package users_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/users"
)

// Ports "UserService characterization" of backend/tests/service-characterization.test.ts.

var characterizationNow = testutil.MustTime("2026-07-14T15:00:00Z")

const rootID = "00000000-0000-4000-8000-000000000001"

func fixtureUser(modify ...func(*domain.User)) domain.User {
	user := domain.User{
		ID: rootID, Name: "Root", Email: "root@example.com", PasswordHash: "hash", Role: domain.RoleAdmin,
		WorkStartDate: ptr("2026-07-01"), DailyWorkloadMinutes: 480, StandardEntryTime: ptr("08:00"),
		StandardExitTime: ptr("17:00"), LunchEnabled: true, LunchDurationMinutes: 60,
		WorkDays:  []domain.WorkDay{domain.Monday, domain.Tuesday, domain.Wednesday, domain.Thursday, domain.Friday},
		CreatedAt: characterizationNow, UpdatedAt: characterizationNow,
	}
	for _, apply := range modify {
		apply(&user)
	}
	return user
}

func withID(id string) func(*domain.User) { return func(user *domain.User) { user.ID = id } }
func withRole(role domain.UserRole) func(*domain.User) {
	return func(user *domain.User) { user.Role = role }
}
func withManager(id *string) func(*domain.User) {
	return func(user *domain.User) { user.ManagerID = id }
}

// fakeStore implements users.Store in memory. byID drives FindUserByID; subtree answers IsInCreatedSubtree.
type fakeStore struct {
	byID            map[string]domain.User
	byEmail         map[string]domain.User
	emails          map[string]bool
	subtree         func(rootID, targetID string) bool
	team            []domain.User
	tree            []domain.User
	created         []users.NewUser
	saved           []domain.User
	teamCalls       []string
	subtreeArgs     [][2]string
	deactivatedArgs [][2]any
	activeReports   int
}

func newFakeStore(known ...domain.User) *fakeStore {
	store := &fakeStore{byID: map[string]domain.User{}, byEmail: map[string]domain.User{}, emails: map[string]bool{}}
	for _, user := range known {
		store.byID[user.ID] = user
		store.byEmail[user.Email] = user
	}
	return store
}

func (f *fakeStore) FindUserByEmail(_ context.Context, email string) (*domain.User, error) {
	if user, ok := f.byEmail[email]; ok {
		return &user, nil
	}
	return nil, nil
}

func (f *fakeStore) FindUserByID(_ context.Context, id string) (*domain.User, error) {
	if user, ok := f.byID[id]; ok {
		return &user, nil
	}
	return nil, nil
}

func (f *fakeStore) EmailExists(_ context.Context, email string) (bool, error) {
	return f.emails[email], nil
}

func (f *fakeStore) CreateUser(_ context.Context, input users.NewUser) (domain.User, error) {
	f.created = append(f.created, input)
	return domain.User{
		ID: "created", Name: input.Name, Email: input.Email, PasswordHash: input.PasswordHash, Role: input.Role,
		ManagerID: input.ManagerID, CreatedByID: input.CreatedByID, WorkStartDate: input.WorkStartDate,
		DailyWorkloadMinutes: input.DailyWorkloadMinutes, StandardEntryTime: input.StandardEntryTime,
		StandardExitTime: input.StandardExitTime, LunchEnabled: input.LunchEnabled,
		LunchDurationMinutes: input.LunchDurationMinutes, WorkDays: input.WorkDays,
	}, nil
}

func (f *fakeStore) SaveUser(_ context.Context, user domain.User) (domain.User, error) {
	f.saved = append(f.saved, user)
	return user, nil
}

func (f *fakeStore) ListCreatedSubtree(_ context.Context, _ string) ([]domain.User, error) {
	return f.tree, nil
}

func (f *fakeStore) ListManagerTeam(_ context.Context, managerID string) ([]domain.User, error) {
	f.teamCalls = append(f.teamCalls, managerID)
	return f.team, nil
}

func (f *fakeStore) IsInCreatedSubtree(_ context.Context, rootID, targetID string) (bool, error) {
	f.subtreeArgs = append(f.subtreeArgs, [2]string{rootID, targetID})
	return f.subtree != nil && f.subtree(rootID, targetID), nil
}

func (f *fakeStore) SetDeactivated(_ context.Context, id string, deactivated bool) (domain.User, error) {
	f.deactivatedArgs = append(f.deactivatedArgs, [2]any{id, deactivated})
	user, ok := f.byID[id]
	if !ok {
		user = domain.User{ID: id}
	}
	if deactivated {
		user.DeactivatedAt = &characterizationNow
	} else {
		user.DeactivatedAt = nil
	}
	f.byID[id] = user
	return user, nil
}

