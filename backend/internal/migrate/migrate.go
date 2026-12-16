package migrate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MigrationFile represents a numbered SQL migration file on disk.
type MigrationFile struct {
	Version  string
	Path     string
	SQL      string
	Checksum string
}

// LoadMigrations reads and sorts *.sql files from dir and computes SHA-256 checksums.
func LoadMigrations(dir string) ([]MigrationFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations directory %q: %w", dir, err)
	}

	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)

	files := make([]MigrationFile, 0, len(names))
	for _, name := range names {
		fullPath := filepath.Join(dir, name)
		raw, err := os.ReadFile(fullPath)
		if err != nil {
			return nil, fmt.Errorf("read migration %q: %w", name, err)
		}
		sum := sha256.Sum256(raw)
		files = append(files, MigrationFile{
			Version:  name,
			Path:     fullPath,
			SQL:      string(raw),
			Checksum: hex.EncodeToString(sum[:]),
		})
	}
	return files, nil
}

// Apply applies all pending migrations in order inside individual transactions.
// It refuses to run if any previously applied migration has a different checksum.
func Apply(ctx context.Context, pool *pgxpool.Pool, dir string) ([]string, error) {
	if pool == nil {
		return nil, errors.New("database pool is nil")
	}

	files, err := LoadMigrations(dir)
	if err != nil {
		return nil, err
	}

	if _, err := pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			checksum TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`); err != nil {
		return nil, fmt.Errorf("ensure schema_migrations table: %w", err)
	}

	var applied []string
	for _, f := range files {
		var existingChecksum string
		err := pool.QueryRow(ctx, `SELECT checksum FROM schema_migrations WHERE version = $1`, f.Version).Scan(&existingChecksum)
		if err == nil {
			if existingChecksum != f.Checksum {
				return applied, fmt.Errorf("migration %q checksum mismatch (applied=%s, disk=%s): refusing to run", f.Version, existingChecksum, f.Checksum)
			}
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return applied, fmt.Errorf("query schema_migrations for %q: %w", f.Version, err)
		}

		tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
		if err != nil {
			return applied, fmt.Errorf("begin tx for %q: %w", f.Version, err)
		}

		if _, err := tx.Exec(ctx, f.SQL); err != nil {
			_ = tx.Rollback(ctx)
			return applied, fmt.Errorf("execute migration %q: %w", f.Version, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version, checksum) VALUES ($1, $2)`, f.Version, f.Checksum); err != nil {
			_ = tx.Rollback(ctx)
			return applied, fmt.Errorf("record migration %q: %w", f.Version, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return applied, fmt.Errorf("commit migration %q: %w", f.Version, err)
		}
		applied = append(applied, f.Version)
	}

	return applied, nil
}
