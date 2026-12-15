package worklogs_test

import (
	"fmt"
	"testing"
	"time"

	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidaycal"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/timeutil"
	"controle-horas/backend-go/internal/worklogs"
)

// Ports backend/tests/work-time-service.test.ts plus the WorkTimeService cases of
// service-characterization.test.ts. Same inputs, same outputs.

var logSequence int

// wlog builds a work log; exit "" means open. Reason defaults to EXIT when closed.
func wlog(entry, exit string, reason ...domain.CloseReason) domain.WorkLog {
	logSequence++
	value := domain.WorkLog{
		ID: fmt.Sprintf("log-%d", logSequence), UserID: "user",
		EntryAt: testutil.MustTime(entry), CreatedAt: testutil.MustTime(entry),
	}
	value.UpdatedAt = value.CreatedAt
	if exit != "" {
		exitAt := testutil.MustTime(exit)
		value.ExitAt = &exitAt
		value.UpdatedAt = exitAt
		closeReason := domain.CloseExit
		if len(reason) > 0 {
			closeReason = reason[0]
		}
		value.CloseReason = &closeReason
	}
	return value
}

func days(values ...domain.WorkDay) []domain.WorkDay { return values }

var workTime = worklogs.NewWorkTime(timeutil.SaoPaulo)

func isoOrNil(value *time.Time) string {
	if value == nil {
		return "<nil>"
	}
	return domain.ISO(*value)
}

func holidayCalendar(entries ...holidaycal.Entry) holidaycal.Calendar {
	return holidaycal.Build(entries)
}

func testHoliday(date string) domain.Holiday {
	return domain.Holiday{
		ID: "holiday-1", CountryCode: "BR", Date: date, Name: "Feriado de teste",
		Scope: domain.ScopeNational, Source: domain.SourceNager,
	}
}

