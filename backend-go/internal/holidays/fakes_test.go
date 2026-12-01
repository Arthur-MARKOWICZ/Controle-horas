package holidays_test

import (
	"context"
	"sync"
	"time"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidays"
	"controle-horas/backend-go/internal/testutil"
)

const (
	rootID     = "00000000-0000-4000-8000-00000000000a"
	managerID  = "00000000-0000-4000-8000-00000000000b"
	employeeID = "00000000-0000-4000-8000-00000000000c"
	outsiderID = "00000000-0000-4000-8000-00000000000d"
)

var syncedAt = testutil.MustTime("2026-09-10T09:00:00Z")

var nationalHoliday = holidays.ProvidedHoliday{
	Date: "2026-09-07", Name: "Independência do Brasil", ExternalKey: "Independence Day", Scope: domain.ScopeNational,
}

func user(modify ...func(*domain.User)) domain.User {
	created := testutil.MustTime("2026-01-01T00:00:00Z")
	value := domain.User{
		ID: rootID, Name: "Root", Email: "root@example.com", PasswordHash: "hash", Role: domain.RoleAdmin,
		DailyWorkloadMinutes: 480, StandardEntryTime: testutil.Ptr("08:00"), StandardExitTime: testutil.Ptr("17:00"),
		LunchEnabled: true, LunchDurationMinutes: 60,
		WorkDays:  []domain.WorkDay{domain.Monday, domain.Tuesday, domain.Wednesday, domain.Thursday, domain.Friday},
		CreatedAt: created, UpdatedAt: created,
	}
	for _, apply := range modify {
		apply(&value)
	}
	return value
}

// fakeStore implements holidays.Store and holidays.SyncStore. Every call is recorded.
type fakeStore struct {
	mutex sync.Mutex

	yearSyncs     []holidays.YearSync
	yearSyncsErr  error
	replaceResult holidays.YearSync
	replaceErr    error
	resolved      []holidays.ResolvedHoliday
	resolvedErr   error
	holiday       *domain.Holiday
	rules         []holidays.Rule
	rule          *holidays.Rule
	upserted      []holidays.Rule
	created       domain.Holiday
	createErr     error
	deleteManual  *bool
	deleteRuleErr error

	yearSyncCalls     [][]int
	replaceCalls      []replaceCall
	failureCalls      []failureCall
	resolvedCalls     [][]string
	findRulesCalls    []findRulesCall
	upsertCalls       [][]holidays.RuleRecord
	deleteRuleCalls   [][2]string
	createManualCalls []holidays.ManualHolidayRecord
	deleteManualCalls [][2]string
}

type replaceCall struct {
	countryCode string
	year        int
	holidays    []holidays.ProvidedHoliday
	force       bool
}

type failureCall struct {
	countryCode string
	year        int
	message     string
}

type findRulesCall struct {
	organizationID string
	userIDs        []string
}

func newFakeStore() *fakeStore {
	return &fakeStore{replaceResult: holidays.YearSync{Year: 2026, Status: holidays.SyncSuccess, HolidayCount: 1, SyncedAt: syncedAt}}
}

func (f *fakeStore) FindHolidayYearSyncs(_ context.Context, _ string, years []int) ([]holidays.YearSync, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.yearSyncCalls = append(f.yearSyncCalls, append([]int(nil), years...))
	return f.yearSyncs, f.yearSyncsErr
}

func (f *fakeStore) ReplaceSyncedHolidayYear(_ context.Context, countryCode string, year int, provided []holidays.ProvidedHoliday, force bool) (holidays.YearSync, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.replaceCalls = append(f.replaceCalls, replaceCall{countryCode, year, provided, force})
	return f.replaceResult, f.replaceErr
}

func (f *fakeStore) RecordHolidaySyncFailure(_ context.Context, countryCode string, year int, message string) error {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.failureCalls = append(f.failureCalls, failureCall{countryCode, year, message})
	return nil
}

func (f *fakeStore) FindResolvedHolidays(_ context.Context, countryCode, organizationID, userID, startDate, endDate string) ([]holidays.ResolvedHoliday, error) {
	f.resolvedCalls = append(f.resolvedCalls, []string{countryCode, organizationID, userID, startDate, endDate})
	return f.resolved, f.resolvedErr
}

func (f *fakeStore) FindHolidayByID(_ context.Context, _ string) (*domain.Holiday, error) {
	return f.holiday, nil
}

