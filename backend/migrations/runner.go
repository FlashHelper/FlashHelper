// Package migrations applies the embedded, forward-only database history.
package migrations

import (
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

//go:embed *.sql
var scripts embed.FS

type migration struct {
	version  int64
	name     string
	checksum string
	sql      string
}

// Status describes one migration in the binary and its database state.
type Status struct {
	Version int64
	Name    string
	Applied bool
}

// Run verifies all historical checksums and optionally applies pending versions.
// All pending versions and history entries commit together. A failed upgrade
// leaves the database at its previous version. Concurrent runners serialize on
// a transaction-scoped advisory lock; the API never invokes this function.
func Run(ctx context.Context, conn *pgx.Conn, apply bool) ([]Status, error) {
	return run(ctx, conn, scripts, apply)
}

func load(source fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return nil, err
	}
	pattern := regexp.MustCompile(`^([0-9]{4})_[a-z0-9_]+\.sql$`)
	var result []migration
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		match := pattern.FindStringSubmatch(entry.Name())
		if match == nil {
			return nil, fmt.Errorf("invalid migration filename: %s", entry.Name())
		}
		version, _ := strconv.ParseInt(match[1], 10, 64)
		if version != int64(len(result)+1) {
			return nil, fmt.Errorf("migration versions must be contiguous from 0001: %s", entry.Name())
		}
		data, err := fs.ReadFile(source, entry.Name())
		if err != nil {
			return nil, err
		}
		// Git checkouts on Windows may use CRLF; checksums are portable across OSes.
		sql := strings.ReplaceAll(string(data), "\r\n", "\n")
		if strings.TrimSpace(sql) == "" {
			return nil, fmt.Errorf("empty migration: %s", entry.Name())
		}
		result = append(result, migration{version, entry.Name(), fmt.Sprintf("%x", sha256.Sum256([]byte(sql))), sql})
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("no migration files found")
	}
	return result, nil
}

func run(ctx context.Context, conn *pgx.Conn, source fs.FS, apply bool) ([]Status, error) {
	all, err := load(source)
	if err != nil {
		return nil, err
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin migrations: %w", err)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '15s'`); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(724018306131)`); err != nil {
		return nil, fmt.Errorf("lock migrations: %w", err)
	}
	if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version bigint PRIMARY KEY,
		name text NOT NULL UNIQUE,
		checksum text NOT NULL CHECK (length(checksum) = 64),
		applied_at timestamptz NOT NULL DEFAULT now()
	)`); err != nil {
		return nil, fmt.Errorf("create migration history: %w", err)
	}
	rows, err := tx.Query(ctx, `SELECT version, name, checksum FROM schema_migrations ORDER BY version`)
	if err != nil {
		return nil, fmt.Errorf("read migration history: %w", err)
	}
	var history []migration
	for rows.Next() {
		var item migration
		if err := rows.Scan(&item.version, &item.name, &item.checksum); err != nil {
			rows.Close()
			return nil, err
		}
		history = append(history, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, applied := range history {
		if i >= len(all) || applied.version != all[i].version || applied.name != all[i].name {
			return nil, fmt.Errorf("database migration history is not a prefix of this binary at version %d", applied.version)
		}
		if applied.checksum != all[i].checksum {
			return nil, fmt.Errorf("checksum mismatch for %s; restore the original file and add a new version", applied.name)
		}
	}
	result := make([]Status, 0, len(all))
	for i, item := range all {
		applied := i < len(history)
		if apply && !applied {
			// No arguments: pgx uses the simple protocol, supporting full SQL files.
			if _, err := tx.Exec(ctx, item.sql); err != nil {
				return nil, fmt.Errorf("apply %s: %w", item.name, err)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version, name, checksum) VALUES ($1, $2, $3)`,
				item.version, item.name, item.checksum); err != nil {
				return nil, fmt.Errorf("record %s: %w", item.name, err)
			}
			applied = true
		}
		result = append(result, Status{item.version, item.name, applied})
	}
	// Status may inspect an unmanaged database but must leave it untouched.
	if !apply {
		return result, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit migrations: %w", err)
	}
	return result, nil
}