func TestWorkTime_ExpectedExit(t *testing.T) {
	dayOff := holidayCalendar(holidaycal.Entry{Holiday: testHoliday("2026-07-13"), DayOff: true})
	cases := []struct {
		name         string
		logs         []domain.WorkLog
		date         string
		dailyMinutes int
		workDays     []domain.WorkDay
		lunchEnabled bool
		lunchMinutes int
		calendar     holidaycal.Calendar
		want         string
	}{
		{
			name: "uses the first entry to calculate expected exit",
			logs: []domain.WorkLog{wlog("2026-07-14T11:30:00Z", "2026-07-14T15:00:00Z", domain.ClosePause)},
			date: "2026-07-14", dailyMinutes: 530, workDays: days(domain.Tuesday), want: "2026-07-14T20:20:00.000Z",
		},
		{
			name: "extends expected exit by completed pauses",
			logs: []domain.WorkLog{
				wlog("2026-07-14T11:30:00Z", "2026-07-14T15:00:00Z", domain.ClosePause),
				wlog("2026-07-14T15:30:00Z", ""),
			},
			date: "2026-07-14", dailyMinutes: 530, workDays: days(domain.Tuesday), want: "2026-07-14T20:50:00.000Z",
		},
		{
			name: "returns null expected exit without entry", logs: nil,
			date: "2026-07-14", dailyMinutes: 530, workDays: days(domain.Tuesday), want: "<nil>",
		},
		{
			name: "uses zero workload on non-work day",
			logs: []domain.WorkLog{wlog("2026-07-18T11:30:00Z", "")},
			date: "2026-07-18", dailyMinutes: 530, workDays: days(domain.Monday), want: "2026-07-18T11:30:00.000Z",
		},
		{
			name: "includes planned lunch before lunch is registered",
			logs: []domain.WorkLog{wlog("2026-07-14T11:30:00Z", "")},
			date: "2026-07-14", dailyMinutes: 470, workDays: days(domain.Tuesday), lunchEnabled: true, lunchMinutes: 60,
			want: "2026-07-14T20:20:00.000Z",
		},
		{
			name: "does not double count registered lunch",
			logs: []domain.WorkLog{
				wlog("2026-07-14T11:30:00Z", "2026-07-14T15:00:00Z", domain.CloseLunch),
				wlog("2026-07-14T16:00:00Z", ""),
			},
			date: "2026-07-14", dailyMinutes: 470, workDays: days(domain.Tuesday), lunchEnabled: true, lunchMinutes: 60,
			want: "2026-07-14T20:20:00.000Z",
		},
		{
			name: "ignores lunch when lunch is enabled with zero minutes",
			logs: []domain.WorkLog{wlog("2026-07-14T11:30:00Z", "")},
			date: "2026-07-14", dailyMinutes: 480, workDays: days(domain.Tuesday), lunchEnabled: true, lunchMinutes: 0,
			want: "2026-07-14T19:30:00.000Z",
		},
		{
			name: "ignores configured lunch minutes when lunch is disabled",
			logs: []domain.WorkLog{wlog("2026-07-14T11:30:00Z", "")},
			date: "2026-07-14", dailyMinutes: 480, workDays: days(domain.Tuesday), lunchEnabled: false, lunchMinutes: 60,
			want: "2026-07-14T19:30:00.000Z",
		},
		{
			name: "uses the earliest entry even when logs are unordered",
			logs: []domain.WorkLog{
				wlog("2026-07-14T16:00:00Z", ""),
				wlog("2026-07-14T11:00:00Z", "2026-07-14T15:00:00Z", domain.ClosePause),
			},
			date: "2026-07-14", dailyMinutes: 480, workDays: days(domain.Tuesday),
			want: "2026-07-14T20:00:00.000Z", // 11:00 + 480 + 60 paused
		},
		{
			name: "pause, lunch and pause are all added, lunch not planned again",
			logs: []domain.WorkLog{
				wlog("2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z", domain.ClosePause),
				wlog("2026-07-14T12:10:00Z", "2026-07-14T15:00:00Z", domain.CloseLunch),
				wlog("2026-07-14T16:00:00Z", "2026-07-14T18:00:00Z", domain.ClosePause),
				wlog("2026-07-14T18:05:00Z", ""),
			},
			date: "2026-07-14", dailyMinutes: 480, workDays: days(domain.Tuesday), lunchEnabled: true, lunchMinutes: 60,
			want: "2026-07-14T20:15:00.000Z", // 11:00 + 480 + 10 + 60 + 5
		},
		{
			name: "does not calculate an expected exit over a zero workload holiday",
			logs: []domain.WorkLog{wlog("2026-07-13T11:30:00Z", "2026-07-13T15:00:00Z")},
			date: "2026-07-13", dailyMinutes: 480, workDays: days(domain.Monday), calendar: dayOff,
			want: "2026-07-13T11:30:00.000Z",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			calendar := testCase.calendar
			if calendar == nil {
				calendar = holidaycal.Empty
			}
			got := workTime.ExpectedExit(testCase.logs, testCase.date, testCase.dailyMinutes, testCase.workDays,
				testCase.lunchEnabled, testCase.lunchMinutes, calendar)
			if isoOrNil(got) != testCase.want {
				t.Fatalf("got %s, want %s", isoOrNil(got), testCase.want)
			}
		})
	}
}

