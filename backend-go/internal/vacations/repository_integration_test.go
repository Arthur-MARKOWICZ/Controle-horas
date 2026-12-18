package vacations_test

import (
	"context"
	"net/http"
	"testing"

	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/ids"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/timeutil"
	"controle-horas/backend-go/internal/vacations"
)

func TestRepository_LifecycleVisibilityAndCalendar(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := context.Background()
	repo := vacations.NewRepository(db)
	root := testutil.InsertUser(t, db, testutil.ScheduledUser())
	managerParams := testutil.ScheduledUser()
	managerParams.Role, managerParams.CreatedByID = domain.RoleManager, &root.ID
	manager := testutil.InsertUser(t, db, managerParams)
	memberParams := testutil.ScheduledUser()
	memberParams.Role, memberParams.CreatedByID, memberParams.ManagerID = domain.RoleUser, &root.ID, &manager.ID
	member := testutil.InsertUser(t, db, memberParams)
	strangerParams := testutil.ScheduledUser()
	strangerParams.Role = domain.RoleManager
	stranger := testutil.InsertUser(t, db, strangerParams) // another organization

	newItem := func(userID, start, end string) vacations.Vacation {
		return vacations.Vacation{
			ID: ids.New(), UserID: userID, StartDate: start, EndDate: end, Status: vacations.StatusPending, CreatedAt: now,
		}
	}
	first := newItem(member.ID, "2026-08-10", "2026-08-20")
	if err := repo.Create(ctx, first); err != nil {
		t.Fatal(err)
	}
	t.Run("an overlapping active period is a conflict, an adjacent one is not", func(t *testing.T) {
		requireAppError(t, repo.Create(ctx, newItem(member.ID, "2026-08-15", "2026-08-25")), http.StatusConflict)
		if err := repo.Create(ctx, newItem(member.ID, "2026-08-21", "2026-08-25")); err != nil {
			t.Fatalf("adjacent period: %v", err)
		}
	})
	t.Run("the queue follows the visibility", func(t *testing.T) {
		for actor, want := range map[string]int{manager.ID: 2, root.ID: 2, stranger.ID: 0} {
			role := domain.RoleManager
			if actor == root.ID {
				role = domain.RoleAdmin
			}
			items, err := repo.ListPendingFor(ctx, domain.User{ID: actor, Role: role})
			if err != nil || len(items) != want {
				t.Fatalf("actor %s: got %d (%v), want %d", actor, len(items), err, want)
			}
		}
	})
	t.Run("only an approved vacation of the user enters the calendar", func(t *testing.T) {
		service := vacations.NewService(repo, nil, clock.Fixed(now), timeutil.SaoPaulo)
		calendar, err := service.CalendarFor(ctx, member, "2026-08-01", "2026-08-31")
		if err != nil || len(calendar.Days()) != 0 {
			t.Fatalf("pending must not count: %v %v", calendar.Days(), err)
		}
		decided, err := repo.Decide(ctx, first.ID, vacations.StatusApproved, manager.ID, now, nil)
		if err != nil || !decided {
			t.Fatalf("decided=%v err=%v", decided, err)
		}
		again, err := repo.Decide(ctx, first.ID, vacations.StatusRejected, manager.ID, now, nil)
		if err != nil || again {
			t.Fatalf("a decided vacation must not be decided again: %v %v", again, err)
		}
		calendar, _ = service.CalendarFor(ctx, member, "2026-08-01", "2026-08-31")
		if len(calendar.Days()) != 11 || !calendar.IsDayOff("2026-08-10") || !calendar.IsDayOff("2026-08-20") || calendar.IsDayOff("2026-08-21") {
			t.Fatalf("days = %d", len(calendar.Days()))
		}
		strangerCalendar, _ := service.CalendarFor(ctx, stranger, "2026-08-01", "2026-08-31")
		if len(strangerCalendar.Days()) != 0 {
			t.Fatal("another user must not get the days off")
		}
	})
	t.Run("cancel needs an active vacation that starts after today", func(t *testing.T) {
		started := newItem(member.ID, "2026-07-14", "2026-07-16")
		if err := repo.Create(ctx, started); err != nil {
			t.Fatal(err)
		}
		if cancelled, err := repo.Cancel(ctx, started.ID, "2026-07-14"); err != nil || cancelled {
			t.Fatalf("a started vacation must not be cancelled: %v %v", cancelled, err)
		}
		if cancelled, err := repo.Cancel(ctx, first.ID, "2026-07-14"); err != nil || !cancelled {
			t.Fatalf("future approved vacation: %v %v", cancelled, err)
		}
		// the period is free again once cancelled
		if err := repo.Create(ctx, newItem(member.ID, "2026-08-12", "2026-08-14")); err != nil {
			t.Fatalf("after cancel: %v", err)
		}
	})
}
