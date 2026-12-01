package timeutil

import (
	"reflect"
	"testing"
	"time"

	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidaycal"
)

// Expected values marked "oracle" were produced by running backend/src/shared/time.ts under Node 24.

func instant(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func pointer[T any](value T) *T { return &value }

var sequence int

func log(t *testing.T, entry string, exit string, reason ...domain.CloseReason) domain.WorkLog {
	t.Helper()
	sequence++
	value := domain.WorkLog{ID: string(rune('a' + sequence%26)), UserID: "user", EntryAt: instant(t, entry)}
	if exit != "" {
		value.ExitAt = pointer(instant(t, exit))
		closeReason := domain.CloseExit
		if len(reason) > 0 {
			closeReason = reason[0]
		}
		value.CloseReason = &closeReason
	}
	value.CreatedAt, value.UpdatedAt = value.EntryAt, value.EntryAt
	return value
}

func TestSaoPauloLocationIsLoaded(t *testing.T) {
	if SaoPaulo == nil || SaoPaulo.String() != SaoPauloTimeZone {
		t.Fatalf("SaoPaulo = %v", SaoPaulo)
	}
}

func TestLocalDateStart(t *testing.T) {
	cases := []struct{ date, want string }{
		{"2026-07-14", "2026-07-14T03:00:00.000Z"},
		{"2026-01-01", "2026-01-01T03:00:00.000Z"},
		{"2019-11-03", "2019-11-03T03:00:00.000Z"}, // DST was abolished in 2019: no transition
		{"2018-02-17", "2018-02-17T02:00:00.000Z"}, // still DST (-02)
		{"2018-02-18", "2018-02-18T03:00:00.000Z"}, // first day after DST ended
		{"2019-02-16", "2019-02-16T02:00:00.000Z"}, // last day of the last DST
		{"2019-02-17", "2019-02-17T03:00:00.000Z"}, // midnight after the repeated 23h hour
		// DST start: local midnight did not exist (00:00 -> 01:00). The TS algorithm lands on
		// 23:00 of the previous day; ported as-is for parity (oracle).
		{"2018-11-04", "2018-11-04T02:00:00.000Z"},
		{"2017-10-15", "2017-10-15T02:00:00.000Z"},
		{"1999-10-03", "1999-10-03T02:00:00.000Z"},
		// Date.UTC maps years 0..99 to 1900..1999 (oracle).
		{"0050-01-01", "1950-01-01T02:00:00.000Z"},
		// Date.UTC normalizes out-of-range months/days.
		{"2026-13-01", "2027-01-01T03:00:00.000Z"},
	}
	for _, testCase := range cases {
		got, err := LocalDateStart(testCase.date, SaoPaulo)
		if err != nil || domain.ISO(got) != testCase.want {
			t.Errorf("LocalDateStart(%s) = %s, %v want %s", testCase.date, domain.ISO(got), err, testCase.want)
		}
	}
}

func TestLocalDateStartInUTC(t *testing.T) {
	got := MustLocalDateStart("2026-07-14", time.UTC)
	if domain.ISO(got) != "2026-07-14T00:00:00.000Z" {
		t.Fatalf("got %s", domain.ISO(got))
	}
}

func TestLocalDateStartRejectsInvalidDates(t *testing.T) {
	for _, value := range []string{"2026-7-14", "14/07/2026", "", "2026-07-14T00:00", "2026-07-14\n"} {
		if _, err := LocalDateStart(value, SaoPaulo); err == nil || err.Error() != "Invalid date: "+value {
			t.Errorf("LocalDateStart(%q) error = %v", value, err)
		}
	}
	defer func() {
		if recover() == nil {
			t.Fatal("MustLocalDateStart must panic on invalid input")
		}
	}()
	MustLocalDateStart("bad", SaoPaulo)
}

func TestLocalDateOf(t *testing.T) {
	cases := []struct{ instant, want string }{
		{"2026-07-15T01:00:00Z", "2026-07-14"}, // uses America/Sao_Paulo display date
		{"2026-07-15T02:59:59.999Z", "2026-07-14"},
		{"2026-07-15T03:00:00Z", "2026-07-15"},
		{"2018-11-04T02:59:59.999Z", "2018-11-03"},
		{"2018-11-04T03:00:00Z", "2018-11-04"},
		{"2019-02-17T01:59:59Z", "2019-02-16"},
		{"2019-02-17T02:00:00Z", "2019-02-16"}, // repeated hour, second pass
		{"2019-02-17T02:59:59Z", "2019-02-16"},
		{"2019-02-17T03:00:00Z", "2019-02-17"},
	}
	for _, testCase := range cases {
		if got := LocalDateOf(instant(t, testCase.instant), SaoPaulo); got != testCase.want {
			t.Errorf("LocalDateOf(%s) = %s want %s", testCase.instant, got, testCase.want)
		}
	}
}

func TestBrazilianDateTimeToInstant(t *testing.T) {
	cases := []struct{ input, want, err string }{
		{"14/07/2026 08:00", "2026-07-14T11:00:00.000Z", ""},
		{"29/02/2024 12:00", "2024-02-29T15:00:00.000Z", ""},
		{"04/11/2018 01:00", "2018-11-04T03:00:00.000Z", ""},
		{"16/02/2019 23:30", "2019-02-17T01:30:00.000Z", ""}, // ambiguous: first occurrence (-02)
		{"16/02/2019 22:59", "2019-02-17T00:59:00.000Z", ""},
		{"17/02/2019 00:00", "2019-02-17T03:00:00.000Z", ""},
		{"04/11/2018 00:30", "", "must be a valid date and time in the configured timezone"}, // skipped by DST
		{"31/02/2026 10:00", "", "must be a valid date and time"},
		{"29/02/2026 12:00", "", "must be a valid date and time"},
		{"01/01/0050 10:00", "", "must be a valid date and time"},
		{"14/07/2026 24:00", "", "must be a valid date and time"},
		{"14/07/2026 23:60", "", "must be a valid date and time"},
		{"2026-07-14 08:00", "", "must follow format DD/MM/YYYY HH:mm"},
		{"14/07/2026 8:00", "", "must follow format DD/MM/YYYY HH:mm"},
		{"14/07/2026 08:00 ", "", "must follow format DD/MM/YYYY HH:mm"},
	}
	for _, testCase := range cases {
		got, err := BrazilianDateTimeToInstant(testCase.input, SaoPaulo)
		if testCase.err != "" {
			if err == nil || err.Error() != testCase.err {
				t.Errorf("BrazilianDateTimeToInstant(%q) error = %v want %q", testCase.input, err, testCase.err)
			}
			continue
		}
		if err != nil || domain.ISO(got) != testCase.want {
			t.Errorf("BrazilianDateTimeToInstant(%q) = %s, %v want %s", testCase.input, domain.ISO(got), err, testCase.want)
		}
	}
}

func TestAddDays(t *testing.T) {
	cases := []struct {
		date   string
		amount int
		want   string
	}{
		{"2026-12-31", 1, "2027-01-01"},
		{"2024-02-28", 1, "2024-02-29"},
		{"2026-03-01", -1, "2026-02-28"},
		{"2018-11-03", 1, "2018-11-04"},
		{"2026-07-14", -400, "2025-06-09"},
		{"2026-07-14", 0, "2026-07-14"},
		{"0050-01-01", 1, "1950-01-02"}, // oracle: Date.UTC two-digit year quirk
	}
	for _, testCase := range cases {
		got, err := AddDays(testCase.date, testCase.amount)
		if err != nil || got != testCase.want {
			t.Errorf("AddDays(%s, %d) = %s, %v want %s", testCase.date, testCase.amount, got, err, testCase.want)
		}
	}
	if _, err := AddDays("2026/07/14", 1); err == nil || err.Error() != "Invalid date: 2026/07/14" {
		t.Fatalf("error = %v", err)
	}
}

func TestCompareDaysBetweenAndEachDate(t *testing.T) {
	if CompareDates("2026-07-14", "2026-07-15") >= 0 || CompareDates("2026-07-15", "2026-07-15") != 0 || CompareDates("2027-01-01", "2026-12-31") <= 0 {
		t.Fatal("CompareDates mismatch")
	}
	betweenCases := []struct {
		start, end string
		want       int
	}{
		{"2026-01-01", "2026-12-31", 364}, {"2026-12-31", "2026-01-01", -364}, {"2018-11-01", "2018-11-10", 9}, {"2026-07-14", "2026-07-14", 0},
	}
	for _, testCase := range betweenCases {
		if got, err := DaysBetween(testCase.start, testCase.end); err != nil || got != testCase.want {
			t.Errorf("DaysBetween(%s,%s) = %d, %v", testCase.start, testCase.end, got, err)
		}
	}
	if _, err := DaysBetween("bad", "2026-01-01"); err == nil {
		t.Fatal("expected invalid date error")
	}
	dates, err := EachDate("2026-07-30", "2026-08-02")
	if err != nil || !reflect.DeepEqual(dates, []string{"2026-07-30", "2026-07-31", "2026-08-01", "2026-08-02"}) {
		t.Fatalf("EachDate = %v %v", dates, err)
	}
	dates, err = EachDate("2026-08-02", "2026-07-30")
	if err != nil || dates == nil || len(dates) != 0 {
		t.Fatalf("EachDate reversed = %#v %v", dates, err)
	}
}

func TestWorkDayOf(t *testing.T) {
	cases := map[string]domain.WorkDay{
		"2026-07-13": domain.Monday, "2026-07-14": domain.Tuesday, "2026-07-18": domain.Saturday,
		"2026-07-19": domain.Sunday, "2018-11-04": domain.Sunday, "0050-01-01": domain.Sunday, "bad": "",
	}
	for date, want := range cases {
		if got := WorkDayOf(date); got != want {
			t.Errorf("WorkDayOf(%s) = %s want %s", date, got, want)
		}
	}
	if !IsWorkDay("2026-07-14", []domain.WorkDay{domain.Tuesday}) || IsWorkDay("2026-07-14", nil) {
		t.Fatal("IsWorkDay mismatch")
	}
}

func TestEffectiveWorkload(t *testing.T) {
	workDays := []domain.WorkDay{domain.Monday, domain.Tuesday, domain.Wednesday, domain.Thursday, domain.Friday}
	independence := domain.Holiday{ID: "holiday-1", CountryCode: "BR", Date: "2026-09-07", Name: "Dia da Independência", Scope: domain.ScopeNational, Source: domain.SourceNager}
	dayOff := holidaycal.Build([]holidaycal.Entry{{Holiday: independence, DayOff: true}})
	working := holidaycal.Build([]holidaycal.Entry{{Holiday: independence, DayOff: false}})
	cases := []struct {
		name     string
		date     string
		minutes  int
		workDays []domain.WorkDay
		calendar holidaycal.Calendar
		want     int
	}{
		{"keeps the full workload on a scheduled day without holidays", "2026-09-08", 480, workDays, holidaycal.Empty, 480},
		{"zeroes the workload on a holiday that is a day off", "2026-09-07", 480, workDays, dayOff, 0},
		{"keeps the full workload on a holiday that is not a day off", "2026-09-07", 480, workDays, working, 480},
		{"stays at zero on a holiday that falls outside the schedule", "2026-09-07", 480, []domain.WorkDay{domain.Saturday}, dayOff, 0},
		{"stays at zero when the user has no configured workload", "2026-09-08", 0, workDays, holidaycal.Empty, 0},
		{"stays at zero for a negative workload", "2026-09-08", -10, workDays, holidaycal.Empty, 0},
		{"uses zero workload on a non-work day", "2026-07-18", 530, []domain.WorkDay{domain.Monday}, holidaycal.Empty, 0},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := EffectiveWorkload(testCase.date, testCase.minutes, testCase.workDays, testCase.calendar); got != testCase.want {
				t.Fatalf("got %d want %d", got, testCase.want)
			}
		})
	}
}

