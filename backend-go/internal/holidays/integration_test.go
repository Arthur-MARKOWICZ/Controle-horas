package holidays_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/history"
	"controle-horas/backend-go/internal/holidays"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/timeutil"
	"controle-horas/backend-go/internal/users"
	"controle-horas/backend-go/internal/worklogs"
)

// Integration suite on real PostgreSQL: ports the holiday cases of backend/tests/postgres-integration.test.ts
// at service level (no HTTP layer yet) and wires the holidays Service as the holidaycal.Source of
// the work-log and history services. The provider is a fake: the suite never reaches the internet.

var providedHolidays = []holidays.ProvidedHoliday{
	{Date: "2026-09-07", Name: "Independência do Brasil", ExternalKey: "Independence Day", Scope: domain.ScopeNational},
	{Date: "2026-07-09", Name: "Revolução Constitucionalista", ExternalKey: "Constitutionalist Revolution", SubdivisionCode: testutil.Ptr("BR-SP"), Scope: domain.ScopeSubdivision},
}

// sqlUsers stands in for the users package (being ported in parallel): same SQL as
// UserRepository.findOrganizationRootId/listManagerTeam/isInCreatedSubtree and UserService.requireAccess.
type sqlUsers struct {
	t  *testing.T
	db *pgxpool.Pool
}

