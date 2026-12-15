package justifications_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidaycal"
	"controle-horas/backend-go/internal/justifications"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/timeutil"
	"controle-horas/backend-go/internal/worklogs"
)

// 2026-07-14 is a Tuesday; the clock is 12:00 in São Paulo.
var now = testutil.MustTime("2026-07-14T15:00:00Z")

const monday = "2026-07-13"

type fakeStore struct {
	items       map[string]justifications.Justification
	createErr   error
	decideFalse bool
}

func newStore() *fakeStore { return &fakeStore{items: map[string]justifications.Justification{}} }

func (f *fakeStore) Create(_ context.Context, item justifications.Justification) error {
	if f.createErr != nil {
		return f.createErr
	}
	f.items[item.ID] = item
	return nil
}

func (f *fakeStore) ByID(_ context.Context, id string) (*justifications.Justification, error) {
	item, ok := f.items[id]
	if !ok {
		return nil, nil
	}
	return &item, nil
}

func (f *fakeStore) ListByUser(_ context.Context, userID string) ([]justifications.Justification, error) {
	result := []justifications.Justification{}
	for _, item := range f.items {
		if item.UserID == userID {
			result = append(result, item)
		}
	}
	return result, nil
}

func (f *fakeStore) ListPendingFor(context.Context, domain.User) ([]justifications.Justification, error) {
	return []justifications.Justification{}, nil
}

func (f *fakeStore) Decide(_ context.Context, id string, status justifications.Status, approved *int, by string, at time.Time, note *string) (bool, error) {
	if f.decideFalse {
		return false, nil
	}
	item := f.items[id]
	item.Status, item.ApprovedMinutes, item.DecidedByID, item.DecidedAt, item.DecisionNote = status, approved, &by, &at, note
	f.items[id] = item
	return true, nil
}

type fakeUsers struct {
	users   map[string]domain.User
	allowed map[[2]string]bool
}

func (f *fakeUsers) ByID(_ context.Context, id string) (domain.User, error) { return f.users[id], nil }

func (f *fakeUsers) CanAccess(_ context.Context, actor, target domain.User) (bool, error) {
	return f.allowed[[2]string{actor.ID, target.ID}], nil
}

type fakeLogs struct{ logs []domain.WorkLog }

func (f fakeLogs) FindWorkLogsOverlappingRange(context.Context, string, time.Time, time.Time) ([]domain.WorkLog, error) {
	return f.logs, nil
}

func person(id string, role domain.UserRole, createdBy *string) domain.User {
	return domain.User{
		ID: id, Name: id, Role: role, CreatedByID: createdBy, DailyWorkloadMinutes: 480,
		WorkDays: []domain.WorkDay{domain.Monday, domain.Tuesday, domain.Wednesday, domain.Thursday, domain.Friday},
	}
}

type fixture struct {
	service *justifications.Service
	store   *fakeStore
	users   *fakeUsers
	root    domain.User
	manager domain.User
	member  domain.User
	other   domain.User
}

func newFixture(logs ...domain.WorkLog) fixture {
	root := person("root", domain.RoleAdmin, nil)
	manager := person("manager", domain.RoleManager, &root.ID)
	member := person("member", domain.RoleUser, &root.ID)
	other := person("other", domain.RoleManager, &root.ID)
	users := &fakeUsers{
		users: map[string]domain.User{"root": root, "manager": manager, "member": member, "other": other},
		allowed: map[[2]string]bool{
			{"manager", "member"}: true, {"root", "member"}: true, {"root", "manager"}: true,
			{"member", "member"}: true, {"root", "root"}: true,
		},
	}
	store := newStore()
	workTime := worklogs.NewWorkTime(timeutil.SaoPaulo)
	service := justifications.NewService(store, users, fakeLogs{logs: logs}, workTime, holidaycal.NoHolidays, clock.Fixed(now))
	return fixture{service: service, store: store, users: users, root: root, manager: manager, member: member, other: other}
}

