package vacations

import (
	"context"
	"time"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidaycal"
	"controle-horas/backend-go/internal/ids"
	"controle-horas/backend-go/internal/timeutil"
)

const (
	// maxPeriodDays bounds the calendar expansion of one request.
	maxPeriodDays = 366
	// calendarLabel is the name every vacation day carries in the calendar and history.
	calendarLabel = "Férias"

	MessageOverlap        = "There is already an active vacation overlapping this period"
	MessageStartInPast    = "A vacation cannot start in the past"
	MessageInvertedPeriod = "The end date cannot be before the start date"
	MessagePeriodTooLong  = "A vacation cannot exceed 366 days"
	MessageNotFound       = "Vacation not found"
	MessageNotPending     = "The vacation was already decided"
	MessageCannotDecide   = "You cannot decide this vacation"
	MessageOnlyManagers   = "Only administrators and managers can decide vacations"
	MessageNotOwner       = "Only the requester can cancel this vacation"
	MessageNotCancellable = "The vacation is not active anymore"
	MessageAlreadyStarted = "A vacation that already started cannot be cancelled"
)

// Store is what Service needs from Repository.
type Store interface {
	Create(ctx context.Context, item Vacation) error
	ByID(ctx context.Context, id string) (*Vacation, error)
	ListByUser(ctx context.Context, userID string) ([]Vacation, error)
	ListPendingFor(ctx context.Context, actor domain.User) ([]Vacation, error)
	Decide(ctx context.Context, id string, status Status, decidedBy string, at time.Time, note *string) (bool, error)
	Cancel(ctx context.Context, id, today string) (bool, error)
	ApprovedOverlapping(ctx context.Context, userID, startDate, endDate string) ([]Vacation, error)
}

// Users is the visibility rule shared with the rest of the API (users.Service implements it).
type Users interface {
	ByID(ctx context.Context, id string) (domain.User, error)
	CanAccess(ctx context.Context, actor, target domain.User) (bool, error)
}

var (
	_ Store             = (*Repository)(nil)
	_ holidaycal.Source = (*Service)(nil)
)

// Service holds the vacation rules; the zero workload itself comes from the calendar it provides.
type Service struct {
	store    Store
	users    Users
	clock    clock.Clock
	location *time.Location
}

func NewService(store Store, users Users, clk clock.Clock, location *time.Location) *Service {
	return &Service{store: store, users: users, clock: clk, location: location}
}

// Create opens a vacation request. Any ADMIN is approved at once and recorded as decided by themselves.
func (s *Service) Create(ctx context.Context, user domain.User, input CreateInput) (Response, error) {
	now := domain.TruncateMillis(s.clock.Now())
	if input.StartDate < timeutil.LocalDateOf(now, s.location) {
		return Response{}, apperr.Validation(MessageStartInPast)
	}
	if input.EndDate < input.StartDate {
		return Response{}, apperr.Validation(MessageInvertedPeriod)
	}
	last, err := timeutil.AddDays(input.StartDate, maxPeriodDays-1)
	if err != nil {
		return Response{}, err
	}
	if input.EndDate > last {
		return Response{}, apperr.Validation(MessagePeriodTooLong)
	}
	item := Vacation{
		ID: ids.New(), UserID: user.ID, UserName: user.Name, StartDate: input.StartDate, EndDate: input.EndDate,
		Status: StatusPending, CreatedAt: now,
	}
	if input.Note != "" {
		item.Note = &input.Note
	}
	if user.Role == domain.RoleAdmin {
		item.Status, item.DecidedByID, item.DecidedAt = StatusApproved, &user.ID, &now
	}
	if err := s.store.Create(ctx, item); err != nil {
		return Response{}, err
	}
	return ToResponse(item), nil
}