func (f *fakeStore) CountActiveDirectReports(context.Context, string) (int, error) {
	return f.activeReports, nil
}

type fakeRevoker struct {
	revoked       []string
	refresh       []string
	passwordReset []string
}

func (f *fakeRevoker) RevokeAllRefreshTokens(_ context.Context, userID string) error {
	f.refresh = append(f.refresh, userID)
	return nil
}

func (f *fakeRevoker) RevokeAllBiometricCredentials(_ context.Context, userID string) error {
	f.revoked = append(f.revoked, userID)
	return nil
}

func (f *fakeRevoker) RevokeAllPasswordResetTokens(_ context.Context, userID string) error {
	f.passwordReset = append(f.passwordReset, userID)
	return nil
}

func newService(store *fakeStore, revoker *fakeRevoker) *users.Service {
	if revoker == nil {
		revoker = &fakeRevoker{}
	}
	return users.NewService(store, revoker, bcrypt.MinCost)
}

func always(string, string) bool { return true }

func emptyStore() *fakeStore { return newFakeStore() }

func assertAppError(t *testing.T, err error, status int, message string) {
	t.Helper()
	appError, ok := apperr.As(err)
	if !ok || appError.StatusCode != status || (message != "" && appError.Message != message) {
		t.Fatalf("got %v, want %d %q", err, status, message)
	}
}

func TestUserService_CurrentUserReturnsOnlyPublicFields(t *testing.T) {
	body, err := domain.MarshalJSON(newService(newFakeStore(), nil).CurrentUser(fixtureUser()))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":"` + rootID + `","name":"Root","email":"root@example.com","role":"ADMIN"}`
	if string(body) != want {
		t.Fatalf("got %s", body)
	}
}

func TestUserService_RejectsAMissingUserID(t *testing.T) {
	_, err := newService(newFakeStore(), nil).ByID(context.Background(), "missing")
	assertAppError(t, err, http.StatusNotFound, "User not found")
}

func TestUserService_ByEmailNormalizes(t *testing.T) {
	service := newService(newFakeStore(fixtureUser()), nil)
	user, err := service.ByEmail(context.Background(), "  ROOT@Example.com ")
	if err != nil || user.ID != rootID {
		t.Fatalf("got %+v, %v", user, err)
	}
	_, err = service.ByEmail(context.Background(), "other@example.com")
	assertAppError(t, err, http.StatusNotFound, "User not found")
}

func TestUserService_List(t *testing.T) {
	t.Run("prevents common users from listing accounts", func(t *testing.T) {
		_, err := newService(newFakeStore(), nil).List(context.Background(), fixtureUser(withRole(domain.RoleUser)))
		assertAppError(t, err, http.StatusForbidden, "You do not have permission to manage users")
	})
	t.Run("lists only a manager direct team", func(t *testing.T) {
		store := newFakeStore()
		store.team = []domain.User{fixtureUser(withID("child"), withRole(domain.RoleUser))}
		result, err := newService(store, nil).List(context.Background(), fixtureUser(withRole(domain.RoleManager)))
		if err != nil || len(result) != 1 || len(store.teamCalls) != 1 || store.teamCalls[0] != rootID {
			t.Fatalf("got %+v, %v, calls %v", result, err, store.teamCalls)
		}
	})
	t.Run("lists the complete admin-created subtree", func(t *testing.T) {
		store := newFakeStore()
		store.tree = []domain.User{fixtureUser(), fixtureUser(withID("child"))}
		result, err := newService(store, nil).List(context.Background(), fixtureUser())
		if err != nil || len(result) != 2 {
			t.Fatalf("got %+v, %v", result, err)
		}
	})
	t.Run("empty list serializes as []", func(t *testing.T) {
		result, err := newService(newFakeStore(), nil).List(context.Background(), fixtureUser())
		body, _ := domain.MarshalJSON(result)
		if err != nil || string(body) != "[]" {
			t.Fatalf("got %s, %v", body, err)
		}
	})
}

