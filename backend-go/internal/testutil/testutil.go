// Package testutil provides helpers for integration tests against a real PostgreSQL.
//
// Every test binary (= Go package) gets its own database, derived from TEST_DATABASE_URL, which
// is dropped, recreated and migrated once per run. Packages therefore run in parallel safely;
// tests inside one package must not call t.Parallel() because they share that database.
package testutil

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"controle-horas/backend-go/internal/database"
)

// EnvDatabaseURL names the variable that enables integration tests.
const EnvDatabaseURL = "TEST_DATABASE_URL"

const createDatabaseLock = "controle_horas_go_testutil_create_database"

var (
	sharedOnce sync.Once
	sharedPool *pgxpool.Pool
	sharedErr  error
)

// DatabaseURL returns TEST_DATABASE_URL or skips the test when it is not set.
func DatabaseURL(t testing.TB) string {
	t.Helper()
	value := strings.TrimSpace(os.Getenv(EnvDatabaseURL))
	if value == "" {
		t.Skip(EnvDatabaseURL + " is not set; skipping PostgreSQL integration test")
	}
	return value
}

// NewDB returns the migrated database of this package with every table emptied. Skips without
// TEST_DATABASE_URL. The pool lives until the test binary exits; do not Close it.
func NewDB(t testing.TB) *pgxpool.Pool {
	t.Helper()
	adminURL := DatabaseURL(t)
	sharedOnce.Do(func() { sharedPool, sharedErr = createPackageDatabase(adminURL) })
	if sharedErr != nil {
		t.Fatalf("prepare test database: %v", sharedErr)
	}
	ResetDB(t, sharedPool)
	return sharedPool
}

// ResetDB truncates every table except the migration history.
func ResetDB(t testing.TB, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	rows, err := pool.Query(ctx,
		`SELECT tablename FROM pg_tables WHERE schemaname = 'public' AND tablename <> $1 ORDER BY tablename`,
		database.MigrationTable)
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	if len(tables) == 0 {
		return
	}
	quoted := make([]string, len(tables))
	for index, table := range tables {
		quoted[index] = pgx.Identifier{table}.Sanitize()
	}
	if _, err := pool.Exec(ctx, "TRUNCATE "+strings.Join(quoted, ", ")+" RESTART IDENTITY CASCADE"); err != nil {
		t.Fatalf("truncate tables: %v", err)
	}
}

// PackageDatabaseName is the database used by the current test binary: <base>_<package dir>_<hash>.
func PackageDatabaseName(adminURL string) (string, error) {
	parsed, err := url.Parse(adminURL)
	if err != nil {
		return "", err
	}
	base := strings.TrimPrefix(parsed.Path, "/")
	if base == "" {
		base = "postgres"
	}
	directory, err := os.Getwd()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(directory))
	name := fmt.Sprintf("%s_%s", base, sanitize(filepath.Base(directory)))
	suffix := fmt.Sprintf("_%x", sum[:4])
	if len(name)+len(suffix) > 63 {
		name = name[:63-len(suffix)]
	}
	return name + suffix, nil
}

var unsafeIdentifier = regexp.MustCompile(`[^a-z0-9_]+`)

func sanitize(value string) string {
	return unsafeIdentifier.ReplaceAllString(strings.ToLower(value), "_")
}

func withDatabase(adminURL, name string) (string, error) {
	parsed, err := url.Parse(adminURL)
	if err != nil {
		return "", err
	}
	parsed.Path = "/" + name
	return parsed.String(), nil
}

func createPackageDatabase(adminURL string) (*pgxpool.Pool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	name, err := PackageDatabaseName(adminURL)
	if err != nil {
		return nil, err
	}
	if err := RecreateDatabase(ctx, adminURL, name); err != nil {
		return nil, err
	}
	packageURL, err := withDatabase(adminURL, name)
	if err != nil {
		return nil, err
	}
	pool, err := database.NewPool(context.Background(), packageURL, 5)
	if err != nil {
		return nil, err
	}
	if err := database.Migrate(ctx, pool, nil); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate %s: %w", name, err)
	}
	return pool, nil
}

// RecreateDatabase drops (WITH FORCE) and creates database name on the server of adminURL,
// serialized across concurrent test binaries by an advisory lock.
func RecreateDatabase(ctx context.Context, adminURL, name string) error {
	connection, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return fmt.Errorf("connect to %s: %w", EnvDatabaseURL, err)
	}
	defer connection.Close(context.Background())
	if _, err := connection.Exec(ctx, "SELECT pg_advisory_lock(hashtext($1))", createDatabaseLock); err != nil {
		return err
	}
	defer func() {
		_, _ = connection.Exec(context.Background(), "SELECT pg_advisory_unlock(hashtext($1))", createDatabaseLock)
	}()
	identifier := pgx.Identifier{name}.Sanitize()
	if _, err := connection.Exec(ctx, "DROP DATABASE IF EXISTS "+identifier+" WITH (FORCE)"); err != nil {
		return err
	}
	_, err = connection.Exec(ctx, "CREATE DATABASE "+identifier)
	return err
}

// DropDatabase removes a database created with RecreateDatabase.
func DropDatabase(ctx context.Context, adminURL, name string) error {
	connection, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return err
	}
	defer connection.Close(context.Background())
	_, err = connection.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
	return err
}

// URLForDatabase returns adminURL pointing at another database on the same server.
func URLForDatabase(adminURL, name string) (string, error) { return withDatabase(adminURL, name) }

// MustTime parses an RFC 3339 instant ("2026-07-14T15:00:00Z") or panics.
func MustTime(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		panic(err)
	}
	return parsed
}

// Ptr returns a pointer to value (handy for nullable fields).
func Ptr[T any](value T) *T { return &value }
