package testdb

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/migrate"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MigrationsDir returns the absolute path to backend/migrations.
func MigrationsDir() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return filepath.Join("..", "..", "migrations")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "migrations"))
}

// OpenPool creates a throwaway schema in the test PostgreSQL database, applies all
// migrations using internal/migrate, and registers cleanup to drop the schema.
// It skips loudly when PAYSPLIT_TEST_DATABASE_URL is not set and refuses to run
// against non-localhost hosts or databases not ending in _test.
func OpenPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := strings.TrimSpace(os.Getenv("PAYSPLIT_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("skipping PostgreSQL integration test: PAYSPLIT_TEST_DATABASE_URL is not set")
	}

	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("invalid PAYSPLIT_TEST_DATABASE_URL: %v", err)
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "localhost" && host != "127.0.0.1" && host != "::1" {
		t.Fatalf("refusing to run integration tests against non-localhost host %q", host)
	}
	dbName := strings.TrimPrefix(parsed.Path, "/")
	if !strings.HasSuffix(dbName, "_test") {
		t.Fatalf("refusing to run integration tests against database %q: name must end in _test", dbName)
	}

	schemaName := "test_run_" + strings.ReplaceAll(repository.NewUUID(), "-", "")

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse test dsn: %v", err)
	}
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = make(map[string]string)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schemaName

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	adminPool, err := repository.NewPostgresPool(ctx, dsn)
	if err != nil {
		t.Fatalf("connect test postgres: %v", err)
	}
	defer adminPool.Close()

	// Serialize schema creation and migrations across parallel test packages
	// so database-wide statements like CREATE EXTENSION IF NOT EXISTS do not race.
	lockConn, err := adminPool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire migration lock connection: %v", err)
	}
	if _, err := lockConn.Exec(ctx, `SELECT pg_advisory_lock(88421001)`); err != nil {
		lockConn.Release()
		t.Fatalf("acquire migration advisory lock: %v", err)
	}
	defer func() {
		_, _ = lockConn.Exec(context.Background(), `SELECT pg_advisory_unlock(88421001)`)
		lockConn.Release()
	}()

	if _, err := adminPool.Exec(ctx, `CREATE SCHEMA `+schemaName); err != nil {
		t.Fatalf("create throwaway schema %s: %v", schemaName, err)
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("create scoped test pool: %v", err)
	}

	t.Cleanup(func() {
		pool.Close()
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		if ap, err := repository.NewPostgresPool(cleanupCtx, dsn); err == nil {
			_, _ = ap.Exec(cleanupCtx, `DROP SCHEMA IF EXISTS `+schemaName+` CASCADE`)
			ap.Close()
		}
	})

	if _, err := migrate.Apply(ctx, pool, MigrationsDir()); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	return pool
}