func TestMinutesBetween(t *testing.T) {
	cases := []struct {
		start, end string
		want       int
	}{
		{"2026-07-14T10:00:00Z", "2026-07-14T10:00:59.999Z", 0},
		{"2026-07-14T10:00:00Z", "2026-07-14T10:01:00Z", 1},
		{"2026-07-14T10:00:00Z", "2026-07-14T12:30:30Z", 150},
		{"2026-07-14T12:00:00Z", "2026-07-14T10:00:00Z", 0},
		// Sub-millisecond precision is ignored like JS Dates: 59.9999s -> 59.999s from 0.000 (0 min) but
		// 0.0005 -> 60.0004 is 0.000 -> 60.000 = 1 minute.
		{"2026-07-14T10:00:00.0005Z", "2026-07-14T10:01:00.0004Z", 1},
	}
	for _, testCase := range cases {
		if got := MinutesBetween(instant(t, testCase.start), instant(t, testCase.end)); got != testCase.want {
			t.Errorf("MinutesBetween(%s,%s) = %d want %d", testCase.start, testCase.end, got, testCase.want)
		}
	}
}

func TestClosedMinutesByDate(t *testing.T) {
	cases := []struct {
		name string
		logs []domain.WorkLog
		want map[string]int
	}{
		{"splits a closed interval at local midnight",
			[]domain.WorkLog{log(t, "2026-07-15T02:00:00Z", "2026-07-15T04:00:00Z")},
			map[string]int{"2026-07-14": 60, "2026-07-15": 60}},
		{"attributes spillover minutes to the next date",
			[]domain.WorkLog{log(t, "2026-07-15T02:30:00Z", "2026-07-15T03:30:00Z")},
			map[string]int{"2026-07-14": 30, "2026-07-15": 30}},
		{"sums multiple closed pairs on the same date",
			[]domain.WorkLog{log(t, "2026-07-14T11:00:00Z", "2026-07-14T15:00:00Z"), log(t, "2026-07-14T16:00:00Z", "2026-07-14T20:00:00Z")},
			map[string]int{"2026-07-14": 480}},
		{"spans several full days (oracle)",
			[]domain.WorkLog{log(t, "2026-07-14T23:00:00Z", "2026-07-17T04:00:59.999Z")},
			map[string]int{"2026-07-14": 240, "2026-07-15": 1440, "2026-07-16": 1440, "2026-07-17": 60}},
		{"ignores open sessions", []domain.WorkLog{log(t, "2026-07-14T11:00:00Z", "")}, map[string]int{}},
		{"ignores zero-length sessions", []domain.WorkLog{log(t, "2026-07-14T11:00:00Z", "2026-07-14T11:00:00Z")}, map[string]int{}},
		{"skips segments shorter than a minute",
			[]domain.WorkLog{log(t, "2026-07-15T02:59:30Z", "2026-07-15T03:10:00Z")},
			map[string]int{"2026-07-15": 10}},
		{"DST end: the repeated hour belongs to the earlier date (oracle)",
			[]domain.WorkLog{log(t, "2019-02-17T01:00:00Z", "2019-02-17T05:00:00Z")},
			map[string]int{"2019-02-16": 120, "2019-02-17": 120}},
		{"DST start: interval ending before the shifted midnight (oracle)",
			[]domain.WorkLog{log(t, "2018-11-03T23:00:00Z", "2018-11-04T01:30:00Z")},
			map[string]int{"2018-11-03": 150}},
		// The TS loop never terminates for this interval (its computed midnight is 23:00 of the
		// previous day, so the cursor stops advancing). Go advances to the real start of the day.
		{"DST start: crossing the missing midnight terminates and keeps every minute",
			[]domain.WorkLog{log(t, "2018-11-04T00:00:00Z", "2018-11-04T04:00:00Z")},
			map[string]int{"2018-11-03": 180, "2018-11-04": 60}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := ClosedMinutesByDate(testCase.logs, SaoPaulo)
			if !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("got %v want %v", got, testCase.want)
			}
		})
	}
}

