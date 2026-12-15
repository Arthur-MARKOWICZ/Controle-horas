package worklogs_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidaycal"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/worklogs"
)

// Unit tests of WorkLogService with a fake store: ports the "Administrative work-log
// characterization" and the dashboard cases of "Holiday characterization".

var characterizationNow = testutil.MustTime("2026-07-14T15:00:00Z")

func characterizationUser(modify ...func(*domain.User)) domain.User {
	user := domain.User{
		ID: "00000000-0000-4000-8000-000000000001", Name: "Root", Email: "root@example.com", PasswordHash: "hash",
		Role: domain.RoleAdmin, WorkStartDate: testutil.Ptr("2026-07-01"), DailyWorkloadMinutes: 480,
		StandardEntryTime: testutil.Ptr("08:00"), StandardExitTime: testutil.Ptr("17:00"), LunchEnabled: true,
		LunchDurationMinutes: 60, WorkDays: days(domain.Monday, domain.Tuesday, domain.Wednesday, domain.Thursday, domain.Friday),
		CreatedAt: characterizationNow, UpdatedAt: characterizationNow,
	}
	for _, apply := range modify {
		apply(&user)
	}
	return user
}

type call struct {
	method string
	args   []any
}

// fakeStore implements worklogs.Store. Unset behaviours return zero values; every call is recorded.
type fakeStore struct {
	calls          []call
	openErr        error
	closeResult    bool
	closeErr       error
	created        domain.WorkLog
	createErr      error
	updated        *domain.WorkLog
	updateErr      error
	deleted        bool
	deleteErr      error
	overlapping    []domain.WorkLog
	overlappingErr error
	until          []domain.WorkLog
	untilErr       error
	first          *domain.WorkLog
	firstErr       error
	credits        map[string]int
	creditsErr     error
	replaced       domain.HourBankRecalculationResponse
	replaceErr     error
	totals         domain.WorkedDayTotals
	totalsErr      error
}

func (f *fakeStore) record(method string, args ...any) { f.calls = append(f.calls, call{method, args}) }

func (f *fakeStore) called(method string) []call {
	result := []call{}
	for _, entry := range f.calls {
		if entry.method == method {
			result = append(result, entry)
		}
	}
	return result
}

func (f *fakeStore) OpenWorkLog(_ context.Context, userID string, entryAt time.Time) error {
	f.record("OpenWorkLog", userID, entryAt)
	return f.openErr
}

func (f *fakeStore) CloseOpenWorkLog(_ context.Context, userID string, exitAt time.Time, reason domain.CloseReason) (bool, error) {
	f.record("CloseOpenWorkLog", userID, exitAt, reason)
	return f.closeResult, f.closeErr
}

func (f *fakeStore) CreateClosedWorkLog(_ context.Context, userID string, entryAt, exitAt time.Time) (domain.WorkLog, error) {
	f.record("CreateClosedWorkLog", userID, entryAt, exitAt)
	return f.created, f.createErr
}

func (f *fakeStore) UpdateClosedWorkLog(_ context.Context, userID, id string, entryAt, exitAt time.Time) (*domain.WorkLog, error) {
	f.record("UpdateClosedWorkLog", userID, id, entryAt, exitAt)
	return f.updated, f.updateErr
}

func (f *fakeStore) DeleteClosedWorkLog(_ context.Context, userID, id string) (bool, error) {
	f.record("DeleteClosedWorkLog", userID, id)
	return f.deleted, f.deleteErr
}

func (f *fakeStore) FindWorkLogsOverlappingRange(_ context.Context, userID string, start, end time.Time) ([]domain.WorkLog, error) {
	f.record("FindWorkLogsOverlappingRange", userID, start, end)
	return f.overlapping, f.overlappingErr
}

func (f *fakeStore) FindWorkLogsUntil(_ context.Context, userID string, start *time.Time, end time.Time) ([]domain.WorkLog, error) {
	f.record("FindWorkLogsUntil", userID, start, end)
	return f.until, f.untilErr
}

