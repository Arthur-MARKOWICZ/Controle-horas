package holidays_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidaycal"
	"controle-horas/backend-go/internal/holidays"
	"controle-horas/backend-go/internal/testutil"
)

// Ports backend/tests/holiday-service.test.ts (HolidayService + HolidaySyncService with fakes).

var _ holidaycal.Source = (*holidays.Service)(nil)

var ctx = context.Background()

func TestService_PeriodValidation(t *testing.T) {
	cases := []struct {
		name, start, end, message string
	}{
		{"rejects dates outside YYYY-MM-DD", "07/09/2026", "2026-09-30", "startDate and endDate are required in YYYY-MM-DD format."},
		{"rejects a malformed end date", "2026-09-01", "2026-9-30", "startDate and endDate are required in YYYY-MM-DD format."},
		{"rejects an inverted period", "2026-09-30", "2026-09-01", "startDate must be less than or equal to endDate."},
		{"rejects a period longer than a year so a single request cannot fan out to many provider calls", "2020-01-01", "2026-12-31", "The period must not exceed 366 days."},
		{"rejects a period of 367 days", "2024-01-01", "2025-01-01", "The period must not exceed 366 days."},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			h := newHarness()
			_, err := h.service.Calendar(ctx, user(), testCase.start, testCase.end)
			requireAppError(t, err, http.StatusBadRequest, testCase.message)
			if h.provider.callCount() != 0 {
				t.Fatal("provider reached before validation")
			}
		})
	}

	t.Run("accepts a period of exactly the maximum length", func(t *testing.T) {
		for _, period := range [][2]string{{"2026-01-01", "2026-12-31"}, {"2024-01-01", "2024-12-31"}, {"2026-09-07", "2026-09-07"}} {
			result, err := newHarness().service.Calendar(ctx, user(), period[0], period[1])
			if err != nil {
				t.Fatal(err)
			}
			if result.Days == nil || result.StartDate != period[0] || result.EndDate != period[1] {
				t.Fatalf("result %+v", result)
			}
		}
	})
}

func resolvedRow(holiday domain.Holiday) holidays.ResolvedHoliday {
	return holidays.ResolvedHoliday{Holiday: holiday}
}

var independence = domain.Holiday{
	ID: "holiday-1", CountryCode: "BR", Date: "2026-09-07", Name: "Independência do Brasil",
	Scope: domain.ScopeNational, Source: domain.SourceNager,
}

