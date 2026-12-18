package database_test

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"controle-horas/backend-go/internal/database"
	"controle-horas/backend-go/internal/testutil"
)

// freshDatabase creates an empty database only for this test and drops it afterwards.
func freshDatabase(t *testing.T, suffix string) *pgxpool.Pool {
	t.Helper()
	adminURL := testutil.DatabaseURL(t)
	ctx := context.Background()
	name := "controle_horas_go_db_" + suffix
	if err := testutil.RecreateDatabase(ctx, adminURL, name); err != nil {
		t.Fatal(err)
	}
	databaseURL, err := testutil.URLForDatabase(adminURL, name)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := database.NewPool(ctx, databaseURL, 5)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		if err := testutil.DropDatabase(context.Background(), adminURL, name); err != nil {
			t.Errorf("drop %s: %v", name, err)
		}
	})
	return pool
}

type historyRow struct {
	Version int
	Source  string
}

func history(t *testing.T, pool *pgxpool.Pool) []historyRow {
	t.Helper()
	rows, err := pool.Query(context.Background(), "SELECT version, source FROM app_schema_migrations ORDER BY version")
	if err != nil {
		t.Fatal(err)
	}
	result, err := pgx.CollectRows(rows, pgx.RowToStructByPos[historyRow])
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func TestMigrateFreshDatabaseIsIdempotent(t *testing.T) {
	pool := freshDatabase(t, "fresh")
	ctx := context.Background()
	var output bytes.Buffer
	if err := database.Migrate(ctx, pool, &output); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(output.String(), "Applied V1__create_users_table.sql\n") || strings.Count(output.String(), "Applied ") != 21 {
		t.Fatalf("unexpected output %q", output.String())
	}
	output.Reset()
	if err := database.Migrate(ctx, pool, &output); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if output.Len() != 0 {
		t.Fatalf("second run must apply nothing, got %q", output.String())
	}

	rows := history(t, pool)
	if len(rows) != 21 {
		t.Fatalf("history = %v", rows)
	}
	for index, row := range rows {
		if row.Version != index+1 || row.Source != database.MigrationSource {
			t.Fatalf("history row %d = %+v", index, row)
		}
	}

	var checksum string
	if err := pool.QueryRow(ctx, "SELECT checksum FROM app_schema_migrations WHERE version = 1").Scan(&checksum); err != nil {
		t.Fatal(err)
	}
	if checksum != "867042e6222db642be0c249061befffba8fe2017910f0a374016a698354cd0a2" {
		t.Fatalf("checksum = %s", checksum)
	}

	tableRows, _ := pool.Query(ctx, "SELECT tablename FROM pg_tables WHERE schemaname = 'public' ORDER BY tablename")
	tables, err := pgx.CollectRows(tableRows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"app_schema_migrations", "auth_refresh_tokens", "holiday_rules", "holiday_year_syncs", "holidays", "hour_justifications",
		"mobile_biometric_credentials", "password_reset_tokens", "user_work_schedule_versions", "users", "vacations", "work_logs",
	}
	if !reflect.DeepEqual(tables, want) {
		t.Fatalf("tables = %v", tables)
	}

	var unique, partial bool
	var definition string
	err = pool.QueryRow(ctx, `
		SELECT index.indisunique, index.indpred IS NOT NULL, pg_get_indexdef(index.indexrelid)
		  FROM pg_index index JOIN pg_class class ON class.oid = index.indexrelid
		 WHERE class.relname = 'uk_work_logs_one_open_per_user'`).Scan(&unique, &partial, &definition)
	if err != nil {
		t.Fatal(err)
	}
	if !unique || !partial || !strings.Contains(definition, "(user_id) WHERE (exit_at IS NULL)") {
		t.Fatalf("one-open-log index: unique=%v partial=%v %s", unique, partial, definition)
	}
}

func TestMigrateRunsConcurrentlyUnderTheAdvisoryLock(t *testing.T) {
	pool := freshDatabase(t, "concurrent")
	var group sync.WaitGroup
	errs := make([]error, 3)
	for index := range errs {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			errs[index] = database.Migrate(context.Background(), pool, nil)
		}(index)
	}
	group.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	if rows := history(t, pool); len(rows) != 21 {
		t.Fatalf("history = %v", rows)
	}
}