func TestWorkTime_WorkedMinutes(t *testing.T) {
	t.Run("sums multiple closed pairs", func(t *testing.T) {
		logs := []domain.WorkLog{wlog("2026-07-14T11:00:00Z", "2026-07-14T15:00:00Z"), wlog("2026-07-14T16:00:00Z", "2026-07-14T20:00:00Z")}
		if got := workTime.WorkedMinutesOnDate(logs, "2026-07-14"); got != 480 {
			t.Fatalf("got %d", got)
		}
	})
	t.Run("ignores an open session in closed minutes", func(t *testing.T) {
		logs := []domain.WorkLog{wlog("2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z"), wlog("2026-07-14T13:00:00Z", "")}
		if got := workTime.WorkedMinutesOnDate(logs, "2026-07-14"); got != 60 {
			t.Fatalf("got %d", got)
		}
	})
	t.Run("includes an open session in worked minutes", func(t *testing.T) {
		if got := workTime.WorkedMinutesIncludingOpen([]domain.WorkLog{wlog("2026-07-14T11:00:00Z", "")}, testutil.MustTime("2026-07-14T12:30:00Z")); got != 90 {
			t.Fatalf("got %d", got)
		}
		got := workTime.WorkedMinutesOnDateIncludingOpen([]domain.WorkLog{wlog("2026-07-15T02:30:00Z", "")}, "2026-07-15", testutil.MustTime("2026-07-15T03:30:00Z"))
		if got != 30 {
			t.Fatalf("got %d", got)
		}
	})
	t.Run("open session crossing midnight counts until now on each date", func(t *testing.T) {
		logs := []domain.WorkLog{wlog("2026-07-15T01:00:00Z", "")} // 22:00 local on the 14th
		now := testutil.MustTime("2026-07-15T05:00:00Z")           // 02:00 local on the 15th
		if got := workTime.WorkedMinutesOnDateIncludingOpen(logs, "2026-07-14", now); got != 120 {
			t.Fatalf("14th: got %d", got)
		}
		if got := workTime.WorkedMinutesOnDateIncludingOpen(logs, "2026-07-15", now); got != 120 {
			t.Fatalf("15th: got %d", got)
		}
		if got := workTime.WorkedMinutesIncludingOpen(logs, now); got != 240 {
			t.Fatalf("total: got %d", got)
		}
	})
	t.Run("open session counts truncated whole minutes", func(t *testing.T) {
		logs := []domain.WorkLog{wlog("2026-07-14T11:00:00Z", "")}
		now := testutil.MustTime("2026-07-14T11:01:59.999Z")
		if got := workTime.WorkedMinutesOnDateIncludingOpen(logs, "2026-07-14", now); got != 1 {
			t.Fatalf("got %d", got)
		}
	})
	t.Run("sums per log, truncating each one", func(t *testing.T) {
		logs := []domain.WorkLog{
			wlog("2026-07-14T11:00:00Z", "2026-07-14T11:00:59Z"),
			wlog("2026-07-14T12:00:00Z", "2026-07-14T12:00:59Z"),
		}
		if got := workTime.WorkedMinutesIncludingOpen(logs, testutil.MustTime("2026-07-14T13:00:00Z")); got != 0 {
			t.Fatalf("got %d", got)
		}
	})
	t.Run("splits a closed interval at local midnight", func(t *testing.T) {
		values := timeutil.ClosedMinutesByDate([]domain.WorkLog{wlog("2026-07-15T02:00:00Z", "2026-07-15T04:00:00Z")}, timeutil.SaoPaulo)
		if values["2026-07-14"] != 60 || values["2026-07-15"] != 60 {
			t.Fatalf("got %v", values)
		}
	})
	t.Run("uses America/Sao_Paulo display date", func(t *testing.T) {
		if got := timeutil.LocalDateOf(testutil.MustTime("2026-07-15T01:00:00Z"), timeutil.SaoPaulo); got != "2026-07-14" {
			t.Fatalf("got %s", got)
		}
	})
	t.Run("counts lunch gaps as paused minutes", func(t *testing.T) {
		logs := []domain.WorkLog{wlog("2026-07-14T11:00:00Z", "2026-07-14T15:00:00Z", domain.CloseLunch), wlog("2026-07-14T16:00:00Z", "")}
		if got := timeutil.PausedMinutes(logs); got != 60 {
			t.Fatalf("got %d", got)
		}
	})
	t.Run("recognizes temporary close as incomplete", func(t *testing.T) {
		if timeutil.IsDayComplete([]domain.WorkLog{wlog("2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z", domain.CloseLunch)}) {
			t.Fatal("expected incomplete")
		}
	})
}

func TestWorkTime_BalanceArithmetic(t *testing.T) {
	// "supports balance arithmetic" and "counts Saturday work as positive" (worked - workload).
	for _, values := range [][3]int{{530, 530, 0}, {600, 530, 70}, {400, 530, -130}, {120, 0, 120}} {
		if values[0]-values[1] != values[2] {
			t.Fatalf("%v", values)
		}
	}
}

