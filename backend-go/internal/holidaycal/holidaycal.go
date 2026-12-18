// Package holidaycal ports backend/src/shared/holiday-calendar.ts.
//
// A Calendar holds the holidays affecting a period, already resolved into the only question the
// workload arithmetic needs to ask: is this date a day off? Scope, company rules, moved dates and
// bridged days are resolved before the calendar is built, so timeutil never knows about them.
package holidaycal

import (
	"context"
	"sort"

	"controle-horas/backend-go/internal/domain"
)

// Day is one date of the calendar (HolidayCalendarDay).
type Day = domain.HolidayCalendarDay

// Calendar ports the HolidayCalendar interface.
type Calendar interface {
	IsDayOff(date string) bool
	// DayOn returns a copy of the entry for date, or nil.
	DayOn(date string) *Day
	// Days returns every entry ordered by date; never nil.
	Days() []Day
}

// Source loads the calendar for a period (HolidayCalendarSource). Implemented by the holidays
// module, consumed by the calculation services.
type Source interface {
	CalendarFor(ctx context.Context, user domain.User, startDate, endDate string) (Calendar, error)
}

// Entry is a holiday plus the company rule that applies to it, if any (HolidayCalendarEntry).
type Entry struct {
	Holiday      domain.Holiday
	DayOff       bool
	RuleID       *string
	ObservedDate *string
	BridgeDate   *string
}

type mappedCalendar struct{ byDate map[string]Day }

func (c mappedCalendar) IsDayOff(date string) bool {
	day, ok := c.byDate[date]
	return ok && day.DayOff
}

func (c mappedCalendar) DayOn(date string) *Day {
	day, ok := c.byDate[date]
	if !ok {
		return nil
	}
	return &day
}

func (c mappedCalendar) Days() []Day {
	result := make([]Day, 0, len(c.byDate))
	for _, day := range c.byDate {
		result = append(result, day)
	}
	sort.Slice(result, func(left, right int) bool { return result[left].Date < result[right].Date })
	return result
}

// Build turns each holiday and its rule into the dates it actually affects (buildHolidayCalendar).
//
// Moving a holiday produces two entries: the new date becomes the day off, and the original
// date goes back to being a working day that is still labelled with the holiday.
func Build(entries []Entry) Calendar {
	byDate := map[string]Day{}
	mark := func(day Day) {
		existing, ok := byDate[day.Date]
		// A date that is a day off for any reason stays a day off, whatever else lands on it.
		if !ok || (day.DayOff && !existing.DayOff) {
			byDate[day.Date] = day
		}
	}

	for _, entry := range entries {
		base := Day{
			Holiday: entry.Holiday, RuleID: entry.RuleID,
			RuleObservedDate: entry.ObservedDate, RuleBridgeDate: entry.BridgeDate,
		}
		at := func(date string, dayOff bool, kind domain.HolidayDayKind) Day {
			day := base
			day.Date, day.DayOff, day.Kind = date, dayOff, kind
			return day
		}
		if entry.DayOff {
			if entry.ObservedDate != nil && *entry.ObservedDate != "" {
				mark(at(*entry.ObservedDate, true, domain.KindObserved))
				mark(at(entry.Holiday.Date, false, domain.KindHoliday))
			} else {
				mark(at(entry.Holiday.Date, true, domain.KindHoliday))
			}
		} else {
			mark(at(entry.Holiday.Date, false, domain.KindHoliday))
		}
		if entry.BridgeDate != nil && *entry.BridgeDate != "" {
			mark(at(*entry.BridgeDate, true, domain.KindBridge))
		}
	}
	return mappedCalendar{byDate: byDate}
}

// Empty is a calendar with no days off (EMPTY_HOLIDAY_CALENDAR).
var Empty Calendar = Build(nil)

type noHolidays struct{}

func (noHolidays) CalendarFor(context.Context, domain.User, string, string) (Calendar, error) {
	return Empty, nil
}

// NoHolidays is the default Source wherever a holiday calendar is not wired in, so behaviour matches
// the system as it was before holidays existed (NO_HOLIDAY_CALENDAR).
var NoHolidays Source = noHolidays{}

type merged []Source

// Merge combines several sources into one calendar. A date that is a day off in any source stays a
// day off; when both a day off and a working day land on a date the day off wins, and between two
// of the same kind the earlier source wins (so a holiday keeps its label over a vacation).
func Merge(sources ...Source) Source { return merged(sources) }

func (m merged) CalendarFor(ctx context.Context, user domain.User, startDate, endDate string) (Calendar, error) {
	byDate := map[string]Day{}
	for _, source := range m {
		calendar, err := source.CalendarFor(ctx, user, startDate, endDate)
		if err != nil {
			return nil, err
		}
		for _, day := range calendar.Days() {
			if existing, ok := byDate[day.Date]; !ok || (day.DayOff && !existing.DayOff) {
				byDate[day.Date] = day
			}
		}
	}
	return mappedCalendar{byDate: byDate}, nil
}

// FromDays builds a calendar from days already resolved by a source that is not the holiday
// catalogue (vacations). A date listed twice keeps the day off.
func FromDays(days []Day) Calendar {
	byDate := make(map[string]Day, len(days))
	for _, day := range days {
		if existing, ok := byDate[day.Date]; !ok || (day.DayOff && !existing.DayOff) {
			byDate[day.Date] = day
		}
	}
	return mappedCalendar{byDate: byDate}
}