func TestUserService_UpdateOwnSchedule(t *testing.T) {
	t.Run("calculates net workload from schedule and lunch", func(t *testing.T) {
		store := newFakeStore()
		result, err := newService(store, nil).UpdateOwnSchedule(context.Background(), fixtureUser(), users.ScheduleInput{
			StandardEntryTime: users.Present(ptr("08:30")), StandardExitTime: users.Present(ptr("17:30")),
			LunchEnabled: users.Present(true), LunchDurationMinutes: users.Present(60),
			WorkDays: users.Present([]domain.WorkDay{domain.Monday}),
		})
		if err != nil || result.DailyWorkloadMinutes != 480 {
			t.Fatalf("got %+v, %v", result, err)
		}
		body, _ := domain.MarshalJSON(result)
		want := `{"workStartDate":"2026-07-01","dailyWorkloadMinutes":480,"standardEntryTime":"08:30","standardExitTime":"17:30","lunchEnabled":true,"lunchDurationMinutes":60,"workDays":["MONDAY"]}`
		if string(body) != want {
			t.Fatalf("got %s", body)
		}
	})
	t.Run("clearing the schedule zeroes the workload", func(t *testing.T) {
		result, err := newService(newFakeStore(), nil).UpdateOwnSchedule(context.Background(), fixtureUser(), users.ScheduleInput{
			StandardEntryTime: users.Present[*string](nil), StandardExitTime: users.Present[*string](nil),
			WorkDays: users.Present([]domain.WorkDay{}), WorkStartDate: users.Present[*string](nil),
		})
		body, _ := domain.MarshalJSON(result)
		want := `{"workStartDate":null,"dailyWorkloadMinutes":0,"standardEntryTime":null,"standardExitTime":null,"lunchEnabled":true,"lunchDurationMinutes":60,"workDays":[]}`
		if err != nil || string(body) != want {
			t.Fatalf("got %s, %v", body, err)
		}
	})

	cases := []struct {
		name    string
		user    domain.User
		input   users.ScheduleInput
		message string
	}{
		{"rejects exit before entry", fixtureUser(), users.ScheduleInput{StandardEntryTime: users.Present(ptr("18:00")), StandardExitTime: users.Present(ptr("08:00"))},
			"Standard exit time must be after standard entry time"},
		{"rejects lunch durations over four hours", fixtureUser(), users.ScheduleInput{LunchDurationMinutes: users.Present(241)},
			"Lunch duration must be between 0 and 240 minutes"},
		{"rejects negative lunch", fixtureUser(), users.ScheduleInput{LunchDurationMinutes: users.Present(-1)},
			"Lunch duration must be between 0 and 240 minutes"},
		{"rejects invalid work day", fixtureUser(), users.ScheduleInput{WorkDays: users.Present([]domain.WorkDay{"FUNDAY"})},
			"Work days contain an invalid value"},
		{"requires all schedule parts", fixtureUser(), users.ScheduleInput{StandardExitTime: users.Present[*string](nil)},
			"Entry, exit and at least one work day are required"},
		{"empty work days with times", fixtureUser(), users.ScheduleInput{WorkDays: users.Present([]domain.WorkDay{})},
			"Entry, exit and at least one work day are required"},
		{"bad time format", fixtureUser(), users.ScheduleInput{StandardEntryTime: users.Present(ptr("8:00"))},
			"Time must use HH:mm format"},
		{"exit is parsed before entry", fixtureUser(), users.ScheduleInput{StandardEntryTime: users.Present(ptr("8:00")), StandardExitTime: users.Present(ptr("25:00"))},
			"Time must be valid"},
		{"invalid minutes", fixtureUser(), users.ScheduleInput{StandardEntryTime: users.Present(ptr("08:60"))},
			"Time must be valid"},
		{"lunch eats the whole day", fixtureUser(), users.ScheduleInput{StandardEntryTime: users.Present(ptr("08:00")), StandardExitTime: users.Present(ptr("09:00"))},
			"Daily workload must be between 1 and 1440 minutes after lunch"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := newService(newFakeStore(), nil).UpdateOwnSchedule(context.Background(), testCase.user, testCase.input)
			assertAppError(t, err, http.StatusBadRequest, testCase.message)
		})
	}
}

