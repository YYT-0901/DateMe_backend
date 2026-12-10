package migrations

import (
	"context"
	_ "embed"
	"errors"
	"strings"
	"time"

	driver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

//go:embed 0001_initial.sql
var initial string

//go:embed 0002_availability_rules.sql
var availabilityRules string

//go:embed 0003_ai_integration.sql
var aiIntegration string

//go:embed 0004_oauth_login.sql
var oauthLogin string

//go:embed 0005_oauth_registration.sql
var oauthRegistration string

//go:embed 0006_notification_preferences.sql
var notificationPreferences string

//go:embed 0007_friend_aliases.sql
var friendAliases string

//go:embed 0008_push_devices.sql
var pushDevices string

//go:embed 0009_native_oauth.sql
var nativeOAuth string

var scripts = []string{initial, availabilityRules, aiIntegration, oauthLogin, oauthRegistration, notificationPreferences, friendAliases, pushDevices, nativeOAuth}

type SchemaMigration struct {
	Version   uint `gorm:"primaryKey"`
	AppliedAt time.Time
}

// Apply is an explicit administrative operation. MySQL DDL commits implicitly;
// statements are therefore restartable, rather than falsely wrapped as atomic DDL.
func Apply(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Connection(func(conn *gorm.DB) error {
		// Connection supplies a reusable statement. Clone each independent query
		// so one version's WHERE clause cannot leak into the next version check.
		conn = conn.Session(&gorm.Session{NewDB: true})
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
		for i, script := range scripts {
			version := uint(i + 1)
			var count int64
			if err := conn.Model(&SchemaMigration{}).Where(&SchemaMigration{Version: version}).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				continue
			}
			for _, statement := range strings.Split(script, ";") {
				trimmed := strings.TrimSpace(statement)
				if trimmed == "" {
					continue
				}
				if err := conn.Exec(trimmed).Error; err != nil {
					var mysqlErr *driver.MySQLError
					if errors.As(err, &mysqlErr) && mysqlErr.Number == 1060 &&
						strings.Contains(strings.ToUpper(trimmed), "ADD COLUMN") {
						continue
					}
					return err
				}
			}
			if err := conn.Create(&SchemaMigration{Version: version, AppliedAt: time.Now().UTC()}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
func Check(ctx context.Context, db *gorm.DB) error {
	var row SchemaMigration
	if err := db.WithContext(ctx).Where(&SchemaMigration{Version: uint(len(scripts))}).Take(&row).Error; err != nil {
		return errors.New("database schema missing; run the explicit migrate command using a migration account")
	}
	return nil
}
