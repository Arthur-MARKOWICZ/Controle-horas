package holidaycal

import (
	"context"
	"reflect"
	"testing"

	"controle-horas/backend-go/internal/domain"
)

func pointer[T any](value T) *T { return &value }

func holiday(modify ...func(*domain.Holiday)) domain.Holiday {
	value := domain.Holiday{
		ID: "holiday-1", CountryCode: "BR", Date: "2026-09-07", Name: "Dia da Independência",
		Scope: domain.ScopeNational, Source: domain.SourceNager,
	}
	for _, apply := range modify {
		apply(&value)
	}
	return value
}

func entry(modify ...func(*Entry)) Entry {
	value := Entry{Holiday: holiday(), DayOff: true}
	for _, apply := range modify {
		apply(&value)
	}
	return value
}

func dates(calendar Calendar) []string {
	result := []string{}
	for _, day := range calendar.Days() {
		result = append(result, day.Date)
	}
	return result
}

func TestReportsADayOffAndTheHolidayThatCausedIt(t *testing.T) {
	calendar := Build([]Entry{entry()})
	if !calendar.IsDayOff("2026-09-07") || calendar.DayOn("2026-09-07").Holiday.Name != "Dia da Independência" {
		t.Fatal("expected day off with holiday")
	}
}

func TestReportsAHolidayThatIsNotADayOff(t *testing.T) {
	state := holiday(func(h *domain.Holiday) {
		h.ID, h.Date, h.Scope, h.SubdivisionCode = "holiday-2", "2026-07-09", domain.ScopeSubdivision, pointer("BR-SP")
	})
	calendar := Build([]Entry{entry(func(e *Entry) { e.Holiday, e.DayOff = state, false })})
	if calendar.IsDayOff("2026-07-09") || calendar.DayOn("2026-07-09").Holiday.Scope != domain.ScopeSubdivision {
		t.Fatal("expected working holiday")
	}
}

func TestKnowsNothingAboutDatesItWasNotGiven(t *testing.T) {
	calendar := Build([]Entry{entry()})
	if calendar.IsDayOff("2026-09-08") || calendar.DayOn("2026-09-08") != nil {
		t.Fatal("unexpected date")
	}
}

func TestKeepsADateOffWhenTwoHolidaysLandOnItAndOnlyOneIsADayOff(t *testing.T) {
	calendar := Build([]Entry{
		entry(func(e *Entry) {
			e.Holiday = holiday(func(h *domain.Holiday) {
				h.ID, h.Scope, h.SubdivisionCode = "a", domain.ScopeSubdivision, pointer("BR-SP")
			})
			e.DayOff = false
		}),
		entry(func(e *Entry) { e.Holiday = holiday(func(h *domain.Holiday) { h.ID = "b" }) }),
	})
	if !calendar.IsDayOff("2026-09-07") || calendar.DayOn("2026-09-07").Holiday.ID != "b" {
		t.Fatal("day off must win")
	}
}

func TestListsOneEntryPerDate(t *testing.T) {
	calendar := Build([]Entry{
		entry(func(e *Entry) { e.Holiday = holiday(func(h *domain.Holiday) { h.ID = "a" }) }),
		entry(func(e *Entry) {
			e.Holiday = holiday(func(h *domain.Holiday) { h.ID, h.Date, h.Name = "b", "2026-12-25", "Natal" })
		}),
	})
	if got := dates(calendar); !reflect.DeepEqual(got, []string{"2026-09-07", "2026-12-25"}) {
		t.Fatalf("got %v", got)
	}
}

func TestEmptyCalendarHasNoDaysOff(t *testing.T) {
	if Empty.IsDayOff("2026-09-07") || len(Empty.Days()) != 0 || Empty.Days() == nil {
		t.Fatal("empty calendar must have no days and a non-nil list")
	}
}

