//go:build integration

// Package testutil starts real Postgres and Redis containers for integration
// tests. The bugs these tests cover live in SQL and in Redis command
// semantics, so neither is mocked.
package testutil

import (
	"context"
	"fmt"
	"testing"

	"github.com/AnkitSinha0/HashVault/internal/database"
	goredis "github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// Env holds the handles shared by every test in a package.
type Env struct {
	DB    *gorm.DB
	Redis *goredis.Client
}

// Start boots one Postgres and one Redis container and migrates the schema.
// Call it from TestMain, and call stop when the package's tests are done.
func Start(ctx context.Context) (env *Env, stop func(), err error) {
	var started []testcontainers.Container
	stop = func() {
		for _, c := range started {
			_ = testcontainers.TerminateContainer(c)
		}
	}
	defer func() {
		if err != nil {
			stop()
		}
	}()

	pg, err := tcpostgres.Run(ctx, "postgres:16-alpine",
		tcpostgres.WithDatabase("hashvault"),
		tcpostgres.WithUsername("hashvault"),
		tcpostgres.WithPassword("hashvault"),
		tcpostgres.BasicWaitStrategies(),
	)
	if pg != nil {
		started = append(started, pg)
	}
	if err != nil {
		return nil, stop, fmt.Errorf("starting postgres: %w", err)
	}
	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return nil, stop, err
	}

	rc, err := tcredis.Run(ctx, "redis:7-alpine")
	if rc != nil {
		started = append(started, rc)
	}
	if err != nil {
		return nil, stop, fmt.Errorf("starting redis: %w", err)
	}
	redisURL, err := rc.ConnectionString(ctx)
	if err != nil {
		return nil, stop, err
	}
	opts, err := goredis.ParseURL(redisURL)
	if err != nil {
		return nil, stop, err
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		return nil, stop, err
	}
	if err := database.AutoMigrate(db); err != nil {
		return nil, stop, fmt.Errorf("migrating: %w", err)
	}
	return &Env{DB: db, Redis: goredis.NewClient(opts)}, stop, nil
}

// Reset empties every table and Redis, so tests don't see each other's data.
func (e *Env) Reset(t *testing.T) {
	t.Helper()
	if err := e.DB.Exec(`TRUNCATE users, folders, storage_objects, files, share_links CASCADE`).Error; err != nil {
		t.Fatalf("truncating: %v", err)
	}
	if err := e.Redis.FlushDB(context.Background()).Err(); err != nil {
		t.Fatalf("flushing redis: %v", err)
	}
}