func TestMinutesByDateIncludingOpen(t *testing.T) {
	got := MinutesByDateIncludingOpen([]domain.WorkLog{log(t, "2026-07-15T02:30:00Z", "")}, SaoPaulo, instant(t, "2026-07-15T03:30:00Z"))
	if !reflect.DeepEqual(got, map[string]int{"2026-07-14": 30, "2026-07-15": 30}) {
		t.Fatalf("got %v", got)
	}
	got = MinutesByDateIncludingOpen([]domain.WorkLog{log(t, "2026-07-14T11:00:00Z", "")}, SaoPaulo, instant(t, "2026-07-14T12:30:00Z"))
	if got["2026-07-14"] != 90 {
		t.Fatalf("an open session counts until now: %v", got)
	}
	got = MinutesByDateIncludingOpen([]domain.WorkLog{log(t, "2019-02-16T23:00:00Z", "")}, SaoPaulo, instant(t, "2019-02-17T04:00:30Z"))
	if !reflect.DeepEqual(got, map[string]int{"2019-02-16": 240, "2019-02-17": 60}) { // oracle
		t.Fatalf("got %v", got)
	}
	got = MinutesByDateIncludingOpen([]domain.WorkLog{log(t, "2026-07-14T11:00:00Z", "")}, SaoPaulo, instant(t, "2026-07-14T10:00:00Z"))
	if len(got) != 0 {
		t.Fatalf("now before entry must count nothing: %v", got)
	}
}