func TestWorkTime_HourBank(t *testing.T) {
	dayOff := holidaycal.Entry{Holiday: testHoliday("2026-07-13"), DayOff: true, RuleID: testutil.Ptr("rule-1")}
	moved := dayOff
	moved.ObservedDate = testutil.Ptr("2026-07-14")
	bridged := dayOff
	bridged.BridgeDate = testutil.Ptr("2026-07-14")
	cases := []struct {
		name                      string
		logs                      []domain.WorkLog
		daily                     int
		workDays                  []domain.WorkDay
		from, until, absenceStart string
		calendar                  holidaycal.Calendar
		want                      int
	}{
		{"does not add an open current journey to hour bank", []domain.WorkLog{wlog("2026-07-14T11:00:00Z", "")}, 530, days(domain.Tuesday), "2026-07-14", "2026-07-14", "2026-07-14", nil, 0},
		{"includes a past day ending in pause", []domain.WorkLog{wlog("2026-07-13T11:00:00Z", "2026-07-13T12:00:00Z", domain.ClosePause)}, 530, days(domain.Monday), "2026-07-13", "2026-07-14", "2026-07-13", nil, -470},
		{"accumulates closed balances", []domain.WorkLog{wlog("2026-07-13T11:00:00Z", "2026-07-13T20:00:00Z"), wlog("2026-07-14T11:00:00Z", "2026-07-14T20:00:00Z")}, 530, days(domain.Monday, domain.Tuesday), "2026-07-13", "2026-07-14", "2026-07-13", nil, 20},
		{"debits a past work day without logs", nil, 530, days(domain.Monday), "2026-07-13", "2026-07-14", "2026-07-13", nil, -530},
		{"does not debit days before the configured absence start", nil, 480, days(domain.Monday, domain.Tuesday), "2026-07-13", "2026-07-15", "2026-07-15", nil, 0},
		{"counts imported work before the configured absence start against the daily workload", []domain.WorkLog{wlog("2026-07-13T11:00:00Z", "2026-07-13T20:00:00Z")}, 480, days(domain.Monday), "2026-07-13", "2026-07-14", "2026-07-14", nil, 60},
		{"does not debit today without logs", nil, 530, days(domain.Tuesday), "2026-07-14", "2026-07-14", "2026-07-14", nil, 0},
		{"adds non-work-day effort", []domain.WorkLog{wlog("2026-07-18T11:00:00Z", "2026-07-18T13:00:00Z")}, 530, days(domain.Monday), "2026-07-18", "2026-07-18", "2026-07-18", nil, 120},
		{"attributes spillover minutes to the next date", []domain.WorkLog{wlog("2026-07-15T02:30:00Z", "2026-07-15T03:30:00Z")}, 0, nil, "2026-07-14", "2026-07-15", "2026-07-14", nil, 60},
		{"respects configured work days", nil, 60, days(domain.Monday), "2026-07-13", "2026-07-14", "2026-07-13", nil, -60},
		{"leaves the hour bank untouched by a holiday with no records", nil, 480, days(domain.Monday, domain.Tuesday), "2026-07-13", "2026-07-15", "2026-07-13", holidayCalendar(dayOff), -480},
		{"keeps the hour bank consistent with a moved day off", nil, 480, days(domain.Monday, domain.Tuesday), "2026-07-13", "2026-07-15", "2026-07-13", holidayCalendar(moved), -480},
		{"keeps the hour bank consistent with a plain day off", nil, 480, days(domain.Monday, domain.Tuesday), "2026-07-13", "2026-07-15", "2026-07-13", holidayCalendar(dayOff), -480},
		{"costs one extra day of workload when the holiday is bridged", nil, 480, days(domain.Monday, domain.Tuesday), "2026-07-13", "2026-07-15", "2026-07-13", holidayCalendar(bridged), 0},
		// Additional coverage of the same algorithm.
		{"skips weekends without logs", nil, 480, days(domain.Monday, domain.Tuesday, domain.Wednesday, domain.Thursday, domain.Friday), "2026-07-17", "2026-07-20", "2026-07-17", nil, -480},
		{"today incomplete (paused) is not counted yet", []domain.WorkLog{wlog("2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z", domain.ClosePause)}, 480, days(domain.Tuesday), "2026-07-14", "2026-07-14", "2026-07-14", nil, 0},
		{"today complete is counted", []domain.WorkLog{wlog("2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z")}, 480, days(domain.Tuesday), "2026-07-14", "2026-07-14", "2026-07-14", nil, -420},
		{"past day with open log counts closed minutes only", []domain.WorkLog{wlog("2026-07-13T11:00:00Z", "2026-07-13T13:00:00Z", domain.ClosePause), wlog("2026-07-13T14:00:00Z", "")}, 480, days(domain.Monday), "2026-07-13", "2026-07-14", "2026-07-13", nil, -360},
		{"empty range when from is after until", nil, 480, days(domain.Monday), "2026-07-15", "2026-07-14", "2026-07-15", nil, 0},
		{"day outside schedule counts as zero workload", []domain.WorkLog{wlog("2026-07-19T12:00:00Z", "2026-07-19T13:00:00Z")}, 480, days(domain.Monday), "2026-07-19", "2026-07-20", "2026-07-19", nil, 60},
		{"spillover onto a past day with no entry still counts worked minus workload", []domain.WorkLog{wlog("2026-07-14T01:00:00Z", "2026-07-14T05:00:00Z")}, 480, days(domain.Monday, domain.Tuesday), "2026-07-13", "2026-07-15", "2026-07-13", nil, (120 - 480) + (120 - 480)},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			calendar := testCase.calendar
			if calendar == nil {
				calendar = holidaycal.Empty
			}
			got, err := workTime.HourBank(testCase.logs, testCase.daily, testCase.workDays, testCase.from, testCase.until, testCase.absenceStart, calendar, nil)
			if err != nil || got != testCase.want {
				t.Fatalf("got %d, want %d", got, testCase.want)
			}
		})
	}
}