// TestUserService_CanAccess is the permission matrix of canAccess.
func TestUserService_CanAccess(t *testing.T) {
	admin := fixtureUser()
	manager := fixtureUser(withID("manager"), withRole(domain.RoleManager))
	cases := []struct {
		name    string
		actor   domain.User
		target  domain.User
		subtree bool
		want    bool
	}{
		{"self is always allowed", fixtureUser(withRole(domain.RoleUser)), fixtureUser(withRole(domain.RoleUser)), false, true},
		{"admin inside its creation tree", admin, fixtureUser(withID("child")), true, true},
		{"uses the creation tree for admin isolation", admin, fixtureUser(withID("foreign")), false, false},
		{"allows a manager to access a direct report", manager, fixtureUser(withID("child"), withRole(domain.RoleUser), withManager(ptr("manager"))), false, true},
		{"manager cannot access another team", manager, fixtureUser(withID("child"), withRole(domain.RoleUser), withManager(ptr("other"))), true, false},
		{"user cannot access others", fixtureUser(withID("u"), withRole(domain.RoleUser)), fixtureUser(withID("child")), true, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			store := newFakeStore()
			store.subtree = func(string, string) bool { return testCase.subtree }
			got, err := newService(store, nil).CanAccess(context.Background(), testCase.actor, testCase.target)
			if err != nil || got != testCase.want {
				t.Fatalf("got %v, %v", got, err)
			}
		})
	}
}

func TestUserService_RequireAccess(t *testing.T) {
	store := newFakeStore(fixtureUser(withID("foreign")))
	_, err := newService(store, nil).RequireAccess(context.Background(), fixtureUser(), "foreign")
	assertAppError(t, err, http.StatusForbidden, "You do not have permission to access this user")
	_, err = newService(store, nil).RequireAccess(context.Background(), fixtureUser(), "missing")
	assertAppError(t, err, http.StatusNotFound, "User not found")
}

