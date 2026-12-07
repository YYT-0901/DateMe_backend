package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
	_ "time/tzdata"

	"dateme/internal/config"
	"dateme/internal/database"
	"dateme/internal/httpserver"
	"dateme/internal/service"
	"dateme/migrations"
	"dateme/web"

	"github.com/joho/godotenv"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("application stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	preview := flag.Bool("preview", false, "run on loopback without MySQL; readiness remains unavailable")
	frontendDir := flag.String("frontend", "", "React build directory; defaults to ../DateMe_frontend/dist when present")
	migrate := flag.Bool("migrate", false, "apply explicit versioned schema using a migration account, then exit")
	flag.Parse()
	if *preview && *migrate {
		return errors.New("preview and migrate cannot be combined")
	}
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("cannot load .env; check file permissions and syntax")
	}
	cfg, err := config.Load(*preview)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var ping httpserver.PingFunc
	var application *service.Service
	var workerDone chan struct{}
	if !*preview {
		connectCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		db, err := database.Open(connectCtx, cfg)
		cancel()
		if err != nil {
			return err
		}
		pool, err := db.DB()
		if err != nil {
			return errors.New("cannot access MySQL connection pool")
		}
		defer pool.Close()
		ping = pool.PingContext
		if *migrate {
			return migrations.Apply(ctx, db)
		}
		if err := cfg.ValidateApp(); err != nil {
			return err
		}
		if err := migrations.Check(ctx, db); err != nil {
			return err
		}
		catalog, err := web.Catalog()
		if err != nil {
			return err
		}
		application = service.New(db, cfg, catalog)
		workerDone = make(chan struct{})
		go func() { defer close(workerDone); application.RunWorker(ctx) }()
		defer func() {
			stop()
			select {
			case <-workerDone:
			case <-time.After(5 * time.Second):
				slog.Warn("worker shutdown timed out; leased mail jobs will recover on restart")
			}
		}()
	}
	path := *frontendDir
	if path == "" {
		path = filepath.Join("..", "DateMe_frontend", "dist")
	}
	var frontend fs.FS
	root, err := os.OpenRoot(path)
	if err == nil {
		defer root.Close()
		frontend = root.FS()
	} else if *frontendDir != "" || !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("open frontend build: %w", err)
	}
	handler, err := httpserver.New(ping, application, frontend)
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr: cfg.HTTPAddr, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
	}
	result := make(chan error, 1)
	go func() { result <- server.ListenAndServe() }()
	slog.Info("starting HTTP server", "address", cfg.HTTPAddr, "preview", *preview)
	select {
	case err := <-result:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		if application != nil && application.Realtime != nil {
			application.Realtime.CloseAll()
		}
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}
