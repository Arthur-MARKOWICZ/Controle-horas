package worklogs_test

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/worklogs"
)

func TestAdministrative_CreateUpdateDelete(t *testing.T) {
	f := newFixture(t, "2026-07-14T15:00:00Z")
	user := testutil.InsertUser(t, f.db, testutil.UnscheduledUser())
	other := testutil.InsertUser(t, f.db, testutil.UnscheduledUser())
	ctx := context.Background()

	created, err := f.service.CreateAdministrative(ctx, user, testutil.MustTime("2026-07-13T11:00:00Z"), testutil.MustTime("2026-07-13T20:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if created.EntryAt != "2026-07-13T11:00:00.000Z" || *created.ExitAt != "2026-07-13T20:00:00.000Z" || *created.CloseReason != "EXIT" {
		t.Fatalf("created %+v", created)
	}
	// Unscheduled user: the Monday counts as outside the schedule.
	if got := totalsOf(t, f.db, user.ID); got != (domain.WorkedDayTotals{Total: 1, OutsideSchedule: 1}) {
		t.Fatalf("totals %+v", got)
	}

	overlaps := []struct{ name, entry, exit string }{
		{"overlapping the end", "2026-07-13T19:00:00Z", "2026-07-13T21:00:00Z"},
		{"overlapping the start", "2026-07-13T10:00:00Z", "2026-07-13T11:00:01Z"},
		{"inside", "2026-07-13T12:00:00Z", "2026-07-13T13:00:00Z"},
		{"covering", "2026-07-13T10:00:00Z", "2026-07-13T21:00:00Z"},
	}
	for _, testCase := range overlaps {
		t.Run("create rejects "+testCase.name, func(t *testing.T) {
			_, err := f.service.CreateAdministrative(ctx, user, testutil.MustTime(testCase.entry), testutil.MustTime(testCase.exit))
			requireAppError(t, err, http.StatusConflict, "Overlapping work log already exists for this period")
		})
	}
	// Touching intervals do not overlap.
	adjacent, err := f.service.CreateAdministrative(ctx, user, testutil.MustTime("2026-07-13T20:00:00Z"), testutil.MustTime("2026-07-13T21:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	// Another user's logs never overlap.
	if _, err := f.service.CreateAdministrative(ctx, other, testutil.MustTime("2026-07-13T11:00:00Z"), testutil.MustTime("2026-07-13T20:00:00Z")); err != nil {
		t.Fatal(err)
	}

	updated, err := f.service.UpdateAdministrative(ctx, user, created.ID, testutil.MustTime("2026-07-13T10:30:00Z"), testutil.MustTime("2026-07-13T19:30:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != created.ID || updated.EntryAt != "2026-07-13T10:30:00.000Z" || *updated.ExitAt != "2026-07-13T19:30:00.000Z" {
		t.Fatalf("updated %+v", updated)
	}
	// Updating against itself is not an overlap, against another log is.
	if _, err := f.service.UpdateAdministrative(ctx, user, created.ID, testutil.MustTime("2026-07-13T10:00:00Z"), testutil.MustTime("2026-07-13T19:00:00Z")); err != nil {
		t.Fatal(err)
	}
	_, err = f.service.UpdateAdministrative(ctx, user, created.ID, testutil.MustTime("2026-07-13T10:00:00Z"), testutil.MustTime("2026-07-13T20:30:00Z"))
	requireAppError(t, err, http.StatusConflict, "Overlapping work log already exists for this period")
	_, err = f.service.UpdateAdministrative(ctx, user, created.ID, testutil.MustTime("2026-07-13T20:00:00Z"), testutil.MustTime("2026-07-13T19:00:00Z"))
	requireAppError(t, err, http.StatusBadRequest, "Exit time must be after entry time")

	// Not found: unknown id, or a log of another user.
	_, err = f.service.UpdateAdministrative(ctx, other, created.ID, testutil.MustTime("2026-07-12T10:00:00Z"), testutil.MustTime("2026-07-12T11:00:00Z"))
	requireAppError(t, err, http.StatusNotFound, "Work log not found")
	requireAppError(t, f.service.DeleteAdministrative(ctx, other, created.ID), http.StatusNotFound, "Work log not found")
	requireAppError(t, f.service.DeleteAdministrative(ctx, user, "00000000-0000-4000-8000-00000000ffff"), http.StatusNotFound, "Work log not found")

	if err := f.service.DeleteAdministrative(ctx, user, adjacent.ID); err != nil {
		t.Fatal(err)
	}
	requireAppError(t, f.service.DeleteAdministrative(ctx, user, adjacent.ID), http.StatusNotFound, "Work log not found")
	if err := f.service.DeleteAdministrative(ctx, user, created.ID); err != nil {
		t.Fatal(err)
	}
	if got := totalsOf(t, f.db, user.ID); got != (domain.WorkedDayTotals{}) {
		t.Fatalf("totals after deleting everything %+v", got)
	}
	if got := totalsOf(t, f.db, other.ID); got != (domain.WorkedDayTotals{Total: 1, OutsideSchedule: 1}) {
		t.Fatalf("other totals %+v", got)
	}
}

func TestAdministrative_OpenLogs(t *testing.T) {
	f := newFixture(t, "2026-07-14T15:00:00Z")
	user := testutil.InsertUser(t, f.db, testutil.ScheduledUser())
	ctx := context.Background()
	open := testutil.InsertWorkLog(t, f.db, testutil.WorkLogParams{UserID: user.ID, EntryAt: testutil.MustTime("2026-07-14T11:00:00Z")})

	_, err := f.service.UpdateAdministrative(ctx, user, open.ID, testutil.MustTime("2026-07-14T10:00:00Z"), testutil.MustTime("2026-07-14T12:00:00Z"))
	requireAppError(t, err, http.StatusConflict, "An open work log cannot be edited administratively")
	requireAppError(t, f.service.DeleteAdministrative(ctx, user, open.ID), http.StatusConflict, "An open work log cannot be deleted administratively")
	// A closed period after the open entry overlaps it (open logs extend to infinity).
	_, err = f.service.CreateAdministrative(ctx, user, testutil.MustTime("2026-07-14T13:00:00Z"), testutil.MustTime("2026-07-14T14:00:00Z"))
	requireAppError(t, err, http.StatusConflict, "Overlapping work log already exists for this period")
	// A period that ends exactly at the open entry does not.
	if _, err := f.service.CreateAdministrative(ctx, user, testutil.MustTime("2026-07-14T10:00:00Z"), testutil.MustTime("2026-07-14T11:00:00Z")); err != nil {
		t.Fatal(err)
	}
	if openCount(t, f.db, user.ID) != 1 {
		t.Fatal("the open log must be untouched")
	}
}

func TestHourBankRecalculationIsPersisted(t *testing.T) {
	// Mirrors the TS integration case: an unscheduled employee with one 9-hour forgotten day.
	f := newFixture(t, "2026-07-14T15:00:00Z")
	user := testutil.InsertUser(t, f.db, testutil.UnscheduledUser())
	ctx := context.Background()
	created, err := f.service.CreateAdministrative(ctx, user, testutil.MustTime("2026-07-13T10:30:00Z"), testutil.MustTime("2026-07-13T19:30:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	result, err := f.service.RecalculateHourBank(ctx, user)
	if err != nil || result != (domain.HourBankRecalculationResponse{PreviousHourBankMinutes: 0, HourBankMinutes: 540}) {
		t.Fatalf("got %+v %v", result, err)
	}
	if stored := testutil.FindUser(t, f.db, user.ID).HourBankMinutes; stored != 540 {
		t.Fatalf("stored %d", stored)
	}
	if err := f.service.DeleteAdministrative(ctx, user, created.ID); err != nil {
		t.Fatal(err)
	}
	result, err = f.service.RecalculateHourBank(ctx, user)
	if err != nil || result != (domain.HourBankRecalculationResponse{PreviousHourBankMinutes: 540, HourBankMinutes: 0}) {
		t.Fatalf("got %+v %v", result, err)
	}
	if _, err := worklogs.NewRepository(f.db).ReplaceHourBankMinutes(ctx, "00000000-0000-4000-8000-00000000ffff", 1); err == nil ||
		err.Error() != "User not found while replacing hour bank balance" {
		t.Fatalf("got %v", err)
	}
}

func TestRecalculateWorkedDaysUsesHistoricalSchedule(t *testing.T) {
	f := newFixture(t, "2026-08-27T15:00:00Z")
	params := testutil.ScheduledUser()
	params.WorkStartDate = testutil.Ptr("2026-08-18")
	user := testutil.InsertUser(t, f.db, params)
	ctx := context.Background()
	for _, pair := range [][2]string{
		{"2026-08-18T11:21:00Z", "2026-08-18T20:20:00Z"}, {"2026-08-19T11:23:00Z", "2026-08-19T20:19:00Z"},
		{"2026-08-20T11:22:00Z", "2026-08-20T20:19:00Z"}, {"2026-08-21T11:06:00Z", "2026-08-21T20:10:00Z"},
		{"2026-08-24T11:13:00Z", "2026-08-24T20:09:00Z"}, {"2026-08-25T11:19:00Z", "2026-08-25T20:19:00Z"},
		{"2026-08-26T11:23:00Z", "2026-08-26T20:19:00Z"},
	} {
		if _, err := f.service.CreateAdministrative(ctx, user, testutil.MustTime(pair[0]), testutil.MustTime(pair[1])); err != nil {
			t.Fatal(err)
		}
	}
	if got := totalsOf(t, f.db, user.ID); got != (domain.WorkedDayTotals{Total: 7, InSchedule: 7}) {
		t.Fatalf("totals %+v", got)
	}
	// Saturday 15th: outside the schedule. Inserted behind the service's back, then recalculated.
	testutil.InsertWorkLog(t, f.db, testutil.WorkLogParams{UserID: user.ID, EntryAt: testutil.MustTime("2026-08-15T11:00:00Z"), ExitAt: testutil.Ptr(testutil.MustTime("2026-08-15T20:00:00Z"))})
	totals, err := f.service.RecalculateWorkedDays(ctx, user)
	if err != nil || totals != (domain.WorkedDayTotals{Total: 8, InSchedule: 7, OutsideSchedule: 1}) {
		t.Fatalf("got %+v %v", totals, err)
	}
	// Friday 23:30 to Saturday 01:30 local: Saturday is a new outside-schedule date.
	if _, err := f.service.CreateAdministrative(ctx, user, testutil.MustTime("2026-08-22T02:30:00Z"), testutil.MustTime("2026-08-22T04:30:00Z")); err != nil {
		t.Fatal(err)
	}
	if got := totalsOf(t, f.db, user.ID); got != (domain.WorkedDayTotals{Total: 9, InSchedule: 7, OutsideSchedule: 2}) {
		t.Fatalf("totals %+v", got)
	}
	// From 2026-08-01 on Saturdays are scheduled: both Saturdays move inside the schedule.
	if _, err := f.db.Exec(ctx, `INSERT INTO user_work_schedule_versions (user_id, effective_from, work_days) VALUES ($1, '2026-08-01', $2)`,
		user.ID, "MONDAY,TUESDAY,WEDNESDAY,THURSDAY,FRIDAY,SATURDAY"); err != nil {
		t.Fatal(err)
	}
	totals, err = f.service.RecalculateWorkedDays(ctx, user)
	if err != nil || totals != (domain.WorkedDayTotals{Total: 9, InSchedule: 9}) {
		t.Fatalf("got %+v %v", totals, err)
	}
	versions, err := f.repo.FindWorkScheduleVersions(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []worklogs.WorkScheduleVersion{
		{EffectiveFrom: "0001-01-01", WorkDays: days(domain.Monday, domain.Tuesday, domain.Wednesday, domain.Thursday, domain.Friday)},
		{EffectiveFrom: "2026-08-01", WorkDays: days(domain.Monday, domain.Tuesday, domain.Wednesday, domain.Thursday, domain.Friday, domain.Saturday)},
	}
	if !reflect.DeepEqual(versions, want) {
		t.Fatalf("versions %+v", versions)
	}
	if _, err := f.repo.RecalculateWorkedDayTotals(ctx, "00000000-0000-4000-8000-00000000ffff"); err == nil {
		t.Fatal("expected user not found")
	}
}

func TestRepository_Queries(t *testing.T) {
	f := newFixture(t, "2026-07-14T15:00:00Z")
	user := testutil.InsertUser(t, f.db, testutil.ScheduledUser())
	other := testutil.InsertUser(t, f.db, testutil.ScheduledUser())
	ctx := context.Background()
	at := testutil.MustTime
	insert := func(userID, entry, exit string, reason ...domain.CloseReason) domain.WorkLog {
		params := testutil.WorkLogParams{UserID: userID, EntryAt: at(entry)}
		if exit != "" {
			params.ExitAt = testutil.Ptr(at(exit))
		}
		if len(reason) > 0 {
			params.CloseReason = &reason[0]
		}
		return testutil.InsertWorkLog(t, f.db, params)
	}
	early := insert(user.ID, "2026-07-12T11:00:00Z", "2026-07-12T12:00:00Z")
	crossing := insert(user.ID, "2026-07-14T01:00:00Z", "2026-07-14T05:00:00Z", domain.ClosePause) // 13th 22:00 -> 14th 02:00 local
	day := insert(user.ID, "2026-07-14T11:00:00Z", "2026-07-14T13:00:00Z", domain.CloseLunch)
	open := insert(user.ID, "2026-07-14T14:00:00Z", "")
	insert(other.ID, "2026-07-14T09:00:00Z", "")

	ids := func(logs []domain.WorkLog) []string {
		result := []string{}
		for _, log := range logs {
			result = append(result, log.ID)
		}
		return result
	}
	start, end := at("2026-07-14T03:00:00Z"), at("2026-07-15T03:00:00Z")

	found, err := f.repo.FindOpenWorkLog(ctx, user.ID)
	if err != nil || found == nil || found.ID != open.ID || found.ExitAt != nil || found.CloseReason != nil {
		t.Fatalf("open %+v %v", found, err)
	}
	if found, err := f.repo.FindOpenWorkLog(ctx, "00000000-0000-4000-8000-00000000ffff"); err != nil || found != nil {
		t.Fatalf("missing open %+v %v", found, err)
	}
	overlapping, err := f.repo.FindWorkLogsOverlappingRange(ctx, user.ID, start, end)
	if err != nil || !reflect.DeepEqual(ids(overlapping), []string{crossing.ID, day.ID, open.ID}) {
		t.Fatalf("overlapping %v %v", ids(overlapping), err)
	}
	if !reflect.DeepEqual(overlapping[1], day) {
		t.Fatalf("mapping: got %+v, want %+v", overlapping[1], day)
	}
	inRange, err := f.repo.FindWorkLogsInRange(ctx, user.ID, start, end)
	if err != nil || !reflect.DeepEqual(ids(inRange), []string{day.ID, open.ID}) {
		t.Fatalf("in range %v %v", ids(inRange), err)
	}
	until, err := f.repo.FindWorkLogsUntil(ctx, user.ID, nil, at("2026-07-14T11:00:00Z"))
	if err != nil || !reflect.DeepEqual(ids(until), []string{early.ID, crossing.ID}) {
		t.Fatalf("until (no start) %v %v", ids(until), err)
	}
	until, err = f.repo.FindWorkLogsUntil(ctx, user.ID, testutil.Ptr(at("2026-07-14T01:00:00Z")), end)
	if err != nil || !reflect.DeepEqual(ids(until), []string{crossing.ID, day.ID, open.ID}) {
		t.Fatalf("until %v %v", ids(until), err)
	}
	closed, err := f.repo.FindClosedWorkLogs(ctx, user.ID)
	if err != nil || !reflect.DeepEqual(ids(closed), []string{early.ID, crossing.ID, day.ID}) {
		t.Fatalf("closed %v %v", ids(closed), err)
	}
	first, err := f.repo.FindFirstWorkLog(ctx, user.ID)
	if err != nil || first == nil || first.ID != early.ID {
		t.Fatalf("first %+v %v", first, err)
	}
	if first, err := f.repo.FindFirstWorkLog(ctx, "00000000-0000-4000-8000-00000000ffff"); err != nil || first != nil {
		t.Fatalf("missing first %+v %v", first, err)
	}
	empty, err := f.repo.FindWorkLogsInRange(ctx, user.ID, at("2030-01-01T00:00:00Z"), at("2030-01-02T00:00:00Z"))
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty must be a non-nil empty slice: %#v %v", empty, err)
	}
	// Close the open log: CloseOpenWorkLog reports whether it closed anything.
	closedNow, err := f.repo.CloseOpenWorkLog(ctx, user.ID, at("2026-07-14T16:00:00Z"), domain.CloseExit)
	if err != nil || !closedNow {
		t.Fatalf("close %v %v", closedNow, err)
	}
	closedNow, err = f.repo.CloseOpenWorkLog(ctx, user.ID, at("2026-07-14T17:00:00Z"), domain.CloseExit)
	if err != nil || closedNow {
		t.Fatalf("second close %v %v", closedNow, err)
	}
}

func TestRepository_WithDBRunsInsideTheCallerTransaction(t *testing.T) {
	f := newFixture(t, "2026-07-14T15:00:00Z")
	user := testutil.InsertUser(t, f.db, testutil.ScheduledUser())
	ctx := context.Background()
	tx, err := f.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	bound := f.repo.WithDB(tx)
	if err := bound.OpenWorkLog(ctx, user.ID, testutil.MustTime("2026-07-14T11:00:00Z")); err != nil {
		t.Fatal(err)
	}
	if closed, err := bound.CloseOpenWorkLog(ctx, user.ID, testutil.MustTime("2026-07-14T12:00:00Z"), domain.CloseExit); err != nil || !closed {
		t.Fatalf("close %v %v", closed, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if logs := logsOf(t, f.db, user.ID); len(logs) != 0 {
		t.Fatalf("rolled back work leaked: %+v", logs)
	}
}

func TestRepository_ImportClosedWorkLogs(t *testing.T) {
	f := newFixture(t, "2026-07-14T15:00:00Z")
	alice := testutil.InsertUser(t, f.db, testutil.ScheduledUser())
	bob := testutil.InsertUser(t, f.db, testutil.ScheduledUser())
	ctx := context.Background()
	at := testutil.MustTime
	testutil.InsertWorkLog(t, f.db, testutil.WorkLogParams{UserID: alice.ID, EntryAt: at("2026-07-10T11:00:00Z"), ExitAt: testutil.Ptr(at("2026-07-10T20:00:00Z"))})
	rows := []worklogs.ImportedWorkLog{
		{RowNumber: 2, UserID: alice.ID, EntryAt: at("2026-07-13T11:00:00Z"), ExitAt: at("2026-07-13T20:00:00Z"), CloseReason: domain.CloseExit},
		{RowNumber: 3, UserID: alice.ID, EntryAt: at("2026-07-13T11:00:00Z"), ExitAt: at("2026-07-13T20:00:00Z"), CloseReason: domain.CloseExit},
		{RowNumber: 4, UserID: alice.ID, EntryAt: at("2026-07-10T12:00:00Z"), ExitAt: at("2026-07-10T13:00:00Z"), CloseReason: domain.CloseExit},
		{RowNumber: 5, UserID: bob.ID, EntryAt: at("2026-07-11T11:00:00Z"), ExitAt: at("2026-07-11T12:00:00Z"), CloseReason: domain.ClosePause},
		{RowNumber: 6, UserID: bob.ID, EntryAt: at("2026-07-12T12:00:00Z"), ExitAt: at("2026-07-12T11:00:00Z"), CloseReason: domain.CloseExit},
		{RowNumber: 7, UserID: "00000000-0000-4000-8000-00000000ffff", EntryAt: at("2026-07-12T11:00:00Z"), ExitAt: at("2026-07-12T12:00:00Z"), CloseReason: domain.CloseExit},
	}
	rowErrors, err := f.repo.ImportClosedWorkLogs(ctx, rows)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]string{
		3: "Overlapping work log already exists for this period",
		4: "Overlapping work log already exists for this period",
		6: `new row for relation "work_logs" violates check constraint "chk_work_logs_exit_after_entry"`,
		7: `insert or update on table "work_logs" violates foreign key constraint "work_logs_user_id_fkey"`,
	}
	if !reflect.DeepEqual(rowErrors, want) {
		t.Fatalf("errors %#v", rowErrors)
	}
	if logs := logsOf(t, f.db, alice.ID); len(logs) != 2 {
		t.Fatalf("alice logs %+v", logs)
	}
	bobLogs := logsOf(t, f.db, bob.ID)
	if len(bobLogs) != 1 || *bobLogs[0].CloseReason != "PAUSE" {
		t.Fatalf("bob logs %+v", bobLogs)
	}
	// Totals of every imported user were recalculated in the import transaction. The pre-existing
	// Friday log of alice is counted as well (absolute totals).
	if got := totalsOf(t, f.db, alice.ID); got != (domain.WorkedDayTotals{Total: 2, InSchedule: 2}) {
		t.Fatalf("alice totals %+v", got)
	}
	if got := totalsOf(t, f.db, bob.ID); got != (domain.WorkedDayTotals{Total: 1, OutsideSchedule: 1}) {
		t.Fatalf("bob totals %+v", got)
	}
	// Nothing to import is a no-op.
	if rowErrors, err := f.repo.ImportClosedWorkLogs(ctx, nil); err != nil || len(rowErrors) != 0 {
		t.Fatalf("empty import %v %v", rowErrors, err)
	}
	// A cancelled context aborts the whole import.
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.repo.ImportClosedWorkLogs(cancelled, []worklogs.ImportedWorkLog{
		{RowNumber: 2, UserID: bob.ID, EntryAt: at("2026-07-01T11:00:00Z"), ExitAt: at("2026-07-01T12:00:00Z"), CloseReason: domain.CloseExit},
	}); err == nil {
		t.Fatal("expected an error")
	}
	if len(logsOf(t, f.db, bob.ID)) != 1 {
		t.Fatal("cancelled import wrote rows")
	}
}
