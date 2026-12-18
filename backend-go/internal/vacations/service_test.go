package vacations_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/timeutil"
	"controle-horas/backend-go/internal/vacations"
)

// 2026-07-14 is a Tuesday; the clock is 12:00 in São Paulo.
var now = testutil.MustTime("2026-07-14T15:00:00Z")

type fakeStore struct {
	items       map[string]vacations.Vacation
	createErr   error
	decideFalse bool
}

func newStore() *fakeStore { return &fakeStore{items: map[string]vacations.Vacation{}} }

func (f *fakeStore) Create(_ context.Context, item vacations.Vacation) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.items[item.ID] = item
	return nil
}

func (f *fakeStore) ByID(_ context.Context, id string) (*vacations.Vacation, error) {
	item, ok := f.items[id]
	if !ok {
		return nil, nil
	}
	return &item, nil
}

func (f *fakeStore) ListByUser(context.Context, string) ([]vacations.Vacation, error) {
	return []vacations.Vacation{}, nil
}

func (f *fakeStore) ListPendingFor(context.Context, domain.User) ([]vacations.Vacation, error) {
	return []vacations.Vacation{}, nil
}

func (f *fakeStore) Decide(_ context.Context, id string, status vacations.Status, by string, at time.Time, note *string) (bool, error) {
	if f.decideFalse {
		return false, nil
	}
	item := f.items[id]
	item.Status, item.DecidedByID, item.DecidedAt, item.DecisionNote = status, &by, &at, note
	f.items[id] = item
	return true, nil
}

func (f *fakeStore) Cancel(_ context.Context, id, today string) (bool, error) {
	item := f.items[id]
	if item.StartDate <= today {
		return false, nil
	}
	item.Status = vacations.StatusCancelled
	f.items[id] = item
	return true, nil
}

// ApprovedOverlapping mirrors the SQL: approved items of the user that touch the window.
func (f *fakeStore) ApprovedOverlapping(_ context.Context, userID, start, end string) ([]vacations.Vacation, error) {
	result := []vacations.Vacation{}
	for _, item := range f.items {
		if item.UserID == userID && item.Status == vacations.StatusApproved && item.StartDate <= end && item.EndDate >= start {
			result = append(result, item)
		}
	}
	return result, nil
}

type fakeUsers struct {
	users   map[string]domain.User
	allowed map[[2]string]bool
}

func (f *fakeUsers) ByID(_ context.Context, id string) (domain.User, error) { return f.users[id], nil }

func (f *fakeUsers) CanAccess(_ context.Context, actor, target domain.User) (bool, error) {
	return f.allowed[[2]string{actor.ID, target.ID}], nil
}

func person(id string, role domain.UserRole, createdBy *string) domain.User {
	return domain.User{
		ID: id, Name: id, Role: role, CreatedByID: createdBy, DailyWorkloadMinutes: 480,
		WorkDays: []domain.WorkDay{domain.Monday, domain.Tuesday, domain.Wednesday, domain.Thursday, domain.Friday},
	}
}

type fixture struct {
	service *vacations.Service
	store   *fakeStore
	root    domain.User
	child   domain.User // an ADMIN created by root
	manager domain.User
	member  domain.User
	other   domain.User
}

func newFixture() fixture {
	root := person("root", domain.RoleAdmin, nil)
	child := person("child-admin", domain.RoleAdmin, &root.ID)
	manager := person("manager", domain.RoleManager, &root.ID)
	member := person("member", domain.RoleUser, &root.ID)
	other := person("other", domain.RoleManager, &root.ID)
	users := &fakeUsers{
		users: map[string]domain.User{"root": root, "child-admin": child, "manager": manager, "member": member, "other": other},
		allowed: map[[2]string]bool{
			{"manager", "member"}: true, {"root", "member"}: true, {"root", "manager"}: true, {"root", "child-admin"}: true,
		},
	}
	store := newStore()
	return fixture{
		service: vacations.NewService(store, users, clock.Fixed(now), timeutil.SaoPaulo), store: store,
		root: root, child: child, manager: manager, member: member, other: other,
	}
}

func requireAppError(t *testing.T, err error, status int) {
	t.Helper()
	appError, ok := apperr.As(err)
	if !ok || appError.StatusCode != status {
		t.Fatalf("got %v, want status %d", err, status)
	}
}

func period(start, end string) vacations.CreateInput {
	return vacations.CreateInput{StartDate: start, EndDate: end, Note: "viagem"}
}

