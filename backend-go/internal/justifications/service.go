package justifications

import (
	"context"
	"time"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidaycal"
	"controle-horas/backend-go/internal/ids"
	"controle-horas/backend-go/internal/timeutil"
	"controle-horas/backend-go/internal/worklogs"
)

const (
	MessageAlreadyActive   = "There is already an active justification for this date"
	MessageFutureDate      = "A justification cannot be created for a future date"
	MessageNoDeficit       = "There is no deficit to justify on this date"
	MessageAboveDeficit    = "The minutes cannot exceed the deficit of the day"
	MessageNotFound        = "Justification not found"
	MessageNotPending      = "The justification was already decided"
	MessageCannotDecide    = "You cannot decide this justification"
	MessageOnlyManagers    = "Only administrators and managers can decide justifications"
	MessageDeficitOfTheDay = "The approved minutes cannot exceed the deficit of the day"
)

// Store is what Service needs from Repository.
type Store interface {
	Create(ctx context.Context, item Justification) error
	ByID(ctx context.Context, id string) (*Justification, error)
	ListByUser(ctx context.Context, userID string) ([]Justification, error)
	ListPendingFor(ctx context.Context, actor domain.User) ([]Justification, error)
	Decide(ctx context.Context, id string, status Status, approved *int, decidedBy string, at time.Time, note *string) (bool, error)
}

// Users is the visibility rule shared with the rest of the API (users.Service implements it).
type Users interface {
	ByID(ctx context.Context, id string) (domain.User, error)
	CanAccess(ctx context.Context, actor, target domain.User) (bool, error)
}

// Logs gives the worked minutes of a date (worklogs.Repository implements it).
type Logs interface {
	FindWorkLogsOverlappingRange(ctx context.Context, userID string, start, end time.Time) ([]domain.WorkLog, error)
}

var (
	_ Store = (*Repository)(nil)
	_ Logs  = (*worklogs.Repository)(nil)
)

// Service holds the justification rules; the credit itself is computed by worklogs.
type Service struct {
	store    Store
	users    Users
	logs     Logs
	workTime *worklogs.WorkTime
	holidays holidaycal.Source
	clock    clock.Clock
	location *time.Location
}

func NewService(store Store, users Users, logs Logs, workTime *worklogs.WorkTime, holidays holidaycal.Source, clk clock.Clock) *Service {
	if holidays == nil {
		holidays = holidaycal.NoHolidays
	}
	return &Service{store: store, users: users, logs: logs, workTime: workTime, holidays: holidays, clock: clk, location: workTime.Location()}
}

// Create opens a justification for user. A root ADMIN has nobody above to decide, so it is approved
// at once for the requested minutes and recorded as decided by themselves.
func (s *Service) Create(ctx context.Context, user domain.User, input CreateInput) (Response, error) {
	now := domain.TruncateMillis(s.clock.Now())
	if input.Date > timeutil.LocalDateOf(now, s.location) {
		return Response{}, apperr.Validation(MessageFutureDate)
	}
	deficit, err := s.deficit(ctx, user, input.Date, now)
	if err != nil {
		return Response{}, err
	}
	if deficit <= 0 {
		return Response{}, apperr.Validation(MessageNoDeficit)
	}
	if input.RequestedMinutes > deficit {
		return Response{}, apperr.Validation(MessageAboveDeficit)
	}
	item := Justification{
		ID: ids.New(), UserID: user.ID, UserName: user.Name, Date: input.Date, Text: input.Text,
		RequestedMinutes: input.RequestedMinutes, Status: StatusPending, CreatedAt: now,
	}
	if isRootAdmin(user) {
		approved := input.RequestedMinutes
		item.Status, item.ApprovedMinutes, item.DecidedByID, item.DecidedAt = StatusApproved, &approved, &user.ID, &now
	}
	if err := s.store.Create(ctx, item); err != nil {
		return Response{}, err
	}
	return ToResponse(item), nil
}

