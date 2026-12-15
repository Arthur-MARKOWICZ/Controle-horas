package history_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"testing"
	"time"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/history"
	"controle-horas/backend-go/internal/holidaycal"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/timeutil"
	"controle-horas/backend-go/internal/worklogs"
)

// Ports "HistoryService characterization", "Holiday characterization", "Holiday move and bridge
// characterization" and "History period stability characterization" of service-characterization.test.ts.

var now = testutil.MustTime("2026-07-14T15:00:00Z")

var workTime = worklogs.NewWorkTime(timeutil.SaoPaulo)

func user(modify ...func(*domain.User)) domain.User {
	value := domain.User{
		ID: "00000000-0000-4000-8000-000000000001", Name: "Root", Email: "root@example.com", PasswordHash: "hash",
		Role: domain.RoleAdmin, WorkStartDate: testutil.Ptr("2026-07-01"), DailyWorkloadMinutes: 480,
		StandardEntryTime: testutil.Ptr("08:00"), StandardExitTime: testutil.Ptr("17:00"), LunchEnabled: true,
		LunchDurationMinutes: 60,
		WorkDays:             []domain.WorkDay{domain.Monday, domain.Tuesday, domain.Wednesday, domain.Thursday, domain.Friday},
		CreatedAt:            now, UpdatedAt: now,
	}
	for _, apply := range modify {
		apply(&value)
	}
	return value
}

func startingAt(date string) func(*domain.User) {
	return func(u *domain.User) { u.WorkStartDate = testutil.Ptr(date) }
}

var sequence int

func workLog(entry, exit string, reason ...domain.CloseReason) domain.WorkLog {
	sequence++
	value := domain.WorkLog{ID: fmt.Sprintf("log-%d", sequence), UserID: user().ID, EntryAt: testutil.MustTime(entry)}
	if exit != "" {
		exitAt := testutil.MustTime(exit)
		value.ExitAt = &exitAt
		closeReason := domain.CloseExit
		if len(reason) > 0 {
			closeReason = reason[0]
		}
		value.CloseReason = &closeReason
	}
	return value
}

type fakeStore struct {
	overlapping  []domain.WorkLog
	first        *domain.WorkLog
	until        []domain.WorkLog
	closed       []domain.WorkLog
	versions     []worklogs.WorkScheduleVersion
	credits      map[string]int
	err          error
	untilCalls   [][2]*time.Time
	overlapCalls int
}

func (f *fakeStore) FindWorkLogsOverlappingRange(_ context.Context, _ string, _, _ time.Time) ([]domain.WorkLog, error) {
	f.overlapCalls++
	return f.overlapping, f.err
}

func (f *fakeStore) FindFirstWorkLog(context.Context, string) (*domain.WorkLog, error) {
	return f.first, f.err
}

func (f *fakeStore) FindApprovedCredits(_ context.Context, _, _, _ string) (map[string]int, error) {
	return f.credits, nil
}

func (f *fakeStore) FindWorkLogsUntil(_ context.Context, _ string, start *time.Time, end time.Time) ([]domain.WorkLog, error) {
	f.untilCalls = append(f.untilCalls, [2]*time.Time{start, &end})
	return f.until, f.err
}

func (f *fakeStore) FindClosedWorkLogs(context.Context, string) ([]domain.WorkLog, error) {
	return f.closed, f.err
}

