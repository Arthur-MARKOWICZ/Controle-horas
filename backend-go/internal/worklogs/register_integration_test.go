package worklogs_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/database"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidaycal"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/worklogs"
)

// Integration tests of clock-in/clock-out against a real PostgreSQL (TEST_DATABASE_URL).
// DB tests in this package must not call t.Parallel (shared per-package database).

type fixture struct {
	db      *pgxpool.Pool
	repo    *worklogs.Repository
	clock   *clock.Fake
	service *worklogs.Service
}

func newFixture(t *testing.T, now string) fixture {
	t.Helper()
	db := testutil.NewDB(t)
	repo := worklogs.NewRepository(db)
	fake := clock.NewFake(testutil.MustTime(now))
	return fixture{db: db, repo: repo, clock: fake, service: worklogs.NewService(repo, workTime, fake, holidaycal.NoHolidays)}
}

// bigPool opens a second pool on this package's database with room for real concurrency
// (the shared one has 5 connections).
func bigPool(t *testing.T, size int) *pgxpool.Pool {
	t.Helper()
	adminURL := testutil.DatabaseURL(t)
	name, err := testutil.PackageDatabaseName(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	url, err := testutil.URLForDatabase(adminURL, name)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := database.NewPool(context.Background(), url, size)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

type dbLog struct {
	EntryAt     time.Time
	ExitAt      *time.Time
	CloseReason *string
}

func logsOf(t *testing.T, db database.DBTX, userID string) []dbLog {
	t.Helper()
	rows, err := db.Query(context.Background(),
		`SELECT entry_at, exit_at, close_reason FROM work_logs WHERE user_id = $1 ORDER BY entry_at, exit_at NULLS LAST`, userID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	result := []dbLog{}
	for rows.Next() {
		var row dbLog
		if err := rows.Scan(&row.EntryAt, &row.ExitAt, &row.CloseReason); err != nil {
			t.Fatal(err)
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}

func openCount(t *testing.T, db database.DBTX, userID string) int {
	t.Helper()
	var count int
	if err := db.QueryRow(context.Background(), `SELECT COUNT(*) FROM work_logs WHERE user_id = $1 AND exit_at IS NULL`, userID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func totalsOf(t *testing.T, db database.DBTX, userID string) domain.WorkedDayTotals {
	t.Helper()
	return testutil.FindUser(t, db, userID).WorkedDayTotals
}

type dashboardExpectation struct {
	next         domain.NextAction
	worked       int
	paused       int
	balance      int
	hourBank     int
	expectedExit string
	logCount     int
}

func checkDashboard(t *testing.T, step string, got domain.DashboardResponse, want dashboardExpectation) {
	t.Helper()
	exit := "<nil>"
	if got.ExpectedExitAt != nil {
		exit = *got.ExpectedExitAt
	}
	if got.NextAction != want.next || got.WorkedMinutesToday != want.worked || got.PausedMinutesToday != want.paused ||
		got.BalanceMinutesToday != want.balance || got.HourBankMinutes != want.hourBank || exit != want.expectedExit ||
		len(got.WorkLogs) != want.logCount {
		t.Fatalf("%s: got next=%s worked=%d paused=%d balance=%d hourBank=%d exit=%s logs=%d, want %+v",
			step, got.NextAction, got.WorkedMinutesToday, got.PausedMinutesToday, got.BalanceMinutesToday,
			got.HourBankMinutes, exit, len(got.WorkLogs), want)
	}
}

func TestRegister_FullDay(t *testing.T) {
	f := newFixture(t, "2026-07-14T11:00:00Z") // Tuesday 08:00 local
	params := testutil.ScheduledUser()
	params.WorkStartDate = testutil.Ptr("2026-07-14")
	user := testutil.InsertUser(t, f.db, params)
	ctx := context.Background()

	steps := []struct {
		at     string
		action worklogs.Action
		want   dashboardExpectation
	}{
		{"2026-07-14T11:00:00Z", worklogs.ActionEntry, dashboardExpectation{domain.NextPauseOrExit, 0, 0, -480, 0, "2026-07-14T20:00:00.000Z", 1}},
		{"2026-07-14T13:00:00Z", worklogs.ActionPause, dashboardExpectation{domain.NextResume, 120, 0, -360, 0, "2026-07-14T20:00:00.000Z", 1}},
		{"2026-07-14T13:15:00Z", worklogs.ActionResume, dashboardExpectation{domain.NextPauseOrExit, 120, 15, -360, 0, "2026-07-14T20:15:00.000Z", 2}},
		{"2026-07-14T15:00:00Z", worklogs.ActionLunch, dashboardExpectation{domain.NextResume, 225, 15, -255, 0, "2026-07-14T19:15:00.000Z", 2}},
		{"2026-07-14T16:00:00Z", worklogs.ActionResume, dashboardExpectation{domain.NextPauseOrExit, 225, 75, -255, 0, "2026-07-14T20:15:00.000Z", 3}},
		{"2026-07-14T20:45:00Z", worklogs.ActionExit, dashboardExpectation{domain.NextEntry, 510, 75, 30, 30, "2026-07-14T20:15:00.000Z", 3}},
	}
	for _, step := range steps {
		f.clock.Set(testutil.MustTime(step.at))
		dashboard, err := f.service.Register(ctx, user, step.action)
		if err != nil {
			t.Fatalf("%s at %s: %v", step.action, step.at, err)
		}
		checkDashboard(t, string(step.action)+" at "+step.at, dashboard, step.want)
		if dashboard.Date != "2026-07-14" || !dashboard.ScheduleConfigured {
			t.Fatalf("dashboard %+v", dashboard)
		}
	}

	// The open session counts until now: halfway through the afternoon block.
	f.clock.Set(testutil.MustTime("2026-07-14T21:00:00Z"))
	dashboard, err := f.service.Dashboard(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	checkDashboard(t, "after exit", dashboard, dashboardExpectation{domain.NextEntry, 510, 75, 30, 30, "2026-07-14T20:15:00.000Z", 3})

	logs := logsOf(t, f.db, user.ID)
	wantReasons := []string{"PAUSE", "LUNCH", "EXIT"}
	if len(logs) != 3 {
		t.Fatalf("logs %+v", logs)
	}
	for index, log := range logs {
		if log.ExitAt == nil || log.CloseReason == nil || *log.CloseReason != wantReasons[index] {
			t.Fatalf("log %d: %+v", index, log)
		}
	}
	responses := dashboard.WorkLogs
	if responses[0].EntryAt != "2026-07-14T11:00:00.000Z" || *responses[0].ExitAt != "2026-07-14T13:00:00.000Z" ||
		*responses[2].ExitAt != "2026-07-14T20:45:00.000Z" || *responses[2].CloseReason != "EXIT" {
		t.Fatalf("responses %+v", responses)
	}
	if got := totalsOf(t, f.db, user.ID); got != (domain.WorkedDayTotals{Total: 1, InSchedule: 1}) {
		t.Fatalf("totals %+v", got)
	}

	// A second entry the same day starts a new journey.
	f.clock.Set(testutil.MustTime("2026-07-14T22:00:00Z"))
	dashboard, err = f.service.Register(ctx, user, worklogs.ActionEntry)
	if err != nil {
		t.Fatal(err)
	}
	// TS behaviour: today has an open log again, so the day is incomplete and leaves the hour bank
	// until it is closed (or becomes a past day).
	checkDashboard(t, "second entry", dashboard, dashboardExpectation{domain.NextPauseOrExit, 510, 75, 30, 0, "2026-07-14T20:15:00.000Z", 4})
	f.clock.Set(testutil.MustTime("2026-07-14T22:30:00Z"))
	dashboard, err = f.service.Register(ctx, user, worklogs.ActionExit)
	if err != nil {
		t.Fatal(err)
	}
	checkDashboard(t, "second exit", dashboard, dashboardExpectation{domain.NextEntry, 540, 75, 60, 60, "2026-07-14T20:15:00.000Z", 4})
}

func TestRegister_OpenSessionCountsUntilNow(t *testing.T) {
	f := newFixture(t, "2026-07-14T11:00:00Z")
	params := testutil.ScheduledUser()
	params.WorkStartDate = testutil.Ptr("2026-07-14")
	user := testutil.InsertUser(t, f.db, params)
	if _, err := f.service.Register(context.Background(), user, worklogs.ActionEntry); err != nil {
		t.Fatal(err)
	}
	for _, testCase := range []struct {
		advance time.Duration
		worked  int
	}{{90 * time.Second, 1}, {29*time.Minute - 90*time.Second + 59*time.Second, 29}, {time.Second, 30}, {3 * time.Hour, 210}} {
		f.clock.Advance(testCase.advance)
		dashboard, err := f.service.Dashboard(context.Background(), user)
		if err != nil {
			t.Fatal(err)
		}
		if dashboard.WorkedMinutesToday != testCase.worked || dashboard.BalanceMinutesToday != testCase.worked-480 {
			t.Fatalf("at %s: worked %d balance %d, want %d", f.clock.Now().Format(time.RFC3339Nano), dashboard.WorkedMinutesToday, dashboard.BalanceMinutesToday, testCase.worked)
		}
	}
}

func TestRegister_SecondEntryIsAConflict(t *testing.T) {
	f := newFixture(t, "2026-07-14T11:00:00Z")
	user := testutil.InsertUser(t, f.db, testutil.ScheduledUser())
	if _, err := f.service.Register(context.Background(), user, worklogs.ActionEntry); err != nil {
		t.Fatal(err)
	}
	for _, action := range []worklogs.Action{worklogs.ActionEntry, worklogs.ActionResume} {
		f.clock.Advance(time.Minute)
		_, err := f.service.Register(context.Background(), user, action)
		requireAppError(t, err, http.StatusConflict, "An entry is already open. Pause or register the exit first.")
	}
	if got := openCount(t, f.db, user.ID); got != 1 {
		t.Fatalf("open logs %d", got)
	}
	if logs := logsOf(t, f.db, user.ID); len(logs) != 1 || !logs[0].EntryAt.Equal(testutil.MustTime("2026-07-14T11:00:00Z")) {
		t.Fatalf("logs %+v", logs)
	}
}

func TestRegister_ClosingWithoutOpenEntry(t *testing.T) {
	f := newFixture(t, "2026-07-14T11:00:00Z")
	user := testutil.InsertUser(t, f.db, testutil.ScheduledUser())
	// A closed log exists, but nothing is open.
	testutil.InsertWorkLog(t, f.db, testutil.WorkLogParams{UserID: user.ID, EntryAt: testutil.MustTime("2026-07-13T11:00:00Z"), ExitAt: testutil.Ptr(testutil.MustTime("2026-07-13T20:00:00Z"))})
	before := totalsOf(t, f.db, user.ID)
	cases := []struct {
		action  worklogs.Action
		message string
	}{
		{worklogs.ActionPause, "There is no open entry to pause."},
		{worklogs.ActionLunch, "There is no open entry to register lunch."},
		{worklogs.ActionExit, "There is no open entry to register an exit."},
	}
	for _, testCase := range cases {
		t.Run(string(testCase.action), func(t *testing.T) {
			_, err := f.service.Register(context.Background(), user, testCase.action)
			requireAppError(t, err, http.StatusConflict, testCase.message)
		})
	}
	if logs := logsOf(t, f.db, user.ID); len(logs) != 1 || *logs[0].CloseReason != "EXIT" {
		t.Fatalf("logs %+v", logs)
	}
	if got := totalsOf(t, f.db, user.ID); got != before {
		t.Fatalf("totals changed without a close: %+v -> %+v", before, got)
	}
}

func TestRegister_LunchDisabled(t *testing.T) {
	f := newFixture(t, "2026-07-14T11:00:00Z")
	params := testutil.ScheduledUser()
	params.LunchEnabled = false
	params.LunchDurationMinutes = 0
	user := testutil.InsertUser(t, f.db, params)
	if _, err := f.service.Register(context.Background(), user, worklogs.ActionEntry); err != nil {
		t.Fatal(err)
	}
	f.clock.Advance(time.Hour)
	_, err := f.service.Register(context.Background(), user, worklogs.ActionLunch)
	requireAppError(t, err, http.StatusBadRequest, "Lunch registration is disabled for this user.")
	if got := openCount(t, f.db, user.ID); got != 1 {
		t.Fatalf("the open entry must stay open, got %d open", got)
	}
}

func TestRegister_StoresMillisecondInstants(t *testing.T) {
	f := newFixture(t, "2026-07-14T11:00:00.123456789Z")
	user := testutil.InsertUser(t, f.db, testutil.ScheduledUser())
	dashboard, err := f.service.Register(context.Background(), user, worklogs.ActionEntry)
	if err != nil {
		t.Fatal(err)
	}
	if dashboard.WorkLogs[0].EntryAt != "2026-07-14T11:00:00.123Z" {
		t.Fatalf("entry %s", dashboard.WorkLogs[0].EntryAt)
	}
	f.clock.Set(testutil.MustTime("2026-07-14T12:00:00.987654321Z"))
	dashboard, err = f.service.Register(context.Background(), user, worklogs.ActionExit)
	if err != nil {
		t.Fatal(err)
	}
	if *dashboard.WorkLogs[0].ExitAt != "2026-07-14T12:00:00.987Z" || dashboard.WorkedMinutesToday != 60 {
		t.Fatalf("dashboard %+v", dashboard.WorkLogs[0])
	}
	var exact bool
	err = f.db.QueryRow(context.Background(), `SELECT entry_at = '2026-07-14T11:00:00.123Z'::timestamptz AND exit_at = '2026-07-14T12:00:00.987Z'::timestamptz
		FROM work_logs WHERE user_id = $1`, user.ID).Scan(&exact)
	if err != nil || !exact {
		t.Fatalf("stored instants are not millisecond-truncated: %v %v", exact, err)
	}
}

func TestRegister_ExitCrossingMidnight(t *testing.T) {
	f := newFixture(t, "2026-07-15T01:00:00Z") // Tuesday 2026-07-14 22:00 local
	params := testutil.ScheduledUser()
	params.WorkStartDate = testutil.Ptr("2026-07-14")
	user := testutil.InsertUser(t, f.db, params)
	ctx := context.Background()
	if _, err := f.service.Register(ctx, user, worklogs.ActionEntry); err != nil {
		t.Fatal(err)
	}
	// Just before midnight the session belongs to the 14th.
	f.clock.Set(testutil.MustTime("2026-07-15T02:59:00Z"))
	dashboard, err := f.service.Dashboard(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	if dashboard.Date != "2026-07-14" || dashboard.WorkedMinutesToday != 119 {
		t.Fatalf("before midnight %+v", dashboard)
	}
	// After midnight the open session counts only the part of the 15th.
	f.clock.Set(testutil.MustTime("2026-07-15T03:30:00Z"))
	if dashboard, err = f.service.Dashboard(ctx, user); err != nil || dashboard.Date != "2026-07-15" || dashboard.WorkedMinutesToday != 30 ||
		dashboard.NextAction != domain.NextPauseOrExit || len(dashboard.WorkLogs) != 1 {
		t.Fatalf("after midnight %+v %v", dashboard, err)
	}

	f.clock.Set(testutil.MustTime("2026-07-15T05:00:00Z")) // 02:00 local on the 15th
	dashboard, err = f.service.Register(ctx, user, worklogs.ActionExit)
	if err != nil {
		t.Fatal(err)
	}
	// 14th: 22:00-24:00 (120, complete: its last close is EXIT) -> 120 - 480 = -360.
	// 15th (today): spillover 120 minutes, no entry that day -> 120 - 480 = -360.
	if dashboard.WorkedMinutesToday != 120 || dashboard.BalanceMinutesToday != -360 || dashboard.HourBankMinutes != -720 ||
		dashboard.NextAction != domain.NextEntry {
		t.Fatalf("after exit %+v", dashboard)
	}
	if got := totalsOf(t, f.db, user.ID); got != (domain.WorkedDayTotals{Total: 2, InSchedule: 2}) {
		t.Fatalf("totals %+v", got)
	}
	logs, err := f.repo.FindClosedWorkLogs(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if byDate := workTime.WorkedMinutesOnDate(logs, "2026-07-14"); byDate != 120 {
		t.Fatalf("14th %d", byDate)
	}
	if byDate := workTime.WorkedMinutesOnDate(logs, "2026-07-15"); byDate != 120 {
		t.Fatalf("15th %d", byDate)
	}
}

func TestRegister_MidnightCrossingOutsideSchedule(t *testing.T) {
	// Friday 2026-07-17 23:00 local until Saturday 01:00: one date in the schedule, one outside.
	f := newFixture(t, "2026-07-18T02:00:00Z")
	user := testutil.InsertUser(t, f.db, testutil.ScheduledUser())
	if _, err := f.service.Register(context.Background(), user, worklogs.ActionEntry); err != nil {
		t.Fatal(err)
	}
	f.clock.Set(testutil.MustTime("2026-07-18T04:00:00Z"))
	if _, err := f.service.Register(context.Background(), user, worklogs.ActionExit); err != nil {
		t.Fatal(err)
	}
	if got := totalsOf(t, f.db, user.ID); got != (domain.WorkedDayTotals{Total: 2, InSchedule: 1, OutsideSchedule: 1}) {
		t.Fatalf("totals %+v", got)
	}
}

func TestRegister_UsersAreIsolated(t *testing.T) {
	f := newFixture(t, "2026-07-14T11:00:00Z")
	alice := testutil.InsertUser(t, f.db, testutil.ScheduledUser())
	bob := testutil.InsertUser(t, f.db, testutil.ScheduledUser())
	ctx := context.Background()
	if _, err := f.service.Register(ctx, alice, worklogs.ActionEntry); err != nil {
		t.Fatal(err)
	}
	dashboard, err := f.service.Dashboard(ctx, bob)
	if err != nil || dashboard.NextAction != domain.NextEntry || len(dashboard.WorkLogs) != 0 {
		t.Fatalf("bob sees alice's log: %+v %v", dashboard, err)
	}
	_, err = f.service.Register(ctx, bob, worklogs.ActionExit)
	requireAppError(t, err, http.StatusConflict, "There is no open entry to register an exit.")
	if _, err := f.service.Register(ctx, bob, worklogs.ActionEntry); err != nil {
		t.Fatalf("bob cannot enter while alice is open: %v", err)
	}
	f.clock.Advance(time.Hour)
	if _, err := f.service.Register(ctx, bob, worklogs.ActionExit); err != nil {
		t.Fatal(err)
	}
	if openCount(t, f.db, alice.ID) != 1 || openCount(t, f.db, bob.ID) != 0 {
		t.Fatal("bob's exit touched alice")
	}
	if got := totalsOf(t, f.db, alice.ID); got != (domain.WorkedDayTotals{}) {
		t.Fatalf("alice totals %+v", got)
	}
}

func TestRegister_ExitBeforeOpenEntryIsConflictWithoutPartialState(t *testing.T) {
	// An exit instant earlier than the open entry (out-of-order concurrent requests, clock skew)
	// is refused with 409 under the per-user lock instead of hitting chk_work_logs_exit_after_entry (500).
	f := newFixture(t, "2026-07-14T11:00:00Z")
	user := testutil.InsertUser(t, f.db, testutil.ScheduledUser())
	if _, err := f.service.Register(context.Background(), user, worklogs.ActionEntry); err != nil {
		t.Fatal(err)
	}
	for _, action := range []worklogs.Action{worklogs.ActionPause, worklogs.ActionLunch, worklogs.ActionExit} {
		f.clock.Set(testutil.MustTime("2026-07-14T10:59:59Z"))
		_, err := f.service.Register(context.Background(), user, action)
		appError, ok := apperr.As(err)
		if !ok || appError.StatusCode != http.StatusConflict || appError.Message != worklogs.MessageExitBeforeOpenEntry {
			t.Fatalf("%s: expected 409 %q, got %v", action, worklogs.MessageExitBeforeOpenEntry, err)
		}
		if openCount(t, f.db, user.ID) != 1 || totalsOf(t, f.db, user.ID) != (domain.WorkedDayTotals{}) {
			t.Fatalf("%s: partial state left behind", action)
		}
	}
	// The same instant as the entry is allowed (exit_at >= entry_at).
	f.clock.Set(testutil.MustTime("2026-07-14T11:00:00Z"))
	if _, err := f.service.Register(context.Background(), user, worklogs.ActionExit); err != nil {
		t.Fatal(err)
	}
}

// failUserUpdates installs a trigger that makes every UPDATE of users fail for userID, so the
// worked-day recalculation that runs after closing a log raises inside the same transaction.
func failUserUpdates(t *testing.T, db *pgxpool.Pool, userID string) {
	t.Helper()
	ctx := context.Background()
	statements := []string{
		`CREATE TABLE IF NOT EXISTS worklogs_test_failing_users (user_id UUID PRIMARY KEY)`,
		`CREATE OR REPLACE FUNCTION worklogs_test_fail_user_update() RETURNS trigger AS $$
		 BEGIN
		   IF EXISTS (SELECT 1 FROM worklogs_test_failing_users WHERE user_id = NEW.id) THEN
		     RAISE EXCEPTION 'injected failure';
		   END IF;
		   RETURN NEW;
		 END $$ LANGUAGE plpgsql`,
		`DROP TRIGGER IF EXISTS worklogs_test_fail_user_update ON users`,
		`CREATE TRIGGER worklogs_test_fail_user_update BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION worklogs_test_fail_user_update()`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, statement := range []string{
			`DROP TRIGGER IF EXISTS worklogs_test_fail_user_update ON users`,
			`DROP FUNCTION IF EXISTS worklogs_test_fail_user_update()`,
			`DROP TABLE IF EXISTS worklogs_test_failing_users`,
		} {
			if _, err := db.Exec(context.Background(), statement); err != nil {
				t.Errorf("%s: %v", statement, err)
			}
		}
	})
	if _, err := db.Exec(ctx, `INSERT INTO worklogs_test_failing_users (user_id) VALUES ($1)`, userID); err != nil {
		t.Fatal(err)
	}
}

func TestRegister_FailureMidTransactionLeavesNoPartialState(t *testing.T) {
	f := newFixture(t, "2026-07-14T11:00:00Z")
	user := testutil.InsertUser(t, f.db, testutil.ScheduledUser())
	ctx := context.Background()
	if _, err := f.service.Register(ctx, user, worklogs.ActionEntry); err != nil {
		t.Fatal(err)
	}
	failUserUpdates(t, f.db, user.ID)
	f.clock.Advance(time.Hour)
	for _, action := range []worklogs.Action{worklogs.ActionPause, worklogs.ActionLunch, worklogs.ActionExit} {
		_, err := f.service.Register(ctx, user, action)
		if err == nil || !containsInjected(err) {
			t.Fatalf("%s: expected injected failure, got %v", action, err)
		}
		// The UPDATE of work_logs ran before the failing recalculation: it must have been rolled back.
		if openCount(t, f.db, user.ID) != 1 {
			t.Fatalf("%s: the open log was closed despite the failure", action)
		}
	}
	// Administrative operations roll back too.
	_, err := f.service.CreateAdministrative(ctx, user, testutil.MustTime("2026-07-13T11:00:00Z"), testutil.MustTime("2026-07-13T20:00:00Z"))
	if err == nil {
		t.Fatal("expected failure")
	}
	if logs := logsOf(t, f.db, user.ID); len(logs) != 1 {
		t.Fatalf("logs %+v", logs)
	}
}

func containsInjected(err error) bool { return strings.Contains(err.Error(), "injected failure") }

func TestRegister_CancelledContextChangesNothing(t *testing.T) {
	f := newFixture(t, "2026-07-14T11:00:00Z")
	user := testutil.InsertUser(t, f.db, testutil.ScheduledUser())
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.service.Register(cancelled, user, worklogs.ActionEntry); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if logs := logsOf(t, f.db, user.ID); len(logs) != 0 {
		t.Fatalf("logs %+v", logs)
	}
	if _, err := f.service.Register(context.Background(), user, worklogs.ActionEntry); err != nil {
		t.Fatal(err)
	}
	f.clock.Advance(time.Hour)
	if _, err := f.service.Register(cancelled, user, worklogs.ActionExit); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	if openCount(t, f.db, user.ID) != 1 {
		t.Fatal("cancelled exit closed the log")
	}
}

// runConcurrently starts every call at the same time and returns their errors.
func runConcurrently(count int, call func(index int) error) []error {
	errs := make([]error, count)
	start := make(chan struct{})
	var group sync.WaitGroup
	for index := 0; index < count; index++ {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			<-start
			errs[index] = call(index)
		}(index)
	}
	close(start)
	group.Wait()
	return errs
}

func classify(t *testing.T, errs []error, conflictMessage string) int {
	t.Helper()
	successes := 0
	for _, err := range errs {
		if err == nil {
			successes++
			continue
		}
		appError, ok := apperr.As(err)
		if !ok || appError.StatusCode != http.StatusConflict || appError.Message != conflictMessage {
			t.Fatalf("unexpected error %v", err)
		}
	}
	return successes
}

const concurrency = 40

func concurrentService(t *testing.T, now string) (*pgxpool.Pool, *worklogs.Service, *clock.Fake) {
	t.Helper()
	testutil.NewDB(t)
	pool := bigPool(t, concurrency+5)
	fake := clock.NewFake(testutil.MustTime(now))
	return pool, worklogs.NewService(worklogs.NewRepository(pool), workTime, fake, holidaycal.NoHolidays), fake
}

func TestRegister_ConcurrentEntries(t *testing.T) {
	pool, service, _ := concurrentService(t, "2026-07-14T11:00:00Z")
	for round := 0; round < 3; round++ {
		testutil.NewDB(t)
		user := testutil.InsertUser(t, pool, testutil.ScheduledUser())
		errs := runConcurrently(concurrency, func(index int) error {
			action := worklogs.ActionEntry
			if index%2 == 1 {
				action = worklogs.ActionResume
			}
			_, err := service.Register(context.Background(), user, action)
			return err
		})
		if successes := classify(t, errs, "An entry is already open. Pause or register the exit first."); successes != 1 {
			t.Fatalf("round %d: %d successes", round, successes)
		}
		if got := openCount(t, pool, user.ID); got != 1 {
			t.Fatalf("round %d: %d open logs", round, got)
		}
		if logs := logsOf(t, pool, user.ID); len(logs) != 1 {
			t.Fatalf("round %d: %d logs", round, len(logs))
		}
	}
}

func TestRegister_ConcurrentCloses(t *testing.T) {
	cases := []struct {
		name    string
		actions []worklogs.Action
	}{
		{"exit", []worklogs.Action{worklogs.ActionExit}},
		{"pause", []worklogs.Action{worklogs.ActionPause}},
		{"mixed pause, lunch and exit", []worklogs.Action{worklogs.ActionPause, worklogs.ActionLunch, worklogs.ActionExit}},
	}
	messages := map[worklogs.Action]string{
		worklogs.ActionPause: "There is no open entry to pause.",
		worklogs.ActionLunch: "There is no open entry to register lunch.",
		worklogs.ActionExit:  "There is no open entry to register an exit.",
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			pool, service, fake := concurrentService(t, "2026-07-14T11:00:00Z")
			user := testutil.InsertUser(t, pool, testutil.ScheduledUser())
			if _, err := service.Register(context.Background(), user, worklogs.ActionEntry); err != nil {
				t.Fatal(err)
			}
			fake.Advance(4 * time.Hour)
			errs := runConcurrently(concurrency, func(index int) error {
				_, err := service.Register(context.Background(), user, testCase.actions[index%len(testCase.actions)])
				return err
			})
			successes := 0
			for index, err := range errs {
				if err == nil {
					successes++
					continue
				}
				action := testCase.actions[index%len(testCase.actions)]
				requireAppError(t, err, http.StatusConflict, messages[action])
			}
			if successes != 1 {
				t.Fatalf("%d successes", successes)
			}
			logs := logsOf(t, pool, user.ID)
			if len(logs) != 1 || logs[0].ExitAt == nil || !logs[0].ExitAt.Equal(testutil.MustTime("2026-07-14T15:00:00Z")) {
				t.Fatalf("logs %+v", logs)
			}
			if got := totalsOf(t, pool, user.ID); got != (domain.WorkedDayTotals{Total: 1, InSchedule: 1}) {
				t.Fatalf("totals %+v", got)
			}
		})
	}
}

func TestRegister_ConcurrentEntryAndExitStress(t *testing.T) {
	// Many goroutines alternate entry/exit with a clock that only moves forward. Whatever the
	// interleaving: never more than one open log, no overlapping closed logs, totals consistent.
	pool, service, fake := concurrentService(t, "2026-07-14T11:00:00Z")
	user := testutil.InsertUser(t, pool, testutil.ScheduledUser())
	var mutex sync.Mutex
	errs := runConcurrently(concurrency, func(index int) error {
		for iteration := 0; iteration < 5; iteration++ {
			action := worklogs.ActionEntry
			if (index+iteration)%2 == 1 {
				action = worklogs.ActionExit
			}
			mutex.Lock()
			fake.Advance(time.Second)
			mutex.Unlock()
			_, err := service.Register(context.Background(), user, action)
			if err != nil {
				// Out-of-order instants are refused with 409 under the per-user lock; anything else is a bug.
				if appError, ok := apperr.As(err); !ok || appError.StatusCode != http.StatusConflict {
					return err
				}
			}
		}
		return nil
	})
	for _, err := range errs {
		if err != nil {
			t.Fatalf("unexpected error %v", err)
		}
	}
	if got := openCount(t, pool, user.ID); got > 1 {
		t.Fatalf("%d open logs", got)
	}
	var overlaps int
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM work_logs a JOIN work_logs b
		ON a.user_id = b.user_id AND a.id < b.id
		AND a.entry_at < COALESCE(b.exit_at, 'infinity') AND b.entry_at < COALESCE(a.exit_at, 'infinity')
		WHERE a.user_id = $1`, user.ID).Scan(&overlaps); err != nil {
		t.Fatal(err)
	}
	if overlaps != 0 {
		t.Fatalf("%d overlapping logs after the stress run", overlaps)
	}
	stored := totalsOf(t, pool, user.ID)
	recalculated, err := worklogs.NewRepository(pool).RecalculateWorkedDayTotals(context.Background(), user.ID)
	if err != nil || stored != recalculated {
		t.Fatalf("stored %+v, recalculated %+v, %v", stored, recalculated, err)
	}
}

func TestAdministrative_ConcurrentOverlappingCreates(t *testing.T) {
	pool, service, _ := concurrentService(t, "2026-07-14T15:00:00Z")
	user := testutil.InsertUser(t, pool, testutil.ScheduledUser())
	errs := runConcurrently(concurrency, func(index int) error {
		entry := testutil.MustTime("2026-07-13T11:00:00Z").Add(time.Duration(index) * time.Minute)
		_, err := service.CreateAdministrative(context.Background(), user, entry, entry.Add(8*time.Hour))
		return err
	})
	if successes := classify(t, errs, "Overlapping work log already exists for this period"); successes != 1 {
		t.Fatalf("%d successes", successes)
	}
	if logs := logsOf(t, pool, user.ID); len(logs) != 1 {
		t.Fatalf("logs %+v", logs)
	}
	if got := totalsOf(t, pool, user.ID); got != (domain.WorkedDayTotals{Total: 1, InSchedule: 1}) {
		t.Fatalf("totals %+v", got)
	}
}

func TestRegister_EntryBeforePreviousExitIsConflict(t *testing.T) {
	// An entry instant earlier than the last exit (out-of-order concurrent requests, clock skew)
	// would overlap the closed log, so it is refused with 409 under the per-user lock.
	f := newFixture(t, "2026-07-14T12:00:00Z")
	user := testutil.InsertUser(t, f.db, testutil.ScheduledUser())
	testutil.InsertWorkLog(t, f.db, testutil.WorkLogParams{UserID: user.ID, EntryAt: testutil.MustTime("2026-07-14T11:00:00Z"), ExitAt: testutil.Ptr(testutil.MustTime("2026-07-14T13:00:00Z"))})
	for _, action := range []worklogs.Action{worklogs.ActionEntry, worklogs.ActionResume} {
		_, err := f.service.Register(context.Background(), user, action)
		appError, ok := apperr.As(err)
		if !ok || appError.StatusCode != http.StatusConflict || appError.Message != worklogs.MessageEntryBeforePreviousExit {
			t.Fatalf("%s: expected 409 %q, got %v", action, worklogs.MessageEntryBeforePreviousExit, err)
		}
		if logs := logsOf(t, f.db, user.ID); len(logs) != 1 || openCount(t, f.db, user.ID) != 0 {
			t.Fatalf("%s: logs %+v", action, logs)
		}
	}
	// Exactly at the previous exit is allowed (touching intervals do not overlap).
	f.clock.Set(testutil.MustTime("2026-07-14T13:00:00Z"))
	if _, err := f.service.Register(context.Background(), user, worklogs.ActionEntry); err != nil {
		t.Fatal(err)
	}
	if openCount(t, f.db, user.ID) != 1 {
		t.Fatal("entry at the previous exit instant was not opened")
	}
}
