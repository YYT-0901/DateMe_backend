package database

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"time"

	"dateme/internal/config"

	driver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open establishes a bounded, UTC MySQL connection without changing its schema.
func Open(ctx context.Context, c config.Config) (*gorm.DB, error) {
	dsn := driver.NewConfig()
	dsn.User = c.MySQLUser
	dsn.Passwd = c.MySQLPassword
	dsn.Net = "tcp"
	dsn.Addr = net.JoinHostPort(c.MySQLHost, c.MySQLPort)
	dsn.DBName = c.MySQLDatabase
	dsn.ParseTime = true
	dsn.Loc = time.UTC
	dsn.TLSConfig = c.MySQLTLS
	dsn.Timeout = 5 * time.Second
	dsn.ReadTimeout = 5 * time.Second
	dsn.WriteTimeout = 5 * time.Second
	dsn.Params = map[string]string{"charset": "utf8mb4", "time_zone": "'+00:00'"}
	pool, err := sql.Open("mysql", dsn.FormatDSN())
	if err != nil {
		return nil, errors.New("MySQL configuration rejected")
	}
	pool.SetMaxOpenConns(10)
	pool.SetMaxIdleConns(5)
	pool.SetConnMaxLifetime(3 * time.Minute)
	pool.SetConnMaxIdleTime(time.Minute)
	if err := pool.PingContext(ctx); err != nil {
		pool.Close()
		return nil, errors.New("MySQL connection failed; check local configuration and server availability")
	}
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: pool, SkipInitializeWithVersion: true}), &gorm.Config{
		DisableAutomaticPing: true,
		Logger:               logger.Default.LogMode(logger.Silent),
		NowFunc:              func() time.Time { return time.Now().UTC() },
	})
	if err != nil {
		pool.Close()
		return nil, errors.New("GORM initialization failed")
	}
	return db, nil
}
