package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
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
	preview := flag.Bool("preview", false, "run UI on loopback without MySQL; readiness remains unavailable")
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
	handler, err := httpserver.New(ping, application)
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
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}
