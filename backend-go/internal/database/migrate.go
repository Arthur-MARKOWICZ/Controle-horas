package database

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MigrationFiles holds V1..Vn, byte-identical copies of backend/src/database/migrations.
// Never edit an applied migration: add the next version (and keep both backends in sync).
//
//go:embed migrations/*.sql
var MigrationFiles embed.FS

const (
	// MigrationTable is shared with the TS runner (app_schema_migrations).
	MigrationTable = "app_schema_migrations"
	// AdvisoryLockName is hashed by PostgreSQL: pg_advisory_lock(hashtext('controle_horas_schema_migrations')),
	// the same lock the TS runner takes, so both runners exclude each other.
	AdvisoryLockName = "controle_horas_schema_migrations"
	// MigrationSource is written to app_schema_migrations.source for versions applied by Go
	// (TS writes 'typescript', adopted Flyway versions are 'flyway'). Nothing reads it back.
	MigrationSource = "go"
)

// Migration is one versioned SQL file.
type Migration struct {
	Version     int
	Description string
	Filename    string
	SQL         string
	Checksum    string
}

var migrationFilename = regexp.MustCompile(`^V(\d+)__(.+)\.sql$`)

// LoadMigrations reads V<n>__<description>.sql files from the root of fsys, ordered by version.
// The checksum is the SHA-256 (hex) of the content with CRLF normalized to LF, as in migrate.ts.
func LoadMigrations(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	migrations := []Migration{}
	for _, entry := range entries {
		match := migrationFilename.FindStringSubmatch(entry.Name())
		if entry.IsDir() || match == nil {
			continue
		}
		version, err := strconv.Atoi(match[1])
		if err != nil {
			return nil, fmt.Errorf("invalid migration version in %s: %w", entry.Name(), err)
		}
		content, err := fs.ReadFile(fsys, entry.Name())
		if err != nil {
			return nil, err
		}
		sql := string(content)
		sum := sha256.Sum256([]byte(strings.ReplaceAll(sql, "\r\n", "\n")))
		migrations = append(migrations, Migration{
			Version:     version,
			Description: strings.ReplaceAll(match[2], "_", " "),
			Filename:    entry.Name(),
			SQL:         sql,
			Checksum:    hex.EncodeToString(sum[:]),
		})
	}
	sort.Slice(migrations, func(left, right int) bool { return migrations[left].Version < migrations[right].Version })
	return migrations, nil
}

// EmbeddedMigrations returns the migrations compiled into the binary.
func EmbeddedMigrations() ([]Migration, error) {
	sub, err := fs.Sub(MigrationFiles, "migrations")
	if err != nil {
		return nil, err
	}
	return LoadMigrations(sub)
}

// Migrate applies the embedded migrations. Progress lines ("Applied V1__x.sql") go to out (may be nil).
func Migrate(ctx context.Context, pool *pgxpool.Pool, out io.Writer) error {
	migrations, err := EmbeddedMigrations()
	if err != nil {
		return err
	}
	return MigrateWith(ctx, pool, migrations, out)
}

// MigrateWith ports runMigrations(): one dedicated connection holding the advisory lock, metadata
// bootstrap (including Flyway adoption) in its own transaction, checksum verification of applied
// versions, then one transaction per pending migration.
func MigrateWith(ctx context.Context, pool *pgxpool.Pool, migrations []Migration, out io.Writer) (err error) {
	if out == nil {
		out = io.Discard
	}
	connection, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer connection.Release()

	if _, err = connection.Exec(ctx, "SELECT pg_advisory_lock(hashtext($1))", AdvisoryLockName); err != nil {
		return err
	}
	defer func() {
		// Like the TS `.catch(() => undefined)`: an unlock failure never masks the real outcome.
		_, _ = connection.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock(hashtext($1))", AdvisoryLockName)
	}()

	if err = WithTx(ctx, connection, func(tx pgx.Tx) error { return bootstrapMetadata(ctx, tx, migrations) }); err != nil {
		return err
	}

	applied := map[int]string{}
	rows, err := connection.Query(ctx, "SELECT version, checksum FROM app_schema_migrations ORDER BY version")
	if err != nil {
		return err
	}
	for rows.Next() {
		var version int
		var checksum string
		if err = rows.Scan(&version, &checksum); err != nil {
			rows.Close()
			return err
		}
		applied[version] = strings.TrimSpace(checksum)
	}
	if err = rows.Err(); err != nil {
		return err
	}

	for _, migration := range migrations {
		previous, done := applied[migration.Version]
		if done && previous != "" && previous != migration.Checksum {
			return fmt.Errorf("Applied migration V%d checksum changed", migration.Version)
		}
		if done && previous != "" {
			continue
		}
		err = WithTx(ctx, connection, func(tx pgx.Tx) error {
			// Simple protocol: a migration file may contain several statements.
			if _, err := tx.Conn().PgConn().Exec(ctx, migration.SQL).ReadAll(); err != nil {
				return err
			}
			_, err := tx.Exec(ctx,
				`INSERT INTO app_schema_migrations(version, description, checksum, source)
				 VALUES ($1, $2, $3, $4)`,
				migration.Version, migration.Description, migration.Checksum, MigrationSource)
			return err
		})
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Applied %s\n", migration.Filename)
	}
	return nil
}

