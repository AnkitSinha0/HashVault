package database

import (
	"fmt"
	"io"
	stdlog "log"
	"os"
	"time"

	"github.com/AnkitSinha0/HashVault/internal/config"
	"github.com/AnkitSinha0/HashVault/internal/models"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// NewSQLLogger is GORM's default logger (same output, colours and slow-query
// threshold), with one change: SQL is logged with placeholders, not values.
// GORM otherwise inlines every value, so in development each signup printed
// its bcrypt hash and each lookup the email it searched for (A29). In
// development every statement is logged; otherwise only slow ones and errors.
func NewSQLLogger(env string, w io.Writer) gormlogger.Interface {
	level := gormlogger.Warn
	if env == "development" {
		level = gormlogger.Info
	}
	return gormlogger.New(stdlog.New(w, "\r\n", stdlog.LstdFlags), gormlogger.Config{
		SlowThreshold:        200 * time.Millisecond,
		LogLevel:             level,
		Colorful:             true,
		ParameterizedQueries: true,
	})
}

func NewPostgresDB(cfg *config.Config, log *zap.Logger) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(cfg.Database.DSN), &gorm.Config{
		Logger: NewSQLLogger(cfg.Server.Env, os.Stdout),
	})
	if err != nil {
		return nil, fmt.Errorf("opening postgres connection: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("getting underlying sql.DB: %w", err)
	}

	// Tune the connection pool.
	// MaxOpenConns caps total connections to Postgres (default is unlimited — dangerous).
	// MaxIdleConns limits idle connections kept alive between requests.
	// ConnMaxLifetime prevents stale connections after a DB restart or network hiccup.
	sqlDB.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(time.Duration(cfg.Database.ConnMaxLifetime) * time.Second)

	if err := sqlDB.Ping(); err != nil {
		return nil, fmt.Errorf("pinging postgres: %w", err)
	}

	log.Info("connected to postgres",
		zap.Int("max_open_conns", cfg.Database.MaxOpenConns),
		zap.Int("max_idle_conns", cfg.Database.MaxIdleConns),
	)

	return db, nil
}

func AutoMigrate(db *gorm.DB) error {
	if err := db.AutoMigrate(
		&models.User{},
		&models.Folder{},
		&models.StorageObject{},
		&models.File{},
		&models.ShareLink{},
	); err != nil {
		return err
	}
	// GORM tags can't express an index on an expression. New emails are stored
	// lowercased, but this also covers rows written before that, and makes the
	// database, not a racy check in the service, the judge of "taken". It fails
	// if two existing users differ only in case; merge or rename one first.
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_lower ON users (lower(email))`).Error; err != nil {
		return fmt.Errorf("creating idx_users_email_lower (two users whose emails differ only in case?): %w", err)
	}
	return nil
}
