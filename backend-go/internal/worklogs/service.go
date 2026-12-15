package worklogs

import (
	"context"
	"fmt"
	"time"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidaycal"
	"controle-horas/backend-go/internal/ids"
	"controle-horas/backend-go/internal/timeutil"
)

// Action is a clock-in/clock-out action, as in POST /api/work-logs/{action}.
type Action string

const (
	ActionEntry  Action = "entry"
	ActionPause  Action = "pause"
	ActionLunch  Action = "lunch"
	ActionResume Action = "resume"
	ActionExit   Action = "exit"
)

// Actions lists every action in the order the TS routes are registered.
var Actions = []Action{ActionEntry, ActionPause, ActionLunch, ActionResume, ActionExit}

// Messages identical to work-log-service.ts.
const (
	MessageLunchDisabled       = "Lunch registration is disabled for this user."
	MessageNoOpenEntryPause    = "There is no open entry to pause."
	MessageNoOpenEntryLunch    = "There is no open entry to register lunch."
	MessageNoOpenEntryExit     = "There is no open entry to register an exit."
	MessageWorkLogNotFound     = "Work log not found"
	MessageInvalidInstants     = "Entry and exit must be valid ISO-8601 instants"
	MessageExitNotAfterEntry   = "Exit time must be after entry time"
	MessageEntryAlreadyOpen    = "An entry is already open. Pause or register the exit first."
	MessageOverlappingWorkLog  = "Overlapping work log already exists for this period"
	MessageOpenLogCannotEdit   = "An open work log cannot be edited administratively"
	MessageOpenLogCannotDelete = "An open work log cannot be deleted administratively"
	// Not in TS before the clock-in race fix: out-of-order instants are refused instead of
	// overlapping a closed log (entry) or violating chk_work_logs_exit_after_entry (exit).
	MessageEntryBeforePreviousExit = "The entry cannot be earlier than the previous exit."
	MessageExitBeforeOpenEntry     = "The exit cannot be earlier than the open entry."
)

// Store is what Service needs from the repository (*Repository implements it).
type Store interface {
	OpenWorkLog(ctx context.Context, userID string, entryAt time.Time) error
	CloseOpenWorkLog(ctx context.Context, userID string, exitAt time.Time, reason domain.CloseReason) (bool, error)
	CreateClosedWorkLog(ctx context.Context, userID string, entryAt, exitAt time.Time) (domain.WorkLog, error)
	UpdateClosedWorkLog(ctx context.Context, userID, id string, entryAt, exitAt time.Time) (*domain.WorkLog, error)
	DeleteClosedWorkLog(ctx context.Context, userID, id string) (bool, error)
	FindWorkLogsOverlappingRange(ctx context.Context, userID string, start, end time.Time) ([]domain.WorkLog, error)
	FindWorkLogsUntil(ctx context.Context, userID string, start *time.Time, end time.Time) ([]domain.WorkLog, error)
	FindFirstWorkLog(ctx context.Context, userID string) (*domain.WorkLog, error)
	FindApprovedCredits(ctx context.Context, userID, fromDate, untilDate string) (map[string]int, error)
	ReplaceHourBankMinutes(ctx context.Context, userID string, hourBankMinutes int) (domain.HourBankRecalculationResponse, error)
	RecalculateWorkedDayTotals(ctx context.Context, userID string) (domain.WorkedDayTotals, error)
}

var _ Store = (*Repository)(nil)

// Service ports WorkLogService (work-log-service.ts): clock-in/clock-out, dashboard, administrative
// adjustments and recalculations. Every calculation is done here, never in the clients.
type Service struct {
	logs     Store
	workTime *WorkTime
	clock    clock.Clock
	location *time.Location
	holidays holidaycal.Source
}

// NewService wires the service. Pass holidaycal.NoHolidays when no holiday source exists.
func NewService(logs Store, workTime *WorkTime, clk clock.Clock, holidays holidaycal.Source) *Service {
	if holidays == nil {
		holidays = holidaycal.NoHolidays
	}
	return &Service{logs: logs, workTime: workTime, clock: clk, location: workTime.Location(), holidays: holidays}
}

// now is the clock truncated to milliseconds: the TS API only ever had JS Dates, so every stored
// and compared instant has millisecond precision.
func (s *Service) now() time.Time { return domain.TruncateMillis(s.clock.Now()) }

// Register records an action at the current instant and returns the updated dashboard.
//
// entry and resume open a log (the unique partial index guarantees one open log per user; the
// violation becomes 409). pause, lunch and exit close the open log under an advisory lock and
// recalculate the worked-day totals in the same transaction.
func (s *Service) Register(ctx context.Context, user domain.User, action Action) (domain.DashboardResponse, error) {
	now := s.now()
	switch action {
	case ActionEntry, ActionResume:
		if err := s.logs.OpenWorkLog(ctx, user.ID, now); err != nil {
			return domain.DashboardResponse{}, err
		}
	case ActionPause, ActionLunch, ActionExit:
		if action == ActionLunch && !user.LunchEnabled {
			return domain.DashboardResponse{}, apperr.Validation(MessageLunchDisabled)
		}
		reason, message := closeReasonOf(action)
		closed, err := s.logs.CloseOpenWorkLog(ctx, user.ID, now, reason)
		if err != nil {
			return domain.DashboardResponse{}, err
		}
		if !closed {
			return domain.DashboardResponse{}, apperr.Conflict(message)
		}
	default:
		return domain.DashboardResponse{}, fmt.Errorf("unknown work log action %q", action)
	}
	return s.dashboardAt(ctx, user, now)
}