func TestGroupLogsByEntryDate(t *testing.T) {
	late := log(t, "2026-07-14T20:00:00Z", "2026-07-14T21:00:00Z")
	early := log(t, "2026-07-14T11:00:00Z", "2026-07-14T15:00:00Z")
	nextDay := log(t, "2026-07-15T03:00:00Z", "")
	evening := log(t, "2026-07-15T02:00:00Z", "2026-07-15T04:00:00Z") // 23:00 local on the 14th
	grouped := GroupLogsByEntryDate([]domain.WorkLog{late, nextDay, early, evening}, SaoPaulo)
	if len(grouped) != 2 {
		t.Fatalf("got %d groups", len(grouped))
	}
	ids := func(logs []domain.WorkLog) []string {
		result := []string{}
		for _, item := range logs {
			result = append(result, item.ID)
		}
		return result
	}
	if !reflect.DeepEqual(ids(grouped["2026-07-14"]), []string{early.ID, late.ID, evening.ID}) {
		t.Fatalf("14th = %v", ids(grouped["2026-07-14"]))
	}
	if !reflect.DeepEqual(ids(grouped["2026-07-15"]), []string{nextDay.ID}) {
		t.Fatalf("15th = %v", ids(grouped["2026-07-15"]))
	}
}

func TestPausedMinutes(t *testing.T) {
	cases := []struct {
		name string
		logs []domain.WorkLog
		want int
	}{
		{"counts lunch gaps as paused minutes",
			[]domain.WorkLog{log(t, "2026-07-14T11:00:00Z", "2026-07-14T15:00:00Z", domain.CloseLunch), log(t, "2026-07-14T16:00:00Z", "")}, 60},
		{"counts pause gaps regardless of input order",
			[]domain.WorkLog{log(t, "2026-07-14T15:30:00Z", ""), log(t, "2026-07-14T11:30:00Z", "2026-07-14T15:00:00Z", domain.ClosePause)}, 30},
		{"ignores gaps after an exit",
			[]domain.WorkLog{log(t, "2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z", domain.CloseExit), log(t, "2026-07-14T13:00:00Z", "")}, 0},
		{"ignores a trailing pause without a resume",
			[]domain.WorkLog{log(t, "2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z", domain.ClosePause)}, 0},
		{"no logs", nil, 0},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := PausedMinutes(testCase.logs); got != testCase.want {
				t.Fatalf("got %d want %d", got, testCase.want)
			}
		})
	}
}