func (f *fakeStore) FindWorkScheduleVersions(context.Context, string) ([]worklogs.WorkScheduleVersion, error) {
	return f.versions, f.err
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

func service(store *fakeStore, at time.Time, holidays ...holidaycal.Source) *history.Service {
	source := holidaycal.NoHolidays
	if len(holidays) > 0 {
		source = holidays[0]
	}
	return history.NewService(store, workTime, clock.Fixed(at), source)
}

func requireAppError(t *testing.T, err error, status int, message string) {
	t.Helper()
	appError, ok := apperr.As(err)
	if !ok || appError.StatusCode != status || appError.Message != message {
		t.Fatalf("got %v, want %d %q", err, status, message)
	}
}

func TestGet_Validation(t *testing.T) {
	cases := []struct {
		name, start, end string
		limit, offset    int
		message          string
	}{
		{"rejects reversed periods", "2026-07-15", "2026-07-14", 90, 0, "startDate must be less than or equal to endDate."},
		{"rejects a missing start", "", "2026-07-14", 90, 0, "startDate and endDate are required in YYYY-MM-DD format."},
		{"rejects a missing end", "2026-07-14", "", 90, 0, "startDate and endDate are required in YYYY-MM-DD format."},
		{"rejects a malformed date", "14/07/2026", "2026-07-14", 90, 0, "startDate and endDate are required in YYYY-MM-DD format."},
		{"rejects a date with extra text", "2026-07-14T00:00", "2026-07-14", 90, 0, "startDate and endDate are required in YYYY-MM-DD format."},
		{"period is validated before limit", "2026-07-15", "2026-07-14", 0, -1, "startDate must be less than or equal to endDate."},
		{"rejects limit zero", "2026-07-14", "2026-07-14", 0, 0, "limit must be between 1 and 90"},
		{"rejects limit 91", "2026-07-14", "2026-07-14", 91, 0, "limit must be between 1 and 90"},
		{"rejects a negative limit", "2026-07-14", "2026-07-14", -1, 0, "limit must be between 1 and 90"},
		{"limit is validated before offset", "2026-07-14", "2026-07-14", 0, -1, "limit must be between 1 and 90"},
		{"rejects a negative offset", "2026-07-14", "2026-07-14", 90, -1, "offset must be zero or greater"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			store := &fakeStore{}
			_, err := service(store, now).Get(context.Background(), user(), testCase.start, testCase.end, testCase.limit, testCase.offset)
			requireAppError(t, err, http.StatusBadRequest, testCase.message)
			if store.overlapCalls != 0 {
				t.Fatal("store must not be queried")
			}
		})
	}
	for _, limit := range []int{1, 90} {
		if _, err := service(&fakeStore{}, now).Get(context.Background(), user(), "2026-07-14", "2026-07-14", limit, 0); err != nil {
			t.Fatalf("limit %d: %v", limit, err)
		}
	}
}