func closeReasonOf(action Action) (domain.CloseReason, string) {
	switch action {
	case ActionPause:
		return domain.ClosePause, MessageNoOpenEntryPause
	case ActionLunch:
		return domain.CloseLunch, MessageNoOpenEntryLunch
	default:
		return domain.CloseExit, MessageNoOpenEntryExit
	}
}

// CreateAdministrative inserts a closed EXIT log for user (forgotten day).
func (s *Service) CreateAdministrative(ctx context.Context, user domain.User, entryAt, exitAt time.Time) (domain.WorkLogResponse, error) {
	entryAt, exitAt, err := validateAdministrativeTimes(entryAt, exitAt)
	if err != nil {
		return domain.WorkLogResponse{}, err
	}
	log, err := s.logs.CreateClosedWorkLog(ctx, user.ID, entryAt, exitAt)
	if err != nil {
		return domain.WorkLogResponse{}, err
	}
	return domain.WorkLogToResponse(log), nil
}

// UpdateAdministrative rewrites a closed log of user; 404 when it does not exist for that user.
func (s *Service) UpdateAdministrative(ctx context.Context, user domain.User, workLogID string, entryAt, exitAt time.Time) (domain.WorkLogResponse, error) {
	entryAt, exitAt, err := validateAdministrativeTimes(entryAt, exitAt)
	if err != nil {
		return domain.WorkLogResponse{}, err
	}
	// The TS route validates the id as a UUID before reaching the service; a malformed id can only
	// be a missing record, and must never reach a UUID column (that would be a 500).
	if !ids.Valid(workLogID) {
		return domain.WorkLogResponse{}, apperr.NotFound(MessageWorkLogNotFound)
	}
	log, err := s.logs.UpdateClosedWorkLog(ctx, user.ID, workLogID, entryAt, exitAt)
	if err != nil {
		return domain.WorkLogResponse{}, err
	}
	if log == nil {
		return domain.WorkLogResponse{}, apperr.NotFound(MessageWorkLogNotFound)
	}
	return domain.WorkLogToResponse(*log), nil
}

// DeleteAdministrative removes a closed log of user; 404 when it does not exist for that user.
func (s *Service) DeleteAdministrative(ctx context.Context, user domain.User, workLogID string) error {
	if !ids.Valid(workLogID) {
		return apperr.NotFound(MessageWorkLogNotFound)
	}
	deleted, err := s.logs.DeleteClosedWorkLog(ctx, user.ID, workLogID)
	if err != nil {
		return err
	}
	if !deleted {
		return apperr.NotFound(MessageWorkLogNotFound)
	}
	return nil
}

// Dashboard is today's view (local date in America/Sao_Paulo) at the current instant.
func (s *Service) Dashboard(ctx context.Context, user domain.User) (domain.DashboardResponse, error) {
	return s.dashboardAt(ctx, user, s.now())
}

func (s *Service) dashboardAt(ctx context.Context, user domain.User, now time.Time) (domain.DashboardResponse, error) {
	date := timeutil.LocalDateOf(now, s.location)
	start, err := timeutil.LocalDateStart(date, s.location)
	if err != nil {
		return domain.DashboardResponse{}, err
	}
	end, err := s.nextDayStart(date)
	if err != nil {
		return domain.DashboardResponse{}, err
	}
	logs, err := s.logs.FindWorkLogsOverlappingRange(ctx, user.ID, start, end)
	if err != nil {
		return domain.DashboardResponse{}, err
	}
	scheduleConfigured := isScheduleConfigured(user)
	workedMinutesToday := s.workTime.WorkedMinutesOnDateIncludingOpen(logs, date, now)
	calendar, err := s.holidays.CalendarFor(ctx, user, date, date)
	if err != nil {
		return domain.DashboardResponse{}, err
	}
	holiday := calendar.DayOn(date)
	balanceMinutesToday, hourBankMinutes, creditedMinutesToday := 0, 0, 0
	var expectedExitAt *time.Time
	if scheduleConfigured {
		workload := timeutil.EffectiveWorkload(date, user.DailyWorkloadMinutes, user.WorkDays, calendar)
		credits, err := s.logs.FindApprovedCredits(ctx, user.ID, date, date)
		if err != nil {
			return domain.DashboardResponse{}, err
		}
		creditedMinutesToday = CreditedMinutes(credits[date], workload, workedMinutesToday)
		balanceMinutesToday = workedMinutesToday + creditedMinutesToday - workload
		expectedExitAt = s.workTime.ExpectedExit(logs, date, user.DailyWorkloadMinutes, user.WorkDays,
			user.LunchEnabled, user.LunchDurationMinutes, calendar)
		if hourBankMinutes, err = s.calculateHourBank(ctx, user, date, end); err != nil {
			return domain.DashboardResponse{}, err
		}
	}
	workDays := user.WorkDays
	if workDays == nil {
		workDays = []domain.WorkDay{}
	}
	return domain.DashboardResponse{
		Date: date, WorkStartDate: user.WorkStartDate, DailyWorkloadMinutes: user.DailyWorkloadMinutes,
		StandardEntryTime: user.StandardEntryTime, StandardExitTime: user.StandardExitTime,
		LunchEnabled: user.LunchEnabled, LunchDurationMinutes: user.LunchDurationMinutes, WorkDays: workDays,
		NextAction: s.workTime.NextAction(logs), ExpectedExitAt: domain.ISOPtr(expectedExitAt),
		WorkedMinutesToday: workedMinutesToday, PausedMinutesToday: timeutil.PausedMinutes(logs),
		BalanceMinutesToday: balanceMinutesToday, CreditedMinutesToday: creditedMinutesToday, HourBankMinutes: hourBankMinutes,
		WorkLogs: domain.WorkLogResponses(logs), ScheduleConfigured: scheduleConfigured,
		Holiday: domain.HolidayResponsePtr(holiday), WorkedOnHoliday: holiday != nil && workedMinutesToday > 0,
	}, nil
}