func TestUserService_Create(t *testing.T) {
	t.Run("creates a managed user with a normalized email and schedule", func(t *testing.T) {
		store := newFakeStore(fixtureUser())
		result, err := newService(store, nil).Create(context.Background(), fixtureUser(), users.ManagedUserInput{
			Name: " Child ", Email: users.Present("CHILD@example.com"), Password: "Password123", Role: "USER",
			ScheduleInput: users.ScheduleInput{
				StandardEntryTime: users.Present(ptr("08:00")), StandardExitTime: users.Present(ptr("17:00")),
				LunchEnabled: users.Present(true), LunchDurationMinutes: users.Present(60),
				WorkDays: users.Present([]domain.WorkDay{domain.Monday}),
			},
		})
		if err != nil || result.ID != "created" {
			t.Fatalf("got %+v, %v", result, err)
		}
		created := store.created[0]
		if created.Email != "child@example.com" || created.Name != "Child" || created.DailyWorkloadMinutes != 480 ||
			created.ManagerID == nil || *created.ManagerID != rootID || created.CreatedByID == nil || *created.CreatedByID != rootID {
			t.Fatalf("created %+v", created)
		}
		if bcrypt.CompareHashAndPassword([]byte(created.PasswordHash), []byte("Password123")) != nil {
			t.Fatal("password was not hashed with bcrypt")
		}
	})
	t.Run("manager creates users in its own team", func(t *testing.T) {
		manager := fixtureUser(withID("manager"), withRole(domain.RoleManager))
		store := newFakeStore(manager)
		_, err := newService(store, nil).Create(context.Background(), manager, users.ManagedUserInput{
			Name: "C", Email: users.Present("c@example.com"), Password: "Password123", Role: "USER",
			ManagerID: users.Present(ptr("someone-else")),
		})
		if err != nil || *store.created[0].ManagerID != "manager" || store.created[0].DailyWorkloadMinutes != 0 {
			t.Fatalf("got %v, %+v", err, store.created)
		}
	})
	t.Run("admin role has no manager", func(t *testing.T) {
		store := newFakeStore()
		_, err := newService(store, nil).Create(context.Background(), fixtureUser(), users.ManagedUserInput{
			Name: "C", Email: users.Present("c@example.com"), Password: "Password123", Role: "ADMIN",
		})
		if err != nil || store.created[0].ManagerID != nil || store.created[0].Role != domain.RoleAdmin {
			t.Fatalf("got %v, %+v", err, store.created)
		}
	})
	t.Run("null manager falls back to the admin", func(t *testing.T) {
		store := newFakeStore(fixtureUser())
		_, err := newService(store, nil).Create(context.Background(), fixtureUser(), users.ManagedUserInput{
			Name: "C", Email: users.Present("c@example.com"), Password: "Password123", Role: "MANAGER",
			ManagerID: users.Present[*string](nil),
		})
		if err != nil || *store.created[0].ManagerID != rootID {
			t.Fatalf("got %v, %+v", err, store.created)
		}
	})

	cases := []struct {
		name    string
		actor   domain.User
		store   func() *fakeStore
		input   users.ManagedUserInput
		status  int
		message string
	}{
		{"common users cannot create", fixtureUser(withRole(domain.RoleUser)), emptyStore, users.ManagedUserInput{Name: "C"},
			http.StatusForbidden, "You do not have permission to manage users"},
		{"requires email, password and role", fixtureUser(), emptyStore, users.ManagedUserInput{Name: "C", Email: users.Present("c@example.com"), Password: "Password123"},
			http.StatusBadRequest, "Email, password and role are required"},
		{"duplicate email", fixtureUser(), func() *fakeStore {
			store := newFakeStore()
			store.emails["c@example.com"] = true
			return store
		}, users.ManagedUserInput{Name: "C", Email: users.Present("C@example.com"), Password: "Password123", Role: "USER"},
			http.StatusConflict, "Email is already registered"},
		{"invalid role", fixtureUser(), emptyStore, users.ManagedUserInput{Name: "C", Email: users.Present("c@example.com"), Password: "Password123", Role: "OWNER"},
			http.StatusBadRequest, "Invalid role. Allowed values: ADMIN, MANAGER, USER"},
		{"managers only create common users", fixtureUser(withRole(domain.RoleManager)), emptyStore,
			users.ManagedUserInput{Name: "C", Email: users.Present("c@example.com"), Password: "Password123", Role: "manager"},
			http.StatusForbidden, "Managers can only create common users"},
		{"manager must be accessible", fixtureUser(), func() *fakeStore { return newFakeStore(fixtureUser(withID("foreign"))) },
			users.ManagedUserInput{Name: "C", Email: users.Present("c@example.com"), Password: "Password123", Role: "USER", ManagerID: users.Present(ptr("foreign"))},
			http.StatusForbidden, "You do not have permission to access this user"},
		{"manager must have a managing role", fixtureUser(), func() *fakeStore {
			store := newFakeStore(fixtureUser(withID("plain"), withRole(domain.RoleUser)))
			store.subtree = always
			return store
		}, users.ManagedUserInput{Name: "C", Email: users.Present("c@example.com"), Password: "Password123", Role: "USER", ManagerID: users.Present(ptr("plain"))},
			http.StatusBadRequest, "Assigned manager must have MANAGER or ADMIN role"},
		{"rejects a deactivated manager on create", fixtureUser(), func() *fakeStore {
			store := newFakeStore(fixtureUser(withID("manager"), withRole(domain.RoleManager), func(user *domain.User) { user.DeactivatedAt = &characterizationNow }))
			store.subtree = always
			return store
		}, users.ManagedUserInput{Name: "C", Email: users.Present("c@example.com"), Password: "Password123", Role: "USER", ManagerID: users.Present(ptr("manager"))},
			http.StatusBadRequest, "Assigned manager is deactivated"},
		{"schedule is validated", fixtureUser(), func() *fakeStore { return newFakeStore(fixtureUser()) },
			users.ManagedUserInput{Name: "C", Email: users.Present("c@example.com"), Password: "Password123", Role: "USER",
				ScheduleInput: users.ScheduleInput{StandardEntryTime: users.Present(ptr("08:00"))}},
			http.StatusBadRequest, "Entry, exit and at least one work day are required"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			store := testCase.store()
			_, err := newService(store, nil).Create(context.Background(), testCase.actor, testCase.input)
			assertAppError(t, err, testCase.status, testCase.message)
			if len(store.created) != 0 {
				t.Fatal("user must not be created")
			}
		})
	}
}

