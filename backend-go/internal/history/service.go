// Package history ports backend/src/modules/history/history-service.ts.
package history

import (
	"context"
	"regexp"
	"sort"
	"time"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidaycal"
	"controle-horas/backend-go/internal/timeutil"
	"controle-horas/backend-go/internal/worklogs"
)

// Pagination defaults used by the TS routes when the query omits limit/offset.
const (
	DefaultLimit                = 90
	DefaultOutsideScheduleLimit = 10
	MaxLimit                    = 90
)

// Messages identical to history-service.ts.
const (
	MessagePeriodFormat   = "startDate and endDate are required in YYYY-MM-DD format."
	MessagePeriodReversed = "startDate must be less than or equal to endDate."
	MessageLimitRange     = "limit must be between 1 and 90"
	MessageOffsetRange    = "offset must be zero or greater"
)

var datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// Store is what Service needs from worklogs.Repository (which implements it).
type Store interface {
	FindWorkLogsOverlappingRange(ctx context.Context, userID string, start, end time.Time) ([]domain.WorkLog, error)
	FindFirstWorkLog(ctx context.Context, userID string) (*domain.WorkLog, error)
	FindApprovedCredits(ctx context.Context, userID, fromDate, untilDate string) (map[string]int, error)
	FindWorkLogsUntil(ctx context.Context, userID string, start *time.Time, end time.Time) ([]domain.WorkLog, error)
	FindClosedWorkLogs(ctx context.Context, userID string) ([]domain.WorkLog, error)
	FindWorkScheduleVersions(ctx context.Context, userID string) ([]worklogs.WorkScheduleVersion, error)
}

var _ Store = (*worklogs.Repository)(nil)

// Service ports HistoryService.
type Service struct {
	logs     Store
	workTime *worklogs.WorkTime
	clock    clock.Clock
	location *time.Location
	holidays holidaycal.Source
}

// NewService wires the service. Pass holidaycal.NoHolidays when no holiday source exists.
func NewService(logs Store, workTime *worklogs.WorkTime, clk clock.Clock, holidays holidaycal.Source) *Service {
	if holidays == nil {
		holidays = holidaycal.NoHolidays
	}
	return &Service{logs: logs, workTime: workTime, clock: clk, location: workTime.Location(), holidays: holidays}
}

// Get returns the day-by-day history of [startDate, endDate] (inclusive civil dates), its totals and
// the accumulated hour bank up to today. Days are paginated with limit/offset; totals are not.
func (s *Service) Get(ctx context.Context, user domain.User, startDate, endDate string, limit, offset int) (domain.HistoryResponse, error) {
	if err := validatePeriod(startDate, endDate); err != nil {
		return domain.HistoryResponse{}, err
	}
	if err := validatePagination(limit, offset); err != nil {
		return domain.HistoryResponse{}, err
	}
	now := domain.TruncateMillis(s.clock.Now())
	rangeStart, err := timeutil.LocalDateStart(startDate, s.location)
	if err != nil {
		return domain.HistoryResponse{}, err
	}
	rangeEnd, err := s.dateStartAfter(endDate, 1)
	if err != nil {
		return domain.HistoryResponse{}, err
	}
	periodLogs, err := s.logs.FindWorkLogsOverlappingRange(ctx, user.ID, rangeStart, rangeEnd)
	if err != nil {
		return domain.HistoryResponse{}, err
	}
	first, err := s.logs.FindFirstWorkLog(ctx, user.ID)
	if err != nil {
		return domain.HistoryResponse{}, err
	}
	absenceStart := s.workTime.ResolvedStartDate(user.WorkStartDate, first)
	hourBankStart := s.workTime.HourBankStartDate(user.WorkStartDate, first)
	today := timeutil.LocalDateOf(now, s.location)
	// One load covering both the requested period and the hour-bank span, so neither path queries per day.
	calendarStart := startDate
	if hourBankStart != nil && *hourBankStart < calendarStart {
		calendarStart = *hourBankStart
	}
	calendarEnd := endDate
	if today > calendarEnd {
		calendarEnd = today
	}
	calendar, err := s.holidays.CalendarFor(ctx, user, calendarStart, calendarEnd)
	if err != nil {
		return domain.HistoryResponse{}, err
	}
	credits, err := s.logs.FindApprovedCredits(ctx, user.ID, calendarStart, calendarEnd)
	if err != nil {
		return domain.HistoryResponse{}, err
	}
	days, err := s.buildDays(user, startDate, endDate, today, absenceStart, periodLogs, now, calendar, credits)
	if err != nil {
		return domain.HistoryResponse{}, err
	}
	totalWorked, totalBalance := 0, 0
	for _, day := range days {
		totalWorked += day.WorkedMinutes
		totalBalance += day.BalanceMinutes
	}
	hourBankMinutes := 0
	if hourBankStart != nil && *hourBankStart <= today {
		start, err := s.dateStartAfter(*hourBankStart, -1)
		if err != nil {
			return domain.HistoryResponse{}, err
		}
		end, err := s.dateStartAfter(today, 1)
		if err != nil {
			return domain.HistoryResponse{}, err
		}
		allLogs, err := s.logs.FindWorkLogsUntil(ctx, user.ID, &start, end)
		if err != nil {
			return domain.HistoryResponse{}, err
		}
		absenceStartDate := *hourBankStart
		if absenceStart != nil {
			absenceStartDate = *absenceStart
		}
		hourBankMinutes, err = s.workTime.HourBank(allLogs, user.DailyWorkloadMinutes, user.WorkDays, *hourBankStart, today, absenceStartDate, calendar, credits)
		if err != nil {
			return domain.HistoryResponse{}, err
		}
	}
	return domain.HistoryResponse{
		StartDate: startDate, EndDate: endDate, TotalWorkedMinutes: totalWorked, TotalBalanceMinutes: totalBalance,
		HourBankMinutes: hourBankMinutes, WorkedDayTotals: user.WorkedDayTotals,
		Days:       page(days, offset, limit),
		Pagination: domain.Pagination{Limit: limit, Offset: offset, Total: len(days)},
	}, nil
}