func TestNoHolidaySourceGivesEveryPeriodAnEmptyCalendar(t *testing.T) {
	calendar, err := NoHolidays.CalendarFor(context.Background(), domain.User{}, "2026-01-01", "2026-12-31")
	if err != nil || calendar.IsDayOff("2026-09-07") {
		t.Fatalf("got %v %v", calendar, err)
	}
}

// 2026-09-07 is the holiday; 2026-09-08 is the day the company may move or bridge it to.
func TestMovedOrBridgedDayOff(t *testing.T) {
	moved := Build([]Entry{entry(func(e *Entry) { e.ObservedDate = pointer("2026-09-08") })})
	bridged := Build([]Entry{entry(func(e *Entry) { e.BridgeDate = pointer("2026-09-08") })})

	t.Run("moves the day off to the observed date", func(t *testing.T) {
		day := moved.DayOn("2026-09-08")
		if !moved.IsDayOff("2026-09-08") || day.Kind != domain.KindObserved || !day.DayOff {
			t.Fatalf("got %+v", day)
		}
	})
	t.Run("turns the original date back into a working day that is still labelled", func(t *testing.T) {
		day := moved.DayOn("2026-09-07")
		if moved.IsDayOff("2026-09-07") || day.Kind != domain.KindHoliday || day.DayOff {
			t.Fatalf("got %+v", day)
		}
	})
	t.Run("keeps both dates off when the holiday is bridged", func(t *testing.T) {
		if !bridged.IsDayOff("2026-09-07") || !bridged.IsDayOff("2026-09-08") {
			t.Fatal("both must be off")
		}
		if bridged.DayOn("2026-09-07").Kind != domain.KindHoliday || bridged.DayOn("2026-09-08").Kind != domain.KindBridge {
			t.Fatal("unexpected kinds")
		}
	})
	t.Run("supports working on the holiday and taking the bridged day instead", func(t *testing.T) {
		compensated := Build([]Entry{entry(func(e *Entry) { e.DayOff, e.BridgeDate = false, pointer("2026-09-08") })})
		if compensated.IsDayOff("2026-09-07") || !compensated.IsDayOff("2026-09-08") {
			t.Fatal("unexpected compensation")
		}
	})
	t.Run("ignores a bridge that lands on the holiday itself", func(t *testing.T) {
		same := Build([]Entry{entry(func(e *Entry) { e.BridgeDate = pointer("2026-09-07") })})
		if !same.IsDayOff("2026-09-07") || len(same.Days()) != 1 {
			t.Fatal("bridge on the holiday must collapse")
		}
	})
	t.Run("lets a day off from one holiday survive a working day from another", func(t *testing.T) {
		calendar := Build([]Entry{
			entry(func(e *Entry) {
				e.Holiday = holiday(func(h *domain.Holiday) { h.ID, h.Date = "a", "2026-09-08" })
				e.DayOff = false
			}),
			entry(func(e *Entry) {
				e.Holiday = holiday(func(h *domain.Holiday) { h.ID = "b" })
				e.ObservedDate = pointer("2026-09-08")
			}),
		})
		if !calendar.IsDayOff("2026-09-08") || calendar.DayOn("2026-09-08").Holiday.ID != "b" {
			t.Fatal("day off must survive")
		}
	})
	t.Run("carries the rule that produced each date", func(t *testing.T) {
		calendar := Build([]Entry{entry(func(e *Entry) { e.RuleID, e.BridgeDate = pointer("rule-1"), pointer("2026-09-08") })})
		if *calendar.DayOn("2026-09-07").RuleID != "rule-1" || *calendar.DayOn("2026-09-08").RuleID != "rule-1" {
			t.Fatal("rule must be carried")
		}
		if *calendar.DayOn("2026-09-08").RuleBridgeDate != "2026-09-08" || calendar.DayOn("2026-09-08").RuleObservedDate != nil {
			t.Fatal("rule dates must be carried")
		}
	})
	t.Run("orders the days chronologically whatever order they were built in", func(t *testing.T) {
		calendar := Build([]Entry{
			entry(func(e *Entry) { e.Holiday = holiday(func(h *domain.Holiday) { h.ID, h.Date = "b", "2026-12-25" }) }),
			entry(func(e *Entry) {
				e.Holiday = holiday(func(h *domain.Holiday) { h.ID = "a" })
				e.BridgeDate = pointer("2026-09-08")
			}),
		})
		if got := dates(calendar); !reflect.DeepEqual(got, []string{"2026-09-07", "2026-09-08", "2026-12-25"}) {
			t.Fatalf("got %v", got)
		}
	})
}

