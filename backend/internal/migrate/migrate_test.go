package migrate

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/repository"
)

func TestLoadMigrations_OrdersAndChecksums(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "002_second.sql"), []byte("SELECT 2;"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "001_first.sql"), []byte("SELECT 1;"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("ignored"), 0o600); err != nil {
		t.Fatal(err)
	}

	files, err := LoadMigrations(dir)
	if err != nil {
		t.Fatalf("LoadMigrations failed: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 sql files, got %d", len(files))
	}
	if files[0].Version != "001_first.sql" || files[1].Version != "002_second.sql" {
		t.Fatalf("unexpected order: %+v", files)
	}
	if len(files[0].Checksum) != 64 {
		t.Fatalf("expected sha256 hex checksum, got %q", files[0].Checksum)
	}
}

func TestApply_IdempotentAndRefusesModifiedChecksum(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("PAYSPLIT_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("skipping PostgreSQL migration test: PAYSPLIT_TEST_DATABASE_URL is not set")
	}

	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("invalid PAYSPLIT_TEST_DATABASE_URL: %v", err)
	}
	dbName := strings.TrimPrefix(parsed.Path, "/")
	if !strings.HasSuffix(dbName, "_test") {
		t.Fatalf("refusing to run against non-test db %q", dbName)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pool, err := repository.NewPostgresPool(ctx, dsn)
	if err != nil {
		t.Fatalf("connect test postgres: %v", err)
	}
	defer pool.Close()

	schemaName := "mig_test_" + strings.ReplaceAll(repository.NewUUID(), "-", "")
	if _, err := pool.Exec(ctx, `CREATE SCHEMA `+schemaName); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), `DROP SCHEMA IF EXISTS `+schemaName+` CASCADE`)
	}()

	if _, err := pool.Exec(ctx, `SET search_path TO `+schemaName); err != nil {
		t.Fatalf("set search_path: %v", err)
	}

	dir := t.TempDir()
	migPath := filepath.Join(dir, "001_test.sql")
	if err := os.WriteFile(migPath, []byte(`CREATE TABLE items (id INT PRIMARY KEY);`), 0o600); err != nil {
		t.Fatal(err)
	}

	applied, err := Apply(ctx, pool, dir)
	if err != nil {
		t.Fatalf("first Apply failed: %v", err)
	}
	if len(applied) != 1 || applied[0] != "001_test.sql" {
		t.Fatalf("unexpected applied list: %+v", applied)
	}

	// Second run must be idempotent.
	applied2, err := Apply(ctx, pool, dir)
	if err != nil {
		t.Fatalf("second Apply failed: %v", err)
	}
	if len(applied2) != 0 {
		t.Fatalf("expected 0 applied on rerun, got %+v", applied2)
	}

	// Modifying an already applied file must fail.
	if err := os.WriteFile(migPath, []byte(`CREATE TABLE items (id BIGINT PRIMARY KEY);`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(ctx, pool, dir); err == nil {
		t.Fatal("expected Apply to refuse modified migration checksum")
	}
}