func TestUserService_Update(t *testing.T) {
	t.Run("updates a user and prevents managers from changing roles", func(t *testing.T) {
		target := fixtureUser(withID("child"), withRole(domain.RoleUser))
		store := newFakeStore(target)
		store.subtree = always
		service := newService(store, nil)
		result, err := service.Update(context.Background(), fixtureUser(), "child", users.ManagedUserInput{
			Name: "Updated", ScheduleInput: users.ScheduleInput{StandardEntryTime: users.Present(ptr("08:00")),
				StandardExitTime: users.Present(ptr("17:00")), WorkDays: users.Present([]domain.WorkDay{domain.Monday})},
		})
		if err != nil || result.Name != "Updated" {
			t.Fatalf("got %+v, %v", result, err)
		}
		manager := fixtureUser(withID("manager"), withRole(domain.RoleManager))
		store.byID["child"] = fixtureUser(withID("child"), withRole(domain.RoleUser), withManager(ptr("manager")))
		store.byID["manager"] = manager
		_, err = service.Update(context.Background(), manager, "child", users.ManagedUserInput{Name: "Updated", Role: "ADMIN"})
		assertAppError(t, err, http.StatusForbidden, "Only administrators can change user roles")
	})
	t.Run("allows only administrators to change a user email address", func(t *testing.T) {
		target := fixtureUser(withID("child"), withRole(domain.RoleUser))
		store := newFakeStore(target)
		store.subtree = always
		revoker := &fakeRevoker{}
		result, err := newService(store, revoker).Update(context.Background(), fixtureUser(), "child",
			users.ManagedUserInput{Name: "Child", Email: users.Present("NEW@example.com")})
		if err != nil || result.Email != "new@example.com" || len(revoker.revoked) != 1 || revoker.revoked[0] != "child" {
			t.Fatalf("got %+v, %v, revoked %v", result, err, revoker.revoked)
		}
		managed := fixtureUser(withID("child"), withRole(domain.RoleUser), withManager(ptr("manager")))
		store = newFakeStore(managed)
		_, err = newService(store, nil).Update(context.Background(), fixtureUser(withID("manager"), withRole(domain.RoleManager)), "child",
			users.ManagedUserInput{Name: "Child", Email: users.Present("new@example.com")})
		assertAppError(t, err, http.StatusForbidden, "Only administrators can change user email addresses")
	})
	t.Run("unchanged email does not revoke biometrics", func(t *testing.T) {
		store := newFakeStore(fixtureUser(withID("child"), withRole(domain.RoleUser)))
		store.subtree = always
		revoker := &fakeRevoker{}
		_, err := newService(store, revoker).Update(context.Background(), fixtureUser(), "child",
			users.ManagedUserInput{Name: "Child", Email: users.Present(" root@example.com ")})
		if err != nil || len(revoker.revoked) != 0 {
			t.Fatalf("got %v, revoked %v", err, revoker.revoked)
		}
	})
	t.Run("duplicate email", func(t *testing.T) {
		store := newFakeStore(fixtureUser(withID("child"), withRole(domain.RoleUser)))
		store.subtree = always
		store.emails["taken@example.com"] = true
		_, err := newService(store, nil).Update(context.Background(), fixtureUser(), "child",
			users.ManagedUserInput{Name: "Child", Email: users.Present("taken@example.com")})
		assertAppError(t, err, http.StatusConflict, "Email is already registered")
	})
	t.Run("promoting to admin clears the manager", func(t *testing.T) {
		store := newFakeStore(fixtureUser(withID("child"), withRole(domain.RoleUser), withManager(ptr(rootID))))
		store.subtree = always
		result, err := newService(store, nil).Update(context.Background(), fixtureUser(), "child", users.ManagedUserInput{Name: "Child", Role: "admin"})
		if err != nil || result.Role != domain.RoleAdmin || result.ManagerID != nil {
			t.Fatalf("got %+v, %v", result, err)
		}
	})
	t.Run("admin cannot make a user its own manager", func(t *testing.T) {
		store := newFakeStore(fixtureUser(withID("child"), withRole(domain.RoleManager)))
		store.subtree = always
		_, err := newService(store, nil).Update(context.Background(), fixtureUser(), "child",
			users.ManagedUserInput{Name: "Child", ManagerID: users.Present(ptr("child"))})
		assertAppError(t, err, http.StatusBadRequest, "A user cannot be their own manager")
	})
	t.Run("managers ignore managerId", func(t *testing.T) {
		manager := fixtureUser(withID("manager"), withRole(domain.RoleManager))
		store := newFakeStore(manager, fixtureUser(withID("child"), withRole(domain.RoleUser), withManager(ptr("manager"))))
		result, err := newService(store, nil).Update(context.Background(), manager, "child",
			users.ManagedUserInput{Name: "Child", ManagerID: users.Present[*string](nil)})
		if err != nil || result.ManagerID == nil || *result.ManagerID != "manager" {
			t.Fatalf("got %+v, %v", result, err)
		}
	})
	t.Run("common users cannot update", func(t *testing.T) {
		_, err := newService(newFakeStore(), nil).Update(context.Background(), fixtureUser(withRole(domain.RoleUser)), rootID, users.ManagedUserInput{Name: "x"})
		assertAppError(t, err, http.StatusForbidden, "You do not have permission to manage users")
	})
}