func (f *fakeStore) FindHolidayRules(_ context.Context, organizationID string, userIDs []string) ([]holidays.Rule, error) {
	f.findRulesCalls = append(f.findRulesCalls, findRulesCall{organizationID, userIDs})
	return f.rules, nil
}

func (f *fakeStore) FindHolidayRuleByID(_ context.Context, _ string) (*holidays.Rule, error) {
	return f.rule, nil
}

func (f *fakeStore) UpsertHolidayRules(_ context.Context, inputs []holidays.RuleRecord) ([]holidays.Rule, error) {
	f.upsertCalls = append(f.upsertCalls, inputs)
	return f.upserted, nil
}

func (f *fakeStore) DeleteHolidayRule(_ context.Context, id, organizationID string) (bool, error) {
	f.deleteRuleCalls = append(f.deleteRuleCalls, [2]string{id, organizationID})
	return true, f.deleteRuleErr
}

func (f *fakeStore) CreateManualHoliday(_ context.Context, input holidays.ManualHolidayRecord) (domain.Holiday, error) {
	f.createManualCalls = append(f.createManualCalls, input)
	return f.created, f.createErr
}

func (f *fakeStore) DeleteManualHoliday(_ context.Context, id, organizationID string) (bool, error) {
	f.deleteManualCalls = append(f.deleteManualCalls, [2]string{id, organizationID})
	if f.deleteManual != nil {
		return *f.deleteManual, nil
	}
	return true, nil
}

// fakeUsers mirrors UserRepository + UserService.requireAccess as the TS tests wire them.
type fakeUsers struct {
	byID    map[string]domain.User
	subtree func(root, target string) bool
	rootOf  func(id string) string
	team    []domain.User
}

func newFakeUsers() *fakeUsers {
	return &fakeUsers{
		byID:    map[string]domain.User{},
		subtree: func(string, string) bool { return false },
		rootOf:  func(string) string { return rootID },
	}
}

func (f *fakeUsers) FindOrganizationRootID(_ context.Context, userID string) (*string, error) {
	root := f.rootOf(userID)
	if root == "" {
		return nil, nil
	}
	return &root, nil
}

func (f *fakeUsers) ListManagerTeam(_ context.Context, _ string) ([]domain.User, error) {
	return f.team, nil
}

// RequireAccess ports UserService.requireAccess/canAccess.
func (f *fakeUsers) RequireAccess(_ context.Context, actor domain.User, targetID string) (domain.User, error) {
	target, ok := f.byID[targetID]
	if !ok {
		return domain.User{}, apperr.NotFound("User not found")
	}
	allowed := actor.ID == target.ID ||
		(actor.Role == domain.RoleAdmin && f.subtree(actor.ID, target.ID)) ||
		(actor.Role == domain.RoleManager && target.ManagerID != nil && *target.ManagerID == actor.ID)
	if !allowed {
		return domain.User{}, apperr.ForbiddenWithMessage("You do not have permission to access this user")
	}
	return target, nil
}

type fakeProvider struct {
	mutex  sync.Mutex
	result []holidays.ProvidedHoliday
	err    error
	calls  []int
}

func newFakeProvider() *fakeProvider {
	return &fakeProvider{result: []holidays.ProvidedHoliday{nationalHoliday}}
}

func (f *fakeProvider) FetchYear(_ context.Context, year int, countryCode string) ([]holidays.ProvidedHoliday, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	if countryCode != "BR" {
		panic("unexpected country " + countryCode)
	}
	f.calls = append(f.calls, year)
	return f.result, f.err
}

func (f *fakeProvider) callCount() int {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return len(f.calls)
}

type harness struct {
	store    *fakeStore
	users    *fakeUsers
	provider *fakeProvider
	clock    *clock.Fake
	service  *holidays.Service
}

func newHarness() *harness {
	h := &harness{store: newFakeStore(), users: newFakeUsers(), provider: newFakeProvider(), clock: clock.NewFake(time.UnixMilli(0))}
	h.rebuild()
	return h
}

// rebuild recreates the service (fresh resolver cache and cooldowns) over the same fakes.
func (h *harness) rebuild() {
	sync := holidays.NewSyncService(h.store, h.provider, h.clock, nil)
	h.service = holidays.NewService(h.store, h.users, h.users, holidays.NewOrganizationResolver(h.users), sync, "BR")
}