func (f *fakeStore) FindFirstWorkLog(_ context.Context, userID string) (*domain.WorkLog, error) {
	f.record("FindFirstWorkLog", userID)
	return f.first, f.firstErr
}

func (f *fakeStore) FindApprovedCredits(_ context.Context, userID, fromDate, untilDate string) (map[string]int, error) {
	f.record("FindApprovedCredits", userID, fromDate, untilDate)
	return f.credits, f.creditsErr
}

func (f *fakeStore) ReplaceHourBankMinutes(_ context.Context, userID string, minutes int) (domain.HourBankRecalculationResponse, error) {
	f.record("ReplaceHourBankMinutes", userID, minutes)
	return f.replaced, f.replaceErr
}

func (f *fakeStore) RecalculateWorkedDayTotals(_ context.Context, userID string) (domain.WorkedDayTotals, error) {
	f.record("RecalculateWorkedDayTotals", userID)
	return f.totals, f.totalsErr
}

type staticSource struct {
	calendar holidaycal.Calendar
	err      error
	ranges   [][2]string
}

func (s *staticSource) CalendarFor(_ context.Context, _ domain.User, start, end string) (holidaycal.Calendar, error) {
	s.ranges = append(s.ranges, [2]string{start, end})
	return s.calendar, s.err
}

func newService(store worklogs.Store, now time.Time, holidays ...holidaycal.Source) *worklogs.Service {
	source := holidaycal.NoHolidays
	if len(holidays) > 0 {
		source = holidays[0]
	}
	return worklogs.NewService(store, workTime, clock.Fixed(now), source)
}

func importedLog(entry, exit string) domain.WorkLog {
	value := wlog(entry, exit)
	value.ID = "imported-log"
	value.UserID = characterizationUser().ID
	return value
}

func requireAppError(t *testing.T, err error, status int, message string) {
	t.Helper()
	appError, ok := apperr.As(err)
	if !ok {
		t.Fatalf("expected *apperr.Error, got %T %v", err, err)
	}
	if appError.StatusCode != status || (message != "" && appError.Message != message) {
		t.Fatalf("got %d %q, want %d %q", appError.StatusCode, appError.Message, status, message)
	}
}