func TestUserService_AssignManager(t *testing.T) {
	t.Run("allows administrators to assign an accessible manager", func(t *testing.T) {
		store := newFakeStore(fixtureUser(withID("child"), withRole(domain.RoleUser)), fixtureUser(withID("manager"), withRole(domain.RoleManager)))
		store.subtree = always
		result, err := newService(store, nil).AssignManager(context.Background(), fixtureUser(), "child", ptr("manager"))
		if err != nil || result.ManagerID == nil || *result.ManagerID != "manager" {
			t.Fatalf("got %+v, %v", result, err)
		}
	})
	t.Run("removes the manager with null", func(t *testing.T) {
		store := newFakeStore(fixtureUser(withID("child"), withRole(domain.RoleUser), withManager(ptr(rootID))))
		store.subtree = always
		result, err := newService(store, nil).AssignManager(context.Background(), fixtureUser(), "child", nil)
		if err != nil || result.ManagerID != nil {
			t.Fatalf("got %+v, %v", result, err)
		}
	})
	cases := []struct {
		name      string
		actor     domain.User
		target    domain.User
		managerID *string
		status    int
		message   string
	}{
		{"only administrators", fixtureUser(withRole(domain.RoleManager)), fixtureUser(withID("child")), nil, http.StatusForbidden, "Only administrators can assign managers"},
		{"administrators cannot have a manager", fixtureUser(), fixtureUser(withID("child")), ptr(rootID), http.StatusBadRequest, "Administrators cannot have a manager"},
		{"not its own manager", fixtureUser(), fixtureUser(withID("child"), withRole(domain.RoleUser)), ptr("child"), http.StatusBadRequest, "A user cannot be their own manager"},
		{"manager role required", fixtureUser(), fixtureUser(withID("child"), withRole(domain.RoleUser)), ptr("plain"), http.StatusBadRequest, "Assigned manager must have MANAGER or ADMIN role"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			store := newFakeStore(testCase.target, fixtureUser(withID("plain"), withRole(domain.RoleUser)))
			store.subtree = always
			_, err := newService(store, nil).AssignManager(context.Background(), testCase.actor, testCase.target.ID, testCase.managerID)
			assertAppError(t, err, testCase.status, testCase.message)
		})
	}
}