func requireAppError(t *testing.T, err error, status int) {
	t.Helper()
	appError, ok := apperr.As(err)
	if !ok || appError.StatusCode != status {
		t.Fatalf("got %v, want status %d", err, status)
	}
}

func input(date string, minutes int) justifications.CreateInput {
	return justifications.CreateInput{Date: date, Text: "consulta médica", RequestedMinutes: minutes}
}

func TestCreate(t *testing.T) {
	ctx := context.Background()
	t.Run("stores a pending justification", func(t *testing.T) {
		f := newFixture()
		response, err := f.service.Create(ctx, f.member, input(monday, 120))
		if err != nil || response.Status != justifications.StatusPending || response.ApprovedMinutes != nil {
			t.Fatalf("got %+v %v", response, err)
		}
	})
	t.Run("rejects a future date", func(t *testing.T) {
		_, err := newFixture().service.Create(ctx, newFixture().member, input("2026-07-15", 60))
		requireAppError(t, err, http.StatusBadRequest)
	})
	t.Run("rejects a day without workload", func(t *testing.T) {
		f := newFixture()
		_, err := f.service.Create(ctx, f.member, input("2026-07-12", 60)) // Sunday
		requireAppError(t, err, http.StatusBadRequest)
	})
	t.Run("rejects minutes above the deficit", func(t *testing.T) {
		f := newFixture()
		_, err := f.service.Create(ctx, f.member, input(monday, 481))
		requireAppError(t, err, http.StatusBadRequest)
	})
	t.Run("rejects a day with no deficit left", func(t *testing.T) {
		f := newFixture(domain.WorkLog{EntryAt: testutil.MustTime("2026-07-13T11:00:00Z"), ExitAt: testutil.Ptr(testutil.MustTime("2026-07-13T19:00:00Z"))})
		_, err := f.service.Create(ctx, f.member, input(monday, 30))
		requireAppError(t, err, http.StatusBadRequest)
	})
	t.Run("conflicts with an active justification", func(t *testing.T) {
		f := newFixture()
		f.store.createErr = apperr.Conflict(justifications.MessageAlreadyActive)
		_, err := f.service.Create(ctx, f.member, input(monday, 60))
		requireAppError(t, err, http.StatusConflict)
	})
	t.Run("approves a root admin request at once", func(t *testing.T) {
		f := newFixture()
		response, err := f.service.Create(ctx, f.root, input(monday, 90))
		if err != nil || response.Status != justifications.StatusApproved || response.DecidedByID == nil || *response.DecidedByID != "root" ||
			response.ApprovedMinutes == nil || *response.ApprovedMinutes != 90 {
			t.Fatalf("got %+v %v", response, err)
		}
	})
	t.Run("does not auto-approve an admin that has a creator", func(t *testing.T) {
		f := newFixture()
		child := person("child-admin", domain.RoleAdmin, &f.root.ID)
		response, err := f.service.Create(ctx, child, input(monday, 90))
		if err != nil || response.Status != justifications.StatusPending {
			t.Fatalf("got %+v %v", response, err)
		}
	})
}

func pending(t *testing.T, f fixture) string {
	t.Helper()
	response, err := f.service.Create(context.Background(), f.member, input(monday, 120))
	if err != nil {
		t.Fatal(err)
	}
	return response.ID
}