func (u sqlUsers) FindOrganizationRootID(ctx context.Context, userID string) (*string, error) {
	var id string
	err := u.db.QueryRow(ctx,
		`WITH RECURSIVE ancestors AS (
		   SELECT id, created_by_id, 0 AS depth FROM users WHERE id=$1
		   UNION ALL
		   SELECT parent.id, parent.created_by_id, child.depth + 1
		   FROM users parent JOIN ancestors child ON child.created_by_id = parent.id
		   WHERE child.depth < 64
		 )
		 SELECT id FROM ancestors ORDER BY (created_by_id IS NOT NULL) ASC, depth DESC LIMIT 1`, userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &id, err
}

func (u sqlUsers) ListManagerTeam(ctx context.Context, managerID string) ([]domain.User, error) {
	rows, err := u.db.Query(ctx, `SELECT id FROM users u WHERE u.id = $1 OR u.manager_id = $1 ORDER BY u.name ASC`, managerID)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	team := []domain.User{}
	for _, id := range ids {
		team = append(team, testutil.FindUser(u.t, u.db, id))
	}
	return team, nil
}

func (u sqlUsers) RequireAccess(ctx context.Context, actor domain.User, targetID string) (domain.User, error) {
	var exists bool
	if err := u.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)`, targetID).Scan(&exists); err != nil {
		return domain.User{}, err
	}
	if !exists {
		return domain.User{}, apperr.NotFound("User not found")
	}
	target := testutil.FindUser(u.t, u.db, targetID)
	allowed := actor.ID == target.ID
	if !allowed && actor.Role == domain.RoleAdmin {
		err := u.db.QueryRow(ctx,
			`WITH RECURSIVE ancestors AS (
			   SELECT id, created_by_id FROM users WHERE id = $2
			   UNION ALL
			   SELECT parent.id, parent.created_by_id FROM users parent
			   JOIN ancestors child ON child.created_by_id = parent.id
			 ) SELECT EXISTS(SELECT 1 FROM ancestors WHERE id = $1)`, actor.ID, target.ID).Scan(&allowed)
		if err != nil {
			return domain.User{}, err
		}
	}
	if !allowed && actor.Role == domain.RoleManager {
		allowed = target.ManagerID != nil && *target.ManagerID == actor.ID
	}
	if !allowed {
		return domain.User{}, apperr.ForbiddenWithMessage("You do not have permission to access this user")
	}
	return target, nil
}

type integration struct {
	t        *testing.T
	db       *pgxpool.Pool
	repo     *holidays.Repository
	provider *fakeProvider
	clock    *clock.Fake
	service  *holidays.Service
	workLogs *worklogs.Service
	history  *history.Service
}

func newIntegration(t *testing.T, now string) *integration {
	t.Helper()
	db := testutil.NewDB(t)
	f := &integration{
		t: t, db: db, repo: holidays.NewRepository(db),
		provider: &fakeProvider{result: providedHolidays}, clock: clock.NewFake(testutil.MustTime(now)),
	}
	users := sqlUsers{t: t, db: db}
	syncService := holidays.NewSyncService(f.repo, f.provider, f.clock, nil)
	f.service = holidays.NewService(f.repo, users, users, holidays.NewOrganizationResolver(users), syncService, "BR")
	logs := worklogs.NewRepository(db)
	workTime := worklogs.NewWorkTime(timeutil.SaoPaulo)
	f.workLogs = worklogs.NewService(logs, workTime, f.clock, f.service)
	f.history = history.NewService(logs, workTime, f.clock, f.service)
	return f
}

func (f *integration) count(sql string, arguments ...any) int {
	f.t.Helper()
	var value int
	if err := f.db.QueryRow(context.Background(), sql, arguments...).Scan(&value); err != nil {
		f.t.Fatal(err)
	}
	return value
}

// root inserts a root ADMIN (public registration) with no schedule.
func (f *integration) root(name string) domain.User {
	params := testutil.UnscheduledUser()
	params.Name = name
	return testutil.InsertUser(f.t, f.db, params)
}

// employee inserts a USER created by root, Monday-Friday 08:00-17:00 with lunch (480 min).
func (f *integration) employee(root domain.User, workStartDate string, modify ...func(*testutil.UserParams)) domain.User {
	params := testutil.ScheduledUser()
	params.Role, params.CreatedByID, params.ManagerID, params.WorkStartDate = domain.RoleUser, &root.ID, &root.ID, &workStartDate
	for _, apply := range modify {
		apply(&params)
	}
	return testutil.InsertUser(f.t, f.db, params)
}

func (f *integration) calendar(user domain.User, start, end string) domain.HolidayCalendarResponse {
	f.t.Helper()
	result, err := f.service.Calendar(ctx, user, start, end)
	if err != nil {
		f.t.Fatal(err)
	}
	return result
}

func (f *integration) holidayID(admin domain.User) string {
	f.t.Helper()
	return f.calendar(admin, "2026-09-01", "2026-09-30").Days[0].HolidayID
}

func (f *integration) historyDays(user domain.User, start, end string) domain.HistoryResponse {
	f.t.Helper()
	result, err := f.history.Get(ctx, user, start, end, 90, 0)
	if err != nil {
		f.t.Fatal(err)
	}
	return result
}

func (f *integration) balanceOn(user domain.User, date string) int {
	f.t.Helper()
	return f.historyDays(user, date, date).Days[0].BalanceMinutes
}

func (f *integration) saveRule(actor domain.User, holidayID string, input holidays.RuleInput) []domain.HolidayRuleResponse {
	f.t.Helper()
	saved, err := f.service.SaveRule(ctx, actor, holidayID, input)
	if err != nil {
		f.t.Fatal(err)
	}
	return saved
}

func TestIntegration_SynchronizesAYearOnceAndServesItFromTheLocalCatalogue(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	admin := f.root("holiday-admin")

	first := f.calendar(admin, "2026-07-01", "2026-09-30")
	body, _ := domain.MarshalJSON(first.Days)
	got := string(body)
	for _, day := range first.Days {
		got = strings.Replace(got, day.HolidayID, "<id>", 1)
	}
	want := `[{"holidayId":"<id>","date":"2026-07-09","holidayDate":"2026-07-09","name":"Revolução Constitucionalista",` +
		`"scope":"SUBDIVISION","source":"NAGER","subdivisionCode":"BR-SP","dayOff":false,"kind":"HOLIDAY","ruleId":null,` +
		`"ruleObservedDate":null,"ruleBridgeDate":null},` +
		`{"holidayId":"<id>","date":"2026-09-07","holidayDate":"2026-09-07","name":"Independência do Brasil",` +
		`"scope":"NATIONAL","source":"NAGER","subdivisionCode":null,"dayOff":true,"kind":"HOLIDAY","ruleId":null,` +
		`"ruleObservedDate":null,"ruleBridgeDate":null}]`
	if got != want {
		t.Fatalf("days\n got %s\nwant %s", got, want)
	}

	var year, holidayCount, attempts int
	var status string
	if err := f.db.QueryRow(ctx, `SELECT year,status,holiday_count,attempts FROM holiday_year_syncs WHERE country_code=$1`, "BR").
		Scan(&year, &status, &holidayCount, &attempts); err != nil {
		t.Fatal(err)
	}
	if year != 2026 || status != "SUCCESS" || holidayCount != 2 || attempts != 1 {
		t.Fatalf("sync row %d %s %d %d", year, status, holidayCount, attempts)
	}

	// A second read must be served from the catalogue: no duplicated rows, no second provider call.
	if days := f.calendar(admin, "2026-07-01", "2026-09-30").Days; len(days) != 2 {
		t.Fatalf("days %+v", days)
	}
	if f.count(`SELECT count(*) FROM holidays`) != 2 || f.provider.callCount() != 1 {
		t.Fatalf("holidays %d provider calls %d", f.count(`SELECT count(*) FROM holidays`), f.provider.callCount())
	}
}

func TestIntegration_ResyncIsIdempotentAndValidatesTheYear(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	first, err := f.service.Sync(ctx, 2026)
	if err != nil {
		t.Fatal(err)
	}
	if first.Year != 2026 || first.CountryCode != "BR" || first.HolidayCount != 2 || !strings.HasSuffix(first.SyncedAt, "Z") {
		t.Fatalf("first %+v", first)
	}
	if _, err := f.service.Sync(ctx, 2026); err != nil {
		t.Fatal(err)
	}
	if f.count(`SELECT count(*) FROM holidays`) != 2 || f.count(`SELECT attempts FROM holiday_year_syncs`) != 2 {
		t.Fatal("resync duplicated rows or did not count the attempt")
	}
	_, err = f.service.Sync(ctx, 1500)
	requireAppError(t, err, http.StatusBadRequest, "year must be between 1900 and 2200")
}

func TestIntegration_RecordsAProviderFailureAndRecoversOnResync(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	admin := f.root("failure-admin")
	f.provider.err = apperr.ExternalService("provider down")
	if days := f.calendar(admin, "2026-09-01", "2026-09-30").Days; len(days) != 0 {
		t.Fatalf("days %+v", days)
	}
	var status, message string
	if err := f.db.QueryRow(ctx, `SELECT status, error_message FROM holiday_year_syncs`).Scan(&status, &message); err != nil {
		t.Fatal(err)
	}
	if status != "FAILED" || message != "provider down" {
		t.Fatalf("%s %s", status, message)
	}
	_, err := f.service.Sync(ctx, 2026)
	requireAppError(t, err, http.StatusBadGateway, "provider down")
	if f.count(`SELECT attempts FROM holiday_year_syncs`) != 2 {
		t.Fatal("attempts not counted")
	}

	f.provider.err = nil
	if _, err := f.service.Sync(ctx, 2026); err != nil {
		t.Fatal(err)
	}
	var cleared *string
	if err := f.db.QueryRow(ctx, `SELECT status, error_message FROM holiday_year_syncs`).Scan(&status, &cleared); err != nil {
		t.Fatal(err)
	}
	if status != "SUCCESS" || cleared != nil || len(f.calendar(admin, "2026-09-01", "2026-09-30").Days) != 1 {
		t.Fatalf("%s %v", status, cleared)
	}
}

func TestIntegration_RejectsAPeriodThatWouldFanOutIntoManyProviderRequests(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	_, err := f.service.Calendar(ctx, f.root("period"), "2020-01-01", "2026-12-31")
	requireAppError(t, err, http.StatusBadRequest, "The period must not exceed 366 days.")
}

func TestIntegration_RemovesTheAbsenceOfAHolidayFromTheHourBankOnceTheYearIsSynchronized(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	admin := f.root("holiday-balance-admin")
	// 2026-09-07 is a Monday and is in the past, so without a holiday it is charged as an absence.
	employee := f.employee(admin, "2026-09-01")

	before := f.historyDays(employee, "2026-09-01", "2026-09-09")
	if before.TotalBalanceMinutes != -3360 {
		t.Fatalf("before %d", before.TotalBalanceMinutes)
	}
	for _, day := range before.Days {
		if day.Date == "2026-09-07" && (day.BalanceMinutes != -480 || day.Holiday != nil || day.WorkedOnHoliday) {
			t.Fatalf("before %+v", day)
		}
	}

	// Reading the calendar is what fills the catalogue: the lazy path the calculation relies on.
	f.calendar(admin, "2026-09-01", "2026-09-09")

	after := f.historyDays(employee, "2026-09-01", "2026-09-09")
	if after.TotalBalanceMinutes != -2880 {
		t.Fatalf("after %d", after.TotalBalanceMinutes)
	}
	for _, day := range after.Days {
		if day.Date == "2026-09-07" && (day.BalanceMinutes != 0 || day.WorkedOnHoliday || day.Holiday == nil ||
			day.Holiday.Name != "Independência do Brasil" || day.Holiday.Scope != domain.ScopeNational || !day.Holiday.DayOff) {
			t.Fatalf("after %+v", day)
		}
	}
}

func TestIntegration_CreditsWorkDoneOnAHolidayAndFlagsIt(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	admin := f.root("holiday-worked-admin")
	employee := f.employee(admin, "2026-09-07")
	f.calendar(admin, "2026-09-01", "2026-09-30")
	if _, err := f.workLogs.CreateAdministrative(ctx, employee, testutil.MustTime("2026-09-07T12:00:00Z"), testutil.MustTime("2026-09-07T16:00:00Z")); err != nil {
		t.Fatal(err)
	}
	day := f.historyDays(employee, "2026-09-07", "2026-09-07").Days[0]
	// Every worked minute is a credit: the day carried no workload to offset it.
	if day.WorkedMinutes != 240 || day.BalanceMinutes != 240 || !day.WorkedOnHoliday {
		t.Fatalf("day %+v", day)
	}
}

func TestIntegration_LeavesAStateHolidayAsAnOrdinaryWorkingDay(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	admin := f.root("holiday-state-admin")
	employee := f.employee(admin, "2026-07-09")
	f.calendar(admin, "2026-07-01", "2026-07-31")
	// 2026-07-09 is a Thursday and only a state holiday, so the workload still applies.
	day := f.historyDays(employee, "2026-07-09", "2026-07-09").Days[0]
	if day.BalanceMinutes != -480 || day.Holiday == nil || day.Holiday.Scope != domain.ScopeSubdivision ||
		*day.Holiday.SubdivisionCode != "BR-SP" || day.Holiday.DayOff {
		t.Fatalf("day %+v", day)
	}
}

func TestIntegration_LetsARuleTurnAHolidayIntoAWorkingDayAndBack(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	admin := f.root("rule-admin")
	employee := f.employee(admin, "2026-09-01")
	holidayID := f.holidayID(admin)
	if balance := f.balanceOn(employee, "2026-09-07"); balance != 0 {
		t.Fatalf("balance %d", balance)
	}

	saved := f.saveRule(admin, holidayID, holidays.RuleInput{DayOff: testutil.Ptr(false), Notes: testutil.Ptr("Expediente normal")})
	if len(saved) != 1 || saved[0].UserID != nil || saved[0].DayOff || *saved[0].Notes != "Expediente normal" ||
		saved[0].CreatedByName != "rule-admin" || saved[0].HolidayName != "Independência do Brasil" || saved[0].HolidayDate != "2026-09-07" {
		t.Fatalf("saved %+v", saved)
	}
	// The rule turned the holiday back into a full working day, so the absence returns.
	if balance := f.balanceOn(employee, "2026-09-07"); balance != -480 {
		t.Fatalf("balance %d", balance)
	}

	listed, err := f.service.ListRules(ctx, admin)
	if err != nil || len(listed) != 1 || listed[0].ID != saved[0].ID {
		t.Fatalf("listed %+v %v", listed, err)
	}
	if err := f.service.DeleteRule(ctx, admin, saved[0].ID); err != nil {
		t.Fatal(err)
	}
	if balance := f.balanceOn(employee, "2026-09-07"); balance != 0 {
		t.Fatalf("balance %d", balance)
	}
	requireAppError(t, f.service.DeleteRule(ctx, admin, saved[0].ID), http.StatusNotFound, "Holiday rule not found")
}

func TestIntegration_ResolvesAUserRuleAheadOfTheOrganizationRule(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	admin := f.root("precedence-admin")
	first := f.employee(admin, "2026-09-01", func(p *testutil.UserParams) { p.Name = "precedence-a" })
	second := f.employee(admin, "2026-09-01", func(p *testutil.UserParams) { p.Name = "precedence-b" })
	holidayID := f.holidayID(admin)

	// Organization says it is a working day; the first user is excepted back into a day off.
	f.saveRule(admin, holidayID, orgWide(false))
	userRules := f.saveRule(admin, holidayID, forUsers(true, first.ID))
	if len(userRules) != 1 || *userRules[0].UserID != first.ID || *userRules[0].UserName != "precedence-a" {
		t.Fatalf("user rules %+v", userRules)
	}

	if balance := f.balanceOn(first, "2026-09-07"); balance != 0 {
		t.Fatalf("first %d", balance)
	}
	if balance := f.balanceOn(second, "2026-09-07"); balance != -480 {
		t.Fatalf("second %d", balance)
	}
	forFirst := f.calendar(first, "2026-09-01", "2026-09-30").Days[0]
	if !forFirst.DayOff || forFirst.RuleID == nil || *forFirst.RuleID != userRules[0].ID {
		t.Fatalf("for first %+v", forFirst)
	}
}

func TestIntegration_KeepsASecondOrganizationRuleForTheSameHolidayFromBeingCreated(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	admin := f.root("rule-conflict-admin")
	holidayID := f.holidayID(admin)
	firstSave := f.saveRule(admin, holidayID, orgWide(false))
	// The unique index makes the second write an update, not a duplicate.
	secondSave := f.saveRule(admin, holidayID, orgWide(true))
	if f.count(`SELECT count(*) FROM holiday_rules`) != 1 || firstSave[0].ID != secondSave[0].ID || !secondSave[0].DayOff {
		t.Fatalf("first %+v second %+v", firstSave, secondSave)
	}
	// Same for a user rule.
	employee := f.employee(admin, "2026-09-01")
	f.saveRule(admin, holidayID, forUsers(true, employee.ID, employee.ID))
	f.saveRule(admin, holidayID, forUsers(false, employee.ID))
	if f.count(`SELECT count(*) FROM holiday_rules`) != 2 {
		t.Fatal("user rule duplicated")
	}
}

func TestIntegration_ManagerRules(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	admin := f.root("rule-manager-admin")
	managerParams := testutil.UnscheduledUser()
	managerParams.Name, managerParams.Role, managerParams.CreatedByID = "Boss", domain.RoleManager, &admin.ID
	boss := testutil.InsertUser(t, f.db, managerParams)
	teamMember := f.employee(admin, "2026-09-01", func(p *testutil.UserParams) { p.ManagerID = &boss.ID })
	outsider := f.employee(admin, "2026-09-01")
	holidayID := f.holidayID(admin)

	t.Run("stops a manager from creating an organization-wide holiday rule", func(t *testing.T) {
		_, err := f.service.SaveRule(ctx, boss, holidayID, orgWide(false))
		requireAppError(t, err, http.StatusForbidden, "Only the root administrator can manage organization-wide holiday rules")
		if f.count(`SELECT count(*) FROM holiday_rules`) != 0 {
			t.Fatal("rule written")
		}
	})

	t.Run("lets a manager write a rule for their team member only", func(t *testing.T) {
		saved := f.saveRule(boss, holidayID, forUsers(false, teamMember.ID))
		if len(saved) != 1 || saved[0].CreatedByName != "Boss" {
			t.Fatalf("saved %+v", saved)
		}
		_, err := f.service.SaveRule(ctx, boss, holidayID, forUsers(false, outsider.ID))
		requireAppError(t, err, http.StatusForbidden, "You do not have permission to access this user")
	})

	t.Run("limits a manager listing to organization rules plus their own team", func(t *testing.T) {
		f.saveRule(admin, holidayID, orgWide(true))
		f.saveRule(admin, holidayID, forUsers(true, outsider.ID))
		managerView, err := f.service.ListRules(ctx, boss)
		if err != nil {
			t.Fatal(err)
		}
		adminView, err := f.service.ListRules(ctx, admin)
		if err != nil {
			t.Fatal(err)
		}
		targets := func(rules []domain.HolidayRuleResponse) []string {
			result := []string{}
			for _, rule := range rules {
				if rule.UserID == nil {
					result = append(result, "org")
				} else {
					result = append(result, *rule.UserID)
				}
			}
			return result
		}
		if got := targets(managerView); len(got) != 2 || !contains(got, "org") || !contains(got, teamMember.ID) {
			t.Fatalf("manager view %v", got)
		}
		if got := targets(adminView); len(got) != 3 {
			t.Fatalf("admin view %v", got)
		}
	})

	t.Run("a manager deletes team rules but not organization-wide ones", func(t *testing.T) {
		rules, _ := f.service.ListRules(ctx, boss)
		for _, rule := range rules {
			err := f.service.DeleteRule(ctx, boss, rule.ID)
			if rule.UserID == nil {
				requireAppError(t, err, http.StatusForbidden, "Only the root administrator can manage organization-wide holiday rules")
			} else if err != nil {
				t.Fatal(err)
			}
		}
		if f.count(`SELECT count(*) FROM holiday_rules`) != 2 {
			t.Fatal("unexpected rule count")
		}
	})

	t.Run("an administrator of another organization cannot see or delete the rules", func(t *testing.T) {
		stranger := f.root("stranger")
		rules, err := f.service.ListRules(ctx, stranger)
		if err != nil || len(rules) != 0 {
			t.Fatalf("rules %+v %v", rules, err)
		}
		adminRules, _ := f.service.ListRules(ctx, admin)
		requireAppError(t, f.service.DeleteRule(ctx, stranger, adminRules[0].ID), http.StatusNotFound, "Holiday rule not found")
		_, err = f.service.SaveRule(ctx, stranger, holidayID, forUsers(true, teamMember.ID))
		requireAppError(t, err, http.StatusForbidden, "You do not have permission to access this user")
	})
}

func TestIntegration_MovesADayOffToAnotherDateAndHandsTheWorkloadBackToTheHoliday(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	admin := f.root("bridge-admin")
	employee := f.employee(admin, "2026-09-01")
	holidayID := f.holidayID(admin)
	dayOn := func(days []domain.HistoryDayResponse, date string) domain.HistoryDayResponse {
		for _, day := range days {
			if day.Date == date {
				return day
			}
		}
		t.Fatalf("no %s", date)
		return domain.HistoryDayResponse{}
	}

	// 2026-09-07 is the Monday holiday; move its day off to Tuesday the 8th.
	f.saveRule(admin, holidayID, holidays.RuleInput{DayOff: testutil.Ptr(true), ObservedDate: testutil.Ptr("2026-09-08")})
	moved := f.historyDays(employee, "2026-09-07", "2026-09-08").Days
	if day := dayOn(moved, "2026-09-07"); day.BalanceMinutes != -480 || day.Holiday == nil || day.Holiday.Kind != domain.KindHoliday || day.Holiday.DayOff {
		t.Fatalf("07 %+v", day)
	}
	if day := dayOn(moved, "2026-09-08"); day.BalanceMinutes != 0 || day.Holiday == nil || day.Holiday.Kind != domain.KindObserved ||
		!day.Holiday.DayOff || day.Holiday.HolidayDate != "2026-09-07" {
		t.Fatalf("08 %+v", day)
	}

	// Switching to a bridge clears both days instead.
	f.saveRule(admin, holidayID, holidays.RuleInput{DayOff: testutil.Ptr(true), BridgeDate: testutil.Ptr("2026-09-08")})
	bridged := f.historyDays(employee, "2026-09-07", "2026-09-08").Days
	if day := dayOn(bridged, "2026-09-07"); day.BalanceMinutes != 0 {
		t.Fatalf("07 %+v", day)
	}
	if day := dayOn(bridged, "2026-09-08"); day.BalanceMinutes != 0 || day.Holiday == nil || day.Holiday.Kind != domain.KindBridge {
		t.Fatalf("08 %+v", day)
	}
}

func TestIntegration_FindsAMovedDayOffWhoseHolidayFallsOutsideTheRequestedPeriod(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	admin := f.root("bridge-window-admin")
	holidayID := f.holidayID(admin)
	f.saveRule(admin, holidayID, holidays.RuleInput{DayOff: testutil.Ptr(true), BridgeDate: testutil.Ptr("2026-10-05")})

	// October alone contains no holiday, only the bridged day off that September's holiday produced.
	october := f.calendar(admin, "2026-10-01", "2026-10-31").Days
	if len(october) != 1 || october[0].Date != "2026-10-05" || october[0].HolidayDate != "2026-09-07" ||
		october[0].Kind != domain.KindBridge || !october[0].DayOff {
		t.Fatalf("october %+v", october)
	}
}

func TestIntegration_RejectsRuleDatesThatAreMalformedOrFarFromTheHoliday(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	admin := f.root("bridge-validation-admin")
	holidayID := f.holidayID(admin)
	for _, input := range []holidays.RuleInput{
		{DayOff: testutil.Ptr(true), BridgeDate: testutil.Ptr("07/09/2026")},
		{DayOff: testutil.Ptr(true), BridgeDate: testutil.Ptr("2027-09-07")},
		{DayOff: testutil.Ptr(false), ObservedDate: testutil.Ptr("2026-09-08")},
	} {
		_, err := f.service.SaveRule(ctx, admin, holidayID, input)
		requireAppError(t, err, http.StatusBadRequest, "")
	}
	if f.count(`SELECT count(*) FROM holiday_rules`) != 0 {
		t.Fatal("rule written")
	}
	_, err := f.service.SaveRule(ctx, admin, "00000000-0000-4000-8000-000000000999", orgWide(true))
	requireAppError(t, err, http.StatusNotFound, "Holiday not found")
}

func TestIntegration_RegistersAMunicipalHolidayAndLetsItZeroTheWorkloadOfTheDay(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	admin := f.root("municipal-admin")
	employee := f.employee(admin, "2026-09-01")
	// 2026-09-09 is an ordinary Wednesday until the company says otherwise.
	if balance := f.balanceOn(employee, "2026-09-09"); balance != -480 {
		t.Fatalf("balance %d", balance)
	}

	created, err := f.service.CreateHoliday(ctx, admin, holidays.ManualHolidayInput{
		Date: "2026-09-09", Name: "Aniversário da cidade", Scope: domain.ScopeMunicipal, SubdivisionCode: testutil.Ptr("br-sp"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Date != "2026-09-09" || created.Name != "Aniversário da cidade" || created.Scope != domain.ScopeMunicipal ||
		created.Source != domain.SourceManual || !created.DayOff || *created.SubdivisionCode != "BR-SP" {
		t.Fatalf("created %+v", created)
	}
	if balance := f.balanceOn(employee, "2026-09-09"); balance != 0 {
		t.Fatalf("balance %d", balance)
	}

	if err := f.service.DeleteHoliday(ctx, admin, created.HolidayID); err != nil {
		t.Fatal(err)
	}
	if balance := f.balanceOn(employee, "2026-09-09"); balance != -480 {
		t.Fatalf("balance %d", balance)
	}
}

func TestIntegration_KeepsAManualHolidayInsideTheOrganizationThatCreatedIt(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	first, second := f.root("tenant-one"), f.root("tenant-two")
	created, err := f.service.CreateHoliday(ctx, first, holidays.ManualHolidayInput{Date: "2026-09-09", Name: "Festa da cidade", Scope: domain.ScopeMunicipal})
	if err != nil {
		t.Fatal(err)
	}
	namesFor := func(user domain.User) []string {
		names := []string{}
		for _, day := range f.calendar(user, "2026-09-01", "2026-09-30").Days {
			names = append(names, day.Name)
		}
		return names
	}
	if !contains(namesFor(first), "Festa da cidade") || contains(namesFor(second), "Festa da cidade") {
		t.Fatalf("first %v second %v", namesFor(first), namesFor(second))
	}
	// Another organization can neither delete nor attach rules to it.
	requireAppError(t, f.service.DeleteHoliday(ctx, second, created.HolidayID), http.StatusNotFound, "Manual holiday not found")
	_, err = f.service.SaveRule(ctx, second, created.HolidayID, orgWide(false))
	requireAppError(t, err, http.StatusNotFound, "Holiday not found")
}

func TestIntegration_RejectsADuplicatedManualHolidayAndRefusesToDeleteASyncedOne(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	admin := f.root("municipal-dup-admin")
	create := func(name string) error {
		_, err := f.service.CreateHoliday(ctx, admin, holidays.ManualHolidayInput{Date: "2026-09-09", Name: name, Scope: domain.ScopeMunicipal})
		return err
	}
	if err := create("Aniversário da cidade"); err != nil {
		t.Fatal(err)
	}
	// The unique index is case insensitive.
	requireAppError(t, create("ANIVERSÁRIO DA CIDADE"), http.StatusConflict, "A holiday with this name already exists on this date")

	// The synced catalogue is shared, so it is not the company's to delete.
	for _, day := range f.calendar(admin, "2026-09-01", "2026-09-30").Days {
		if day.Source == domain.SourceNager {
			requireAppError(t, f.service.DeleteHoliday(ctx, admin, day.HolidayID), http.StatusNotFound, "Manual holiday not found")
		}
	}
}

func TestIntegration_TakesTheRulesOfAManualHolidayWithItWhenItIsRemoved(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	admin := f.root("municipal-cascade-admin")
	created, err := f.service.CreateHoliday(ctx, admin, holidays.ManualHolidayInput{Date: "2026-09-09", Name: "Aniversário da cidade", Scope: domain.ScopeCompany})
	if err != nil {
		t.Fatal(err)
	}
	f.saveRule(admin, created.HolidayID, orgWide(false))
	if f.count(`SELECT count(*) FROM holiday_rules`) != 1 {
		t.Fatal("rule missing")
	}
	if err := f.service.DeleteHoliday(ctx, admin, created.HolidayID); err != nil {
		t.Fatal(err)
	}
	if f.count(`SELECT count(*) FROM holiday_rules`) != 0 {
		t.Fatal("rule survived")
	}
}

func TestIntegration_StopsAManagerAndANonRootAdministratorFromRegisteringCompanyHolidays(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	admin := f.root("municipal-perm-admin")
	for _, role := range []domain.UserRole{domain.RoleManager, domain.RoleAdmin} {
		params := testutil.UnscheduledUser()
		params.Role, params.CreatedByID = role, &admin.ID
		actor := testutil.InsertUser(t, f.db, params)
		_, err := f.service.CreateHoliday(ctx, actor, holidays.ManualHolidayInput{Date: "2026-09-09", Name: "Festa", Scope: domain.ScopeMunicipal})
		requireAppError(t, err, http.StatusForbidden, "Only the root administrator can manage organization-wide holiday rules")
	}
	if f.count(`SELECT count(*) FROM holidays WHERE source = $1`, "MANUAL") != 0 {
		t.Fatal("manual holiday written")
	}
}

// The dashboard of the work-log service reads the calendar through holidaycal.Source.
func TestIntegration_DashboardOnAHolidayDayOff(t *testing.T) {
	f := newIntegration(t, "2026-09-07T15:00:00Z") // Monday 12:00 in São Paulo, Independence Day.
	admin := f.root("dashboard-admin")
	employee := f.employee(admin, "2026-09-01")
	holidayID := f.holidayID(admin)

	dashboard := func(user domain.User) domain.DashboardResponse {
		t.Helper()
		result, err := f.workLogs.Dashboard(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}

	t.Run("returns the holiday and zero expected workload", func(t *testing.T) {
		result := dashboard(employee)
		if result.Holiday == nil || result.Holiday.HolidayID != holidayID || !result.Holiday.DayOff || result.Holiday.Kind != domain.KindHoliday {
			t.Fatalf("holiday %+v", result.Holiday)
		}
		// Nothing worked and nothing expected: no negative balance on the holiday. 2026-09-01..04
		// were four absent workdays (-1920); the holiday adds nothing.
		if result.BalanceMinutesToday != 0 || result.WorkedOnHoliday || result.HourBankMinutes != -1920 {
			t.Fatalf("balance %d hour bank %d worked %v", result.BalanceMinutesToday, result.HourBankMinutes, result.WorkedOnHoliday)
		}
	})

	t.Run("credits work done on the holiday", func(t *testing.T) {
		f.clock.Set(testutil.MustTime("2026-09-07T13:00:00Z")) // 10:00 local
		if _, err := f.workLogs.Register(ctx, employee, worklogs.ActionEntry); err != nil {
			t.Fatal(err)
		}
		f.clock.Set(testutil.MustTime("2026-09-07T15:00:00Z"))
		result := dashboard(employee)
		if result.WorkedMinutesToday != 120 || result.BalanceMinutesToday != 120 || !result.WorkedOnHoliday {
			t.Fatalf("result %+v", result)
		}
		if _, err := f.workLogs.Register(ctx, employee, worklogs.ActionExit); err != nil {
			t.Fatal(err)
		}
		if _, err := f.db.Exec(ctx, `DELETE FROM work_logs`); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("an observed rule moves the day off and the workload returns to the holiday", func(t *testing.T) {
		f.saveRule(admin, holidayID, holidays.RuleInput{DayOff: testutil.Ptr(true), ObservedDate: testutil.Ptr("2026-09-08")})
		onHoliday := dashboard(employee)
		if onHoliday.Holiday == nil || onHoliday.Holiday.DayOff || onHoliday.Holiday.Kind != domain.KindHoliday ||
			onHoliday.BalanceMinutesToday != -480 {
			t.Fatalf("holiday day %+v balance %d", onHoliday.Holiday, onHoliday.BalanceMinutesToday)
		}
		f.clock.Set(testutil.MustTime("2026-09-08T15:00:00Z"))
		observed := dashboard(employee)
		if observed.Holiday == nil || !observed.Holiday.DayOff || observed.Holiday.Kind != domain.KindObserved ||
			observed.Holiday.Date != "2026-09-08" || observed.Holiday.HolidayDate != "2026-09-07" || observed.BalanceMinutesToday != 0 {
			t.Fatalf("observed day %+v balance %d", observed.Holiday, observed.BalanceMinutesToday)
		}
		// Hour bank to the 8th: 4 absences (01-04) + the 7th, now a working day = -2400.
		if observed.HourBankMinutes != -2400 {
			t.Fatalf("hour bank %d", observed.HourBankMinutes)
		}
	})

	t.Run("a bridge rule keeps the holiday off and adds the bridged day", func(t *testing.T) {
		f.saveRule(admin, holidayID, holidays.RuleInput{DayOff: testutil.Ptr(true), BridgeDate: testutil.Ptr("2026-09-08")})
		bridged := dashboard(employee)
		if bridged.Holiday == nil || !bridged.Holiday.DayOff || bridged.Holiday.Kind != domain.KindBridge || bridged.BalanceMinutesToday != 0 {
			t.Fatalf("bridge day %+v balance %d", bridged.Holiday, bridged.BalanceMinutesToday)
		}
		if bridged.HourBankMinutes != -1920 {
			t.Fatalf("hour bank %d", bridged.HourBankMinutes)
		}
		f.clock.Set(testutil.MustTime("2026-09-07T15:00:00Z"))
		if holiday := dashboard(employee); holiday.BalanceMinutesToday != 0 || !holiday.Holiday.DayOff {
			t.Fatalf("holiday %+v", holiday)
		}
	})
}

// With a workStartDate in the future the dashboard asks for [workStartDate, today], an inverted
// range. TS sends it to SQL as is; BETWEEN with start > end matches nothing, so the calendar is
// empty and the dashboard still answers.
func TestIntegration_InvertedRangeYieldsAnEmptyCalendar(t *testing.T) {
	f := newIntegration(t, "2026-09-07T15:00:00Z")
	admin := f.root("future-admin")
	future := f.employee(admin, "2026-12-01")
	holidayID := f.holidayID(admin)
	f.saveRule(admin, holidayID, holidays.RuleInput{DayOff: testutil.Ptr(true), BridgeDate: testutil.Ptr("2026-09-08")})

	calendar, err := f.service.CalendarFor(ctx, future, "2026-12-01", "2026-09-07")
	if err != nil {
		t.Fatal(err)
	}
	if days := calendar.Days(); len(days) != 0 {
		t.Fatalf("days %+v", days)
	}

	result, err := f.workLogs.Dashboard(ctx, future)
	if err != nil {
		t.Fatal(err)
	}
	if result.Holiday == nil || !result.Holiday.DayOff || result.HourBankMinutes != 0 || result.BalanceMinutesToday != 0 {
		t.Fatalf("dashboard %+v", result)
	}
}

func TestRepository_ReplaceSyncedHolidayYear(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	repo := f.repo

	first, err := repo.ReplaceSyncedHolidayYear(ctx, "BR", 2026, providedHolidays, false)
	if err != nil {
		t.Fatal(err)
	}
	if first.Year != 2026 || first.Status != holidays.SyncSuccess || first.HolidayCount != 2 {
		t.Fatalf("first %+v", first)
	}
	// Without force a succeeded year is returned untouched, even with a different payload.
	again, err := repo.ReplaceSyncedHolidayYear(ctx, "BR", 2026, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again, first) || f.count(`SELECT attempts FROM holiday_year_syncs`) != 1 {
		t.Fatalf("again %+v", again)
	}
	// Forced: the upsert renames in place instead of duplicating.
	renamed := append([]holidays.ProvidedHoliday{}, providedHolidays...)
	renamed[0].Name = "Independência"
	forced, err := repo.ReplaceSyncedHolidayYear(ctx, "BR", 2026, renamed, true)
	if err != nil {
		t.Fatal(err)
	}
	if forced.HolidayCount != 2 || f.count(`SELECT count(*) FROM holidays`) != 2 ||
		f.count(`SELECT count(*) FROM holidays WHERE name = 'Independência'`) != 1 || f.count(`SELECT attempts FROM holiday_year_syncs`) != 2 {
		t.Fatalf("forced %+v", forced)
	}

	syncs, err := repo.FindHolidayYearSyncs(ctx, "BR", []int{2025, 2026, 2027})
	if err != nil || len(syncs) != 1 || syncs[0].Year != 2026 {
		t.Fatalf("syncs %+v %v", syncs, err)
	}
	empty, err := repo.FindHolidayYearSyncs(ctx, "BR", nil)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty %#v %v", empty, err)
	}

	// Failure messages are cut to the column size.
	if err := repo.RecordHolidaySyncFailure(ctx, "BR", 2027, strings.Repeat("x", 300)); err != nil {
		t.Fatal(err)
	}
	if f.count(`SELECT length(error_message) FROM holiday_year_syncs WHERE year = 2027`) != 255 {
		t.Fatal("message not truncated")
	}

	// A failing write inside the transaction rolls everything back.
	invalid := []holidays.ProvidedHoliday{{Date: "2028-01-01", Name: "Ok", ExternalKey: "ok", Scope: domain.ScopeNational},
		{Date: "2028-01-02", Name: "Bad", ExternalKey: "bad", Scope: "UNKNOWN"}}
	if _, err := repo.ReplaceSyncedHolidayYear(ctx, "BR", 2028, invalid, false); err == nil {
		t.Fatal("expected a check violation")
	}
	if f.count(`SELECT count(*) FROM holidays WHERE date >= '2028-01-01'`) != 0 || f.count(`SELECT count(*) FROM holiday_year_syncs WHERE year = 2028`) != 0 {
		t.Fatal("partial write")
	}
}

func TestRepository_LookupsOfMissingRows(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	missing := "00000000-0000-4000-8000-000000000999"
	holiday, err := f.repo.FindHolidayByID(ctx, missing)
	if err != nil || holiday != nil {
		t.Fatalf("%+v %v", holiday, err)
	}
	rule, err := f.repo.FindHolidayRuleByID(ctx, missing)
	if err != nil || rule != nil {
		t.Fatalf("%+v %v", rule, err)
	}
	deleted, err := f.repo.DeleteHolidayRule(ctx, missing, missing)
	if err != nil || deleted {
		t.Fatalf("%v %v", deleted, err)
	}
	rules, err := f.repo.FindHolidayRules(ctx, missing, []string{})
	if err != nil || rules == nil || len(rules) != 0 {
		t.Fatalf("%#v %v", rules, err)
	}
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func TestRepository_WithDBJoinsTheCallerTransaction(t *testing.T) {
	f := newIntegration(t, "2026-10-01T15:00:00Z")
	tx, err := f.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.repo.WithDB(tx).ReplaceSyncedHolidayYear(ctx, "BR", 2026, providedHolidays, false); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if f.count(`SELECT count(*) FROM holidays`) != 0 || f.count(`SELECT count(*) FROM holiday_year_syncs`) != 0 {
		t.Fatal("the savepoint escaped the caller transaction")
	}
}

// The real users package satisfies the holiday dependencies, so cmd/server can wire it directly.
var (
	_ holidays.RootFinder    = (*users.Repository)(nil)
	_ holidays.TeamLister    = (*users.Repository)(nil)
	_ holidays.AccessChecker = (*users.Service)(nil)
)