func TestDayOnReturnsACopy(t *testing.T) {
	calendar := Build([]Entry{entry()})
	calendar.DayOn("2026-09-07").DayOff = false
	if !calendar.IsDayOff("2026-09-07") {
		t.Fatal("mutating the returned day must not change the calendar")
	}
}

type staticSource struct{ calendar Calendar }

func (s staticSource) CalendarFor(context.Context, domain.User, string, string) (Calendar, error) {
	return s.calendar, nil
}

func vacationDay(date string, dayOff bool) Day {
	return Day{
		Date: date, DayOff: dayOff, Kind: domain.KindVacation,
		Holiday: domain.Holiday{ID: "vacation-1", Date: date, Name: "Férias", Source: domain.SourceVacation},
	}
}

func calendarOf(days ...Day) Calendar { return mappedCalendar{byDate: dayMap(days)} }

func dayMap(days []Day) map[string]Day {
	result := map[string]Day{}
	for _, day := range days {
		result[day.Date] = day
	}
	return result
}

func mergeOf(t *testing.T, sources ...Source) Calendar {
	t.Helper()
	calendar, err := Merge(sources...).CalendarFor(context.Background(), domain.User{}, "2026-01-01", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	return calendar
}

func TestMergeKeepsTheHolidayLabelWhenBothAreDaysOff(t *testing.T) {
	holidays := Build([]Entry{entry()}) // 2026-09-07 day off
	calendar := mergeOf(t, staticSource{holidays}, staticSource{calendarOf(vacationDay("2026-09-07", true), vacationDay("2026-09-08", true))})
	if !calendar.IsDayOff("2026-09-07") || calendar.DayOn("2026-09-07").Kind != domain.KindHoliday {
		t.Fatalf("holiday must keep its label: %+v", calendar.DayOn("2026-09-07"))
	}
	if !calendar.IsDayOff("2026-09-08") || calendar.DayOn("2026-09-08").Kind != domain.KindVacation {
		t.Fatalf("vacation day: %+v", calendar.DayOn("2026-09-08"))
	}
}

func TestMergeLetsAVacationOverAMovedHolidayBeADayOff(t *testing.T) {
	// The holiday was moved: 09-07 is a working day labelled with the holiday, 09-08 the observed day off.
	moved := Build([]Entry{entry(func(e *Entry) { e.ObservedDate = pointer("2026-09-08") })})
	calendar := mergeOf(t, staticSource{moved}, staticSource{calendarOf(vacationDay("2026-09-07", true))})
	if !calendar.IsDayOff("2026-09-07") || calendar.DayOn("2026-09-07").Kind != domain.KindVacation {
		t.Fatalf("a vacation must win over a working-day holiday label: %+v", calendar.DayOn("2026-09-07"))
	}
	if !calendar.IsDayOff("2026-09-08") {
		t.Fatal("the observed day off must remain")
	}
}

func TestMergeWithNoVacationsEqualsTheHolidays(t *testing.T) {
	calendar := mergeOf(t, staticSource{Build([]Entry{entry()})}, staticSource{Empty})
	if got := dates(calendar); !reflect.DeepEqual(got, []string{"2026-09-07"}) {
		t.Fatalf("dates = %v", got)
	}
}
