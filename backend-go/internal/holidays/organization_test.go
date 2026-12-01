package holidays_test

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidays"
	"controle-horas/backend-go/internal/testutil"
)

// Ports backend/tests/organization-resolver.test.ts.

type fakeRootFinder struct {
	mutex sync.Mutex
	root  string
	err   error
	calls []string
}

func (f *fakeRootFinder) FindOrganizationRootID(_ context.Context, userID string) (*string, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.calls = append(f.calls, userID)
	if f.root == "" {
		return nil, f.err
	}
	return &f.root, f.err
}

func (f *fakeRootFinder) callCount() int {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return len(f.calls)
}

func resolverUser(id string, createdByID *string) domain.User {
	return domain.User{ID: id, CreatedByID: createdByID}
}

func TestOrganizationResolver(t *testing.T) {
	ctx := context.Background()

	t.Run("treats a user without a creator as their own organization root", func(t *testing.T) {
		finder := &fakeRootFinder{}
		resolver := holidays.NewOrganizationResolver(finder)
		for _, user := range []domain.User{resolverUser("root", nil), resolverUser("root", testutil.Ptr(""))} {
			root, err := resolver.RootIDOf(ctx, user)
			if err != nil || root != "root" {
				t.Fatalf("got %q, %v", root, err)
			}
		}
		// The cheap case must not reach the database at all.
		if finder.callCount() != 0 {
			t.Fatalf("calls %v", finder.calls)
		}
	})

	t.Run("walks the creation tree for a created user", func(t *testing.T) {
		finder := &fakeRootFinder{root: "root"}
		root, err := holidays.NewOrganizationResolver(finder).RootIDOf(ctx, resolverUser("child", testutil.Ptr("parent")))
		if err != nil || root != "root" {
			t.Fatalf("got %q, %v", root, err)
		}
		if len(finder.calls) != 1 || finder.calls[0] != "child" {
			t.Fatalf("calls %v", finder.calls)
		}
	})

	t.Run("caches the answer because created_by_id never changes", func(t *testing.T) {
		finder := &fakeRootFinder{root: "root"}
		resolver := holidays.NewOrganizationResolver(finder)
		for range 2 {
			if _, err := resolver.RootIDOf(ctx, resolverUser("child", testutil.Ptr("parent"))); err != nil {
				t.Fatal(err)
			}
		}
		if finder.callCount() != 1 {
			t.Fatalf("calls %v", finder.calls)
		}
	})

	t.Run("clears the cache instead of growing without bound", func(t *testing.T) {
		finder := &fakeRootFinder{root: "root"}
		resolver := holidays.NewOrganizationResolverWithLimit(finder, 2)
		for _, id := range []string{"a", "b", "c", "a"} {
			if _, err := resolver.RootIDOf(ctx, resolverUser(id, testutil.Ptr("parent"))); err != nil {
				t.Fatal(err)
			}
		}
		if finder.callCount() != 4 {
			t.Fatalf("calls %v", finder.calls)
		}
	})

	t.Run("fails when the tree has no root", func(t *testing.T) {
		_, err := holidays.NewOrganizationResolver(&fakeRootFinder{}).RootIDOf(ctx, resolverUser("child", testutil.Ptr("parent")))
		requireAppError(t, err, http.StatusNotFound, "Organization not found for this user")
	})

	t.Run("propagates repository errors without caching them", func(t *testing.T) {
		boom := errors.New("boom")
		finder := &fakeRootFinder{err: boom}
		resolver := holidays.NewOrganizationResolver(finder)
		if _, err := resolver.RootIDOf(ctx, resolverUser("child", testutil.Ptr("parent"))); !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("is safe for concurrent use", func(t *testing.T) {
		finder := &fakeRootFinder{root: "root"}
		resolver := holidays.NewOrganizationResolverWithLimit(finder, 3)
		var group sync.WaitGroup
		for index := range 50 {
			group.Add(1)
			go func() {
				defer group.Done()
				id := string(rune('a' + index%10))
				if _, err := resolver.RootIDOf(ctx, resolverUser(id, testutil.Ptr("parent"))); err != nil {
					t.Error(err)
				}
			}()
		}
		group.Wait()
	})
}

func requireAppError(t *testing.T, err error, status int, message string) {
	t.Helper()
	var appError *apperr.Error
	if !errors.As(err, &appError) {
		t.Fatalf("expected *apperr.Error %d %q, got %v", status, message, err)
	}
	if appError.StatusCode != status || (message != "" && appError.Message != message) {
		t.Fatalf("expected %d %q, got %d %q", status, message, appError.StatusCode, appError.Message)
	}
}