// ListOwn returns the justifications of user, newest first.
func (s *Service) ListOwn(ctx context.Context, user domain.User) ([]Response, error) {
	items, err := s.store.ListByUser(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	return ToResponses(items), nil
}

// ListPending is the queue of actor: the PENDING justifications of the users actor can decide for.
func (s *Service) ListPending(ctx context.Context, actor domain.User) ([]Response, error) {
	if !isManagingRole(actor.Role) {
		return nil, apperr.ForbiddenWithMessage(MessageOnlyManagers)
	}
	items, err := s.store.ListPendingFor(ctx, actor)
	if err != nil {
		return nil, err
	}
	return ToResponses(items), nil
}

// Approve credits approvedMinutes (1 up to the deficit of the day), which may differ from the request.
func (s *Service) Approve(ctx context.Context, actor domain.User, id string, approvedMinutes int) (Response, error) {
	item, target, err := s.loadDecidable(ctx, actor, id)
	if err != nil {
		return Response{}, err
	}
	now := domain.TruncateMillis(s.clock.Now())
	deficit, err := s.deficit(ctx, target, item.Date, now)
	if err != nil {
		return Response{}, err
	}
	if approvedMinutes > deficit {
		return Response{}, apperr.Validation(MessageDeficitOfTheDay)
	}
	return s.decide(ctx, *item, StatusApproved, &approvedMinutes, actor.ID, now, nil)
}

// Reject keeps the justification for the history; the employee may submit a new one.
func (s *Service) Reject(ctx context.Context, actor domain.User, id, note string) (Response, error) {
	item, _, err := s.loadDecidable(ctx, actor, id)
	if err != nil {
		return Response{}, err
	}
	var storedNote *string
	if note != "" {
		storedNote = &note
	}
	return s.decide(ctx, *item, StatusRejected, nil, actor.ID, domain.TruncateMillis(s.clock.Now()), storedNote)
}

func (s *Service) decide(ctx context.Context, item Justification, status Status, approved *int, by string, at time.Time, note *string) (Response, error) {
	decided, err := s.store.Decide(ctx, item.ID, status, approved, by, at, note)
	if err != nil {
		return Response{}, err
	}
	if !decided {
		return Response{}, apperr.Conflict(MessageNotPending)
	}
	item.Status, item.ApprovedMinutes, item.DecidedByID, item.DecidedAt, item.DecisionNote = status, approved, &by, &at, note
	return ToResponse(item), nil
}

// loadDecidable finds a PENDING justification and checks that actor may decide it: only an ADMIN or
// MANAGER who already sees the owner, and never the owner.
func (s *Service) loadDecidable(ctx context.Context, actor domain.User, id string) (*Justification, domain.User, error) {
	if !isManagingRole(actor.Role) {
		return nil, domain.User{}, apperr.ForbiddenWithMessage(MessageOnlyManagers)
	}
	item, err := s.store.ByID(ctx, id)
	if err != nil {
		return nil, domain.User{}, err
	}
	if item == nil {
		return nil, domain.User{}, apperr.NotFound(MessageNotFound)
	}
	if item.UserID == actor.ID {
		return nil, domain.User{}, apperr.ForbiddenWithMessage(MessageCannotDecide)
	}
	target, err := s.users.ByID(ctx, item.UserID)
	if err != nil {
		return nil, domain.User{}, err
	}
	allowed, err := s.users.CanAccess(ctx, actor, target)
	if err != nil {
		return nil, domain.User{}, err
	}
	if !allowed {
		return nil, domain.User{}, apperr.ForbiddenWithMessage(MessageCannotDecide)
	}
	if item.Status != StatusPending {
		return nil, domain.User{}, apperr.Conflict(MessageNotPending)
	}
	return item, target, nil
}

// deficit is the effective workload of date minus the minutes worked on it (0 when none is due).
func (s *Service) deficit(ctx context.Context, user domain.User, date string, now time.Time) (int, error) {
	start, err := timeutil.LocalDateStart(date, s.location)
	if err != nil {
		return 0, apperr.Validation("date must be a valid civil date")
	}
	nextDate, err := timeutil.AddDays(date, 1)
	if err != nil {
		return 0, err
	}
	end, err := timeutil.LocalDateStart(nextDate, s.location)
	if err != nil {
		return 0, err
	}
	logs, err := s.logs.FindWorkLogsOverlappingRange(ctx, user.ID, start, end)
	if err != nil {
		return 0, err
	}
	calendar, err := s.holidays.CalendarFor(ctx, user, date, date)
	if err != nil {
		return 0, err
	}
	workload := timeutil.EffectiveWorkload(date, user.DailyWorkloadMinutes, user.WorkDays, calendar)
	worked := s.workTime.WorkedMinutesOnDateIncludingOpen(logs, date, now)
	return max(0, workload-worked), nil
}

func isRootAdmin(user domain.User) bool {
	return user.Role == domain.RoleAdmin && user.CreatedByID == nil
}

func isManagingRole(role domain.UserRole) bool {
	return role == domain.RoleAdmin || role == domain.RoleManager
}