func TestWorkTime_HourBankRejectsMalformedDates(t *testing.T) {
	if _, err := workTime.HourBank(nil, 480, days(domain.Monday), "0044-03-15 BC", "2026-07-14", "2026-07-14", holidaycal.Empty, nil); err == nil {
		t.Fatal("expected an error")
	}
}

func TestWorkTime_NextAction(t *testing.T) {
	cases := []struct {
		name string
		logs []domain.WorkLog
		want domain.NextAction
	}{
		{"no logs", nil, domain.NextEntry},
		{"open log", []domain.WorkLog{wlog("2026-07-14T11:00:00Z", "")}, domain.NextPauseOrExit},
		{"last closed by PAUSE", []domain.WorkLog{wlog("2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z", domain.ClosePause)}, domain.NextResume},
		{"last closed by LUNCH", []domain.WorkLog{wlog("2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z", domain.CloseLunch)}, domain.NextResume},
		{"last closed by EXIT", []domain.WorkLog{wlog("2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z", domain.CloseExit)}, domain.NextEntry},
		{"open after a pause", []domain.WorkLog{wlog("2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z", domain.ClosePause), wlog("2026-07-14T12:10:00Z", "")}, domain.NextPauseOrExit},
		{"latest exit wins regardless of order", []domain.WorkLog{
			wlog("2026-07-14T13:00:00Z", "2026-07-14T14:00:00Z", domain.CloseExit),
			wlog("2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z", domain.ClosePause),
		}, domain.NextEntry},
		{"latest exit is a lunch", []domain.WorkLog{
			wlog("2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z", domain.CloseExit),
			wlog("2026-07-14T13:00:00Z", "2026-07-14T14:00:00Z", domain.CloseLunch),
		}, domain.NextResume},
		{"null close reason on a closed log", []domain.WorkLog{func() domain.WorkLog {
			value := wlog("2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z")
			value.CloseReason = nil
			return value
		}()}, domain.NextEntry},
		{"ties on exit keep the first log in input order", []domain.WorkLog{
			wlog("2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z", domain.ClosePause),
			wlog("2026-07-14T11:30:00Z", "2026-07-14T12:00:00Z", domain.CloseExit),
		}, domain.NextResume},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := workTime.NextAction(testCase.logs); got != testCase.want {
				t.Fatalf("got %s, want %s", got, testCase.want)
			}
		})
	}
}