func TestIsDayComplete(t *testing.T) {
	cases := []struct {
		name string
		logs []domain.WorkLog
		want bool
	}{
		{"no logs", nil, false},
		{"recognizes temporary close as incomplete", []domain.WorkLog{log(t, "2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z", domain.CloseLunch)}, false},
		{"pause is incomplete", []domain.WorkLog{log(t, "2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z", domain.ClosePause)}, false},
		{"open session is incomplete", []domain.WorkLog{log(t, "2026-07-14T11:00:00Z", "2026-07-14T12:00:00Z"), log(t, "2026-07-14T13:00:00Z", "")}, false},
		{"exit is complete", []domain.WorkLog{log(t, "2026-07-14T11:00:00Z", "2026-07-14T15:00:00Z", domain.CloseLunch), log(t, "2026-07-14T16:00:00Z", "2026-07-14T20:00:00Z")}, true},
		{"uses the latest exit, not the input order", []domain.WorkLog{log(t, "2026-07-14T16:00:00Z", "2026-07-14T20:00:00Z", domain.ClosePause), log(t, "2026-07-14T11:00:00Z", "2026-07-14T15:00:00Z")}, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := IsDayComplete(testCase.logs); got != testCase.want {
				t.Fatalf("got %v want %v", got, testCase.want)
			}
		})
	}
}