func TestMigrateContinuesADatabaseMigratedByTypeScript(t *testing.T) {
	pool := freshDatabase(t, "from_ts")
	ctx := context.Background()
	migrations, err := database.EmbeddedMigrations()
	if err != nil {
		t.Fatal(err)
	}
	if err := database.MigrateWith(ctx, pool, migrations[:20], nil); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, "UPDATE app_schema_migrations SET source = 'typescript'")
	var output bytes.Buffer
	if err := database.Migrate(ctx, pool, &output); err != nil {
		t.Fatal(err)
	}
	if output.String() != "Applied V21__add_vacations.sql\n" {
		t.Fatalf("output = %q", output.String())
	}
	rows := history(t, pool)
	if rows[0].Source != "typescript" || rows[20] != (historyRow{Version: 21, Source: database.MigrationSource}) {
		t.Fatalf("history = %v", rows)
	}
}

func TestMigrateRejectsAChangedChecksum(t *testing.T) {
	pool := freshDatabase(t, "checksum")
	ctx := context.Background()
	if err := database.Migrate(ctx, pool, nil); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, "UPDATE app_schema_migrations SET checksum = repeat('0', 64) WHERE version = 5")
	err := database.Migrate(ctx, pool, nil)
	if err == nil || err.Error() != "Applied migration V5 checksum changed" {
		t.Fatalf("error = %v", err)
	}
}

func TestMigrateRollsBackAFailingMigration(t *testing.T) {
	pool := freshDatabase(t, "failing")
	ctx := context.Background()
	broken := []database.Migration{
		{Version: 1, Description: "ok", Filename: "V1__ok.sql", SQL: "CREATE TABLE ok_table (id INT);", Checksum: strings.Repeat("a", 64)},
		{Version: 2, Description: "broken", Filename: "V2__broken.sql", SQL: "CREATE TABLE half (id INT); SELECT * FROM missing_table;", Checksum: strings.Repeat("b", 64)},
	}
	if err := database.MigrateWith(ctx, pool, broken, nil); err == nil {
		t.Fatal("expected failure")
	}
	var halfExists bool
	if err := pool.QueryRow(ctx, "SELECT to_regclass('public.half') IS NOT NULL").Scan(&halfExists); err != nil || halfExists {
		t.Fatalf("failed migration must roll back: exists=%v err=%v", halfExists, err)
	}
	if rows := history(t, pool); len(rows) != 1 || rows[0].Version != 1 {
		t.Fatalf("history = %v", rows)
	}
}

func TestMigrateRefusesAnUnknownExistingSchema(t *testing.T) {
	pool := freshDatabase(t, "unknown")
	exec(t, pool, "CREATE TABLE users (id UUID PRIMARY KEY)")
	err := database.Migrate(context.Background(), pool, nil)
	if err == nil || err.Error() != "Existing schema has no recognized migration metadata; refusing automatic adoption" {
		t.Fatalf("error = %v", err)
	}
}

const flywayTable = `
	CREATE TABLE flyway_schema_history (
	  installed_rank INTEGER PRIMARY KEY, version VARCHAR(50), description VARCHAR(200), type VARCHAR(20),
	  script VARCHAR(1000), checksum INTEGER, installed_by VARCHAR(100), installed_on TIMESTAMP DEFAULT NOW(),
	  execution_time INTEGER, success BOOLEAN
	)`

