package database

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"dateme/internal/config"

	"gorm.io/gorm"
)

type integrationProbe struct {
	ID    uint64 `gorm:"primaryKey"`
	Label string
	At    time.Time
}

func TestMySQLIntegration(t *testing.T) {
	if os.Getenv("DATEME_MYSQL_TEST") != "1" {
		t.Skip("set DATEME_MYSQL_TEST=1 and MYSQL_* for an isolated *_test database")
	}
	c, err := config.Load(false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(c.MySQLDatabase, "_test") {
		t.Fatal("integration tests require a dedicated database ending in _test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db, err := Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	// A temporary table on one connection leaves the database schema unchanged.
	err = db.WithContext(ctx).Connection(func(conn *gorm.DB) error {
		if err := conn.Exec("CREATE TEMPORARY TABLE integration_probes (id BIGINT UNSIGNED PRIMARY KEY, label VARCHAR(100) NOT NULL, at DATETIME(6) NOT NULL)").Error; err != nil {
			return err
		}
		defer conn.Exec("DROP TEMPORARY TABLE integration_probes")
		abort := errors.New("rollback probe")
		instant := time.Date(2026, 11, 26, 10, 0, 0, 0, time.FixedZone("UTC+8", 8*3600)).UTC()
		err := conn.Transaction(func(tx *gorm.DB) error {
			probe := integrationProbe{ID: 1, Label: "朋友见面 🌿", At: instant}
			if err := tx.Create(&probe).Error; err != nil {
				return err
			}
			var got integrationProbe
			if err := tx.First(&got, probe.ID).Error; err != nil {
				return err
			}
			if got.Label != probe.Label || !got.At.Equal(instant) || got.At.Location() != time.UTC {
				return errors.New("UTF-8 or UTC round trip failed")
			}
			return abort
		})
		if !errors.Is(err, abort) {
			return errors.New("transaction did not reach rollback probe")
		}
		var count int64
		if err := conn.Model(&integrationProbe{}).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return errors.New("transaction rollback left a record behind")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
