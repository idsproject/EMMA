package data

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres" // postgres:// driver
	_ "github.com/golang-migrate/migrate/v4/source/file"       // file:// source
)

// MigrationsTable is the golang-migrate version table used by EMMA.
//
// It must never be "schema_migrations", which is the table Rails uses; the
// gateway compose stack also gives every service bundle its own table.
const MigrationsTable = "go_schema_migrations"

// migrationsTableParam is the golang-migrate postgres driver option naming
// the version table.
const migrationsTableParam = "x-migrations-table"

// ErrMigrationsTable is returned when DB_URL names a migrations table other
// than [MigrationsTable].
var ErrMigrationsTable = errors.New("DB_URL must not name a migrations table other than " + MigrationsTable)

// MigrationURL returns connectionStr with x-migrations-table set to
// [MigrationsTable] when it is not already present. It returns
// [ErrMigrationsTable] if connectionStr names any other table.
func MigrationURL(connectionStr string) (string, error) {
	u, err := url.Parse(connectionStr)
	if err != nil {
		return "", fmt.Errorf("unable to parse DB_URL: %w", err)
	}
	q := u.Query()
	switch table := q.Get(migrationsTableParam); table {
	case "":
		q.Set(migrationsTableParam, MigrationsTable)
	case MigrationsTable:
	default:
		return "", fmt.Errorf("%w (got %q)", ErrMigrationsTable, table)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// sourceURL turns a migrations directory into a golang-migrate source URL.
func sourceURL(migrationDir string) string {
	if strings.Contains(migrationDir, "://") {
		return migrationDir
	}
	return "file://" + migrationDir
}

// RunMigrations applies all pending up migrations from migrationDir to the
// database at connectionStr. It returns the schema version before and after,
// whether the schema is left in a dirty state, and any error. A missing initial
// version or an already up-to-date schema is not treated as an error.
func RunMigrations(migrationDir, connectionStr string) (uint, uint, bool, error) {
	var from, to uint
	var dirty bool

	dbURL, err := MigrationURL(connectionStr)
	if err != nil {
		return from, to, dirty, err
	}

	migration, err := migrate.New(sourceURL(migrationDir), dbURL)
	if err != nil {
		return from, to, dirty, fmt.Errorf("failed to create migration: %w", err)
	}
	defer migration.Close() //nolint:errcheck

	from, dirty, err = migration.Version()
	if err != nil && !errors.Is(err, migrate.ErrNilVersion) {
		return from, to, dirty, fmt.Errorf("failed to get from version: %w", err)
	}

	err = migration.Up()
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return from, to, dirty, fmt.Errorf("failed to run migrations: %w", err)
	}

	to, dirty, err = migration.Version()
	if err != nil && !errors.Is(err, migrate.ErrNilVersion) {
		return from, to, dirty, fmt.Errorf("failed to get to version: %w", err)
	}

	return from, to, dirty, nil
}

// RollbackMigrations applies all down migrations from migrationDir to the
// database at connectionStr. It is used by tests.
func RollbackMigrations(migrationDir, connectionStr string) error {
	dbURL, err := MigrationURL(connectionStr)
	if err != nil {
		return err
	}
	migration, err := migrate.New(sourceURL(migrationDir), dbURL)
	if err != nil {
		return fmt.Errorf("failed to create migration: %w", err)
	}
	defer migration.Close() //nolint:errcheck
	err = migration.Down()
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("failed to roll back migrations: %w", err)
	}
	return nil
}
