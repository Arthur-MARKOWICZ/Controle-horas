package worklogs

import (
	"sort"
	"time"

	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidaycal"
	"controle-horas/backend-go/internal/timeutil"
)

// WorkTime ports WorkTimeService (work-time-service.ts): pure calculations over work logs, without I/O.
type WorkTime struct {
	location *time.Location
}

// NewWorkTime returns the calculator for location (always timeutil.SaoPaulo in the API).
func NewWorkTime(location *time.Location) *WorkTime { return &WorkTime{location: location} }

// Location is the time zone every civil date is computed in.
func (w *WorkTime) Location() *time.Location { return w.location }

// WorkedMinutesIncludingOpen sums each log (open ones until now), truncating every log to whole minutes.
func (w *WorkTime) WorkedMinutesIncludingOpen(logs []domain.WorkLog, now time.Time) int {
	total := 0
	for _, log := range logs {
		end := now
		if log.ExitAt != nil {
			end = *log.ExitAt
		}
		total += timeutil.MinutesBetween(log.EntryAt, end)
	}
	return total
}

// WorkedMinutesOnDate is the closed minutes that fall on date (intervals split at local midnight).
func (w *WorkTime) WorkedMinutesOnDate(logs []domain.WorkLog, date string) int {
	return timeutil.ClosedMinutesByDate(logs, w.location)[date]
}

// WorkedMinutesOnDateIncludingOpen is WorkedMinutesOnDate where an open session counts until now.
func (w *WorkTime) WorkedMinutesOnDateIncludingOpen(logs []domain.WorkLog, date string, now time.Time) int {
	return timeutil.MinutesByDateIncludingOpen(logs, w.location, now)[date]
}

// ExpectedExit is the first entry of the day plus the effective workload, the completed pauses and,
// when lunch is enabled and was not registered yet, the planned lunch. Nil without logs.
func (w *WorkTime) ExpectedExit(
	logs []domain.WorkLog, date string, dailyMinutes int, workDays []domain.WorkDay,
	lunchEnabled bool, lunchMinutes int, calendar holidaycal.Calendar,
) *time.Time {
	if len(logs) == 0 {
		return nil
	}
	firstEntry := logs[0].EntryAt
	for _, log := range logs[1:] {
		if log.EntryAt.Before(firstEntry) {
			firstEntry = log.EntryAt
		}
	}
	workload := timeutil.EffectiveWorkload(date, dailyMinutes, workDays, calendar)
	hasLunch := false
	for _, log := range logs {
		if log.CloseReason != nil && *log.CloseReason == domain.CloseLunch {
			hasLunch = true
			break
		}
	}
	plannedLunch := 0
	if lunchEnabled && lunchMinutes > 0 && !hasLunch {
		plannedLunch = lunchMinutes
	}
	minutes := workload + timeutil.PausedMinutes(logs) + plannedLunch
	result := firstEntry.Add(time.Duration(minutes) * time.Minute)
	return &result
}

// CreditedMinutes is the part of the approved justification minutes that counts on a day: never
// more than the day deficit (workload minus worked, floored at zero), so a credit cannot create a surplus.
func CreditedMinutes(approved, workload, worked int) int {
	deficit := workload - worked
	if deficit <= 0 || approved <= 0 {
		return 0
	}
	if approved < deficit {
		return approved
	}
	return deficit
}

// HourBank accumulates worked minus effective workload for every date from fromDate to untilDate.
//
//   - A date without entries counts its spillover minutes (an interval that crossed midnight); a
//     past date without any minutes, on or after absenceStartDate and with workload, is an absence.
//   - A date whose journey is not complete (open, or last close is PAUSE/LUNCH) only counts once it
//     is in the past (today is still running).
//   - A complete date always counts.
//
// credits maps a date to the minutes approved by justifications; each counted date adds
// CreditedMinutes of it (nil means no credits).
func (w *WorkTime) HourBank(
	logs []domain.WorkLog, dailyMinutes int, workDays []domain.WorkDay, fromDate, untilDate, absenceStartDate string,
	calendar holidaycal.Calendar, credits map[string]int,
) (int, error) {
	grouped := timeutil.GroupLogsByEntryDate(logs, w.location)
	worked := timeutil.ClosedMinutesByDate(logs, w.location)
	dates, err := timeutil.EachDate(fromDate, untilDate)
	if err != nil {
		// Only reachable with a malformed date (the TS version throws as well).
		return 0, err
	}
	total := 0
	for _, date := range dates {
		dayLogs := grouped[date]
		pastDay := date < untilDate
		workload := timeutil.EffectiveWorkload(date, dailyMinutes, workDays, calendar)
		dayWorked := worked[date]
		switch {
		case len(dayLogs) == 0:
			if dayWorked > 0 {
				total += dayWorked - workload + CreditedMinutes(credits[date], workload, dayWorked)
			} else if pastDay && date >= absenceStartDate && workload > 0 {
				total += CreditedMinutes(credits[date], workload, 0) - workload
			}
		case !timeutil.IsDayComplete(dayLogs):
			if pastDay {
				total += dayWorked - workload + CreditedMinutes(credits[date], workload, dayWorked)
			}
		default:
			total += dayWorked - workload + CreditedMinutes(credits[date], workload, dayWorked)
		}
	}
	return total, nil
}

// NextAction ports nextAction: an open log means PAUSE_OR_EXIT; otherwise the most recent close decides (PAUSE or
// LUNCH means RESUME), and no logs or a last EXIT means ENTRY.
func (w *WorkTime) NextAction(logs []domain.WorkLog) domain.NextAction {
	for _, log := range logs {
		if log.ExitAt == nil {
			return domain.NextPauseOrExit
		}
	}
	closed := make([]domain.WorkLog, 0, len(logs))
	closed = append(closed, logs...)
	// Stable like Array.prototype.sort: ties keep the input order.
	sort.SliceStable(closed, func(left, right int) bool { return closed[left].ExitAt.After(*closed[right].ExitAt) })
	if len(closed) == 0 || closed[0].CloseReason == nil {
		return domain.NextEntry
	}
	if reason := *closed[0].CloseReason; reason == domain.ClosePause || reason == domain.CloseLunch {
		return domain.NextResume
	}
	return domain.NextEntry
}

// ResolvedStartDate is the configured work start date or, when absent (or empty), the local date
// of the first log. Absences are charged only from this date on.
func (w *WorkTime) ResolvedStartDate(configured *string, firstLog *domain.WorkLog) *string {
	if configured != nil && *configured != "" {
		value := *configured
		return &value
	}
	return w.firstLogDate(firstLog)
}

// HourBankStartDate is the earliest of the configured start date and the first log date, so work
// imported from before the start date still counts.
func (w *WorkTime) HourBankStartDate(configured *string, firstLog *domain.WorkLog) *string {
	firstLogDate := w.firstLogDate(firstLog)
	if configured == nil || *configured == "" {
		return firstLogDate
	}
	value := *configured
	if firstLogDate == nil {
		return &value
	}
	if *firstLogDate < value {
		return firstLogDate
	}
	return &value
}

func (w *WorkTime) firstLogDate(firstLog *domain.WorkLog) *string {
	if firstLog == nil {
		return nil
	}
	date := timeutil.LocalDateOf(firstLog.EntryAt, w.location)
	return &date
}