// OutsideScheduleDays lists, newest first, the dates with closed work that were not work days under
// the schedule version in effect on each date.
func (s *Service) OutsideScheduleDays(ctx context.Context, user domain.User, limit, offset int) (domain.OutsideScheduleWorkDaysResponse, error) {
	if err := validatePagination(limit, offset); err != nil {
		return domain.OutsideScheduleWorkDaysResponse{}, err
	}
	logs, err := s.logs.FindClosedWorkLogs(ctx, user.ID)
	if err != nil {
		return domain.OutsideScheduleWorkDaysResponse{}, err
	}
	versions, err := s.logs.FindWorkScheduleVersions(ctx, user.ID)
	if err != nil {
		return domain.OutsideScheduleWorkDaysResponse{}, err
	}
	minutesByDate := timeutil.ClosedMinutesByDate(logs, s.location)
	dates := []string{}
	for date := range minutesByDate {
		if !timeutil.IsWorkDay(date, workDaysAt(versions, date)) {
			dates = append(dates, date)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dates)))
	selected := page(dates, offset, limit)
	days := make([]domain.OutsideScheduleWorkDayResponse, 0, len(selected))
	for _, date := range selected {
		start, err := timeutil.LocalDateStart(date, s.location)
		if err != nil {
			return domain.OutsideScheduleWorkDaysResponse{}, err
		}
		end, err := s.dateStartAfter(date, 1)
		if err != nil {
			return domain.OutsideScheduleWorkDaysResponse{}, err
		}
		dayLogs := []domain.WorkLog{}
		for _, log := range logs {
			if log.EntryAt.Before(end) && log.ExitAt != nil && log.ExitAt.After(start) {
				dayLogs = append(dayLogs, log)
			}
		}
		days = append(days, domain.OutsideScheduleWorkDayResponse{
			Date: date, WorkedMinutes: minutesByDate[date], WorkLogs: domain.WorkLogResponses(dayLogs),
		})
	}
	return domain.OutsideScheduleWorkDaysResponse{
		Days: days, Pagination: domain.Pagination{Limit: limit, Offset: offset, Total: len(dates)},
	}, nil
}

func workDaysAt(versions []worklogs.WorkScheduleVersion, date string) []domain.WorkDay {
	result := []domain.WorkDay{}
	for _, version := range versions {
		if version.EffectiveFrom > date {
			break
		}
		result = version.WorkDays
	}
	return result
}

