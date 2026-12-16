package testdb_test

import (
	"context"
	"testing"

	"github.com/Sus-Nexus07/Paysplit/backend/internal/migrate"
	"github.com/Sus-Nexus07/Paysplit/backend/internal/testdb"
)

func TestHarness_AppliesAllMigrations(t *testing.T) {
	pool := testdb.OpenPool(t)
	ctx := context.Background()

	files, err := migrate.LoadMigrations(testdb.MigrationsDir())
	if err != nil {
		t.Fatalf("LoadMigrations: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("expected at least one migration file on disk")
	}

	applied := make(map[string]string)
	rows, err := pool.Query(ctx, `SELECT version, checksum FROM schema_migrations`)
	if err != nil {
		t.Fatalf("query schema_migrations: %v", err)
	}
	defer rows.Close()

	for rows.Next() {
		var version, checksum string
		if err := rows.Scan(&version, &checksum); err != nil {
			t.Fatalf("scan schema_migrations: %v", err)
		}
		applied[version] = checksum
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate schema_migrations: %v", err)
	}

	for _, f := range files {
		gotChecksum, ok := applied[f.Version]
		if !ok {
			t.Fatalf("migration %q on disk was NOT applied by the test harness", f.Version)
		}
		if gotChecksum != f.Checksum {
			t.Fatalf("migration %q checksum mismatch: got %q, want %q", f.Version, gotChecksum, f.Checksum)
		}
	}
}