func TestService_Calendar(t *testing.T) {
	t.Run("marks national holidays as days off", func(t *testing.T) {
		h := newHarness()
		h.store.resolved = []holidays.ResolvedHoliday{resolvedRow(independence)}
		result, err := h.service.Calendar(ctx, user(), "2026-09-01", "2026-09-30")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := domain.MarshalJSON(result.Days)
		want := `[{"holidayId":"holiday-1","date":"2026-09-07","holidayDate":"2026-09-07","name":"Independência do Brasil",` +
			`"scope":"NATIONAL","source":"NAGER","subdivisionCode":null,"dayOff":true,"kind":"HOLIDAY","ruleId":null,` +
			`"ruleObservedDate":null,"ruleBridgeDate":null}]`
		if string(body) != want {
			t.Fatalf("got %s", body)
		}
	})

	t.Run("reports state holidays without making them days off", func(t *testing.T) {
		h := newHarness()
		h.store.resolved = []holidays.ResolvedHoliday{resolvedRow(domain.Holiday{
			ID: "holiday-2", CountryCode: "BR", SubdivisionCode: testutil.Ptr("BR-SP"), Date: "2026-07-09",
			Name: "Revolução Constitucionalista", Scope: domain.ScopeSubdivision, Source: domain.SourceNager,
		})}
		result, err := h.service.Calendar(ctx, user(), "2026-07-01", "2026-07-31")
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Days) != 1 || result.Days[0].Scope != domain.ScopeSubdivision || result.Days[0].DayOff {
			t.Fatalf("days %+v", result.Days)
		}
	})

	t.Run("drops moved or bridged days that fall outside the requested window", func(t *testing.T) {
		h := newHarness()
		row := resolvedRow(independence)
		row.RuleID, row.RuleDayOff = testutil.Ptr("rule-1"), testutil.Ptr(true)
		row.RuleBridgeDate = testutil.Ptr("2026-10-05")
		h.store.resolved = []holidays.ResolvedHoliday{row}

		september, err := h.service.Calendar(ctx, user(), "2026-09-01", "2026-09-30")
		if err != nil {
			t.Fatal(err)
		}
		if len(september.Days) != 1 || september.Days[0].Date != "2026-09-07" || september.Days[0].RuleBridgeDate == nil {
			t.Fatalf("september %+v", september.Days)
		}
		october, err := h.service.Calendar(ctx, user(), "2026-10-01", "2026-10-31")
		if err != nil {
			t.Fatal(err)
		}
		if len(october.Days) != 1 || october.Days[0].Date != "2026-10-05" || october.Days[0].Kind != domain.KindBridge ||
			october.Days[0].HolidayDate != "2026-09-07" || !october.Days[0].DayOff {
			t.Fatalf("october %+v", october.Days)
		}
	})

	t.Run("calculates the calendar of the requested user inside their organization", func(t *testing.T) {
		h := newHarness()
		employee := user(func(u *domain.User) { u.ID, u.CreatedByID = "user-1", testutil.Ptr(rootID) })
		if _, err := h.service.Calendar(ctx, employee, "2026-09-01", "2026-09-30"); err != nil {
			t.Fatal(err)
		}
		want := [][]string{{"BR", rootID, "user-1", "2026-09-01", "2026-09-30"}}
		if !reflect.DeepEqual(h.store.resolvedCalls, want) {
			t.Fatalf("calls %v", h.store.resolvedCalls)
		}
	})

	t.Run("propagates a failure to read the sync state", func(t *testing.T) {
		h := newHarness()
		boom := errors.New("boom")
		h.store.yearSyncsErr = boom
		if _, err := h.service.Calendar(ctx, user(), "2026-09-01", "2026-09-30"); !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestSyncService(t *testing.T) {
	t.Run("fetches a year that was never synchronized", func(t *testing.T) {
		h := newHarness()
		if _, err := h.service.Calendar(ctx, user(), "2026-09-01", "2026-09-30"); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(h.provider.calls, []int{2026}) {
			t.Fatalf("calls %v", h.provider.calls)
		}
		if len(h.store.replaceCalls) != 1 || h.store.replaceCalls[0].force || h.store.replaceCalls[0].countryCode != "BR" {
			t.Fatalf("replace %+v", h.store.replaceCalls)
		}
	})

	t.Run("does not fetch a year that already succeeded", func(t *testing.T) {
		h := newHarness()
		h.store.yearSyncs = []holidays.YearSync{{Year: 2026, Status: holidays.SyncSuccess, HolidayCount: 12, SyncedAt: syncedAt}}
		if _, err := h.service.Calendar(ctx, user(), "2026-09-01", "2026-09-30"); err != nil {
			t.Fatal(err)
		}
		if h.provider.callCount() != 0 {
			t.Fatalf("calls %v", h.provider.calls)
		}
	})

	t.Run("retries a year whose previous attempt failed", func(t *testing.T) {
		h := newHarness()
		h.store.yearSyncs = []holidays.YearSync{{Year: 2026, Status: holidays.SyncFailed, SyncedAt: syncedAt}}
		if _, err := h.service.Calendar(ctx, user(), "2026-09-01", "2026-09-30"); err != nil {
			t.Fatal(err)
		}
		if h.provider.callCount() != 1 {
			t.Fatalf("calls %v", h.provider.calls)
		}
	})

	t.Run("synchronizes every year a period spans", func(t *testing.T) {
		h := newHarness()
		if _, err := h.service.Calendar(ctx, user(), "2025-12-01", "2026-01-31"); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(h.provider.calls, []int{2025, 2026}) {
			t.Fatalf("calls %v", h.provider.calls)
		}
		if !reflect.DeepEqual(h.store.yearSyncCalls, [][]int{{2025, 2026}}) {
			t.Fatalf("sync lookups %v", h.store.yearSyncCalls)
		}
	})

	t.Run("serves an empty calendar instead of failing when the provider is down", func(t *testing.T) {
		h := newHarness()
		h.provider.err = apperr.ExternalService("provider down")
		result, err := h.service.Calendar(ctx, user(), "2026-09-01", "2026-09-30")
		if err != nil {
			t.Fatal(err)
		}
		if result.Days == nil || len(result.Days) != 0 {
			t.Fatalf("days %#v", result.Days)
		}
		if !reflect.DeepEqual(h.store.failureCalls, []failureCall{{"BR", 2026, "provider down"}}) {
			t.Fatalf("failures %+v", h.store.failureCalls)
		}
	})

	t.Run("holds off on a failed year until the cooldown expires", func(t *testing.T) {
		h := newHarness()
		h.provider.err = apperr.ExternalService("provider down")
		for range 2 {
			if _, err := h.service.Calendar(ctx, user(), "2026-09-01", "2026-09-30"); err != nil {
				t.Fatal(err)
			}
		}
		if h.provider.callCount() != 1 {
			t.Fatalf("calls %v", h.provider.calls)
		}
		h.clock.Advance(59_999 * time.Millisecond)
		if _, err := h.service.Calendar(ctx, user(), "2026-09-01", "2026-09-30"); err != nil {
			t.Fatal(err)
		}
		if h.provider.callCount() != 1 {
			t.Fatalf("retried inside the cooldown: %v", h.provider.calls)
		}
		h.clock.Advance(time.Millisecond)
		if _, err := h.service.Calendar(ctx, user(), "2026-09-01", "2026-09-30"); err != nil {
			t.Fatal(err)
		}
		if h.provider.callCount() != 2 {
			t.Fatalf("did not retry after the cooldown: %v", h.provider.calls)
		}
	})

	t.Run("a success clears the cooldown", func(t *testing.T) {
		h := newHarness()
		h.provider.err = apperr.ExternalService("provider down")
		if _, err := h.service.Calendar(ctx, user(), "2026-09-01", "2026-09-30"); err != nil {
			t.Fatal(err)
		}
		h.provider.err = nil
		if _, err := h.service.Sync(ctx, 2026); err != nil {
			t.Fatal(err)
		}
		if _, err := h.service.Calendar(ctx, user(), "2026-09-01", "2026-09-30"); err != nil {
			t.Fatal(err)
		}
		if h.provider.callCount() != 3 {
			t.Fatalf("calls %v", h.provider.calls)
		}
	})

	t.Run("wraps a non external failure as an external service error", func(t *testing.T) {
		h := newHarness()
		h.store.replaceErr = errors.New("database is down")
		_, err := h.service.Sync(ctx, 2026)
		requireAppError(t, err, http.StatusBadGateway, "database is down")
		if !reflect.DeepEqual(h.store.failureCalls, []failureCall{{"BR", 2026, "database is down"}}) {
			t.Fatalf("failures %+v", h.store.failureCalls)
		}
	})

	t.Run("reports provider failures to the administrator asking for a resync", func(t *testing.T) {
		h := newHarness()
		h.provider.err = apperr.ExternalService("provider down")
		_, err := h.service.Sync(ctx, 2026)
		requireAppError(t, err, http.StatusBadGateway, "provider down")
	})

	t.Run("forces the provider call on resync even when the year already succeeded", func(t *testing.T) {
		h := newHarness()
		h.store.yearSyncs = []holidays.YearSync{{Year: 2026, Status: holidays.SyncSuccess, HolidayCount: 12, SyncedAt: syncedAt}}
		result, err := h.service.Sync(ctx, 2026)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(h.provider.calls, []int{2026}) {
			t.Fatalf("calls %v", h.provider.calls)
		}
		want := []replaceCall{{"BR", 2026, []holidays.ProvidedHoliday{nationalHoliday}, true}}
		if !reflect.DeepEqual(h.store.replaceCalls, want) {
			t.Fatalf("replace %+v", h.store.replaceCalls)
		}
		if result != (domain.HolidaySyncResponse{Year: 2026, CountryCode: "BR", HolidayCount: 1, SyncedAt: "2026-09-10T09:00:00.000Z"}) {
			t.Fatalf("result %+v", result)
		}
	})

	t.Run("rejects a year outside the supported range", func(t *testing.T) {
		for _, year := range []int{1800, 1899, 2201} {
			_, err := newHarness().service.Sync(ctx, year)
			requireAppError(t, err, http.StatusBadRequest, "year must be between 1900 and 2200")
		}
		for _, year := range []int{1900, 2200} {
			if _, err := newHarness().service.Sync(ctx, year); err != nil {
				t.Fatalf("%d: %v", year, err)
			}
		}
	})
}

// rulesHarness reproduces rulesService() of the TS suite.
func rulesHarness() *harness {
	h := newHarness()
	h.store.holiday = &independence
	h.store.upserted = []holidays.Rule{savedRule()}
	h.users.byID[employeeID] = employee
	h.users.byID[managerID] = manager
	h.users.byID[outsiderID] = user(func(u *domain.User) { u.ID, u.Role = outsiderID, domain.RoleUser })
	h.users.subtree = func(root, target string) bool { return root == rootID && target != outsiderID }
	h.users.rootOf = func(id string) string {
		if id == outsiderID {
			return outsiderID
		}
		return rootID
	}
	return h
}

var (
	admin   = user()
	manager = user(func(u *domain.User) {
		u.ID, u.Name, u.Role, u.CreatedByID = managerID, "Manager", domain.RoleManager, testutil.Ptr(rootID)
	})
	subAdmin = user(func(u *domain.User) {
		u.ID, u.Name, u.Role, u.CreatedByID = employeeID, "Sub Admin", domain.RoleAdmin, testutil.Ptr(rootID)
	})
	employee = user(func(u *domain.User) {
		u.ID, u.Name, u.Role, u.ManagerID, u.CreatedByID = employeeID, "Employee", domain.RoleUser, testutil.Ptr(managerID), testutil.Ptr(managerID)
	})
)

func savedRule() holidays.Rule {
	created := testutil.MustTime("2026-09-01T00:00:00Z")
	return holidays.Rule{
		ID: "rule-1", OrganizationID: rootID, HolidayID: "holiday-1", HolidayDate: "2026-09-07",
		HolidayName: "Independência do Brasil", CreatedByID: testutil.Ptr(rootID), CreatedByName: "Root",
		CreatedAt: created, UpdatedAt: created,
	}
}

func orgWide(dayOff bool) holidays.RuleInput {
	return holidays.RuleInput{UserIDs: nil, DayOff: testutil.Ptr(dayOff)}
}

func forUsers(dayOff bool, ids ...string) holidays.RuleInput {
	return holidays.RuleInput{UserIDs: append([]string{}, ids...), DayOff: testutil.Ptr(dayOff)}
}

func TestService_Rules(t *testing.T) {
	t.Run("lets the root administrator create an organization-wide rule", func(t *testing.T) {
		h := rulesHarness()
		result, err := h.service.SaveRule(ctx, admin, "holiday-1", orgWide(false))
		if err != nil {
			t.Fatal(err)
		}
		want := []holidays.RuleRecord{{
			OrganizationID: rootID, HolidayID: "holiday-1", UserID: nil, DayOff: false,
			CreatedByID: rootID, CreatedByName: "Root",
		}}
		if !reflect.DeepEqual(h.store.upsertCalls, [][]holidays.RuleRecord{want}) {
			t.Fatalf("upsert %+v", h.store.upsertCalls)
		}
		body, _ := domain.MarshalJSON(result)
		wantBody := `[{"id":"rule-1","holidayId":"holiday-1","holidayDate":"2026-09-07","holidayName":"Independência do Brasil",` +
			`"userId":null,"userName":null,"dayOff":false,"observedDate":null,"bridgeDate":null,"notes":null,` +
			`"createdByName":"Root","createdAt":"2026-09-01T00:00:00.000Z","updatedAt":"2026-09-01T00:00:00.000Z"}]`
		if string(body) != wantBody {
			t.Fatalf("body %s", body)
		}
	})

	forbiddenOrgWide := []struct {
		name  string
		actor domain.User
	}{
		{"refuses an organization-wide rule from a manager", manager},
		{"refuses an organization-wide rule from a non-root administrator", subAdmin},
	}
	for _, testCase := range forbiddenOrgWide {
		t.Run(testCase.name, func(t *testing.T) {
			h := rulesHarness()
			_, err := h.service.SaveRule(ctx, testCase.actor, "holiday-1", orgWide(false))
			requireAppError(t, err, http.StatusForbidden, "Only the root administrator can manage organization-wide holiday rules")
			if len(h.store.upsertCalls) != 0 {
				t.Fatal("rule written")
			}
		})
	}

	t.Run("lets a manager create a rule for their own team member", func(t *testing.T) {
		h := rulesHarness()
		if _, err := h.service.SaveRule(ctx, manager, "holiday-1", forUsers(false, employeeID)); err != nil {
			t.Fatal(err)
		}
		records := h.store.upsertCalls[0]
		if len(records) != 1 || records[0].UserID == nil || *records[0].UserID != employeeID || records[0].CreatedByName != "Manager" {
			t.Fatalf("records %+v", records)
		}
	})

	t.Run("refuses a manager creating a rule for someone outside their team", func(t *testing.T) {
		_, err := rulesHarness().service.SaveRule(ctx, manager, "holiday-1", forUsers(false, outsiderID))
		requireAppError(t, err, http.StatusForbidden, "You do not have permission to access this user")
	})

	t.Run("refuses a rule for a user of another organization", func(t *testing.T) {
		h := rulesHarness()
		h.users.subtree = func(string, string) bool { return true }
		_, err := h.service.SaveRule(ctx, admin, "holiday-1", forUsers(false, outsiderID))
		requireAppError(t, err, http.StatusForbidden, "You do not have permission to access this user")
	})

	t.Run("refuses a rule for an unknown user", func(t *testing.T) {
		_, err := rulesHarness().service.SaveRule(ctx, admin, "holiday-1", forUsers(false, "missing"))
		requireAppError(t, err, http.StatusNotFound, "User not found")
	})

	t.Run("refuses rule management from a common user", func(t *testing.T) {
		h := rulesHarness()
		_, err := h.service.SaveRule(ctx, employee, "holiday-1", forUsers(false, employeeID))
		requireAppError(t, err, http.StatusForbidden, "Only administrators and managers can manage holiday rules")
		_, err = h.service.ListRules(ctx, employee)
		requireAppError(t, err, http.StatusForbidden, "Only administrators and managers can manage holiday rules")
		err = h.service.DeleteRule(ctx, employee, "rule-1")
		requireAppError(t, err, http.StatusForbidden, "Only administrators and managers can manage holiday rules")
	})

	t.Run("rejects an unknown holiday", func(t *testing.T) {
		h := rulesHarness()
		h.store.holiday = nil
		_, err := h.service.SaveRule(ctx, admin, "holiday-1", orgWide(false))
		requireAppError(t, err, http.StatusNotFound, "Holiday not found")
	})

	t.Run("hides a manual holiday of another organization", func(t *testing.T) {
		h := rulesHarness()
		foreign := independence
		foreign.OrganizationID, foreign.Source = testutil.Ptr(outsiderID), domain.SourceManual
		h.store.holiday = &foreign
		_, err := h.service.SaveRule(ctx, admin, "holiday-1", orgWide(false))
		requireAppError(t, err, http.StatusNotFound, "Holiday not found")
	})

	t.Run("accepts a manual holiday of its own organization", func(t *testing.T) {
		h := rulesHarness()
		own := independence
		own.OrganizationID, own.Source = testutil.Ptr(rootID), domain.SourceManual
		h.store.holiday = &own
		if _, err := h.service.SaveRule(ctx, admin, "holiday-1", orgWide(false)); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("requires dayOff", func(t *testing.T) {
		_, err := rulesHarness().service.SaveRule(ctx, admin, "holiday-1", holidays.RuleInput{})
		requireAppError(t, err, http.StatusBadRequest, "dayOff is required")
	})

	t.Run("rejects an empty target list", func(t *testing.T) {
		_, err := rulesHarness().service.SaveRule(ctx, admin, "holiday-1", forUsers(false))
		requireAppError(t, err, http.StatusBadRequest, "userIds must contain at least one user")
	})

	t.Run("rejects more than 200 targets", func(t *testing.T) {
		ids := make([]string, 201)
		for index := range ids {
			ids[index] = employeeID
		}
		_, err := rulesHarness().service.SaveRule(ctx, admin, "holiday-1", forUsers(false, ids...))
		requireAppError(t, err, http.StatusBadRequest, "userIds must not exceed 200 users")
	})

	t.Run("writes one rule per distinct target", func(t *testing.T) {
		h := rulesHarness()
		if _, err := h.service.SaveRule(ctx, admin, "holiday-1", forUsers(true, employeeID, employeeID, managerID)); err != nil {
			t.Fatal(err)
		}
		records := h.store.upsertCalls[0]
		if len(records) != 2 || *records[0].UserID != employeeID || *records[1].UserID != managerID {
			t.Fatalf("records %+v", records)
		}
	})

	t.Run("trims notes and treats blank notes as absent", func(t *testing.T) {
		h := rulesHarness()
		input := orgWide(false)
		input.Notes = testutil.Ptr("  Expediente normal  ")
		if _, err := h.service.SaveRule(ctx, admin, "holiday-1", input); err != nil {
			t.Fatal(err)
		}
		input.Notes = testutil.Ptr("   ")
		if _, err := h.service.SaveRule(ctx, admin, "holiday-1", input); err != nil {
			t.Fatal(err)
		}
		if got := h.store.upsertCalls[0][0].Notes; got == nil || *got != "Expediente normal" {
			t.Fatalf("notes %v", got)
		}
		if got := h.store.upsertCalls[1][0].Notes; got != nil {
			t.Fatalf("blank notes %v", *got)
		}
	})

	t.Run("rejects notes longer than 255 characters", func(t *testing.T) {
		input := orgWide(false)
		input.Notes = testutil.Ptr(strings.Repeat("a", 256))
		_, err := rulesHarness().service.SaveRule(ctx, admin, "holiday-1", input)
		requireAppError(t, err, http.StatusBadRequest, "notes must not exceed 255 characters")
		input.Notes = testutil.Ptr(strings.Repeat("é", 255))
		if _, err := rulesHarness().service.SaveRule(ctx, admin, "holiday-1", input); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("limits a manager listing to organization rules plus their own team", func(t *testing.T) {
		h := rulesHarness()
		h.users.team = []domain.User{employee}
		h.store.rules = []holidays.Rule{savedRule()}
		result, err := h.service.ListRules(ctx, manager)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(h.store.findRulesCalls, []findRulesCall{{rootID, []string{employeeID}}}) {
			t.Fatalf("calls %+v", h.store.findRulesCalls)
		}
		if len(result) != 1 || result[0].ID != "rule-1" {
			t.Fatalf("result %+v", result)
		}
	})

	t.Run("a manager with an empty team still filters by team", func(t *testing.T) {
		h := rulesHarness()
		result, err := h.service.ListRules(ctx, manager)
		if err != nil {
			t.Fatal(err)
		}
		call := h.store.findRulesCalls[0]
		if call.userIDs == nil || len(call.userIDs) != 0 || result == nil {
			t.Fatalf("call %+v result %#v", call, result)
		}
	})

	t.Run("lets an administrator list every rule of the organization", func(t *testing.T) {
		h := rulesHarness()
		result, err := h.service.ListRules(ctx, admin)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(h.store.findRulesCalls, []findRulesCall{{rootID, nil}}) {
			t.Fatalf("calls %+v", h.store.findRulesCalls)
		}
		if result == nil {
			t.Fatal("nil list")
		}
	})

	t.Run("refuses deleting a rule of another organization", func(t *testing.T) {
		h := rulesHarness()
		foreign := savedRule()
		foreign.OrganizationID = outsiderID
		h.store.rule = &foreign
		requireAppError(t, h.service.DeleteRule(ctx, admin, "rule-1"), http.StatusNotFound, "Holiday rule not found")
	})

	t.Run("refuses deleting a missing rule", func(t *testing.T) {
		requireAppError(t, rulesHarness().service.DeleteRule(ctx, admin, "rule-1"), http.StatusNotFound, "Holiday rule not found")
	})

	t.Run("refuses a manager deleting an organization-wide rule", func(t *testing.T) {
		h := rulesHarness()
		rule := savedRule()
		h.store.rule = &rule
		requireAppError(t, h.service.DeleteRule(ctx, manager, "rule-1"), http.StatusForbidden,
			"Only the root administrator can manage organization-wide holiday rules")
		if len(h.store.deleteRuleCalls) != 0 {
			t.Fatal("deleted")
		}
	})

	t.Run("lets the root administrator delete an organization-wide rule", func(t *testing.T) {
		h := rulesHarness()
		rule := savedRule()
		h.store.rule = &rule
		if err := h.service.DeleteRule(ctx, admin, "rule-1"); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(h.store.deleteRuleCalls, [][2]string{{"rule-1", rootID}}) {
			t.Fatalf("calls %v", h.store.deleteRuleCalls)
		}
	})

	t.Run("lets a manager delete a rule about their own team member", func(t *testing.T) {
		h := rulesHarness()
		rule := savedRule()
		rule.UserID = testutil.Ptr(employeeID)
		h.store.rule = &rule
		if err := h.service.DeleteRule(ctx, manager, "rule-1"); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(h.store.deleteRuleCalls, [][2]string{{"rule-1", rootID}}) {
			t.Fatalf("calls %v", h.store.deleteRuleCalls)
		}
	})

	t.Run("refuses a manager deleting a rule about someone outside their team", func(t *testing.T) {
		h := rulesHarness()
		rule := savedRule()
		rule.UserID = testutil.Ptr(outsiderID)
		h.store.rule = &rule
		requireAppError(t, h.service.DeleteRule(ctx, manager, "rule-1"), http.StatusForbidden, "You do not have permission to access this user")
	})
}

func TestService_RuleDateValidation(t *testing.T) {
	rootAdmin := user()
	dateRule := func(dayOff bool, observed, bridge *string) holidays.RuleInput {
		return holidays.RuleInput{DayOff: testutil.Ptr(dayOff), ObservedDate: observed, BridgeDate: bridge}
	}
	harness := func() *harness {
		h := newHarness()
		h.store.holiday = &independence
		return h
	}

	accepted := []struct {
		name             string
		input            holidays.RuleInput
		observed, bridge *string
	}{
		{"stores a moved day off", dateRule(true, testutil.Ptr("2026-09-08"), nil), testutil.Ptr("2026-09-08"), nil},
		{"stores a bridged day off", dateRule(true, nil, testutil.Ptr("2026-09-08")), nil, testutil.Ptr("2026-09-08")},
		{"accepts a date just before the holiday", dateRule(true, nil, testutil.Ptr("2026-09-04")), nil, testutil.Ptr("2026-09-04")},
		{"accepts a date exactly 30 days away", dateRule(true, nil, testutil.Ptr("2026-10-07")), nil, testutil.Ptr("2026-10-07")},
		{"treats empty dates as absent", dateRule(true, nil, nil), nil, nil},
		{"treats empty strings as absent", dateRule(false, testutil.Ptr(""), testutil.Ptr("")), nil, nil},
		{"lets a working day keep a bridge", dateRule(false, nil, testutil.Ptr("2026-09-08")), nil, testutil.Ptr("2026-09-08")},
	}
	for _, testCase := range accepted {
		t.Run(testCase.name, func(t *testing.T) {
			h := harness()
			if _, err := h.service.SaveRule(ctx, rootAdmin, "holiday-1", testCase.input); err != nil {
				t.Fatal(err)
			}
			record := h.store.upsertCalls[0][0]
			if !reflect.DeepEqual(record.ObservedDate, testCase.observed) || !reflect.DeepEqual(record.BridgeDate, testCase.bridge) {
				t.Fatalf("record %+v", record)
			}
		})
	}

	rejected := []struct {
		name    string
		input   holidays.RuleInput
		message string
	}{
		{"refuses moving a day off that does not exist", dateRule(false, testutil.Ptr("2026-09-08"), nil), "observedDate requires the holiday to count as a day off"},
		{"refuses moving a day off onto the holiday itself", dateRule(true, testutil.Ptr("2026-09-07"), nil), "observedDate must differ from the holiday date"},
		{"refuses a malformed date", dateRule(true, nil, testutil.Ptr("08/09/2026")), "bridgeDate must follow the YYYY-MM-DD format"},
		{"refuses a malformed observed date", dateRule(true, testutil.Ptr("2026-9-8"), nil), "observedDate must follow the YYYY-MM-DD format"},
		{"refuses a date far from the holiday, which is almost always a mistyped year", dateRule(true, nil, testutil.Ptr("2027-09-08")), "bridgeDate must be within 30 days of the holiday"},
		{"refuses a date 31 days before the holiday", dateRule(true, testutil.Ptr("2026-08-07"), nil), "observedDate must be within 30 days of the holiday"},
	}
	for _, testCase := range rejected {
		t.Run(testCase.name, func(t *testing.T) {
			h := harness()
			_, err := h.service.SaveRule(ctx, rootAdmin, "holiday-1", testCase.input)
			requireAppError(t, err, http.StatusBadRequest, testCase.message)
			if len(h.store.upsertCalls) != 0 {
				t.Fatal("rule written")
			}
		})
	}
}

func TestService_RulePrecedence(t *testing.T) {
	dayOffFor := func(t *testing.T, ruleDayOff *bool, scope domain.HolidayScope) bool {
		t.Helper()
		h := newHarness()
		holiday := independence
		holiday.Scope = scope
		row := resolvedRow(holiday)
		row.RuleDayOff = ruleDayOff
		if ruleDayOff != nil {
			row.RuleID = testutil.Ptr("rule-1")
		}
		h.store.resolved = []holidays.ResolvedHoliday{row}
		calendar, err := h.service.CalendarFor(ctx, user(), "2026-09-01", "2026-09-30")
		if err != nil {
			t.Fatal(err)
		}
		if h.provider.callCount() != 0 {
			t.Fatal("CalendarFor must never reach the provider")
		}
		return calendar.IsDayOff("2026-09-07")
	}

	t.Run("falls back to the scope default when no rule applies", func(t *testing.T) {
		defaults := map[domain.HolidayScope]bool{
			domain.ScopeNational: true, domain.ScopeSubdivision: false, domain.ScopeMunicipal: true, domain.ScopeCompany: true,
		}
		for scope, want := range defaults {
			if got := dayOffFor(t, nil, scope); got != want {
				t.Fatalf("%s: got %v", scope, got)
			}
		}
	})

	t.Run("lets a rule turn a national holiday into a working day", func(t *testing.T) {
		if dayOffFor(t, testutil.Ptr(false), domain.ScopeNational) {
			t.Fatal("still a day off")
		}
	})

	t.Run("lets a rule turn a state holiday into a day off", func(t *testing.T) {
		if !dayOffFor(t, testutil.Ptr(true), domain.ScopeSubdivision) {
			t.Fatal("not a day off")
		}
	})

	t.Run("asks the database to resolve precedence for the user being calculated", func(t *testing.T) {
		h := newHarness()
		employee := user(func(u *domain.User) { u.ID, u.CreatedByID = "user-1", testutil.Ptr(rootID) })
		if _, err := h.service.CalendarFor(ctx, employee, "2026-09-01", "2026-09-30"); err != nil {
			t.Fatal(err)
		}
		want := [][]string{{"BR", rootID, "user-1", "2026-09-01", "2026-09-30"}}
		if !reflect.DeepEqual(h.store.resolvedCalls, want) {
			t.Fatalf("calls %v", h.store.resolvedCalls)
		}
	})

	// The dashboard asks for [hourBankStart, today]; with a future workStartDate that range is
	// inverted. TS passes it straight to SQL, where BETWEEN with start > end matches nothing.
	t.Run("forwards an inverted range untouched and builds whatever the store returns", func(t *testing.T) {
		h := newHarness()
		calendar, err := h.service.CalendarFor(ctx, user(), "2026-12-01", "2026-09-30")
		if err != nil {
			t.Fatal(err)
		}
		if len(calendar.Days()) != 0 || calendar.IsDayOff("2026-10-01") {
			t.Fatalf("days %+v", calendar.Days())
		}
		want := [][]string{{"BR", rootID, rootID, "2026-12-01", "2026-09-30"}}
		if !reflect.DeepEqual(h.store.resolvedCalls, want) {
			t.Fatalf("calls %v", h.store.resolvedCalls)
		}
	})

	t.Run("propagates store and organization failures", func(t *testing.T) {
		h := newHarness()
		boom := errors.New("boom")
		h.store.resolvedErr = boom
		if _, err := h.service.CalendarFor(ctx, user(), "2026-09-01", "2026-09-30"); !errors.Is(err, boom) {
			t.Fatalf("got %v", err)
		}
		h = newHarness()
		h.users.rootOf = func(string) string { return "" }
		_, err := h.service.CalendarFor(ctx, employee, "2026-09-01", "2026-09-30")
		requireAppError(t, err, http.StatusNotFound, "Organization not found for this user")
	})
}

func TestService_ManualHolidays(t *testing.T) {
	subAdminManual := user(func(u *domain.User) {
		u.ID, u.Role, u.CreatedByID = "00000000-0000-4000-8000-00000000000e", domain.RoleAdmin, testutil.Ptr(rootID)
	})
	created := domain.Holiday{
		ID: "holiday-9", OrganizationID: testutil.Ptr(rootID), CountryCode: "BR", Date: "2026-01-25",
		Name: "Aniversário da cidade", Scope: domain.ScopeMunicipal, Source: domain.SourceManual,
	}
	manualHarness := func() *harness {
		h := newHarness()
		h.store.created = created
		return h
	}
	valid := func(modify ...func(*holidays.ManualHolidayInput)) holidays.ManualHolidayInput {
		input := holidays.ManualHolidayInput{Date: "2026-01-25", Name: "Aniversário da cidade", Scope: domain.ScopeMunicipal}
		for _, apply := range modify {
			apply(&input)
		}
		return input
	}

	t.Run("registers a municipal holiday the provider does not know about", func(t *testing.T) {
		h := manualHarness()
		result, err := h.service.CreateHoliday(ctx, user(), valid())
		if err != nil {
			t.Fatal(err)
		}
		want := []holidays.ManualHolidayRecord{{
			OrganizationID: rootID, CountryCode: "BR", SubdivisionCode: nil, Date: "2026-01-25",
			Name: "Aniversário da cidade", Scope: domain.ScopeMunicipal, CreatedByID: rootID,
		}}
		if !reflect.DeepEqual(h.store.createManualCalls, want) {
			t.Fatalf("calls %+v", h.store.createManualCalls)
		}
		if result.HolidayID != "holiday-9" || result.Source != domain.SourceManual || !result.DayOff || result.Kind != domain.KindHoliday ||
			result.Date != "2026-01-25" || result.RuleID != nil {
			t.Fatalf("result %+v", result)
		}
	})

	t.Run("normalizes a subdivision code and trims the name", func(t *testing.T) {
		h := manualHarness()
		_, err := h.service.CreateHoliday(ctx, user(), valid(func(i *holidays.ManualHolidayInput) {
			i.SubdivisionCode, i.Name = testutil.Ptr(" br-sp "), "  Aniversário da cidade "
		}))
		if err != nil {
			t.Fatal(err)
		}
		call := h.store.createManualCalls[0]
		if call.SubdivisionCode == nil || *call.SubdivisionCode != "BR-SP" || call.Name != "Aniversário da cidade" {
			t.Fatalf("call %+v", call)
		}
	})

	t.Run("treats a blank subdivision code as absent", func(t *testing.T) {
		h := manualHarness()
		if _, err := h.service.CreateHoliday(ctx, user(), valid(func(i *holidays.ManualHolidayInput) { i.SubdivisionCode = testutil.Ptr("  ") })); err != nil {
			t.Fatal(err)
		}
		if h.store.createManualCalls[0].SubdivisionCode != nil {
			t.Fatal("blank code stored")
		}
	})

	t.Run("refuses a manual holiday from anyone but the root administrator", func(t *testing.T) {
		h := manualHarness()
		for _, actor := range []domain.User{subAdminManual, manager} {
			_, err := h.service.CreateHoliday(ctx, actor, valid())
			requireAppError(t, err, http.StatusForbidden, "Only the root administrator can manage organization-wide holiday rules")
		}
	})

	invalid := []struct {
		name    string
		input   holidays.ManualHolidayInput
		message string
	}{
		{"rejects a scope that belongs to the provider catalogue", valid(func(i *holidays.ManualHolidayInput) { i.Scope = domain.ScopeNational }), "scope must be one of MUNICIPAL, COMPANY"},
		{"rejects a blank name", valid(func(i *holidays.ManualHolidayInput) { i.Name = "   " }), "name is required"},
		{"rejects a long name", valid(func(i *holidays.ManualHolidayInput) { i.Name = strings.Repeat("a", 161) }), "name must not exceed 160 characters"},
		{"rejects a malformed date", valid(func(i *holidays.ManualHolidayInput) { i.Date = "25/01/2026" }), "date is required in YYYY-MM-DD format"},
		{"rejects a missing date", valid(func(i *holidays.ManualHolidayInput) { i.Date = "" }), "date is required in YYYY-MM-DD format"},
		{"rejects a year far outside the supported range", valid(func(i *holidays.ManualHolidayInput) { i.Date = "1899-01-25" }), "date must be between 2000 and 2100"},
		{"rejects a year after 2100", valid(func(i *holidays.ManualHolidayInput) { i.Date = "2101-01-01" }), "date must be between 2000 and 2100"},
		{"rejects a malformed subdivision code", valid(func(i *holidays.ManualHolidayInput) { i.SubdivisionCode = testutil.Ptr("Sao Paulo") }), "subdivisionCode must follow the BR-SP format"},
	}
	for _, testCase := range invalid {
		t.Run(testCase.name, func(t *testing.T) {
			h := manualHarness()
			_, err := h.service.CreateHoliday(ctx, user(), testCase.input)
			requireAppError(t, err, http.StatusBadRequest, testCase.message)
			if len(h.store.createManualCalls) != 0 {
				t.Fatal("holiday written")
			}
		})
	}

	t.Run("accepts a company holiday at the year boundaries", func(t *testing.T) {
		for _, date := range []string{"2000-01-01", "2100-12-31"} {
			h := manualHarness()
			_, err := h.service.CreateHoliday(ctx, user(), valid(func(i *holidays.ManualHolidayInput) { i.Date, i.Scope = date, domain.ScopeCompany }))
			if err != nil {
				t.Fatalf("%s: %v", date, err)
			}
		}
	})

	t.Run("propagates a conflict from the store", func(t *testing.T) {
		h := manualHarness()
		h.store.createErr = apperr.Conflict("A holiday with this name already exists on this date")
		_, err := h.service.CreateHoliday(ctx, user(), valid())
		requireAppError(t, err, http.StatusConflict, "A holiday with this name already exists on this date")
	})

	t.Run("removes a manual holiday of the organization", func(t *testing.T) {
		h := manualHarness()
		if err := h.service.DeleteHoliday(ctx, user(), "holiday-9"); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(h.store.deleteManualCalls, [][2]string{{"holiday-9", rootID}}) {
			t.Fatalf("calls %v", h.store.deleteManualCalls)
		}
	})

	t.Run("reports a holiday it may not remove as missing", func(t *testing.T) {
		h := manualHarness()
		h.store.deleteManual = testutil.Ptr(false)
		requireAppError(t, h.service.DeleteHoliday(ctx, user(), "holiday-9"), http.StatusNotFound, "Manual holiday not found")
	})

	t.Run("refuses removal from anyone but the root administrator", func(t *testing.T) {
		h := manualHarness()
		requireAppError(t, h.service.DeleteHoliday(ctx, subAdminManual, "holiday-9"), http.StatusForbidden,
			"Only the root administrator can manage organization-wide holiday rules")
		if len(h.store.deleteManualCalls) != 0 {
			t.Fatal("deleted")
		}
	})
}

func TestSyncService_LogsSwallowedFailures(t *testing.T) {
	h := newHarness()
	h.provider.err = apperr.ExternalService("provider down")
	var output strings.Builder
	logger := slog.New(slog.NewTextHandler(&output, nil))
	sync := holidays.NewSyncService(h.store, h.provider, h.clock, logger)
	if err := sync.EnsureYears(ctx, []int{2026, 2026}, "BR"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Holiday synchronisation failed") || !strings.Contains(output.String(), "year=2026") {
		t.Fatalf("log %q", output.String())
	}
	if err := sync.EnsureYears(ctx, nil, "BR"); err != nil || len(h.store.yearSyncCalls) != 1 {
		t.Fatalf("empty years reached the store: %v", h.store.yearSyncCalls)
	}
}