func TestService_CreateAdministrative(t *testing.T) {
	t.Run("creates a closed EXIT record for a forgotten day", func(t *testing.T) {
		log := wlog("2026-07-13T11:00:00Z", "2026-07-13T20:00:00Z")
		store := &fakeStore{created: log}
		response, err := newService(store, characterizationNow).CreateAdministrative(context.Background(), characterizationUser(),
			testutil.MustTime("2026-07-13T11:00:00Z"), testutil.MustTime("2026-07-13T20:00:00Z"))
		if err != nil {
			t.Fatal(err)
		}
		if response.CloseReason == nil || *response.CloseReason != "EXIT" || response.EntryAt != "2026-07-13T11:00:00.000Z" || response.ID != log.ID {
			t.Fatalf("unexpected response %+v", response)
		}
		calls := store.called("CreateClosedWorkLog")
		if len(calls) != 1 || calls[0].args[0] != characterizationUser().ID {
			t.Fatalf("calls %+v", store.calls)
		}
	})
	t.Run("truncates sub-millisecond instants like a JS Date", func(t *testing.T) {
		store := &fakeStore{created: wlog("2026-07-13T11:00:00Z", "2026-07-13T20:00:00Z")}
		_, err := newService(store, characterizationNow).CreateAdministrative(context.Background(), characterizationUser(),
			testutil.MustTime("2026-07-13T11:00:00.123456Z"), testutil.MustTime("2026-07-13T20:00:00.999999Z"))
		if err != nil {
			t.Fatal(err)
		}
		args := store.called("CreateClosedWorkLog")[0].args
		if !args[1].(time.Time).Equal(testutil.MustTime("2026-07-13T11:00:00.123Z")) || !args[2].(time.Time).Equal(testutil.MustTime("2026-07-13T20:00:00.999Z")) {
			t.Fatalf("args %+v", args)
		}
	})
	validation := []struct {
		name        string
		entry, exit time.Time
		message     string
	}{
		{"rejects an administrative exit before its entry", testutil.MustTime("2026-07-13T20:00:00Z"), testutil.MustTime("2026-07-13T11:00:00Z"), "Exit time must be after entry time"},
		{"rejects equal entry and exit", testutil.MustTime("2026-07-13T20:00:00Z"), testutil.MustTime("2026-07-13T20:00:00Z"), "Exit time must be after entry time"},
		{"rejects instants equal after millisecond truncation", testutil.MustTime("2026-07-13T20:00:00.0001Z"), testutil.MustTime("2026-07-13T20:00:00.0009Z"), "Exit time must be after entry time"},
		{"rejects a zero entry", time.Time{}, testutil.MustTime("2026-07-13T20:00:00Z"), "Entry and exit must be valid ISO-8601 instants"},
		{"rejects a zero exit", testutil.MustTime("2026-07-13T20:00:00Z"), time.Time{}, "Entry and exit must be valid ISO-8601 instants"},
	}
	for _, testCase := range validation {
		t.Run(testCase.name, func(t *testing.T) {
			store := &fakeStore{}
			_, err := newService(store, characterizationNow).CreateAdministrative(context.Background(), characterizationUser(), testCase.entry, testCase.exit)
			requireAppError(t, err, http.StatusBadRequest, testCase.message)
			if len(store.calls) != 0 {
				t.Fatalf("store must not be called: %+v", store.calls)
			}
			_, err = newService(store, characterizationNow).UpdateAdministrative(context.Background(), characterizationUser(), "00000000-0000-4000-8000-0000000000aa", testCase.entry, testCase.exit)
			requireAppError(t, err, http.StatusBadRequest, testCase.message)
		})
	}
	t.Run("propagates repository errors", func(t *testing.T) {
		store := &fakeStore{createErr: apperr.Conflict("Overlapping work log already exists for this period")}
		_, err := newService(store, characterizationNow).CreateAdministrative(context.Background(), characterizationUser(),
			testutil.MustTime("2026-07-13T11:00:00Z"), testutil.MustTime("2026-07-13T20:00:00Z"))
		requireAppError(t, err, http.StatusConflict, "Overlapping work log already exists for this period")
	})
}

