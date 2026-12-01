package db

//go:generate go tool sqlc generate -f ../../sqlc.yaml

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"strings"

	"github.com/ruiqimao/musubi/minimal-server/internal/db/dbgen"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

var pragmas = []string{
	"_pragma=busy_timeout(5000)",
	"_pragma=journal_mode(WAL)",
	"_pragma=synchronous(NORMAL)",
	"_pragma=foreign_keys(1)",
}

type Database struct {
	db *sql.DB
	q  *dbgen.Queries
}

func Open(ctx context.Context, path string) (*Database, error) {
	dsn := path + "?" + strings.Join(pragmas, "&")
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	// One connection runs one transaction at a time, so seq values are always
	// assigned in commit order. Sync depends on this.
	sqlDB.SetMaxOpenConns(1)

	d := &Database{db: sqlDB, q: dbgen.New(sqlDB)}
	if err := d.migrate(ctx); err != nil {
		sqlDB.Close()
		return nil, err
	}
	return d, nil
}

func (d *Database) Close() error {
	return d.db.Close()
}

func (d *Database) Queries() *dbgen.Queries {
	return d.q
}

// Tx is an active database transaction.
type Tx struct {
	*dbgen.Queries
}

// Tx runs fn in a transaction, committing if it returns nil.
func (d *Database) Tx(ctx context.Context, fn func(*Tx) error) error {
	return d.tx(ctx, func(sqlTx *sql.Tx) error {
		return fn(&Tx{Queries: d.q.WithTx(sqlTx)})
	})
}

func loadMigrations() ([]string, error) {
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		return nil, err
	}
	migrations := make([]string, len(entries))
	for i, e := range entries {
		wantPrefix := fmt.Sprintf("%03d_", i+1)
		if !strings.HasPrefix(e.Name(), wantPrefix) {
			return nil, fmt.Errorf("migration %q does not start with %q", e.Name(), wantPrefix)
		}
		raw, err := fs.ReadFile(migrationFiles, "migrations/"+e.Name())
		if err != nil {
			return nil, err
		}
		migrations[i] = string(raw)
	}
	return migrations, nil
}

func (d *Database) migrate(ctx context.Context) error {
	migrations, err := loadMigrations()
	if err != nil {
		return fmt.Errorf("failed to load migrations: %w", err)
	}
	var version int
	if err := d.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("failed to read schema version: %w", err)
	}
	if version > len(migrations) {
		return fmt.Errorf("database schema version %d is newer than this server supports", version)
	}

	for i := version; i < len(migrations); i++ {
		err := d.tx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1))
			return err
		})
		if err != nil {
			return fmt.Errorf("failed to migrate database to version %d: %w", i+1, err)
		}
	}
	return nil
}

func (d *Database) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
