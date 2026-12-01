package users_test

import (
	"context"
	"net/http"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"controle-horas/backend-go/internal/database"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/users"
)

type noBiometrics struct{}

func (noBiometrics) RevokeAllRefreshTokens(context.Context, string) error        { return nil }
func (noBiometrics) RevokeAllBiometricCredentials(context.Context, string) error { return nil }
func (noBiometrics) RevokeAllPasswordResetTokens(context.Context, string) error  { return nil }

func TestRepository_CreateAndFindUser(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := context.Background()
	repository := users.NewRepository(db)
	root := testutil.InsertUser(t, db, testutil.ScheduledUser())

	created, err := repository.CreateUser(ctx, users.NewUser{
		Name: "Child", Email: "child@example.com", PasswordHash: "hash", Role: domain.RoleUser,
		ManagerID: &root.ID, CreatedByID: &root.ID, WorkStartDate: ptr("2026-07-01"), DailyWorkloadMinutes: 480,
		StandardEntryTime: ptr("08:00"), StandardExitTime: ptr("17:00"), LunchEnabled: true, LunchDurationMinutes: 60,
		WorkDays: []domain.WorkDay{domain.Monday, domain.Friday},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.StandardEntryTime == nil || *created.StandardEntryTime != "08:00:00" || *created.WorkStartDate != "2026-07-01" ||
		created.ManagerName == nil || *created.ManagerName != root.Name || len(created.WorkDays) != 2 {
		t.Fatalf("created %+v", created)
	}
	var versions int
	var versionDays string
	if err := db.QueryRow(ctx, `SELECT count(*), max(work_days) FROM user_work_schedule_versions WHERE user_id=$1 AND effective_from = DATE '0001-01-01'`, created.ID).
		Scan(&versions, &versionDays); err != nil || versions != 1 || versionDays != "MONDAY,FRIDAY" {
		t.Fatalf("versions %d %q %v", versions, versionDays, err)
	}

	byEmail, err := repository.FindUserByEmail(ctx, "child@example.com")
	if err != nil || byEmail == nil || byEmail.ID != created.ID {
		t.Fatalf("by email %+v %v", byEmail, err)
	}
	missing, err := repository.FindUserByEmail(ctx, "nobody@example.com")
	if err != nil || missing != nil {
		t.Fatalf("missing %+v %v", missing, err)
	}
	exists, err := repository.EmailExists(ctx, "child@example.com")
	if err != nil || !exists {
		t.Fatalf("exists %v %v", exists, err)
	}

	_, err = repository.CreateUser(ctx, users.NewUser{Name: "Dup", Email: "child@example.com", PasswordHash: "h", Role: domain.RoleUser})
	assertAppError(t, err, http.StatusConflict, "Email is already registered")

	empty, err := repository.CreateUser(ctx, users.NewUser{Name: "Empty", Email: "empty@example.com", PasswordHash: "h", Role: domain.RoleAdmin, WorkDays: []domain.WorkDay{}})
	if err != nil {
		t.Fatal(err)
	}
	var stored *string
	if err := db.QueryRow(ctx, `SELECT work_days FROM users WHERE id=$1`, empty.ID).Scan(&stored); err != nil || stored == nil || *stored != "" {
		t.Fatalf("createUser must store '' for empty work days, got %v %v", stored, err)
	}
}

func TestRepository_SaveUserVersionsWorkDays(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := context.Background()
	repository := users.NewRepository(db)
	user := testutil.InsertUser(t, db, testutil.ScheduledUser())

	user.Name = "Renamed"
	saved, err := repository.SaveUser(ctx, user)
	if err != nil || saved.Name != "Renamed" {
		t.Fatalf("saved %+v %v", saved, err)
	}
	countVersions := func() int {
		var count int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM user_work_schedule_versions WHERE user_id=$1`, user.ID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	if countVersions() != 1 {
		t.Fatal("unchanged work days must not create a version")
	}

	saved.WorkDays = []domain.WorkDay{domain.Saturday}
	if _, err := repository.SaveUser(ctx, saved); err != nil {
		t.Fatal(err)
	}
	saved.WorkDays = []domain.WorkDay{domain.Sunday}
	if _, err := repository.SaveUser(ctx, saved); err != nil {
		t.Fatal(err)
	}
	var effectiveTomorrow bool
	var days string
	if err := db.QueryRow(ctx,
		`SELECT effective_from = (NOW() AT TIME ZONE 'America/Sao_Paulo')::DATE + 1, work_days
		   FROM user_work_schedule_versions WHERE user_id=$1 ORDER BY effective_from DESC LIMIT 1`, user.ID).
		Scan(&effectiveTomorrow, &days); err != nil {
		t.Fatal(err)
	}
	if countVersions() != 2 || !effectiveTomorrow || days != "SUNDAY" {
		t.Fatalf("versions %d tomorrow %v days %q", countVersions(), effectiveTomorrow, days)
	}

	saved.WorkDays = []domain.WorkDay{}
	cleared, err := repository.SaveUser(ctx, saved)
	if err != nil || len(cleared.WorkDays) != 0 || cleared.WorkDays == nil {
		t.Fatalf("cleared %+v %v", cleared, err)
	}
	var stored *string
	if err := db.QueryRow(ctx, `SELECT work_days FROM users WHERE id=$1`, user.ID).Scan(&stored); err != nil || stored != nil {
		t.Fatalf("saveUser must store NULL for empty work days, got %v %v", stored, err)
	}

	other := testutil.InsertUser(t, db, testutil.ScheduledUser())
	other.Email = user.Email
	_, err = repository.SaveUser(ctx, other)
	assertAppError(t, err, http.StatusConflict, "Email is already registered")
}

// organization builds two independent trees:
//
//	rootA (ADMIN) ─ creates ─ adminA2 (ADMIN) ─ creates ─ userA3 (USER, manager managerA)
//	      └──────── creates ─ managerA (MANAGER, manager rootA) and userA1 (USER, manager managerA)
//	rootB (ADMIN) ─ creates ─ userB1 (USER, manager rootB)
type organization struct {
	rootA, adminA2, managerA, userA1, userA3, rootB, userB1 domain.User
}

func buildOrganizations(t *testing.T, db database.DBTX) organization {
	t.Helper()
	insert := func(name string, role domain.UserRole, createdBy, manager *domain.User) domain.User {
		params := testutil.ScheduledUser()
		params.Name, params.Role = name, role
		if createdBy != nil {
			params.CreatedByID = &createdBy.ID
		}
		if manager != nil {
			params.ManagerID = &manager.ID
		}
		return testutil.InsertUser(t, db, params)
	}
	var org organization
	org.rootA = insert("A Root", domain.RoleAdmin, nil, nil)
	org.adminA2 = insert("A Sub admin", domain.RoleAdmin, &org.rootA, nil)
	org.managerA = insert("A Manager", domain.RoleManager, &org.rootA, &org.rootA)
	org.userA1 = insert("A User one", domain.RoleUser, &org.rootA, &org.managerA)
	org.userA3 = insert("A User three", domain.RoleUser, &org.adminA2, &org.managerA)
	org.rootB = insert("B Root", domain.RoleAdmin, nil, nil)
	org.userB1 = insert("B User", domain.RoleUser, &org.rootB, &org.rootB)
	return org
}

func responseIDs(list []users.UserResponse) []string {
	result := make([]string, len(list))
	for index, user := range list {
		result[index] = user.ID
	}
	return result
}

func TestPermissions_AcrossOrganizationTrees(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := context.Background()
	org := buildOrganizations(t, db)
	service := users.NewService(users.NewRepository(db), noBiometrics{}, bcrypt.MinCost)

	cases := []struct {
		name   string
		actor  domain.User
		target domain.User
		status int // 0 = allowed
	}{
		{"root admin reaches its whole tree", org.rootA, org.userA3, 0},
		{"root admin reaches a sub admin", org.rootA, org.adminA2, 0},
		{"sub admin reaches what it created", org.adminA2, org.userA3, 0},
		{"sub admin does not reach its creator", org.adminA2, org.rootA, http.StatusForbidden},
		{"sub admin does not reach siblings", org.adminA2, org.userA1, http.StatusForbidden},
		{"manager reaches its direct reports", org.managerA, org.userA3, 0},
		{"manager does not reach its own manager", org.managerA, org.rootA, http.StatusForbidden},
		{"user reaches only itself", org.userA1, org.userA1, 0},
		{"user does not reach a colleague", org.userA1, org.userA3, http.StatusForbidden},
		{"cross organization admin", org.rootA, org.rootB, http.StatusForbidden},
		{"cross organization user", org.rootA, org.userB1, http.StatusForbidden},
		{"cross organization reverse", org.rootB, org.userA1, http.StatusForbidden},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			target, err := service.RequireAccess(ctx, testCase.actor, testCase.target.ID)
			if testCase.status == 0 {
				if err != nil || target.ID != testCase.target.ID {
					t.Fatalf("got %+v, %v", target, err)
				}
				return
			}
			assertAppError(t, err, testCase.status, "You do not have permission to access this user")
		})
	}

	t.Run("lists isolate the trees", func(t *testing.T) {
		rootList, err := service.List(ctx, org.rootA)
		if err != nil {
			t.Fatal(err)
		}
		// ORDER BY name: "A Manager", "A Root", "A Sub admin", "A User one", "A User three".
		want := []string{org.managerA.ID, org.rootA.ID, org.adminA2.ID, org.userA1.ID, org.userA3.ID}
		if got := responseIDs(rootList); !equalStrings(got, want) {
			t.Fatalf("root list %v, want %v", got, want)
		}
		subList, _ := service.List(ctx, org.adminA2)
		if got := responseIDs(subList); !equalStrings(got, []string{org.adminA2.ID, org.userA3.ID}) {
			t.Fatalf("sub admin list %v", got)
		}
		teamList, _ := service.List(ctx, org.managerA)
		if got := responseIDs(teamList); !equalStrings(got, []string{org.managerA.ID, org.userA1.ID, org.userA3.ID}) {
			t.Fatalf("manager list %v", got)
		}
		otherList, _ := service.List(ctx, org.rootB)
		if got := responseIDs(otherList); !equalStrings(got, []string{org.rootB.ID, org.userB1.ID}) {
			t.Fatalf("other organization list %v", got)
		}
		_, err = service.List(ctx, org.userA1)
		assertAppError(t, err, http.StatusForbidden, "You do not have permission to manage users")
	})

	t.Run("cannot assign a manager from another organization", func(t *testing.T) {
		_, err := service.AssignManager(ctx, org.rootA, org.userA1.ID, &org.rootB.ID)
		assertAppError(t, err, http.StatusForbidden, "You do not have permission to access this user")
		_, err = service.Create(ctx, org.rootA, users.ManagedUserInput{
			Name: "X", Email: users.Present("x@example.com"), Password: "Password123", Role: "USER", ManagerID: users.Present(&org.rootB.ID),
		})
		assertAppError(t, err, http.StatusForbidden, "You do not have permission to access this user")
	})

	t.Run("organization root", func(t *testing.T) {
		repository := users.NewRepository(db)
		root, err := repository.FindOrganizationRootID(ctx, org.userA3.ID)
		if err != nil || root == nil || *root != org.rootA.ID {
			t.Fatalf("root %v %v", root, err)
		}
		missing, err := repository.FindOrganizationRootID(ctx, "00000000-0000-4000-8000-0000000000ff")
		if err != nil || missing != nil {
			t.Fatalf("missing %v %v", missing, err)
		}
	})
}

func TestService_ManagedUserLifecycle(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := context.Background()
	org := buildOrganizations(t, db)
	service := users.NewService(users.NewRepository(db), noBiometrics{}, bcrypt.MinCost)

	created, err := service.Create(ctx, org.managerA, users.ManagedUserInput{
		Name: "  Ana'); DROP TABLE users; --  ", Email: users.Present(" NEW@Example.com "), Password: "Password123", Role: "USER",
		ScheduleInput: users.ScheduleInput{
			StandardEntryTime: users.Present(ptr("09:00")), StandardExitTime: users.Present(ptr("18:00")),
			LunchEnabled: users.Present(true), LunchDurationMinutes: users.Present(60),
			WorkDays: users.Present([]domain.WorkDay{domain.Monday}), WorkStartDate: users.Present(ptr("2026-08-01")),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Name != "Ana'); DROP TABLE users; --" || created.Email != "new@example.com" || *created.ManagerID != org.managerA.ID ||
		*created.CreatedByID != org.managerA.ID || *created.ManagerName != "A Manager" || created.DailyWorkloadMinutes != 480 ||
		*created.StandardEntryTime != "09:00:00" || *created.WorkStartDate != "2026-08-01" {
		t.Fatalf("created %+v", created)
	}

	updated, err := service.Update(ctx, org.rootA, created.ID, users.ManagedUserInput{
		Name: "Ana", Role: "MANAGER", ManagerID: users.Present(&org.rootA.ID),
		ScheduleInput: users.ScheduleInput{LunchEnabled: users.Present(false)},
	})
	if err != nil || updated.Role != domain.RoleManager || *updated.ManagerID != org.rootA.ID || updated.DailyWorkloadMinutes != 540 {
		t.Fatalf("updated %+v %v", updated, err)
	}

	schedule, err := service.UpdateOwnSchedule(ctx, org.userA1, users.ScheduleInput{
		StandardEntryTime: users.Present[*string](nil), StandardExitTime: users.Present[*string](nil), WorkDays: users.Present([]domain.WorkDay{}),
	})
	if err != nil || schedule.DailyWorkloadMinutes != 0 || schedule.StandardEntryTime != nil || len(schedule.WorkDays) != 0 {
		t.Fatalf("schedule %+v %v", schedule, err)
	}
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func TestRepository_SetDeactivatedAndCountActiveDirectReports(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := context.Background()
	repository := users.NewRepository(db)
	manager := testutil.InsertUser(t, db, testutil.ScheduledUser())
	activeParams := testutil.ScheduledUser()
	activeParams.Role, activeParams.ManagerID, activeParams.CreatedByID = domain.RoleUser, &manager.ID, &manager.ID
	active := testutil.InsertUser(t, db, activeParams)
	deactivatedParams := testutil.ScheduledUser()
	deactivatedParams.Role, deactivatedParams.ManagerID, deactivatedParams.CreatedByID = domain.RoleUser, &manager.ID, &manager.ID
	deactivatedParams.DeactivatedAt = testutil.Ptr(testutil.MustTime("2026-07-14T15:00:00Z"))
	_ = testutil.InsertUser(t, db, deactivatedParams)

	count, err := repository.CountActiveDirectReports(ctx, manager.ID)
	if err != nil || count != 1 {
		t.Fatalf("active reports %d %v", count, err)
	}

	saved, err := repository.SetDeactivated(ctx, active.ID, true)
	if err != nil || saved.DeactivatedAt == nil {
		t.Fatalf("deactivate %+v %v", saved, err)
	}
	again, err := repository.SetDeactivated(ctx, active.ID, true)
	if err != nil || again.DeactivatedAt == nil || !again.DeactivatedAt.Equal(*saved.DeactivatedAt) {
		t.Fatalf("COALESCE must keep the original timestamp %+v %+v %v", saved.DeactivatedAt, again.DeactivatedAt, err)
	}
	count, err = repository.CountActiveDirectReports(ctx, manager.ID)
	if err != nil || count != 0 {
		t.Fatalf("after deactivating the last report %d %v", count, err)
	}

	reactivated, err := repository.SetDeactivated(ctx, active.ID, false)
	if err != nil || reactivated.DeactivatedAt != nil {
		t.Fatalf("reactivate %+v %v", reactivated, err)
	}
	count, err = repository.CountActiveDirectReports(ctx, manager.ID)
	if err != nil || count != 1 {
		t.Fatalf("after reactivate %d %v", count, err)
	}
}

func TestService_DeactivatesAndReactivatesOnlyAccountsInsideTheAdminCreationTree(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := context.Background()
	org := buildOrganizations(t, db)
	service := users.NewService(users.NewRepository(db), noBiometrics{}, bcrypt.MinCost)

	_, err := service.Deactivate(ctx, org.rootB, org.userA3.ID)
	assertAppError(t, err, http.StatusForbidden, "You do not have permission to access this user")
	_, err = service.Deactivate(ctx, org.adminA2, org.rootA.ID)
	assertAppError(t, err, http.StatusForbidden, "You do not have permission to access this user")
	_, err = service.Deactivate(ctx, org.rootA, org.rootA.ID)
	assertAppError(t, err, http.StatusBadRequest, "You cannot deactivate your own account")
	_, err = service.Deactivate(ctx, org.rootA, org.managerA.ID)
	assertAppError(t, err, http.StatusConflict, "Reassign this user team before deactivating")

	deactivated, err := service.Deactivate(ctx, org.rootA, org.userA3.ID)
	if err != nil || deactivated.DeactivatedAt == nil {
		t.Fatalf("grandchild %+v %v", deactivated, err)
	}
	listed, err := service.List(ctx, org.rootA)
	if err != nil {
		t.Fatal(err)
	}
	var listedAt *string
	for _, user := range listed {
		if user.ID == org.userA3.ID {
			listedAt = user.DeactivatedAt
		}
	}
	if listedAt == nil {
		t.Fatal("list must include deactivatedAt")
	}

	reactivated, err := service.Reactivate(ctx, org.rootA, org.userA3.ID)
	if err != nil || reactivated.DeactivatedAt != nil {
		t.Fatalf("reactivate %+v %v", reactivated, err)
	}
}