// ListOwn returns the vacations of user, newest first.
func (s *Service) ListOwn(ctx context.Context, user domain.User) ([]Response, error) {
	items, err := s.store.ListByUser(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	return ToResponses(items), nil
}

// ListPending is the queue of actor: the PENDING vacations of the users actor can decide for.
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

// Approve makes every day of the period a day off of the requester.
func (s *Service) Approve(ctx context.Context, actor domain.User, id string) (Response, error) {
	item, err := s.loadDecidable(ctx, actor, id)
	if err != nil {
		return Response{}, err
	}
	return s.decide(ctx, *item, StatusApproved, actor.ID, nil)
}

// Reject keeps the vacation for the history without any effect on the workload.
func (s *Service) Reject(ctx context.Context, actor domain.User, id, note string) (Response, error) {
	item, err := s.loadDecidable(ctx, actor, id)
	if err != nil {
		return Response{}, err
	}
	var storedNote *string
	if note != "" {
		storedNote = &note
	}
	return s.decide(ctx, *item, StatusRejected, actor.ID, storedNote)
}

// Cancel lets the requester drop an active vacation that has not started. A started period is
// refused because it would rewrite the balance of days already worked.
func (s *Service) Cancel(ctx context.Context, user domain.User, id string) (Response, error) {
	item, err := s.store.ByID(ctx, id)
	if err != nil {
		return Response{}, err
	}
	if item == nil {
		return Response{}, apperr.NotFound(MessageNotFound)
	}
	if item.UserID != user.ID {
		return Response{}, apperr.ForbiddenWithMessage(MessageNotOwner)
	}
	if item.Status != StatusPending && item.Status != StatusApproved {
		return Response{}, apperr.Conflict(MessageNotCancellable)
	}
	today := timeutil.LocalDateOf(s.clock.Now(), s.location)
	if item.StartDate <= today {
		return Response{}, apperr.Validation(MessageAlreadyStarted)
	}
	cancelled, err := s.store.Cancel(ctx, id, today)
	if err != nil {
		return Response{}, err
	}
	if !cancelled {
		return Response{}, apperr.Conflict(MessageNotCancellable)
	}
	item.Status = StatusCancelled
	return ToResponse(*item), nil
}

// CalendarFor is the vacation half of the user's calendar (holidaycal.Source): one day off per date
// of every approved vacation inside [startDate, endDate]. An inverted range yields no days, as the
// holiday source does.
func (s *Service) CalendarFor(ctx context.Context, user domain.User, startDate, endDate string) (holidaycal.Calendar, error) {
	if startDate > endDate {
		return holidaycal.Empty, nil
	}
	items, err := s.store.ApprovedOverlapping(ctx, user.ID, startDate, endDate)
	if err != nil {
		return nil, err
	}
	days := []domain.HolidayCalendarDay{}
	for _, item := range items {
		first, last := max(item.StartDate, startDate), min(item.EndDate, endDate)
		for date := first; date <= last; {
			days = append(days, domain.HolidayCalendarDay{
				Date: date, DayOff: true, Kind: domain.KindVacation,
				Holiday: domain.Holiday{ID: item.ID, Date: date, Name: calendarLabel, Scope: domain.ScopeCompany, Source: domain.SourceVacation},
			})
			next, err := timeutil.AddDays(date, 1)
			if err != nil {
				return nil, err
			}
			date = next
		}
	}
	return holidaycal.FromDays(days), nil
}

func (s *Service) decide(ctx context.Context, item Vacation, status Status, by string, note *string) (Response, error) {
	at := domain.TruncateMillis(s.clock.Now())
	decided, err := s.store.Decide(ctx, item.ID, status, by, at, note)
	if err != nil {
		return Response{}, err
	}
	if !decided {
		return Response{}, apperr.Conflict(MessageNotPending)
	}
	item.Status, item.DecidedByID, item.DecidedAt, item.DecisionNote = status, &by, &at, note
	return ToResponse(item), nil
}

// loadDecidable finds a PENDING vacation and checks that actor may decide it: only an ADMIN or
// MANAGER who already sees the owner, and never the owner.
func (s *Service) loadDecidable(ctx context.Context, actor domain.User, id string) (*Vacation, error) {
	if !isManagingRole(actor.Role) {
		return nil, apperr.ForbiddenWithMessage(MessageOnlyManagers)
	}
	item, err := s.store.ByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, apperr.NotFound(MessageNotFound)
	}
	if item.UserID == actor.ID {
		return nil, apperr.ForbiddenWithMessage(MessageCannotDecide)
	}
	target, err := s.users.ByID(ctx, item.UserID)
	if err != nil {
		return nil, err
	}
	allowed, err := s.users.CanAccess(ctx, actor, target)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, apperr.ForbiddenWithMessage(MessageCannotDecide)
	}
	if item.Status != StatusPending {
		return nil, apperr.Conflict(MessageNotPending)
	}
	return item, nil
}

func isManagingRole(role domain.UserRole) bool {
	return role == domain.RoleAdmin || role == domain.RoleManager
}