func TestApprove(t *testing.T) {
	ctx := context.Background()
	t.Run("approves with adjusted minutes keeping the request", func(t *testing.T) {
		f := newFixture()
		id := pending(t, f)
		response, err := f.service.Approve(ctx, f.manager, id, 90)
		if err != nil || response.Status != justifications.StatusApproved || *response.ApprovedMinutes != 90 || response.RequestedMinutes != 120 ||
			*response.DecidedByID != "manager" {
			t.Fatalf("got %+v %v", response, err)
		}
	})
	t.Run("rejects approved minutes above the deficit", func(t *testing.T) {
		f := newFixture()
		id := pending(t, f)
		_, err := f.service.Approve(ctx, f.manager, id, 481)
		requireAppError(t, err, http.StatusBadRequest)
	})
	t.Run("conflicts when already decided", func(t *testing.T) {
		f := newFixture()
		id := pending(t, f)
		if _, err := f.service.Approve(ctx, f.manager, id, 60); err != nil {
			t.Fatal(err)
		}
		_, err := f.service.Approve(ctx, f.manager, id, 60)
		requireAppError(t, err, http.StatusConflict)
	})
	t.Run("conflicts when a concurrent decision wins", func(t *testing.T) {
		f := newFixture()
		id := pending(t, f)
		f.store.decideFalse = true
		_, err := f.service.Approve(ctx, f.manager, id, 60)
		requireAppError(t, err, http.StatusConflict)
	})
	t.Run("is 404 for an unknown justification", func(t *testing.T) {
		f := newFixture()
		_, err := f.service.Approve(ctx, f.manager, "missing", 60)
		requireAppError(t, err, http.StatusNotFound)
	})
}

func TestDecisionPermissions(t *testing.T) {
	ctx := context.Background()
	t.Run("a manager outside the visibility is forbidden", func(t *testing.T) {
		f := newFixture()
		_, err := f.service.Approve(ctx, f.other, pending(t, f), 60)
		requireAppError(t, err, http.StatusForbidden)
	})
	t.Run("an admin of the tree can decide", func(t *testing.T) {
		f := newFixture()
		if _, err := f.service.Reject(ctx, f.root, pending(t, f), ""); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("a plain user cannot decide", func(t *testing.T) {
		f := newFixture()
		_, err := f.service.Approve(ctx, f.member, pending(t, f), 60)
		requireAppError(t, err, http.StatusForbidden)
	})
	t.Run("nobody decides their own justification", func(t *testing.T) {
		f := newFixture()
		child := person("child-admin", domain.RoleAdmin, &f.root.ID)
		f.users.users[child.ID] = child
		f.users.allowed[[2]string{"child-admin", "child-admin"}] = true
		response, err := f.service.Create(ctx, child, input(monday, 60))
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.service.Approve(ctx, child, response.ID, 60)
		requireAppError(t, err, http.StatusForbidden)
	})
}

func TestReject(t *testing.T) {
	f := newFixture()
	id := pending(t, f)
	response, err := f.service.Reject(context.Background(), f.manager, id, " sem atestado ")
	if err != nil || response.Status != justifications.StatusRejected || response.ApprovedMinutes != nil ||
		response.DecisionNote == nil || *response.DecisionNote != " sem atestado " {
		t.Fatalf("got %+v %v", response, err)
	}
}

func TestListPendingRequiresAManagingRole(t *testing.T) {
	f := newFixture()
	_, err := f.service.ListPending(context.Background(), f.member)
	requireAppError(t, err, http.StatusForbidden)
	if _, err := f.service.ListPending(context.Background(), f.manager); err != nil {
		t.Fatal(err)
	}
}

func TestParseBodies(t *testing.T) {
	parsed, err := justifications.ParseCreateBody(map[string]any{"date": monday, "text": "  atestado ", "requestedMinutes": float64(60)})
	if err != nil || parsed.Text != "atestado" || parsed.RequestedMinutes != 60 {
		t.Fatalf("got %+v %v", parsed, err)
	}
	for _, body := range []map[string]any{
		{"date": "13/07/2026", "text": "x", "requestedMinutes": float64(60)},
		{"date": monday, "text": "", "requestedMinutes": float64(60)},
		{"date": monday, "text": "x", "requestedMinutes": float64(0)},
		{"date": monday, "text": "x"},
	} {
		if _, err := justifications.ParseCreateBody(body); err == nil {
			t.Fatalf("expected an error for %v", body)
		}
	}
	if _, err := justifications.ParseApproveBody(map[string]any{}); err == nil {
		t.Fatal("approvedMinutes is required")
	}
}