// RecalculateHourBank recomputes the accumulated balance up to today and stores it.
func (s *Service) RecalculateHourBank(ctx context.Context, user domain.User) (domain.HourBankRecalculationResponse, error) {
	date := timeutil.LocalDateOf(s.now(), s.location)
	end, err := s.nextDayStart(date)
	if err != nil {
		return domain.HourBankRecalculationResponse{}, err
	}
	hourBankMinutes, err := s.calculateHourBank(ctx, user, date, end)
	if err != nil {
		return domain.HourBankRecalculationResponse{}, err
	}
	return s.logs.ReplaceHourBankMinutes(ctx, user.ID, hourBankMinutes)
}

// RecalculateWorkedDays recomputes the persisted worked-day totals.
func (s *Service) RecalculateWorkedDays(ctx context.Context, user domain.User) (domain.WorkedDayTotals, error) {
	return s.logs.RecalculateWorkedDayTotals(ctx, user.ID)
}

// calculateHourBank ports the private calculateHourBank: the balance from the hour-bank start date
// until untilDate (inclusive), reading every log that starts before end.
func (s *Service) calculateHourBank(ctx context.Context, user domain.User, untilDate string, end time.Time) (int, error) {
	first, err := s.logs.FindFirstWorkLog(ctx, user.ID)
	if err != nil {
		return 0, err
	}
	absenceStart := s.workTime.ResolvedStartDate(user.WorkStartDate, first)
	hourBankStart := s.workTime.HourBankStartDate(user.WorkStartDate, first)
	if hourBankStart == nil {
		return 0, nil
	}
	rangeStart, err := s.dayBeforeStart(*hourBankStart)
	if err != nil {
		return 0, err
	}
	allLogs, err := s.logs.FindWorkLogsUntil(ctx, user.ID, &rangeStart, end)
	if err != nil {
		return 0, err
	}
	// One load for the whole period the hour bank spans, never one per day.
	calendar, err := s.holidays.CalendarFor(ctx, user, *hourBankStart, untilDate)
	if err != nil {
		return 0, err
	}
	absenceStartDate := *hourBankStart
	if absenceStart != nil {
		absenceStartDate = *absenceStart
	}
	credits, err := s.logs.FindApprovedCredits(ctx, user.ID, *hourBankStart, untilDate)
	if err != nil {
		return 0, err
	}
	return s.workTime.HourBank(allLogs, user.DailyWorkloadMinutes, user.WorkDays, *hourBankStart, untilDate, absenceStartDate, calendar, credits)
}

func (s *Service) dayBeforeStart(date string) (time.Time, error) {
	previous, err := timeutil.AddDays(date, -1)
	if err != nil {
		return time.Time{}, err
	}
	return timeutil.LocalDateStart(previous, s.location)
}

func (s *Service) nextDayStart(date string) (time.Time, error) {
	next, err := timeutil.AddDays(date, 1)
	if err != nil {
		return time.Time{}, err
	}
	return timeutil.LocalDateStart(next, s.location)
}

func isScheduleConfigured(user domain.User) bool {
	return user.StandardEntryTime != nil && *user.StandardEntryTime != "" &&
		user.StandardExitTime != nil && *user.StandardExitTime != "" && len(user.WorkDays) > 0
}

func validateAdministrativeTimes(entryAt, exitAt time.Time) (time.Time, time.Time, error) {
	if entryAt.IsZero() || exitAt.IsZero() {
		return entryAt, exitAt, apperr.Validation(MessageInvalidInstants)
	}
	entryAt, exitAt = domain.TruncateMillis(entryAt), domain.TruncateMillis(exitAt)
	if !entryAt.Before(exitAt) {
		return entryAt, exitAt, apperr.Validation(MessageExitNotAfterEntry)
	}
	return entryAt, exitAt, nil
}