func TestUserResponse_JSONMatchesTS(t *testing.T) {
	user := fixtureUser(withManager(ptr("m")), func(user *domain.User) { user.ManagerName = ptr("Boss") })
	body, err := domain.MarshalJSON(users.ToResponse(user))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"id":"` + rootID + `","name":"Root","email":"root@example.com","role":"ADMIN","managerId":"m","managerName":"Boss","createdById":null,` +
		`"workStartDate":"2026-07-01","dailyWorkloadMinutes":480,"standardEntryTime":"08:00","standardExitTime":"17:00",` +
		`"lunchEnabled":true,"lunchDurationMinutes":60,"workDays":["MONDAY","TUESDAY","WEDNESDAY","THURSDAY","FRIDAY"],"deactivatedAt":null}`
	if string(body) != want {
		t.Fatalf("got  %s\nwant %s", body, want)
	}
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil || len(decoded) != 15 {
		t.Fatalf("decoded %v, %v", decoded, err)
	}
}

const childID = "00000000-0000-4000-8000-000000000002"

func deactivationTarget() domain.User {
	return fixtureUser(withID(childID), withRole(domain.RoleUser), func(user *domain.User) {
		user.CreatedByID = ptr(rootID)
		user.Name = "Ana"
		user.Email = "ana@example.com"
	})
}

func deactivationRepos(modify ...func(*fakeStore)) (*users.Service, *fakeStore, *fakeRevoker) {
	store := newFakeStore(deactivationTarget())
	store.subtree = always
	for _, apply := range modify {
		apply(store)
	}
	revoker := &fakeRevoker{}
	return newService(store, revoker), store, revoker
}

// Ports "User deactivation characterization" of backend/tests/service-characterization.test.ts.
func TestUserDeactivationCharacterization(t *testing.T) {
	ctx := context.Background()

	t.Run("lets an admin deactivate someone in their creation tree and revokes every session", func(t *testing.T) {
		service, store, revoker := deactivationRepos()
		result, err := service.Deactivate(ctx, fixtureUser(), childID)
		if err != nil {
			t.Fatal(err)
		}
		if len(store.subtreeArgs) != 1 || store.subtreeArgs[0] != [2]string{rootID, childID} {
			t.Fatalf("subtree %v", store.subtreeArgs)
		}
		if len(store.deactivatedArgs) != 1 || store.deactivatedArgs[0] != [2]any{childID, true} {
			t.Fatalf("setDeactivated %v", store.deactivatedArgs)
		}
		if len(revoker.refresh) != 1 || revoker.refresh[0] != childID ||
			len(revoker.revoked) != 1 || revoker.revoked[0] != childID ||
			len(revoker.passwordReset) != 1 || revoker.passwordReset[0] != childID {
			t.Fatalf("revokes %+v", revoker)
		}
		if result.DeactivatedAt == nil || *result.DeactivatedAt != domain.ISO(characterizationNow) {
			t.Fatalf("deactivatedAt %v", result.DeactivatedAt)
		}
	})

	t.Run("forbids deactivating anyone outside the admin creation tree (another organization or the admin who created them)", func(t *testing.T) {
		service, store, _ := deactivationRepos(func(store *fakeStore) { store.subtree = func(string, string) bool { return false } })
		_, err := service.Deactivate(ctx, fixtureUser(), childID)
		assertAppError(t, err, http.StatusForbidden, "You do not have permission to access this user")
		if len(store.deactivatedArgs) != 0 {
			t.Fatal("setDeactivated must not be called")
		}
	})

	t.Run("allows only administrators to deactivate or reactivate", func(t *testing.T) {
		service, store, _ := deactivationRepos()
		_, err := service.Deactivate(ctx, fixtureUser(withRole(domain.RoleManager)), childID)
		assertAppError(t, err, http.StatusForbidden, "Only administrators can deactivate users")
		_, err = service.Reactivate(ctx, fixtureUser(withRole(domain.RoleUser)), childID)
		assertAppError(t, err, http.StatusForbidden, "Only administrators can reactivate users")
		if len(store.deactivatedArgs) != 0 {
			t.Fatal("setDeactivated must not be called")
		}
	})

	t.Run("prevents an admin from deactivating their own account", func(t *testing.T) {
		service, _, _ := deactivationRepos()
		_, err := service.Deactivate(ctx, fixtureUser(), fixtureUser().ID)
		assertAppError(t, err, http.StatusBadRequest, "You cannot deactivate your own account")
	})

	t.Run("requires the team to be reassigned before deactivating a manager", func(t *testing.T) {
		service, store, _ := deactivationRepos(func(store *fakeStore) { store.activeReports = 2 })
		_, err := service.Deactivate(ctx, fixtureUser(), childID)
		assertAppError(t, err, http.StatusConflict, "Reassign this user team before deactivating")
		if len(store.deactivatedArgs) != 0 {
			t.Fatal("setDeactivated must not be called")
		}
	})

	t.Run("reactivates a deactivated user inside the tree", func(t *testing.T) {
		target := deactivationTarget()
		target.DeactivatedAt = &characterizationNow
		service, store, _ := deactivationRepos(func(store *fakeStore) { store.byID[childID] = target })
		result, err := service.Reactivate(ctx, fixtureUser(), childID)
		if err != nil {
			t.Fatal(err)
		}
		if len(store.deactivatedArgs) != 1 || store.deactivatedArgs[0] != [2]any{childID, false} {
			t.Fatalf("setDeactivated %v", store.deactivatedArgs)
		}
		if result.DeactivatedAt != nil {
			t.Fatalf("deactivatedAt %v", result.DeactivatedAt)
		}
	})

	t.Run("rejects a deactivated manager when assigning a team", func(t *testing.T) {
		manager := fixtureUser(withID(childID), withRole(domain.RoleManager), func(user *domain.User) { user.DeactivatedAt = &characterizationNow })
		employee := fixtureUser(withID("00000000-0000-4000-8000-000000000003"), withRole(domain.RoleUser))
		store := newFakeStore(manager, employee)
		store.subtree = always
		_, err := newService(store, nil).AssignManager(ctx, fixtureUser(), employee.ID, ptr(childID))
		assertAppError(t, err, http.StatusBadRequest, "Assigned manager is deactivated")
	})

	t.Run("rejects an already deactivated account", func(t *testing.T) {
		target := deactivationTarget()
		target.DeactivatedAt = &characterizationNow
		service, store, _ := deactivationRepos(func(store *fakeStore) { store.byID[childID] = target })
		_, err := service.Deactivate(ctx, fixtureUser(), childID)
		assertAppError(t, err, http.StatusConflict, "User is already deactivated")
		if len(store.deactivatedArgs) != 0 {
			t.Fatal("setDeactivated must not be called")
		}
	})

	t.Run("rejects reactivating an already active account", func(t *testing.T) {
		service, store, _ := deactivationRepos()
		_, err := service.Reactivate(ctx, fixtureUser(), childID)
		assertAppError(t, err, http.StatusConflict, "User is already active")
		if len(store.deactivatedArgs) != 0 {
			t.Fatal("setDeactivated must not be called")
		}
	})
}