func TestGet_Characterization(t *testing.T) {
	ctx := context.Background()
	t.Run("accepts periods longer than 90 days", func(t *testing.T) {
		result, err := service(&fakeStore{}, now).Get(ctx, user(), "2026-01-01", "2026-04-02", 90, 0)
		if err != nil || result.StartDate != "2026-01-01" || result.EndDate != "2026-04-02" {
			t.Fatalf("got %+v %v", result, err)
		}
	})
	t.Run("adds absences for past configured work days", func(t *testing.T) {
		result, err := service(&fakeStore{}, now).Get(ctx, user(startingAt("2026-07-13")), "2026-07-13", "2026-07-13", 90, 0)
		if err != nil || len(result.Days) != 1 {
			t.Fatalf("got %+v %v", result, err)
		}
		want := domain.HistoryDayResponse{Date: "2026-07-13", WorkedMinutes: 0, PausedMinutes: 0, BalanceMinutes: -480,
			IsComplete: true, WorkLogs: []domain.WorkLogResponse{}}
		if !reflect.DeepEqual(result.Days[0], want) {
			t.Fatalf("got %+v", result.Days[0])
		}
	})
	t.Run("does not add absence for a non-work day", func(t *testing.T) {
		result, err := service(&fakeStore{}, now).Get(ctx, user(startingAt("2026-07-12")), "2026-07-12", "2026-07-12", 90, 0)
		if err != nil || result.Days == nil || len(result.Days) != 0 {
			t.Fatalf("got %#v %v", result.Days, err)
		}
	})
	t.Run("does not add absence before the start date nor for today", func(t *testing.T) {
		result, err := service(&fakeStore{}, now).Get(ctx, user(startingAt("2026-07-13")), "2026-07-09", "2026-07-15", 90, 0)
		if err != nil || len(result.Days) != 1 || result.Days[0].Date != "2026-07-13" || result.TotalBalanceMinutes != -480 {
			t.Fatalf("got %+v %v", result, err)
		}
	})
	t.Run("returns pagination metadata without removing totals", func(t *testing.T) {
		result, err := service(&fakeStore{}, now).Get(ctx, user(startingAt("2026-07-13")), "2026-07-13", "2026-07-14", 1, 0)
		if err != nil || result.Pagination != (domain.Pagination{Limit: 1, Offset: 0, Total: 1}) {
			t.Fatalf("got %+v %v", result.Pagination, err)
		}
	})
	t.Run("paginates days but keeps totals of the whole period", func(t *testing.T) {
		// 2026-07-06..10: five past absences.
		result, err := service(&fakeStore{}, now).Get(ctx, user(startingAt("2026-07-06")), "2026-07-06", "2026-07-10", 2, 1)
		if err != nil {
			t.Fatal(err)
		}
		if result.Pagination != (domain.Pagination{Limit: 2, Offset: 1, Total: 5}) || len(result.Days) != 2 ||
			result.Days[0].Date != "2026-07-07" || result.Days[1].Date != "2026-07-08" || result.TotalBalanceMinutes != -2400 {
			t.Fatalf("got %+v", result)
		}
		beyond, err := service(&fakeStore{}, now).Get(ctx, user(startingAt("2026-07-06")), "2026-07-06", "2026-07-10", 90, 9_007_199_254_740_991)
		if err != nil || beyond.Days == nil || len(beyond.Days) != 0 || beyond.Pagination.Total != 5 {
			t.Fatalf("got %+v %v", beyond, err)
		}
	})
	t.Run("accumulates imported work before the start date independently of the selected period", func(t *testing.T) {
		imported := workLog("2026-07-13T11:00:00Z", "2026-07-13T20:00:00Z")
		store := &fakeStore{first: &imported, until: []domain.WorkLog{imported}}
		account := user(startingAt("2026-07-14"))
		current, err := service(store, now).Get(ctx, account, "2026-07-14", "2026-07-14", 90, 0)
		if err != nil {
			t.Fatal(err)
		}
		importedPeriod, err := service(store, now).Get(ctx, account, "2026-07-13", "2026-07-13", 90, 0)
		if err != nil {
			t.Fatal(err)
		}
		if current.HourBankMinutes != 60 || importedPeriod.HourBankMinutes != 60 {
			t.Fatalf("got %d and %d", current.HourBankMinutes, importedPeriod.HourBankMinutes)
		}
		call := store.untilCalls[0]
		if !call[0].Equal(testutil.MustTime("2026-07-12T03:00:00.000Z")) || !call[1].Equal(testutil.MustTime("2026-07-15T03:00:00.000Z")) {
			t.Fatalf("range %v %v", call[0], call[1])
		}
	})
	august := func() []domain.WorkLog {
		return []domain.WorkLog{
			workLog("2026-08-18T11:21:00Z", "2026-08-18T20:20:00Z"), workLog("2026-08-19T11:23:00Z", "2026-08-19T20:19:00Z"),
			workLog("2026-08-20T11:22:00Z", "2026-08-20T20:19:00Z"), workLog("2026-08-21T11:06:00Z", "2026-08-21T20:10:00Z"),
			workLog("2026-08-24T11:13:00Z", "2026-08-24T20:09:00Z"), workLog("2026-08-25T11:19:00Z", "2026-08-25T20:19:00Z"),
			workLog("2026-08-26T11:23:00Z", "2026-08-26T20:19:00Z"),
		}
	}
	t.Run("matches the seven supplied August records and exposes persisted absolute day totals", func(t *testing.T) {
		logs := august()
		account := user(startingAt("2026-08-18"), func(u *domain.User) {
			u.DailyWorkloadMinutes = 530
			u.WorkedDayTotals = domain.WorkedDayTotals{Total: 7, InSchedule: 7}
		})
		result, err := service(&fakeStore{overlapping: logs, first: &logs[0], until: logs}, testutil.MustTime("2026-08-27T15:00:00Z")).
			Get(ctx, account, "2026-08-01", "2026-08-31", 90, 0)
		if err != nil || result.TotalBalanceMinutes != 58 || result.HourBankMinutes != 58 ||
			result.WorkedDayTotals != (domain.WorkedDayTotals{Total: 7, InSchedule: 7}) {
			t.Fatalf("got %+v %v", result, err)
		}
	})
	t.Run("adds nine hours for a prior weekend record while preserving the configured workday calculation", func(t *testing.T) {
		weekdays := august()
		weekend := workLog("2026-08-15T11:00:00Z", "2026-08-15T20:00:00Z")
		account := user(startingAt("2026-08-18"), func(u *domain.User) { u.DailyWorkloadMinutes = 530 })
		result, err := service(&fakeStore{overlapping: weekdays, first: &weekend, until: append([]domain.WorkLog{weekend}, weekdays...)},
			testutil.MustTime("2026-08-27T15:00:00Z")).Get(ctx, account, "2026-08-01", "2026-08-31", 90, 0)
		if err != nil || result.HourBankMinutes != 598 {
			t.Fatalf("got %d %v", result.HourBankMinutes, err)
		}
	})
	t.Run("hour bank is zero when the start is in the future", func(t *testing.T) {
		store := &fakeStore{}
		result, err := service(store, now).Get(ctx, user(startingAt("2026-08-01")), "2026-07-01", "2026-07-14", 90, 0)
		if err != nil || result.HourBankMinutes != 0 || len(store.untilCalls) != 0 {
			t.Fatalf("got %+v %v", result, err)
		}
	})
	t.Run("builds a full day with pauses and an open session", func(t *testing.T) {
		logs := []domain.WorkLog{
			workLog("2026-07-14T11:00:00Z", "2026-07-14T13:00:00Z", domain.ClosePause),
			workLog("2026-07-14T13:30:00Z", ""),
		}
		result, err := service(&fakeStore{overlapping: logs}, now).Get(ctx, user(startingAt("2026-07-14")), "2026-07-14", "2026-07-14", 90, 0)
		if err != nil {
			t.Fatal(err)
		}
		want := domain.HistoryDayResponse{
			Date: "2026-07-14", FirstEntryAt: testutil.Ptr("2026-07-14T11:00:00.000Z"), LastExitAt: testutil.Ptr("2026-07-14T13:00:00.000Z"),
			WorkedMinutes: 210, PausedMinutes: 30, BalanceMinutes: -270, IsComplete: false,
			WorkLogs: domain.WorkLogResponses(logs),
		}
		if !reflect.DeepEqual(result.Days, []domain.HistoryDayResponse{want}) || result.TotalWorkedMinutes != 210 {
			t.Fatalf("got %+v", result.Days)
		}
	})
	t.Run("shows a midnight crossing on both dates", func(t *testing.T) {
		crossing := workLog("2026-07-14T01:00:00Z", "2026-07-14T05:00:00Z") // 13th 22:00 -> 14th 02:00
		result, err := service(&fakeStore{overlapping: []domain.WorkLog{crossing}}, testutil.MustTime("2026-07-20T15:00:00Z")).
			Get(ctx, user(startingAt("2026-07-13")), "2026-07-13", "2026-07-14", 90, 0)
		if err != nil || len(result.Days) != 2 {
			t.Fatalf("got %+v %v", result, err)
		}
		first, second := result.Days[0], result.Days[1]
		if first.Date != "2026-07-13" || first.WorkedMinutes != 120 || first.BalanceMinutes != -360 || !first.IsComplete ||
			*first.FirstEntryAt != "2026-07-14T01:00:00.000Z" || *first.LastExitAt != "2026-07-14T05:00:00.000Z" {
			t.Fatalf("first %+v", first)
		}
		if second.Date != "2026-07-14" || second.WorkedMinutes != 120 || second.BalanceMinutes != -360 || len(second.WorkLogs) != 1 ||
			*second.FirstEntryAt != "2026-07-14T01:00:00.000Z" {
			t.Fatalf("second %+v", second)
		}
		if result.TotalWorkedMinutes != 240 || result.TotalBalanceMinutes != -720 {
			t.Fatalf("totals %+v", result)
		}
	})
	t.Run("an open session spilling into today counts until now", func(t *testing.T) {
		open := workLog("2026-07-14T01:00:00Z", "") // 13th 22:00, still open
		result, err := service(&fakeStore{overlapping: []domain.WorkLog{open}}, testutil.MustTime("2026-07-14T04:00:00Z")).
			Get(ctx, user(startingAt("2026-07-13")), "2026-07-13", "2026-07-14", 90, 0)
		if err != nil || len(result.Days) != 2 || result.Days[0].WorkedMinutes != 120 || result.Days[1].WorkedMinutes != 60 ||
			result.Days[1].IsComplete || result.Days[1].LastExitAt != nil {
			t.Fatalf("got %+v %v", result.Days, err)
		}
	})
	t.Run("propagates store and calendar errors", func(t *testing.T) {
		boom := errors.New("boom")
		if _, err := service(&fakeStore{err: boom}, now).Get(ctx, user(), "2026-07-14", "2026-07-14", 90, 0); !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
		if _, err := service(&fakeStore{}, now, &staticSource{err: boom}).Get(ctx, user(), "2026-07-14", "2026-07-14", 90, 0); !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestGet_PeriodStability(t *testing.T) {
	records := func() []domain.WorkLog {
		return []domain.WorkLog{
			workLog("2026-08-18T11:21:00Z", "2026-08-18T20:20:00Z"), workLog("2026-08-19T11:23:00Z", "2026-08-19T20:19:00Z"),
			workLog("2026-08-20T11:22:00Z", "2026-08-20T20:19:00Z"), workLog("2026-08-21T11:06:00Z", "2026-08-21T20:10:00Z"),
			workLog("2026-08-24T11:13:00Z", "2026-08-24T20:09:00Z"), workLog("2026-08-25T11:19:00Z", "2026-08-25T20:19:00Z"),
			workLog("2026-08-26T11:23:00Z", "2026-08-26T20:19:00Z"),
		}
	}
	balanceAt := func(t *testing.T, at, start, end string) int {
		logs := records()
		employee := user(startingAt("2026-08-18"), func(u *domain.User) { u.DailyWorkloadMinutes = 530 })
		result, err := service(&fakeStore{overlapping: logs, first: &logs[0], until: logs}, testutil.MustTime(at)).
			Get(context.Background(), employee, start, end, 90, 0)
		if err != nil {
			t.Fatal(err)
		}
		return result.TotalBalanceMinutes
	}
	for _, testCase := range []struct{ label, at string }{
		{"while the period is still running", "2026-08-20T15:00:00Z"},
		{"right after the period ends", "2026-08-27T15:00:00Z"},
		{"years later", "2030-01-15T15:00:00Z"},
	} {
		t.Run("reports the same balance for a fully recorded period "+testCase.label, func(t *testing.T) {
			if got := balanceAt(t, testCase.at, "2026-08-18", "2026-08-26"); got != 58 {
				t.Fatalf("got %d", got)
			}
		})
	}
	t.Run("charges the work days that follow the last record once they are in the past", func(t *testing.T) {
		if got := balanceAt(t, "2026-08-27T15:00:00Z", "2026-08-18", "2026-08-31"); got != 58 {
			t.Fatalf("running %d", got)
		}
		if got := balanceAt(t, "2026-09-10T15:00:00Z", "2026-08-18", "2026-08-31"); got != 58-3*530 {
			t.Fatalf("later %d", got)
		}
	})
}

func holidayFixture() domain.Holiday {
	return domain.Holiday{ID: "holiday-1", CountryCode: "BR", Date: "2026-07-13", Name: "Feriado de teste",
		Scope: domain.ScopeNational, Source: domain.SourceNager}
}

func sourceOf(entries ...holidaycal.Entry) *staticSource {
	return &staticSource{calendar: holidaycal.Build(entries)}
}

func TestGet_Holidays(t *testing.T) {
	ctx := context.Background()
	const holidayDate = "2026-07-13"
	dayOff := holidaycal.Entry{Holiday: holidayFixture(), DayOff: true}
	working := holidaycal.Entry{Holiday: holidayFixture(), DayOff: false}
	worked := func() []domain.WorkLog {
		return []domain.WorkLog{workLog("2026-07-13T11:00:00Z", "2026-07-13T15:00:00Z")}
	}
	employee := user(startingAt(holidayDate))
	get := func(t *testing.T, store *fakeStore, source holidaycal.Source) domain.HistoryDayResponse {
		t.Helper()
		var result domain.HistoryResponse
		var err error
		if source == nil {
			result, err = service(store, now).Get(ctx, employee, holidayDate, holidayDate, 90, 0)
		} else {
			result, err = service(store, now, source).Get(ctx, employee, holidayDate, holidayDate, 90, 0)
		}
		if err != nil || len(result.Days) != 1 {
			t.Fatalf("got %+v %v", result, err)
		}
		return result.Days[0]
	}
	t.Run("keeps the previous behaviour when no calendar source is wired in", func(t *testing.T) {
		day := get(t, &fakeStore{}, nil)
		if day.BalanceMinutes != -480 || day.Holiday != nil || day.WorkedOnHoliday {
			t.Fatalf("got %+v", day)
		}
	})
	t.Run("does not charge an absence for a holiday without records", func(t *testing.T) {
		day := get(t, &fakeStore{}, sourceOf(dayOff))
		if day.WorkedMinutes != 0 || day.BalanceMinutes != 0 || !day.IsComplete {
			t.Fatalf("got %+v", day)
		}
	})
	t.Run("still shows the holiday in the history so the day does not vanish", func(t *testing.T) {
		day := get(t, &fakeStore{}, sourceOf(dayOff))
		if day.Holiday == nil || day.Holiday.Name != "Feriado de teste" || day.Holiday.Scope != domain.ScopeNational || !day.Holiday.DayOff {
			t.Fatalf("got %+v", day.Holiday)
		}
	})
	t.Run("charges the full workload when the holiday is not a day off", func(t *testing.T) {
		day := get(t, &fakeStore{}, sourceOf(working))
		if day.BalanceMinutes != -480 || day.Holiday == nil || day.Holiday.DayOff {
			t.Fatalf("got %+v", day)
		}
	})
	t.Run("credits every worked minute on a holiday and flags the day", func(t *testing.T) {
		day := get(t, &fakeStore{overlapping: worked()}, sourceOf(dayOff))
		if day.WorkedMinutes != 240 || day.BalanceMinutes != 240 || !day.WorkedOnHoliday {
			t.Fatalf("got %+v", day)
		}
	})
	t.Run("does not flag a worked holiday when the day carries no holiday", func(t *testing.T) {
		day := get(t, &fakeStore{overlapping: worked()}, nil)
		if day.WorkedOnHoliday || day.Holiday != nil {
			t.Fatalf("got %+v", day)
		}
	})
	t.Run("loads one calendar covering the period and the hour bank span", func(t *testing.T) {
		source := sourceOf()
		first := workLog("2026-06-20T11:00:00Z", "2026-06-20T12:00:00Z")
		if _, err := service(&fakeStore{first: &first}, now, source).Get(ctx, user(startingAt("2026-07-01")), "2026-07-10", "2026-07-11", 90, 0); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(source.ranges, [][2]string{{"2026-06-20", "2026-07-14"}}) {
			t.Fatalf("ranges %v", source.ranges)
		}
	})

	// Holiday move and bridge characterization.
	const nextDay = "2026-07-14"
	ruled := func(modify func(*holidaycal.Entry)) *staticSource {
		entry := holidaycal.Entry{Holiday: holidayFixture(), DayOff: true, RuleID: testutil.Ptr("rule-1")}
		modify(&entry)
		return sourceOf(entry)
	}
	dayAt := func(t *testing.T, source holidaycal.Source, date string) domain.HistoryDayResponse {
		t.Helper()
		result, err := service(&fakeStore{}, now, source).Get(ctx, employee, holidayDate, nextDay, 90, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, day := range result.Days {
			if day.Date == date {
				return day
			}
		}
		t.Fatalf("no day %s in %+v", date, result.Days)
		return domain.HistoryDayResponse{}
	}
	moved := ruled(func(e *holidaycal.Entry) { e.ObservedDate = testutil.Ptr(nextDay) })
	bridged := ruled(func(e *holidaycal.Entry) { e.BridgeDate = testutil.Ptr(nextDay) })
	t.Run("charges the holiday and clears the observed day when the date is moved", func(t *testing.T) {
		original := dayAt(t, moved, holidayDate)
		if original.BalanceMinutes != -480 || original.Holiday.Kind != domain.KindHoliday || original.Holiday.DayOff {
			t.Fatalf("original %+v", original)
		}
		observed := dayAt(t, moved, nextDay)
		if observed.BalanceMinutes != 0 || observed.Holiday.Kind != domain.KindObserved || !observed.Holiday.DayOff {
			t.Fatalf("observed %+v", observed)
		}
	})
	t.Run("reports the original holiday date on a moved day off", func(t *testing.T) {
		day := dayAt(t, moved, nextDay)
		if day.Holiday.Date != nextDay || day.Holiday.HolidayDate != holidayDate || day.Holiday.Name != "Feriado de teste" {
			t.Fatalf("got %+v", day.Holiday)
		}
	})
	t.Run("clears both days when the holiday is bridged", func(t *testing.T) {
		if day := dayAt(t, bridged, holidayDate); day.BalanceMinutes != 0 {
			t.Fatalf("holiday %+v", day)
		}
		if day := dayAt(t, bridged, nextDay); day.BalanceMinutes != 0 || day.Holiday.Kind != domain.KindBridge {
			t.Fatalf("bridge %+v", day)
		}
	})
	t.Run("credits work done on a holiday whose day off was moved away", func(t *testing.T) {
		result, err := service(&fakeStore{overlapping: worked()}, now, moved).Get(ctx, employee, holidayDate, holidayDate, 90, 0)
		if err != nil {
			t.Fatal(err)
		}
		day := result.Days[0]
		if day.WorkedMinutes != 240 || day.BalanceMinutes != -240 || !day.WorkedOnHoliday {
			t.Fatalf("got %+v", day)
		}
	})
}

func TestOutsideScheduleDays(t *testing.T) {
	ctx := context.Background()
	weekdays := []worklogs.WorkScheduleVersion{{EffectiveFrom: "0001-01-01",
		WorkDays: []domain.WorkDay{domain.Monday, domain.Tuesday, domain.Wednesday, domain.Thursday, domain.Friday}}}
	t.Run("lists closed days outside the schedule using the historical schedule version", func(t *testing.T) {
		saturday := workLog("2026-08-15T11:00:00Z", "2026-08-15T20:00:00Z")
		monday := workLog("2026-08-17T11:00:00Z", "2026-08-17T20:00:00Z")
		result, err := service(&fakeStore{closed: []domain.WorkLog{saturday, monday}, versions: weekdays}, now).
			OutsideScheduleDays(ctx, user(), 10, 0)
		if err != nil {
			t.Fatal(err)
		}
		want := domain.OutsideScheduleWorkDaysResponse{
			Days:       []domain.OutsideScheduleWorkDayResponse{{Date: "2026-08-15", WorkedMinutes: 540, WorkLogs: domain.WorkLogResponses([]domain.WorkLog{saturday})}},
			Pagination: domain.Pagination{Limit: 10, Offset: 0, Total: 1},
		}
		if !reflect.DeepEqual(result, want) {
			t.Fatalf("got %+v", result)
		}
	})
	t.Run("splits a closed interval that crosses midnight into both outside-schedule dates", func(t *testing.T) {
		crossing := workLog("2026-08-16T02:30:00Z", "2026-08-16T04:30:00Z")
		result, err := service(&fakeStore{closed: []domain.WorkLog{crossing}, versions: weekdays}, now).OutsideScheduleDays(ctx, user(), 10, 0)
		if err != nil || len(result.Days) != 2 ||
			result.Days[0].Date != "2026-08-16" || result.Days[0].WorkedMinutes != 90 ||
			result.Days[1].Date != "2026-08-15" || result.Days[1].WorkedMinutes != 30 ||
			len(result.Days[0].WorkLogs) != 1 || len(result.Days[1].WorkLogs) != 1 {
			t.Fatalf("got %+v %v", result, err)
		}
	})
	t.Run("uses the schedule version in effect on each date", func(t *testing.T) {
		versions := append([]worklogs.WorkScheduleVersion{}, weekdays...)
		versions = append(versions, worklogs.WorkScheduleVersion{EffectiveFrom: "2026-08-20",
			WorkDays: []domain.WorkDay{domain.Monday, domain.Tuesday, domain.Wednesday, domain.Thursday, domain.Friday, domain.Saturday}})
		logs := []domain.WorkLog{
			workLog("2026-08-15T11:00:00Z", "2026-08-15T12:00:00Z"), // Saturday before the change: outside
			workLog("2026-08-22T11:00:00Z", "2026-08-22T12:00:00Z"), // Saturday after: inside
			workLog("2026-08-23T11:00:00Z", "2026-08-23T12:00:00Z"), // Sunday: outside
		}
		result, err := service(&fakeStore{closed: logs, versions: versions}, now).OutsideScheduleDays(ctx, user(), 1, 1)
		if err != nil || result.Pagination != (domain.Pagination{Limit: 1, Offset: 1, Total: 2}) ||
			len(result.Days) != 1 || result.Days[0].Date != "2026-08-15" {
			t.Fatalf("got %+v %v", result, err)
		}
	})
	t.Run("without schedule versions every day is outside", func(t *testing.T) {
		result, err := service(&fakeStore{closed: []domain.WorkLog{workLog("2026-08-17T11:00:00Z", "2026-08-17T12:00:00Z")}}, now).OutsideScheduleDays(ctx, user(), 10, 0)
		if err != nil || len(result.Days) != 1 {
			t.Fatalf("got %+v %v", result, err)
		}
	})
	t.Run("empty", func(t *testing.T) {
		result, err := service(&fakeStore{}, now).OutsideScheduleDays(ctx, user(), 10, 0)
		if err != nil || result.Days == nil || len(result.Days) != 0 {
			t.Fatalf("got %#v %v", result, err)
		}
	})
	t.Run("validates limit and offset", func(t *testing.T) {
		_, err := service(&fakeStore{}, now).OutsideScheduleDays(ctx, user(), 0, 0)
		requireAppError(t, err, http.StatusBadRequest, "limit must be between 1 and 90")
		_, err = service(&fakeStore{}, now).OutsideScheduleDays(ctx, user(), 91, 0)
		requireAppError(t, err, http.StatusBadRequest, "limit must be between 1 and 90")
		_, err = service(&fakeStore{}, now).OutsideScheduleDays(ctx, user(), 10, -1)
		requireAppError(t, err, http.StatusBadRequest, "offset must be zero or greater")
	})
	t.Run("propagates store errors", func(t *testing.T) {
		boom := errors.New("boom")
		if _, err := service(&fakeStore{err: boom}, now).OutsideScheduleDays(ctx, user(), 10, 0); !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestGet_CreditedMinutes(t *testing.T) {
	ctx := context.Background()
	store := &fakeStore{credits: map[string]int{"2026-07-13": 480}}
	result, err := service(store, now).Get(ctx, user(startingAt("2026-07-13")), "2026-07-13", "2026-07-13", 90, 0)
	if err != nil || len(result.Days) != 1 {
		t.Fatalf("got %+v %v", result, err)
	}
	day := result.Days[0]
	if day.BalanceMinutes != 0 || day.CreditedMinutes != 480 || result.TotalBalanceMinutes != 0 {
		t.Fatalf("justified absence must have zero balance, got %+v", day)
	}
	// The accumulated hour bank agrees with the day-by-day total for the same dates.
	if result.HourBankMinutes != result.TotalBalanceMinutes {
		t.Fatalf("hour bank %d disagrees with period balance %d", result.HourBankMinutes, result.TotalBalanceMinutes)
	}
}

func TestGet_CreditIsCappedAtTheDayDeficit(t *testing.T) {
	store := &fakeStore{
		credits:     map[string]int{"2026-07-13": 300},
		overlapping: []domain.WorkLog{workLog("2026-07-13T11:00:00Z", "2026-07-13T19:00:00Z")},
	}
	store.until = store.overlapping
	store.first = &store.overlapping[0]
	result, err := service(store, now).Get(context.Background(), user(startingAt("2026-07-13")), "2026-07-13", "2026-07-13", 90, 0)
	if err != nil || len(result.Days) != 1 {
		t.Fatalf("got %+v %v", result, err)
	}
	if day := result.Days[0]; day.CreditedMinutes != 0 || day.BalanceMinutes != 0 {
		t.Fatalf("a full day has no deficit to credit, got %+v", day)
	}
}
