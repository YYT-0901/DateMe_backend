package migrations

import (
	"context"
	_ "embed"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
)

//go:embed 0001_initial.sql
var initial string

type SchemaMigration struct {
	Version   uint `gorm:"primaryKey"`
	AppliedAt time.Time
}

// Apply is an explicit administrative operation. MySQL DDL commits implicitly;
// statements are therefore restartable, rather than falsely wrapped as atomic DDL.
func Apply(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Connection(func(conn *gorm.DB) error {
		var locked int
		if err := conn.Raw("SELECT GET_LOCK('dateme_schema_migration', 15)").Scan(&locked).Error; err != nil {
			return err
		}
		if locked != 1 {
			return errors.New("migration lock unavailable")
		}
		defer conn.Exec("DO RELEASE_LOCK('dateme_schema_migration')")
		if err := conn.Exec("CREATE TABLE IF NOT EXISTS schema_migrations (version INT UNSIGNED PRIMARY KEY, applied_at DATETIME(6) NOT NULL) ENGINE=InnoDB").Error; err != nil {
			return err
		}
		var count int64
		if err := conn.Model(&SchemaMigration{}).Where(&SchemaMigration{Version: 1}).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return nil
		}
		for _, statement := range strings.Split(initial, ";") {
			if strings.TrimSpace(statement) == "" {
				continue
			}
			if err := conn.Exec(statement).Error; err != nil {
				return err
			}
		}
		return conn.Create(&SchemaMigration{Version: 1, AppliedAt: time.Now().UTC()}).Error
	})
}
func Check(ctx context.Context, db *gorm.DB) error {
	var row SchemaMigration
	if err := db.WithContext(ctx).Where(&SchemaMigration{Version: 1}).Take(&row).Error; err != nil {
		return errors.New("database schema missing; run the explicit migrate command using a migration account")
	}
	return nil
}