func (s *Service) buildDays(
	user domain.User, startDate, endDate, today string, resolvedStart *string, logs []domain.WorkLog, now time.Time,
	calendar holidaycal.Calendar, credits map[string]int,
) ([]domain.HistoryDayResponse, error) {
	byEntry := timeutil.GroupLogsByEntryDate(logs, s.location)
	workedByDate := timeutil.MinutesByDateIncludingOpen(logs, s.location, now)
	dates, err := timeutil.EachDate(startDate, endDate)
	if err != nil {
		return nil, err
	}
	result := []domain.HistoryDayResponse{}
	for _, date := range dates {
		activityLogs := byEntry[date]
		workedMinutes := workedByDate[date]
		if len(activityLogs) == 0 {
			// Logs that started earlier and spill into this date (midnight crossing, open session).
			activityLogs = []domain.WorkLog{}
			for _, log := range logs {
				end := now
				if log.ExitAt != nil {
					end = *log.ExitAt
				}
				if timeutil.LocalDateOf(log.EntryAt, s.location) <= date && timeutil.LocalDateOf(end, s.location) >= date {
					activityLogs = append(activityLogs, log)
				}
			}
		}
		hasActivity := len(activityLogs) > 0 || workedMinutes > 0
		holiday := calendar.DayOn(date)
		workload := timeutil.EffectiveWorkload(date, user.DailyWorkloadMinutes, user.WorkDays, calendar)
		withinTrackedPeriod := resolvedStart != nil && *resolvedStart != "" && date >= *resolvedStart
		pastAbsence := date < today && withinTrackedPeriod && workload > 0
		// A holiday still shows up, otherwise a day would silently vanish from the history.
		if !hasActivity && !pastAbsence && !(holiday != nil && withinTrackedPeriod) {
			continue
		}
		holidayEntry := domain.HolidayResponsePtr(holiday)
		credited := worklogs.CreditedMinutes(credits[date], workload, workedMinutes)
		if !hasActivity {
			result = append(result, domain.HistoryDayResponse{
				Date: date, WorkedMinutes: 0, PausedMinutes: 0, BalanceMinutes: credited - workload, CreditedMinutes: credited, IsComplete: true,
				WorkLogs: []domain.WorkLogResponse{}, Holiday: holidayEntry, WorkedOnHoliday: false,
			})
			continue
		}
		var firstEntryAt, lastExitAt *time.Time
		if len(activityLogs) > 0 {
			firstEntryAt = &activityLogs[0].EntryAt
		}
		for index := range activityLogs {
			if exit := activityLogs[index].ExitAt; exit != nil && (lastExitAt == nil || exit.After(*lastExitAt)) {
				lastExitAt = exit
			}
		}
		isComplete := true
		if len(activityLogs) > 0 {
			isComplete = timeutil.IsDayComplete(activityLogs)
		}
		result = append(result, domain.HistoryDayResponse{
			Date: date, FirstEntryAt: domain.ISOPtr(firstEntryAt), LastExitAt: domain.ISOPtr(lastExitAt),
			WorkedMinutes: workedMinutes, PausedMinutes: timeutil.PausedMinutes(activityLogs),
			BalanceMinutes: workedMinutes + credited - workload, CreditedMinutes: credited, IsComplete: isComplete,
			WorkLogs: domain.WorkLogResponses(activityLogs), Holiday: holidayEntry,
			WorkedOnHoliday: holiday != nil && workedMinutes > 0,
		})
	}
	return result, nil
}

func (s *Service) dateStartAfter(date string, days int) (time.Time, error) {
	shifted, err := timeutil.AddDays(date, days)
	if err != nil {
		return time.Time{}, err
	}
	return timeutil.LocalDateStart(shifted, s.location)
}

func validatePeriod(start, end string) error {
	if !datePattern.MatchString(start) || !datePattern.MatchString(end) {
		return apperr.Validation(MessagePeriodFormat)
	}
	if start > end {
		return apperr.Validation(MessagePeriodReversed)
	}
	return nil
}

func validatePagination(limit, offset int) error {
	if limit < 1 || limit > MaxLimit {
		return apperr.Validation(MessageLimitRange)
	}
	if offset < 0 {
		return apperr.Validation(MessageOffsetRange)
	}
	return nil
}

// page is Array.prototype.slice(offset, offset + limit): out-of-range bounds clamp; never nil.
func page[T any](items []T, offset, limit int) []T {
	if offset >= len(items) {
		return []T{}
	}
	end := len(items)
	if limit < end-offset {
		end = offset + limit
	}
	return append([]T{}, items[offset:end]...)
}
