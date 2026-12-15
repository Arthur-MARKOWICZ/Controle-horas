package justifications_test

import (
	"context"
	"net/http"
	"testing"

	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/ids"
	"controle-horas/backend-go/internal/justifications"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/worklogs"
)

func TestRepository_LifecycleAndVisibility(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := context.Background()
	repo := justifications.NewRepository(db)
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

	newItem := func(userID, date string) justifications.Justification {
		return justifications.Justification{
			ID: ids.New(), UserID: userID, Date: date, Text: "consulta", RequestedMinutes: 120,
			Status: justifications.StatusPending, CreatedAt: now,
		}
	}
	first := newItem(member.ID, "2026-07-13")
	if err := repo.Create(ctx, first); err != nil {
		t.Fatal(err)
	}
	t.Run("a second active justification for the date is a conflict", func(t *testing.T) {
		requireAppError(t, repo.Create(ctx, newItem(member.ID, "2026-07-13")), http.StatusConflict)
	})
	t.Run("the queue follows the visibility", func(t *testing.T) {
		for actor, want := range map[string]int{manager.ID: 1, root.ID: 1, stranger.ID: 0} {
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
	t.Run("an approval is stored once and counts as credit", func(t *testing.T) {
		approved := 90
		decided, err := repo.Decide(ctx, first.ID, justifications.StatusApproved, &approved, manager.ID, now, nil)
		if err != nil || !decided {
			t.Fatalf("decided=%v err=%v", decided, err)
		}
		again, err := repo.Decide(ctx, first.ID, justifications.StatusRejected, nil, manager.ID, now, nil)
		if err != nil || again {
			t.Fatalf("a decided justification must not be decided again: %v %v", again, err)
		}
		credits, err := worklogs.NewRepository(db).FindApprovedCredits(ctx, member.ID, "2026-07-01", "2026-07-31")
		if err != nil || credits["2026-07-13"] != 90 || len(credits) != 1 {
			t.Fatalf("credits = %v (%v)", credits, err)
		}
	})
	t.Run("a rejection keeps the history and allows a new request", func(t *testing.T) {
		second := newItem(member.ID, "2026-07-10")
		if err := repo.Create(ctx, second); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.Decide(ctx, second.ID, justifications.StatusRejected, nil, manager.ID, now, nil); err != nil {
			t.Fatal(err)
		}
		if err := repo.Create(ctx, newItem(member.ID, "2026-07-10")); err != nil {
			t.Fatalf("resubmission after rejection: %v", err)
		}
		items, err := repo.ListByUser(ctx, member.ID)
		if err != nil || len(items) != 3 {
			t.Fatalf("got %d items (%v), want 3", len(items), err)
		}
		credits, _ := worklogs.NewRepository(db).FindApprovedCredits(ctx, member.ID, "2026-07-01", "2026-07-31")
		if len(credits) != 1 {
			t.Fatalf("only approved ones give credit: %v", credits)
		}
	})
}