// Port of the adoption scenario in postgres-integration.test.ts: a Flyway V1-V11 database is
// adopted and brought to the latest version.
func TestMigrateAdoptsSuccessfulFlywayHistory(t *testing.T) {
	pool := freshDatabase(t, "flyway")
	ctx := context.Background()
	if err := database.Migrate(ctx, pool, nil); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		"DROP TABLE vacations", "DROP TABLE hour_justifications", "DROP TABLE holiday_rules", "DROP TABLE holiday_year_syncs", "DROP TABLE holidays",
		"DROP TABLE mobile_biometric_credentials", "DROP TABLE auth_refresh_tokens", "DROP TABLE password_reset_tokens",
		"ALTER TABLE users DROP COLUMN hour_bank_minutes", "ALTER TABLE users DROP COLUMN deactivated_at",
		"DROP TABLE user_work_schedule_versions",
		"ALTER TABLE users DROP CONSTRAINT chk_users_worked_day_totals",
		"ALTER TABLE users DROP COLUMN total_worked_days, DROP COLUMN scheduled_worked_days, DROP COLUMN outside_schedule_worked_days",
		"DROP TABLE app_schema_migrations", flywayTable,
		`INSERT INTO flyway_schema_history(installed_rank,version,description,type,script,success)
		 SELECT value,value::text,'migration','SQL','V'||value,true FROM generate_series(1,11) value`,
	} {
		exec(t, pool, statement)
	}
	if err := database.Migrate(ctx, pool, nil); err != nil {
		t.Fatal(err)
	}
	rows := history(t, pool)
	if len(rows) != 21 {
		t.Fatalf("history = %v", rows)
	}
	for _, row := range rows[:11] {
		if row.Source != "flyway" {
			t.Fatalf("adopted row %+v", row)
		}
	}
	if rows[20] != (historyRow{Version: 21, Source: database.MigrationSource}) {
		t.Fatalf("last row %+v", rows[20])
	}
}

func TestMigrateRefusesBrokenFlywayHistories(t *testing.T) {
	cases := []struct {
		name    string
		inserts string
		message string
	}{
		{"failed migration", `INSERT INTO flyway_schema_history(installed_rank,version,type,success) VALUES (1,'1','SQL',true),(2,'2','SQL',false)`,
			"Flyway contains failed migration 2; repair it before continuing"},
		{"gap", `INSERT INTO flyway_schema_history(installed_rank,version,type,success) VALUES (1,'1','SQL',true),(2,'3','SQL',true)`,
			"Flyway migration history is missing V2; refusing automatic adoption"},
		{"unknown version", `INSERT INTO flyway_schema_history(installed_rank,version,type,success) VALUES (1,'99','SQL',true)`,
			"Flyway contains unknown migration version 99; refusing automatic adoption"},
		{"no versioned migrations with users", `CREATE TABLE users (id UUID PRIMARY KEY)`,
			"Existing Flyway schema has no successful versioned SQL migrations; refusing automatic adoption"},
	}
	for index, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			pool := freshDatabase(t, "flyway_broken_"+string(rune('a'+index)))
			exec(t, pool, flywayTable)
			exec(t, pool, testCase.inserts)
			err := database.Migrate(context.Background(), pool, nil)
			if err == nil || err.Error() != testCase.message {
				t.Fatalf("error = %v", err)
			}
			var metadataExists bool
			_ = pool.QueryRow(context.Background(), "SELECT to_regclass('public.app_schema_migrations') IS NOT NULL").Scan(&metadataExists)
			if metadataExists {
				t.Fatal("the bootstrap transaction must roll back")
			}
		})
	}
}

func TestWithTx(t *testing.T) {
	pool := testutil.NewDB(t)
	ctx := context.Background()
	count := func() int {
		var value int
		if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM holiday_year_syncs").Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	insert := func(db database.DBTX, year int) error {
		_, err := db.Exec(ctx, "INSERT INTO holiday_year_syncs(country_code, year, status) VALUES ('BR', $1, 'SUCCESS')", year)
		return err
	}

	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error { return insert(tx, 2026) }); err != nil {
		t.Fatal(err)
	}
	if count() != 1 {
		t.Fatal("commit expected")
	}

	sentinel := errors.New("stop")
	err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		if err := insert(tx, 2027); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) || count() != 1 {
		t.Fatalf("rollback expected: err=%v count=%d", err, count())
	}

	// Nested WithTx on a pgx.Tx is a savepoint: the failing row is discarded, the outer one kept.
	err = database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		if err := insert(tx, 2028); err != nil {
			return err
		}
		nested := database.WithTx(ctx, tx, func(savepoint pgx.Tx) error { return insert(savepoint, 2026) }) // duplicate key
		if nested == nil {
			t.Error("expected a unique violation inside the savepoint")
		}
		return nil
	})
	if err != nil || count() != 2 {
		t.Fatalf("savepoint expected: err=%v count=%d", err, count())
	}

	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("panic must propagate")
			}
		}()
		_ = database.WithTx(ctx, pool, func(tx pgx.Tx) error {
			_ = insert(tx, 2029)
			panic("boom")
		})
	}()
	if count() != 2 {
		t.Fatal("panic must roll back")
	}
}