func TestCreate(t *testing.T) {
	ctx := context.Background()
	t.Run("stores a pending request", func(t *testing.T) {
		f := newFixture()
		response, err := f.service.Create(ctx, f.member, period("2026-07-15", "2026-07-24"))
		if err != nil || response.Status != vacations.StatusPending || response.DecidedByID != nil || response.Note == nil {
			t.Fatalf("got %+v %v", response, err)
		}
	})
	t.Run("accepts a period starting today", func(t *testing.T) {
		f := newFixture()
		if _, err := f.service.Create(ctx, f.member, period("2026-07-14", "2026-07-14")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("rejects a start in the past", func(t *testing.T) {
		_, err := newFixture().service.Create(ctx, newFixture().member, period("2026-07-13", "2026-07-20"))
		requireAppError(t, err, http.StatusBadRequest)
	})
	t.Run("rejects an inverted period", func(t *testing.T) {
		f := newFixture()
		_, err := f.service.Create(ctx, f.member, period("2026-07-20", "2026-07-15"))
		requireAppError(t, err, http.StatusBadRequest)
	})
	t.Run("rejects more than 366 days and accepts exactly 366", func(t *testing.T) {
		f := newFixture()
		_, err := f.service.Create(ctx, f.member, period("2026-07-15", "2027-07-17")) // 368 days
		requireAppError(t, err, http.StatusBadRequest)
		if _, err := f.service.Create(ctx, f.member, period("2026-07-15", "2027-07-15")); err != nil { // 366 days
			t.Fatalf("366 days must be allowed: %v", err)
		}
	})
	t.Run("conflicts with an overlapping active request", func(t *testing.T) {
		f := newFixture()
		f.store.createErr = apperr.Conflict(vacations.MessageOverlap)
		_, err := f.service.Create(ctx, f.member, period("2026-07-15", "2026-07-24"))
		requireAppError(t, err, http.StatusConflict)
	})
	t.Run("approves any admin at once, with or without creator", func(t *testing.T) {
		f := newFixture()
		for _, admin := range []domain.User{f.root, f.child} {
			response, err := f.service.Create(ctx, admin, period("2026-07-15", "2026-07-24"))
			if err != nil || response.Status != vacations.StatusApproved || response.DecidedByID == nil || *response.DecidedByID != admin.ID || response.DecidedAt == nil {
				t.Fatalf("%s: got %+v %v", admin.ID, response, err)
			}
			delete(f.store.items, response.ID)
		}
	})
	t.Run("does not auto-approve a manager", func(t *testing.T) {
		f := newFixture()
		response, err := f.service.Create(ctx, f.manager, period("2026-07-15", "2026-07-24"))
		if err != nil || response.Status != vacations.StatusPending {
			t.Fatalf("got %+v %v", response, err)
		}
	})
}

func pending(t *testing.T, f fixture, start, end string) string {
	t.Helper()
	response, err := f.service.Create(context.Background(), f.member, period(start, end))
	if err != nil {
		t.Fatal(err)
	}
	return response.ID
}

func TestDecide(t *testing.T) {
	ctx := context.Background()
	t.Run("a manager of the team approves", func(t *testing.T) {
		f := newFixture()
		response, err := f.service.Approve(ctx, f.manager, pending(t, f, "2026-07-15", "2026-07-24"))
		if err != nil || response.Status != vacations.StatusApproved || *response.DecidedByID != "manager" {
			t.Fatalf("got %+v %v", response, err)
		}
	})
	t.Run("an admin of the tree rejects with a note", func(t *testing.T) {
		f := newFixture()
		response, err := f.service.Reject(ctx, f.root, pending(t, f, "2026-07-15", "2026-07-24"), "equipe reduzida")
		if err != nil || response.Status != vacations.StatusRejected || response.DecisionNote == nil {
			t.Fatalf("got %+v %v", response, err)
		}
	})
	t.Run("outside the visibility is forbidden", func(t *testing.T) {
		f := newFixture()
		_, err := f.service.Approve(ctx, f.other, pending(t, f, "2026-07-15", "2026-07-24"))
		requireAppError(t, err, http.StatusForbidden)
	})
	t.Run("an employee and a manager cannot decide their own", func(t *testing.T) {
		f := newFixture()
		id := pending(t, f, "2026-07-15", "2026-07-24")
		_, err := f.service.Approve(ctx, f.member, id)
		requireAppError(t, err, http.StatusForbidden)
		managerRequest, _ := f.service.Create(ctx, f.manager, period("2026-08-15", "2026-08-24"))
		_, err = f.service.Approve(ctx, f.manager, managerRequest.ID)
		requireAppError(t, err, http.StatusForbidden)
	})
	t.Run("a decided or concurrently decided request is a conflict", func(t *testing.T) {
		f := newFixture()
		id := pending(t, f, "2026-07-15", "2026-07-24")
		if _, err := f.service.Approve(ctx, f.manager, id); err != nil {
			t.Fatal(err)
		}
		_, err := f.service.Approve(ctx, f.manager, id)
		requireAppError(t, err, http.StatusConflict)
		other := pending(t, f, "2026-09-01", "2026-09-05")
		f.store.decideFalse = true
		_, err = f.service.Reject(ctx, f.manager, other, "")
		requireAppError(t, err, http.StatusConflict)
	})
	t.Run("an unknown id is not found", func(t *testing.T) {
		_, err := newFixture().service.Approve(ctx, newFixture().root, "missing")
		requireAppError(t, err, http.StatusNotFound)
	})
}

func TestCancel(t *testing.T) {
	ctx := context.Background()
	t.Run("cancels an approved vacation that starts tomorrow", func(t *testing.T) {
		f := newFixture()
		id := pending(t, f, "2026-07-15", "2026-07-24")
		if _, err := f.service.Approve(ctx, f.manager, id); err != nil {
			t.Fatal(err)
		}
		response, err := f.service.Cancel(ctx, f.member, id)
		if err != nil || response.Status != vacations.StatusCancelled {
			t.Fatalf("got %+v %v", response, err)
		}
		if days := calendarDates(t, f, f.member, "2026-07-01", "2026-07-31"); len(days) != 0 {
			t.Fatalf("a cancelled vacation must leave the calendar: %v", days)
		}
	})
	t.Run("refuses a period that already started", func(t *testing.T) {
		f := newFixture()
		id := pending(t, f, "2026-07-14", "2026-07-24")
		_, err := f.service.Cancel(ctx, f.member, id)
		requireAppError(t, err, http.StatusBadRequest)
	})
	t.Run("refuses someone else's request", func(t *testing.T) {
		f := newFixture()
		_, err := f.service.Cancel(ctx, f.other, pending(t, f, "2026-07-15", "2026-07-24"))
		requireAppError(t, err, http.StatusForbidden)
	})
	t.Run("refuses an already cancelled request", func(t *testing.T) {
		f := newFixture()
		id := pending(t, f, "2026-07-15", "2026-07-24")
		if _, err := f.service.Cancel(ctx, f.member, id); err != nil {
			t.Fatal(err)
		}
		_, err := f.service.Cancel(ctx, f.member, id)
		requireAppError(t, err, http.StatusConflict)
	})
}

func TestListPending(t *testing.T) {
	_, err := newFixture().service.ListPending(context.Background(), newFixture().member)
	requireAppError(t, err, http.StatusForbidden)
}

func calendarDates(t *testing.T, f fixture, user domain.User, start, end string) []string {
	t.Helper()
	calendar, err := f.service.CalendarFor(context.Background(), user, start, end)
	if err != nil {
		t.Fatal(err)
	}
	result := []string{}
	for _, day := range calendar.Days() {
		result = append(result, day.Date)
	}
	return result
}

func TestCalendarFor(t *testing.T) {
	approved := func(f fixture, start, end string) {
		id := pending(t, f, start, end)
		if _, err := f.service.Approve(context.Background(), f.manager, id); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("only an approved vacation makes days off, labelled as a vacation", func(t *testing.T) {
		f := newFixture()
		pending(t, f, "2026-08-03", "2026-08-07") // PENDING must not count
		approved(f, "2026-09-07", "2026-09-09")
		if days := calendarDates(t, f, f.member, "2026-08-01", "2026-08-31"); len(days) != 0 {
			t.Fatalf("pending leaked into the calendar: %v", days)
		}
		calendar, _ := f.service.CalendarFor(context.Background(), f.member, "2026-09-01", "2026-09-30")
		day := calendar.DayOn("2026-09-08")
		if !calendar.IsDayOff("2026-09-08") || day == nil || day.Kind != domain.KindVacation || day.Holiday.Name != "Férias" || day.Holiday.Source != domain.SourceVacation {
			t.Fatalf("vacation day = %+v", day)
		}
		if calendar.IsDayOff("2026-09-10") || calendar.IsDayOff("2026-09-06") {
			t.Fatal("days outside the period must stay normal")
		}
	})
	t.Run("clips the period to the requested window", func(t *testing.T) {
		f := newFixture()
		approved(f, "2026-09-07", "2026-09-30")
		got := calendarDates(t, f, f.member, "2026-09-20", "2026-09-22")
		if len(got) != 3 || got[0] != "2026-09-20" || got[2] != "2026-09-22" {
			t.Fatalf("got %v", got)
		}
	})
	t.Run("does not touch other users and tolerates an inverted window", func(t *testing.T) {
		f := newFixture()
		approved(f, "2026-09-07", "2026-09-09")
		if days := calendarDates(t, f, f.other, "2026-09-01", "2026-09-30"); len(days) != 0 {
			t.Fatalf("another user got %v", days)
		}
		if days := calendarDates(t, f, f.member, "2026-09-30", "2026-09-01"); len(days) != 0 {
			t.Fatalf("inverted window got %v", days)
		}
	})
}