func TestService_UpdateAndDeleteAdministrative(t *testing.T) {
	const logID = "00000000-0000-4000-8000-0000000000aa"
	t.Run("updates and maps the record", func(t *testing.T) {
		updated := wlog("2026-07-13T10:30:00Z", "2026-07-13T19:30:00Z")
		store := &fakeStore{updated: &updated}
		response, err := newService(store, characterizationNow).UpdateAdministrative(context.Background(), characterizationUser(), logID,
			testutil.MustTime("2026-07-13T10:30:00Z"), testutil.MustTime("2026-07-13T19:30:00Z"))
		if err != nil || response.ExitAt == nil || *response.ExitAt != "2026-07-13T19:30:00.000Z" {
			t.Fatalf("got %+v %v", response, err)
		}
	})
	t.Run("reports a missing record when updating", func(t *testing.T) {
		_, err := newService(&fakeStore{}, characterizationNow).UpdateAdministrative(context.Background(), characterizationUser(), logID,
			testutil.MustTime("2026-07-13T10:30:00Z"), testutil.MustTime("2026-07-13T19:30:00Z"))
		requireAppError(t, err, http.StatusNotFound, "Work log not found")
	})
	t.Run("deletes a closed administrative record", func(t *testing.T) {
		store := &fakeStore{deleted: true}
		if err := newService(store, characterizationNow).DeleteAdministrative(context.Background(), characterizationUser(), logID); err != nil {
			t.Fatal(err)
		}
		calls := store.called("DeleteClosedWorkLog")
		if len(calls) != 1 || calls[0].args[0] != characterizationUser().ID || calls[0].args[1] != logID {
			t.Fatalf("calls %+v", store.calls)
		}
	})
	t.Run("reports a missing administrative record when deleting", func(t *testing.T) {
		err := newService(&fakeStore{}, characterizationNow).DeleteAdministrative(context.Background(), characterizationUser(), logID)
		requireAppError(t, err, http.StatusNotFound, "Work log not found")
	})
	t.Run("treats a malformed id as not found without querying", func(t *testing.T) {
		store := &fakeStore{deleted: true}
		err := newService(store, characterizationNow).DeleteAdministrative(context.Background(), characterizationUser(), "missing-log")
		requireAppError(t, err, http.StatusNotFound, "Work log not found")
		_, err = newService(store, characterizationNow).UpdateAdministrative(context.Background(), characterizationUser(), "nope",
			testutil.MustTime("2026-07-13T10:30:00Z"), testutil.MustTime("2026-07-13T19:30:00Z"))
		requireAppError(t, err, http.StatusNotFound, "Work log not found")
		if len(store.calls) != 0 {
			t.Fatalf("calls %+v", store.calls)
		}
	})
	t.Run("propagates delete errors", func(t *testing.T) {
		boom := errors.New("boom")
		err := newService(&fakeStore{deleteErr: boom}, characterizationNow).DeleteAdministrative(context.Background(), characterizationUser(), logID)
		if !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestService_Recalculations(t *testing.T) {
	t.Run("recalculates the accumulated hour bank and replaces its stored balance", func(t *testing.T) {
		imported := importedLog("2026-07-13T11:00:00Z", "2026-07-13T20:00:00Z")
		store := &fakeStore{first: &imported, until: []domain.WorkLog{imported},
			replaced: domain.HourBankRecalculationResponse{PreviousHourBankMinutes: 15, HourBankMinutes: 60}}
		user := characterizationUser(func(u *domain.User) { u.WorkStartDate = testutil.Ptr("2026-07-13") })
		result, err := newService(store, characterizationNow).RecalculateHourBank(context.Background(), user)
		if err != nil || result != (domain.HourBankRecalculationResponse{PreviousHourBankMinutes: 15, HourBankMinutes: 60}) {
			t.Fatalf("got %+v %v", result, err)
		}
		calls := store.called("ReplaceHourBankMinutes")
		if len(calls) != 1 || calls[0].args[0] != user.ID || calls[0].args[1] != 60 {
			t.Fatalf("calls %+v", calls)
		}
	})
	t.Run("hour bank is zero without start date nor logs", func(t *testing.T) {
		store := &fakeStore{}
		user := characterizationUser(func(u *domain.User) { u.WorkStartDate = nil })
		if _, err := newService(store, characterizationNow).RecalculateHourBank(context.Background(), user); err != nil {
			t.Fatal(err)
		}
		if calls := store.called("ReplaceHourBankMinutes"); calls[0].args[1] != 0 || len(store.called("FindWorkLogsUntil")) != 0 {
			t.Fatalf("calls %+v", store.calls)
		}
	})
	t.Run("recalculates persisted worked day totals", func(t *testing.T) {
		store := &fakeStore{totals: domain.WorkedDayTotals{Total: 3, InSchedule: 2, OutsideSchedule: 1}}
		result, err := newService(store, characterizationNow).RecalculateWorkedDays(context.Background(), characterizationUser())
		if err != nil || result != (domain.WorkedDayTotals{Total: 3, InSchedule: 2, OutsideSchedule: 1}) {
			t.Fatalf("got %+v %v", result, err)
		}
		if calls := store.called("RecalculateWorkedDayTotals"); len(calls) != 1 || calls[0].args[0] != characterizationUser().ID {
			t.Fatalf("calls %+v", store.calls)
		}
	})
}

func TestService_Register(t *testing.T) {
	t.Run("registers entry and exposes the updated dashboard", func(t *testing.T) {
		store := &fakeStore{}
		dashboard, err := newService(store, characterizationNow).Register(context.Background(), characterizationUser(), worklogs.ActionEntry)
		if err != nil {
			t.Fatal(err)
		}
		calls := store.called("OpenWorkLog")
		if len(calls) != 1 || calls[0].args[0] != characterizationUser().ID || !calls[0].args[1].(time.Time).Equal(characterizationNow) {
			t.Fatalf("calls %+v", store.calls)
		}
		if dashboard.Date != "2026-07-14" {
			t.Fatalf("dashboard %+v", dashboard)
		}
	})
	t.Run("resume opens a new log like entry", func(t *testing.T) {
		store := &fakeStore{}
		if _, err := newService(store, characterizationNow).Register(context.Background(), characterizationUser(), worklogs.ActionResume); err != nil {
			t.Fatal(err)
		}
		if len(store.called("OpenWorkLog")) != 1 || len(store.called("CloseOpenWorkLog")) != 0 {
			t.Fatalf("calls %+v", store.calls)
		}
	})
	t.Run("stores now truncated to milliseconds", func(t *testing.T) {
		store := &fakeStore{closeResult: true}
		now := testutil.MustTime("2026-07-14T15:00:00.123456789Z")
		if _, err := newService(store, now).Register(context.Background(), characterizationUser(), worklogs.ActionExit); err != nil {
			t.Fatal(err)
		}
		args := store.called("CloseOpenWorkLog")[0].args
		if !args[1].(time.Time).Equal(testutil.MustTime("2026-07-14T15:00:00.123Z")) {
			t.Fatalf("args %+v", args)
		}
	})
	closing := []struct {
		action  worklogs.Action
		reason  domain.CloseReason
		message string
	}{
		{worklogs.ActionPause, domain.ClosePause, "There is no open entry to pause."},
		{worklogs.ActionLunch, domain.CloseLunch, "There is no open entry to register lunch."},
		{worklogs.ActionExit, domain.CloseExit, "There is no open entry to register an exit."},
	}
	for _, testCase := range closing {
		t.Run(string(testCase.action)+" closes with its reason", func(t *testing.T) {
			store := &fakeStore{closeResult: true}
			if _, err := newService(store, characterizationNow).Register(context.Background(), characterizationUser(), testCase.action); err != nil {
				t.Fatal(err)
			}
			calls := store.called("CloseOpenWorkLog")
			if len(calls) != 1 || calls[0].args[2] != testCase.reason {
				t.Fatalf("calls %+v", store.calls)
			}
		})
		t.Run(string(testCase.action)+" without open entry is a conflict", func(t *testing.T) {
			store := &fakeStore{closeResult: false}
			_, err := newService(store, characterizationNow).Register(context.Background(), characterizationUser(), testCase.action)
			requireAppError(t, err, http.StatusConflict, testCase.message)
			if len(store.called("FindWorkLogsOverlappingRange")) != 0 {
				t.Fatal("dashboard must not be built after a failure")
			}
		})
	}
	t.Run("rejects closing an absent open entry and lunch when disabled", func(t *testing.T) {
		store := &fakeStore{closeResult: true}
		_, err := newService(store, characterizationNow).Register(context.Background(),
			characterizationUser(func(u *domain.User) { u.LunchEnabled = false }), worklogs.ActionLunch)
		requireAppError(t, err, http.StatusBadRequest, "Lunch registration is disabled for this user.")
		if len(store.calls) != 0 {
			t.Fatalf("calls %+v", store.calls)
		}
	})
	t.Run("propagates the open conflict", func(t *testing.T) {
		store := &fakeStore{openErr: apperr.Conflict("An entry is already open. Pause or register the exit first.")}
		_, err := newService(store, characterizationNow).Register(context.Background(), characterizationUser(), worklogs.ActionEntry)
		requireAppError(t, err, http.StatusConflict, "An entry is already open. Pause or register the exit first.")
	})
	t.Run("propagates close errors", func(t *testing.T) {
		boom := errors.New("boom")
		_, err := newService(&fakeStore{closeErr: boom}, characterizationNow).Register(context.Background(), characterizationUser(), worklogs.ActionExit)
		if !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("rejects an unknown action", func(t *testing.T) {
		store := &fakeStore{}
		_, err := newService(store, characterizationNow).Register(context.Background(), characterizationUser(), worklogs.Action("ENTRY"))
		if err == nil || len(store.calls) != 0 {
			t.Fatalf("got %v, calls %+v", err, store.calls)
		}
	})
}

func TestService_Dashboard(t *testing.T) {
	t.Run("includes imported work before the start date in the dashboard hour bank", func(t *testing.T) {
		imported := importedLog("2026-07-13T11:00:00Z", "2026-07-13T20:00:00Z")
		store := &fakeStore{first: &imported, until: []domain.WorkLog{imported}}
		result, err := newService(store, characterizationNow).Dashboard(context.Background(),
			characterizationUser(func(u *domain.User) { u.WorkStartDate = testutil.Ptr("2026-07-14") }))
		if err != nil || result.HourBankMinutes != 60 {
			t.Fatalf("got %d %v", result.HourBankMinutes, err)
		}
		calls := store.called("FindWorkLogsUntil")
		start := calls[0].args[1].(*time.Time)
		// hourBankStart 2026-07-13 minus one day at local midnight, until the end of today.
		if !start.Equal(testutil.MustTime("2026-07-12T03:00:00Z")) || !calls[0].args[2].(time.Time).Equal(testutil.MustTime("2026-07-15T03:00:00Z")) {
			t.Fatalf("range %v %v", start, calls[0].args[2])
		}
	})
	t.Run("queries today's local day range", func(t *testing.T) {
		store := &fakeStore{}
		// 01:30 UTC on the 15th is still the 14th in Sao Paulo.
		if _, err := newService(store, testutil.MustTime("2026-07-15T01:30:00Z")).Dashboard(context.Background(), characterizationUser()); err != nil {
			t.Fatal(err)
		}
		args := store.called("FindWorkLogsOverlappingRange")[0].args
		if !args[1].(time.Time).Equal(testutil.MustTime("2026-07-14T03:00:00Z")) || !args[2].(time.Time).Equal(testutil.MustTime("2026-07-15T03:00:00Z")) {
			t.Fatalf("args %+v", args)
		}
	})
	t.Run("reports no holiday on the dashboard when there is none", func(t *testing.T) {
		result, err := newService(&fakeStore{}, characterizationNow).Dashboard(context.Background(), characterizationUser())
		if err != nil || result.Holiday != nil || result.WorkedOnHoliday || result.BalanceMinutesToday != -480 {
			t.Fatalf("got %+v %v", result, err)
		}
	})
	t.Run("exposes the holiday on the dashboard", func(t *testing.T) {
		source := &staticSource{calendar: holidayCalendar(holidaycal.Entry{Holiday: testHoliday("2026-07-14"), DayOff: true})}
		result, err := newService(&fakeStore{}, characterizationNow, source).Dashboard(context.Background(), characterizationUser())
		if err != nil {
			t.Fatal(err)
		}
		if result.Date != "2026-07-14" || result.BalanceMinutesToday != 0 || result.WorkedOnHoliday ||
			result.Holiday == nil || result.Holiday.Name != "Feriado de teste" || !result.Holiday.DayOff {
			t.Fatalf("got %+v", result)
		}
	})
	t.Run("credits the justified minutes of today in the dashboard balance", func(t *testing.T) {
		store := &fakeStore{
			overlapping: []domain.WorkLog{wlog("2026-07-14T11:00:00Z", "2026-07-14T15:00:00Z")}, // 240 worked of 480
			credits:     map[string]int{"2026-07-14": 600},                                      // capped at the 240 deficit
		}
		result, err := newService(store, characterizationNow).Dashboard(context.Background(), characterizationUser())
		if err != nil || result.CreditedMinutesToday != 240 || result.BalanceMinutesToday != 0 {
			t.Fatalf("got credited %d balance %d %v", result.CreditedMinutesToday, result.BalanceMinutesToday, err)
		}
	})
	t.Run("flags work on a holiday", func(t *testing.T) {
		source := &staticSource{calendar: holidayCalendar(holidaycal.Entry{Holiday: testHoliday("2026-07-14"), DayOff: true})}
		store := &fakeStore{overlapping: []domain.WorkLog{wlog("2026-07-14T11:00:00Z", "2026-07-14T13:00:00Z")}}
		result, err := newService(store, characterizationNow, source).Dashboard(context.Background(), characterizationUser())
		if err != nil || !result.WorkedOnHoliday || result.BalanceMinutesToday != 120 {
			t.Fatalf("got %+v %v", result, err)
		}
	})
	t.Run("builds the full dashboard during an open session after lunch", func(t *testing.T) {
		logs := []domain.WorkLog{
			wlog("2026-07-14T11:00:00Z", "2026-07-14T15:00:00Z", domain.CloseLunch),
			wlog("2026-07-14T16:00:00Z", ""),
		}
		store := &fakeStore{overlapping: logs}
		now := testutil.MustTime("2026-07-14T17:30:00Z")
		user := characterizationUser(func(u *domain.User) { u.WorkStartDate = testutil.Ptr("2026-07-14") })
		result, err := newService(store, now).Dashboard(context.Background(), user)
		if err != nil {
			t.Fatal(err)
		}
		want := domain.DashboardResponse{
			Date: "2026-07-14", WorkStartDate: testutil.Ptr("2026-07-14"), DailyWorkloadMinutes: 480,
			StandardEntryTime: testutil.Ptr("08:00"), StandardExitTime: testutil.Ptr("17:00"),
			LunchEnabled: true, LunchDurationMinutes: 60, WorkDays: user.WorkDays,
			NextAction: domain.NextPauseOrExit, ExpectedExitAt: testutil.Ptr("2026-07-14T20:00:00.000Z"),
			WorkedMinutesToday: 330, PausedMinutesToday: 60, BalanceMinutesToday: -150, HourBankMinutes: 0,
			WorkLogs: domain.WorkLogResponses(logs), ScheduleConfigured: true, Holiday: nil, WorkedOnHoliday: false,
		}
		if !reflect.DeepEqual(result, want) {
			t.Fatalf("got  %+v\nwant %+v", result, want)
		}
	})
	unscheduled := []struct {
		name   string
		modify func(*domain.User)
	}{
		{"no entry time", func(u *domain.User) { u.StandardEntryTime = nil }},
		{"empty exit time", func(u *domain.User) { u.StandardExitTime = testutil.Ptr("") }},
		{"no work days", func(u *domain.User) { u.WorkDays = []domain.WorkDay{} }},
	}
	for _, testCase := range unscheduled {
		t.Run("without schedule: "+testCase.name, func(t *testing.T) {
			store := &fakeStore{overlapping: []domain.WorkLog{wlog("2026-07-14T11:00:00Z", "")}}
			result, err := newService(store, characterizationNow).Dashboard(context.Background(), characterizationUser(testCase.modify))
			if err != nil {
				t.Fatal(err)
			}
			if result.ScheduleConfigured || result.BalanceMinutesToday != 0 || result.ExpectedExitAt != nil || result.HourBankMinutes != 0 ||
				result.WorkedMinutesToday != 240 || len(store.called("FindFirstWorkLog")) != 0 {
				t.Fatalf("got %+v", result)
			}
		})
	}
	t.Run("never serializes null lists", func(t *testing.T) {
		result, err := newService(&fakeStore{}, characterizationNow).Dashboard(context.Background(),
			characterizationUser(func(u *domain.User) { u.WorkDays = nil }))
		if err != nil || result.WorkLogs == nil || result.WorkDays == nil {
			t.Fatalf("got %+v %v", result, err)
		}
	})
	t.Run("propagates store and calendar errors", func(t *testing.T) {
		boom := errors.New("boom")
		failures := []*fakeStore{{overlappingErr: boom}, {firstErr: boom}, {untilErr: boom}}
		for _, store := range failures {
			if _, err := newService(store, characterizationNow).Dashboard(context.Background(), characterizationUser()); !errors.Is(err, boom) {
				t.Fatalf("got %v", err)
			}
		}
		if _, err := newService(&fakeStore{}, characterizationNow, &staticSource{err: boom}).Dashboard(context.Background(), characterizationUser()); !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
		if _, err := newService(&fakeStore{replaceErr: boom}, characterizationNow).RecalculateHourBank(context.Background(), characterizationUser()); !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
	})
}