func TestWorkTime_StartDates(t *testing.T) {
	first := wlog("2026-07-13T02:00:00Z", "2026-07-13T03:00:00Z") // 2026-07-12 23:00 local
	cases := []struct {
		name                   string
		configured             *string
		first                  *domain.WorkLog
		wantResolved, wantBank *string
	}{
		{"nothing configured, no logs", nil, nil, nil, nil},
		{"empty configured behaves like null", testutil.Ptr(""), nil, nil, nil},
		{"configured only", testutil.Ptr("2026-07-01"), nil, testutil.Ptr("2026-07-01"), testutil.Ptr("2026-07-01")},
		{"first log only uses its local date", nil, &first, testutil.Ptr("2026-07-12"), testutil.Ptr("2026-07-12")},
		{"first log before configured", testutil.Ptr("2026-07-14"), &first, testutil.Ptr("2026-07-14"), testutil.Ptr("2026-07-12")},
		{"first log after configured", testutil.Ptr("2026-07-01"), &first, testutil.Ptr("2026-07-01"), testutil.Ptr("2026-07-01")},
	}
	text := func(value *string) string {
		if value == nil {
			return "<nil>"
		}
		return *value
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := workTime.ResolvedStartDate(testCase.configured, testCase.first); text(got) != text(testCase.wantResolved) {
				t.Fatalf("resolved: got %s, want %s", text(got), text(testCase.wantResolved))
			}
			if got := workTime.HourBankStartDate(testCase.configured, testCase.first); text(got) != text(testCase.wantBank) {
				t.Fatalf("hour bank: got %s, want %s", text(got), text(testCase.wantBank))
			}
		})
	}
}

func TestCreditedMinutes(t *testing.T) {
	cases := []struct {
		name                       string
		approved, workload, worked int
		want                       int
	}{
		{"full-day absence", 480, 480, 0, 480},
		{"partial deficit", 60, 480, 420, 60},
		{"capped at the deficit", 120, 480, 450, 30},
		{"no deficit", 60, 480, 480, 0},
		{"surplus", 60, 480, 500, 0},
		{"day outside the schedule", 60, 0, 0, 0},
		{"nothing approved", 0, 480, 0, 0},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := worklogs.CreditedMinutes(testCase.approved, testCase.workload, testCase.worked); got != testCase.want {
				t.Fatalf("got %d, want %d", got, testCase.want)
			}
		})
	}
}

func TestWorkTime_HourBankWithCredits(t *testing.T) {
	monday := days(domain.Monday)
	cases := []struct {
		name    string
		logs    []domain.WorkLog
		credits map[string]int
		until   string
		want    int
	}{
		{"credit neutralises a justified absence", nil, map[string]int{"2026-07-13": 530}, "2026-07-14", 0},
		{"partial credit on an absence", nil, map[string]int{"2026-07-13": 120}, "2026-07-14", -410},
		{"credit on a short day", []domain.WorkLog{wlog("2026-07-13T11:00:00Z", "2026-07-13T19:00:00Z")}, map[string]int{"2026-07-13": 50}, "2026-07-14", -(530 - 480 - 50)},
		{"credit is capped when the day was later completed", []domain.WorkLog{wlog("2026-07-13T11:00:00Z", "2026-07-13T19:30:00Z")}, map[string]int{"2026-07-13": 120}, "2026-07-14", 0},
		{"credit on today incomplete is not counted yet", []domain.WorkLog{wlog("2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z", domain.ClosePause)}, map[string]int{"2026-07-13": 530, "2026-07-14": 60}, "2026-07-14", 0},
		{"credit on another date is ignored", nil, map[string]int{"2026-07-10": 530}, "2026-07-14", -530},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := workTime.HourBank(testCase.logs, 530, monday, "2026-07-13", testCase.until, "2026-07-13", holidaycal.Empty, testCase.credits)
			if err != nil || got != testCase.want {
				t.Fatalf("got %d (%v), want %d", got, err, testCase.want)
			}
		})
	}
}