func tableExists(ctx context.Context, db DBTX, table string) (bool, error) {
	var exists bool
	err := db.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL AS exists", "public."+table).Scan(&exists)
	return exists, err
}

func bootstrapMetadata(ctx context.Context, tx pgx.Tx, migrations []Migration) error {
	appMetadataExists, err := tableExists(ctx, tx, MigrationTable)
	if err != nil {
		return err
	}
	usersExists, err := tableExists(ctx, tx, "users")
	if err != nil {
		return err
	}
	flywayExists, err := tableExists(ctx, tx, "flyway_schema_history")
	if err != nil {
		return err
	}
	if !appMetadataExists && usersExists && !flywayExists {
		return errors.New("Existing schema has no recognized migration metadata; refusing automatic adoption")
	}

	if _, err := tx.Exec(ctx, `
    CREATE TABLE IF NOT EXISTS app_schema_migrations (
      version INTEGER PRIMARY KEY,
      description TEXT NOT NULL,
      checksum CHAR(64) NOT NULL,
      source VARCHAR(20) NOT NULL,
      applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
    )
  `); err != nil {
		return err
	}
	if !flywayExists {
		return nil
	}
	return adoptFlyway(ctx, tx, migrations, usersExists)
}

func adoptFlyway(ctx context.Context, tx pgx.Tx, migrations []Migration, usersExists bool) error {
	failed, err := textColumn(ctx, tx, "SELECT version FROM flyway_schema_history WHERE success = FALSE ORDER BY installed_rank")
	if err != nil {
		return err
	}
	if len(failed) > 0 {
		return fmt.Errorf("Flyway contains failed migration %s; repair it before continuing", nullText(failed[0]))
	}
	applied, err := textColumn(ctx, tx, "SELECT version FROM flyway_schema_history WHERE success = TRUE AND type = 'SQL'")
	if err != nil {
		return err
	}
	// Number.parseInt semantics: "1.1" -> 1, garbage -> NaN (kept as invalidVersion).
	const invalidVersion = -1
	versions := map[int]bool{}
	for _, raw := range applied {
		version := invalidVersion
		if raw != nil {
			if parsed, ok := parseIntPrefix(strings.TrimSpace(*raw)); ok {
				version = parsed
			}
		}
		versions[version] = true
	}
	if usersExists && len(versions) == 0 {
		return errors.New("Existing Flyway schema has no successful versioned SQL migrations; refusing automatic adoption")
	}
	known := map[int]bool{}
	for _, migration := range migrations {
		known[migration.Version] = true
	}
	ordered := make([]int, 0, len(versions))
	for version := range versions {
		ordered = append(ordered, version)
	}
	sort.Ints(ordered) // deterministic error message (JS iterates in insertion order)
	highest := 0
	for _, version := range ordered {
		if version == invalidVersion {
			return errors.New("Flyway contains unknown migration version NaN; refusing automatic adoption")
		}
		if !known[version] {
			return fmt.Errorf("Flyway contains unknown migration version %d; refusing automatic adoption", version)
		}
		if version > highest {
			highest = version
		}
	}
	for version := 1; version <= highest; version++ {
		if !versions[version] {
			return fmt.Errorf("Flyway migration history is missing V%d; refusing automatic adoption", version)
		}
	}
	for _, migration := range migrations {
		if !versions[migration.Version] {
			continue
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO app_schema_migrations(version, description, checksum, source)
         VALUES ($1, $2, $3, 'flyway') ON CONFLICT (version) DO NOTHING`,
			migration.Version, migration.Description, migration.Checksum); err != nil {
			return err
		}
	}
	return nil
}

func textColumn(ctx context.Context, db DBTX, sql string) ([]*string, error) {
	rows, err := db.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[*string])
}

func nullText(value *string) string {
	if value == nil {
		return "null"
	}
	return *value
}

var integerPrefix = regexp.MustCompile(`^[+-]?\d+`)

func parseIntPrefix(raw string) (int, bool) {
	match := integerPrefix.FindString(raw)
	if match == "" {
		return 0, false
	}
	value, err := strconv.Atoi(match)
	return value, err == nil
}