func TestHourJustificationsAllowOneActiveRequestPerUserAndDate(t *testing.T) {
	pool := freshDatabase(t, "justifications")
	ctx := context.Background()
	if err := database.Migrate(ctx, pool, nil); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `INSERT INTO users(id, name, email, password_hash) VALUES
		('00000000-0000-0000-0000-000000000001', 'Ana', 'ana@example.com', 'hash')`)
	insert := func(id, status string) error {
		decided := "NULL"
		approved := "NULL"
		if status != "PENDING" {
			decided = "NOW()"
		}
		if status == "APPROVED" {
			approved = "30"
		}
		by := "NULL"
		if status == "APPROVED" {
			by = "'00000000-0000-0000-0000-000000000001'"
		}
		_, err := pool.Exec(ctx, `INSERT INTO hour_justifications
			(id, user_id, justification_date, text, requested_minutes, approved_minutes, status, decided_by_id, decided_at)
			VALUES ($1, '00000000-0000-0000-0000-000000000001', '2026-07-14', 'consulta', 30, `+approved+`, $2, `+by+`, `+decided+`)`, id, status)
		return err
	}
	if err := insert("10000000-0000-0000-0000-000000000001", "REJECTED"); err != nil {
		t.Fatalf("rejected: %v", err)
	}
	if err := insert("10000000-0000-0000-0000-000000000002", "PENDING"); err != nil {
		t.Fatalf("pending after rejected: %v", err)
	}
	if err := insert("10000000-0000-0000-0000-000000000003", "APPROVED"); err == nil {
		t.Fatal("second active justification for the same date must violate the unique index")
	}
	if err := insert("10000000-0000-0000-0000-000000000004", "REJECTED"); err != nil {
		t.Fatalf("a second rejected one must be allowed: %v", err)
	}
}

func TestVacationsRejectOverlappingActivePeriodsOfTheSameUser(t *testing.T) {
	pool := freshDatabase(t, "vacations")
	ctx := context.Background()
	if err := database.Migrate(ctx, pool, nil); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `INSERT INTO users(id, name, email, password_hash) VALUES
		('00000000-0000-0000-0000-000000000001', 'Ana', 'ana@example.com', 'hash'),
		('00000000-0000-0000-0000-000000000002', 'Bia', 'bia@example.com', 'hash')`)
	insert := func(id, userID, start, end, status string) error {
		decided, by := "NULL", "NULL"
		if status == "APPROVED" {
			decided, by = "NOW()", "'"+userID+"'"
		}
		_, err := pool.Exec(ctx, `INSERT INTO vacations (id, user_id, start_date, end_date, status, decided_by_id, decided_at)
			VALUES ($1, $2, $3, $4, $5, `+by+`, `+decided+`)`, id, userID, start, end, status)
		return err
	}
	const ana, bia = "00000000-0000-0000-0000-000000000001", "00000000-0000-0000-0000-000000000002"
	if err := insert("20000000-0000-0000-0000-000000000001", ana, "2026-08-10", "2026-08-20", "APPROVED"); err != nil {
		t.Fatalf("first period: %v", err)
	}
	if err := insert("20000000-0000-0000-0000-000000000002", ana, "2026-08-15", "2026-08-25", "PENDING"); err == nil {
		t.Fatal("an overlapping active period of the same user must violate the exclusion constraint")
	}
	if err := insert("20000000-0000-0000-0000-000000000003", ana, "2026-08-21", "2026-08-30", "PENDING"); err != nil {
		t.Fatalf("an adjacent period must be allowed: %v", err)
	}
	if err := insert("20000000-0000-0000-0000-000000000004", bia, "2026-08-15", "2026-08-25", "PENDING"); err != nil {
		t.Fatalf("another user may overlap: %v", err)
	}
	if err := insert("20000000-0000-0000-0000-000000000005", ana, "2026-08-15", "2026-08-25", "CANCELLED"); err != nil {
		t.Fatalf("a cancelled period must not block: %v", err)
	}
	if err := insert("20000000-0000-0000-0000-000000000006", ana, "2026-08-30", "2026-08-01", "PENDING"); err == nil {
		t.Fatal("end before start must violate the check")
	}
}
