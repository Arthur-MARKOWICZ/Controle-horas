// Package holidays ports backend/src/modules/holidays and holiday-repository.ts: the local holiday
// catalogue (synced from Nager.Date or registered by the company), company rules per holiday and
// the calendar that the workload calculation reads through holidaycal.Source.
package holidays

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidaycal"
	"controle-horas/backend-go/internal/timeutil"
)

const (
	maxPeriodDays  = 366
	minSyncYear    = 1900
	maxSyncYear    = 2200
	maxRuleTargets = 200
	maxNotesLength = 255
	maxNameLength  = 160
	minHolidayYear = 2000
	maxHolidayYear = 2100
	// How far a moved or bridged day off may sit from the holiday itself: generous for any real
	// case and tight enough to catch a mistyped year.
	maxRuleDateDistanceDays = 30
)

var manualHolidayScopes = []domain.HolidayScope{domain.ScopeMunicipal, domain.ScopeCompany}

// Messages identical to holiday-service.ts (and the HTTP gates of app.ts that the handler will need).
const (
	MessageRuleManagerOnly          = "Only administrators and managers can manage holiday rules"
	MessageRootAdministratorOnly    = "Only the root administrator can manage organization-wide holiday rules"
	MessageUserAccessForbidden      = "You do not have permission to access this user"
	MessageHolidayNotFound          = "Holiday not found"
	MessageHolidayRuleNotFound      = "Holiday rule not found"
	MessageManualHolidayNotFound    = "Manual holiday not found"
	MessageDayOffRequired           = "dayOff is required"
	MessageObservedRequiresDayOff   = "observedDate requires the holiday to count as a day off"
	MessageObservedEqualsHoliday    = "observedDate must differ from the holiday date"
	MessageEmptyTargets             = "userIds must contain at least one user"
	MessageNameRequired             = "name is required"
	MessageDateRequired             = "date is required in YYYY-MM-DD format"
	MessageSubdivisionFormat        = "subdivisionCode must follow the BR-SP format"
	MessagePeriodFormat             = "startDate and endDate are required in YYYY-MM-DD format."
	MessagePeriodInverted           = "startDate must be less than or equal to endDate."
	MessageCompanyHolidaysAdminOnly = "Only administrators can manage company holidays"
	MessageSyncAdminOnly            = "Only administrators can synchronize holidays"
)

// Store is what Service needs from the repository (*Repository implements it).
type Store interface {
	FindResolvedHolidays(ctx context.Context, countryCode, organizationID, userID, startDate, endDate string) ([]ResolvedHoliday, error)
	FindHolidayByID(ctx context.Context, id string) (*domain.Holiday, error)
	FindHolidayRules(ctx context.Context, organizationID string, userIDs []string) ([]Rule, error)
	FindHolidayRuleByID(ctx context.Context, id string) (*Rule, error)
	UpsertHolidayRules(ctx context.Context, inputs []RuleRecord) ([]Rule, error)
	DeleteHolidayRule(ctx context.Context, id, organizationID string) (bool, error)
	CreateManualHoliday(ctx context.Context, input ManualHolidayRecord) (domain.Holiday, error)
	DeleteManualHoliday(ctx context.Context, id, organizationID string) (bool, error)
}

// TeamLister is UserRepository.listManagerTeam: the manager plus their direct reports.
type TeamLister interface {
	ListManagerTeam(ctx context.Context, managerID string) ([]domain.User, error)
}

// AccessChecker is UserService.requireAccess: the target user, 404 "User not found" when it does
// not exist, 403 when the actor may not reach it.
type AccessChecker interface {
	RequireAccess(ctx context.Context, actor domain.User, targetID string) (domain.User, error)
}

// OrganizationRoots resolves the organization (root administrator id) of a user.
type OrganizationRoots interface {
	RootIDOf(ctx context.Context, user domain.User) (string, error)
}

// YearSyncer keeps the catalogue filled (*SyncService implements it).
type YearSyncer interface {
	EnsureYears(ctx context.Context, years []int, countryCode string) error
	Resync(ctx context.Context, year int, countryCode string) (YearSync, error)
}

// ManualHolidayInput is the body of POST /api/holidays.
type ManualHolidayInput struct {
	Date            string
	Name            string
	Scope           domain.HolidayScope
	SubdivisionCode *string
}

// RuleInput is the body of PUT /api/holidays/{holidayId}/rule.
type RuleInput struct {
	// UserIDs nil targets the whole organization; a non-nil slice (even empty, which is rejected)
	// targets those users individually. JSON null decodes to nil, [] to an empty slice.
	UserIDs []string
	// DayOff is required; nil reproduces the TS "dayOff is required" check.
	DayOff *bool
	// ObservedDate moves the day off to this date; the holiday itself becomes a working day.
	ObservedDate *string
	// BridgeDate is an extra day off next to the holiday.
	BridgeDate *string
	Notes      *string
}

// Service ports HolidayService. It is also the holidaycal.Source injected into the work-log and
// history services.
type Service struct {
	store         Store
	team          TeamLister
	access        AccessChecker
	organizations OrganizationRoots
	sync          YearSyncer
	countryCode   string
	extraDays     holidaycal.Source
}

var _ holidaycal.Source = (*Service)(nil)

func NewService(store Store, team TeamLister, access AccessChecker, organizations OrganizationRoots, sync YearSyncer, countryCode string) *Service {
	return &Service{store: store, team: team, access: access, organizations: organizations, sync: sync, countryCode: countryCode}
}

// ShowAlso adds another source of days off (vacations) to the calendar returned by Calendar, so the
// user sees them next to the holidays. The balance calculation merges its sources at the composition root.
func (s *Service) ShowAlso(source holidaycal.Source) { s.extraDays = source }

// CalendarFor is the calendar used by the balance calculation (holidaycal.Source).
//
// It reads the local catalogue and never synchronizes: an hour bank can span years, and letting it
// trigger provider requests would turn a dashboard into a fan of external calls. A year that was
// never synchronized simply has no holidays. The range is not validated, exactly like TS: an
// inverted range (start > end, e.g. a future workStartDate) matches nothing in SQL and yields an
// empty calendar.
func (s *Service) CalendarFor(ctx context.Context, user domain.User, startDate, endDate string) (holidaycal.Calendar, error) {
	entries, err := s.resolve(ctx, user, startDate, endDate)
	if err != nil {
		return nil, err
	}
	return holidaycal.Build(entries), nil
}

// Calendar backs GET /api/holidays: validates the period, synchronizes the years it spans (best
// effort) and returns the days inside the window.
func (s *Service) Calendar(ctx context.Context, user domain.User, startDate, endDate string) (domain.HolidayCalendarResponse, error) {
	if err := validatePeriod(startDate, endDate); err != nil {
		return domain.HolidayCalendarResponse{}, err
	}
	if err := s.sync.EnsureYears(ctx, yearsBetween(startDate, endDate), s.countryCode); err != nil {
		return domain.HolidayCalendarResponse{}, err
	}
	var source holidaycal.Source = s
	if s.extraDays != nil {
		source = holidaycal.Merge(s, s.extraDays)
	}
	calendar, err := source.CalendarFor(ctx, user, startDate, endDate)
	if err != nil {
		return domain.HolidayCalendarResponse{}, err
	}
	// A moved or bridged day can fall outside the window its holiday belongs to.
	days := []domain.HolidayDayResponse{}
	for _, day := range calendar.Days() {
		if day.Date >= startDate && day.Date <= endDate {
			days = append(days, domain.HolidayResponse(day))
		}
	}
	return domain.HolidayCalendarResponse{StartDate: startDate, EndDate: endDate, Days: days}, nil
}

// CreateHoliday registers a holiday the provider does not know about (municipal or company).
// Like an organization-wide rule it affects everyone, so only the root administrator may do it.
func (s *Service) CreateHoliday(ctx context.Context, actor domain.User, input ManualHolidayInput) (domain.HolidayDayResponse, error) {
	organizationID, err := s.organizations.RootIDOf(ctx, actor)
	if err != nil {
		return domain.HolidayDayResponse{}, err
	}
	if err := requireOrganizationRule(actor, organizationID); err != nil {
		return domain.HolidayDayResponse{}, err
	}

	name := trimJS(input.Name)
	if name == "" {
		return domain.HolidayDayResponse{}, apperr.Validation(MessageNameRequired)
	}
	if lengthJS(name) > maxNameLength {
		return domain.HolidayDayResponse{}, apperr.Validation(fmt.Sprintf("name must not exceed %d characters", maxNameLength))
	}
	if !datePattern.MatchString(input.Date) {
		return domain.HolidayDayResponse{}, apperr.Validation(MessageDateRequired)
	}
	if year, _ := strconv.Atoi(input.Date[:4]); year < minHolidayYear || year > maxHolidayYear {
		return domain.HolidayDayResponse{}, apperr.Validation(fmt.Sprintf("date must be between %d and %d", minHolidayYear, maxHolidayYear))
	}
	if !isManualScope(input.Scope) {
		return domain.HolidayDayResponse{}, apperr.Validation("scope must be one of " + joinScopes(manualHolidayScopes))
	}
	var subdivisionCode *string
	if input.SubdivisionCode != nil {
		if code := strings.ToUpper(trimJS(*input.SubdivisionCode)); code != "" {
			if !subdivisionPattern.MatchString(code) {
				return domain.HolidayDayResponse{}, apperr.Validation(MessageSubdivisionFormat)
			}
			subdivisionCode = &code
		}
	}

	holiday, err := s.store.CreateManualHoliday(ctx, ManualHolidayRecord{
		OrganizationID: organizationID, CountryCode: s.countryCode, SubdivisionCode: subdivisionCode,
		Date: input.Date, Name: name, Scope: input.Scope, CreatedByID: actor.ID,
	})
	if err != nil {
		return domain.HolidayDayResponse{}, err
	}
	return domain.HolidayResponse(domain.HolidayCalendarDay{
		Date: holiday.Date, Holiday: holiday, DayOff: defaultDayOff(holiday.Scope), Kind: domain.KindHoliday,
	}), nil
}

// DeleteHoliday removes a manual holiday of the actor's organization. A synced holiday belongs to
// the shared catalogue, so it is reported as missing.
func (s *Service) DeleteHoliday(ctx context.Context, actor domain.User, holidayID string) error {
	organizationID, err := s.organizations.RootIDOf(ctx, actor)
	if err != nil {
		return err
	}
	if err := requireOrganizationRule(actor, organizationID); err != nil {
		return err
	}
	removed, err := s.store.DeleteManualHoliday(ctx, holidayID, organizationID)
	if err != nil {
		return err
	}
	if !removed {
		return apperr.NotFound(MessageManualHolidayNotFound)
	}
	return nil
}

// ListRules lists the organization's rules; a manager only sees the organization-wide rules plus
// the ones about their own team.
func (s *Service) ListRules(ctx context.Context, actor domain.User) ([]domain.HolidayRuleResponse, error) {
	if err := requireRuleManager(actor); err != nil {
		return nil, err
	}
	organizationID, err := s.organizations.RootIDOf(ctx, actor)
	if err != nil {
		return nil, err
	}
	var userIDs []string
	if actor.Role == domain.RoleManager {
		team, err := s.team.ListManagerTeam(ctx, actor.ID)
		if err != nil {
			return nil, err
		}
		userIDs = make([]string, 0, len(team))
		for _, member := range team {
			userIDs = append(userIDs, member.ID)
		}
	}
	rules, err := s.store.FindHolidayRules(ctx, organizationID, userIDs)
	if err != nil {
		return nil, err
	}
	return ruleResponses(rules), nil
}

// SaveRule creates or replaces the rule of a holiday for the whole organization (root
// administrator only) or for specific users the actor can reach.
func (s *Service) SaveRule(ctx context.Context, actor domain.User, holidayID string, input RuleInput) ([]domain.HolidayRuleResponse, error) {
	if err := requireRuleManager(actor); err != nil {
		return nil, err
	}
	organizationID, err := s.organizations.RootIDOf(ctx, actor)
	if err != nil {
		return nil, err
	}
	holiday, err := s.store.FindHolidayByID(ctx, holidayID)
	if err != nil {
		return nil, err
	}
	if holiday == nil || (holiday.OrganizationID != nil && *holiday.OrganizationID != "" && *holiday.OrganizationID != organizationID) {
		return nil, apperr.NotFound(MessageHolidayNotFound)
	}
	if input.DayOff == nil {
		return nil, apperr.Validation(MessageDayOffRequired)
	}
	dayOff := *input.DayOff

	targets, err := s.resolveTargets(ctx, actor, organizationID, input.UserIDs)
	if err != nil {
		return nil, err
	}
	var notes *string
	if input.Notes != nil {
		if trimmed := trimJS(*input.Notes); trimmed != "" {
			notes = &trimmed
		}
	}
	if notes != nil && lengthJS(*notes) > maxNotesLength {
		return nil, apperr.Validation(fmt.Sprintf("notes must not exceed %d characters", maxNotesLength))
	}

	observedDate, err := validateRuleDate(input.ObservedDate, holiday.Date, "observedDate")
	if err != nil {
		return nil, err
	}
	bridgeDate, err := validateRuleDate(input.BridgeDate, holiday.Date, "bridgeDate")
	if err != nil {
		return nil, err
	}
	// Moving a day off that does not exist is meaningless; the database check agrees.
	if observedDate != nil && !dayOff {
		return nil, apperr.Validation(MessageObservedRequiresDayOff)
	}
	if observedDate != nil && *observedDate == holiday.Date {
		return nil, apperr.Validation(MessageObservedEqualsHoliday)
	}

	records := make([]RuleRecord, 0, len(targets))
	for _, userID := range targets {
		records = append(records, RuleRecord{
			OrganizationID: organizationID, HolidayID: holidayID, UserID: userID, DayOff: dayOff,
			ObservedDate: observedDate, BridgeDate: bridgeDate, Notes: notes,
			CreatedByID: actor.ID, CreatedByName: actor.Name,
		})
	}
	saved, err := s.store.UpsertHolidayRules(ctx, records)
	if err != nil {
		return nil, err
	}
	return ruleResponses(saved), nil
}

// DeleteRule removes a rule of the actor's organization. An organization-wide rule follows the
// same gate as creating one; a user rule requires access to that user.
func (s *Service) DeleteRule(ctx context.Context, actor domain.User, ruleID string) error {
	if err := requireRuleManager(actor); err != nil {
		return err
	}
	organizationID, err := s.organizations.RootIDOf(ctx, actor)
	if err != nil {
		return err
	}
	rule, err := s.store.FindHolidayRuleByID(ctx, ruleID)
	if err != nil {
		return err
	}
	if rule == nil || rule.OrganizationID != organizationID {
		return apperr.NotFound(MessageHolidayRuleNotFound)
	}
	if rule.UserID == nil || *rule.UserID == "" {
		if err := requireOrganizationRule(actor, organizationID); err != nil {
			return err
		}
	} else if _, err := s.access.RequireAccess(ctx, actor, *rule.UserID); err != nil {
		return err
	}
	_, err = s.store.DeleteHolidayRule(ctx, ruleID, organizationID)
	return err
}

// Sync backs POST /api/holidays/sync (TS resync): forces the provider call for one year. The
// ADMIN-only gate lives in the HTTP layer (MessageSyncAdminOnly), as in TS.
func (s *Service) Sync(ctx context.Context, year int) (domain.HolidaySyncResponse, error) {
	if year < minSyncYear || year > maxSyncYear {
		return domain.HolidaySyncResponse{}, apperr.Validation(fmt.Sprintf("year must be between %d and %d", minSyncYear, maxSyncYear))
	}
	result, err := s.sync.Resync(ctx, year, s.countryCode)
	if err != nil {
		return domain.HolidaySyncResponse{}, err
	}
	return domain.HolidaySyncResponse{
		Year: result.Year, CountryCode: s.countryCode, HolidayCount: result.HolidayCount, SyncedAt: domain.ISO(result.SyncedAt),
	}, nil
}

func (s *Service) resolve(ctx context.Context, user domain.User, startDate, endDate string) ([]holidaycal.Entry, error) {
	organizationID, err := s.organizations.RootIDOf(ctx, user)
	if err != nil {
		return nil, err
	}
	rows, err := s.store.FindResolvedHolidays(ctx, s.countryCode, organizationID, user.ID, startDate, endDate)
	if err != nil {
		return nil, err
	}
	entries := make([]holidaycal.Entry, 0, len(rows))
	for _, row := range rows {
		dayOff := defaultDayOff(row.Holiday.Scope)
		if row.RuleDayOff != nil {
			dayOff = *row.RuleDayOff
		}
		entries = append(entries, holidaycal.Entry{
			Holiday: row.Holiday, RuleID: row.RuleID, DayOff: dayOff,
			ObservedDate: row.RuleObservedDate, BridgeDate: row.RuleBridgeDate,
		})
	}
	return entries, nil
}

// resolveTargets returns nil (one organization-wide rule) or the distinct users, in input order,
// after checking the actor can reach each of them inside the same organization.
func (s *Service) resolveTargets(ctx context.Context, actor domain.User, organizationID string, userIDs []string) ([]*string, error) {
	if userIDs == nil {
		if err := requireOrganizationRule(actor, organizationID); err != nil {
			return nil, err
		}
		return []*string{nil}, nil
	}
	if len(userIDs) == 0 {
		return nil, apperr.Validation(MessageEmptyTargets)
	}
	if len(userIDs) > maxRuleTargets {
		return nil, apperr.Validation(fmt.Sprintf("userIds must not exceed %d users", maxRuleTargets))
	}
	seen := map[string]bool{}
	targets := make([]*string, 0, len(userIDs))
	for _, userID := range userIDs {
		if seen[userID] {
			continue
		}
		seen[userID] = true
		target, err := s.access.RequireAccess(ctx, actor, userID)
		if err != nil {
			return nil, err
		}
		targetOrganizationID, err := s.organizations.RootIDOf(ctx, target)
		if err != nil {
			return nil, err
		}
		if targetOrganizationID != organizationID {
			return nil, apperr.ForbiddenWithMessage(MessageUserAccessForbidden)
		}
		targets = append(targets, &userID)
	}
	return targets, nil
}

// defaultDayOff says whether a holiday is a day off when the company has not configured a rule.
// State level holidays are reported but do not stop the clock: only part of a state observes
// some of them, so opting in has to be an explicit company decision.
func defaultDayOff(scope domain.HolidayScope) bool { return scope != domain.ScopeSubdivision }

func requireRuleManager(actor domain.User) error {
	if actor.Role != domain.RoleAdmin && actor.Role != domain.RoleManager {
		return apperr.ForbiddenWithMessage(MessageRuleManagerOnly)
	}
	return nil
}

// requireOrganizationRule restricts organization-wide changes to the root administrator: anywhere
// else an ADMIN only reaches their own subtree, and this keeps that invariant.
func requireOrganizationRule(actor domain.User, organizationID string) error {
	if actor.Role != domain.RoleAdmin || actor.ID != organizationID {
		return apperr.ForbiddenWithMessage(MessageRootAdministratorOnly)
	}
	return nil
}

func validateRuleDate(value *string, holidayDate, field string) (*string, error) {
	if value == nil || *value == "" {
		return nil, nil
	}
	if !datePattern.MatchString(*value) {
		return nil, apperr.Validation(field + " must follow the YYYY-MM-DD format")
	}
	distance, err := timeutil.DaysBetween(holidayDate, *value)
	if err != nil {
		return nil, err
	}
	if distance > maxRuleDateDistanceDays || distance < -maxRuleDateDistanceDays {
		return nil, apperr.Validation(fmt.Sprintf("%s must be within %d days of the holiday", field, maxRuleDateDistanceDays))
	}
	date := *value
	return &date, nil
}

func validatePeriod(startDate, endDate string) error {
	if !datePattern.MatchString(startDate) || !datePattern.MatchString(endDate) {
		return apperr.Validation(MessagePeriodFormat)
	}
	if timeutil.CompareDates(startDate, endDate) > 0 {
		return apperr.Validation(MessagePeriodInverted)
	}
	// Bounded on purpose: every extra year in the range is one more provider request.
	days, err := timeutil.DaysBetween(startDate, endDate)
	if err != nil {
		return err
	}
	if days+1 > maxPeriodDays {
		return apperr.Validation(fmt.Sprintf("The period must not exceed %d days.", maxPeriodDays))
	}
	return nil
}

func yearsBetween(startDate, endDate string) []int {
	first, _ := strconv.Atoi(startDate[:4])
	last, _ := strconv.Atoi(endDate[:4])
	years := []int{}
	for year := first; year <= last; year++ {
		years = append(years, year)
	}
	return years
}

func isManualScope(scope domain.HolidayScope) bool {
	for _, allowed := range manualHolidayScopes {
		if scope == allowed {
			return true
		}
	}
	return false
}

func joinScopes(scopes []domain.HolidayScope) string {
	parts := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		parts = append(parts, string(scope))
	}
	return strings.Join(parts, ", ")
}

func ruleResponses(rules []Rule) []domain.HolidayRuleResponse {
	result := make([]domain.HolidayRuleResponse, 0, len(rules))
	for _, rule := range rules {
		result = append(result, domain.HolidayRuleResponse{
			ID: rule.ID, HolidayID: rule.HolidayID, HolidayDate: rule.HolidayDate, HolidayName: rule.HolidayName,
			UserID: rule.UserID, UserName: rule.UserName, DayOff: rule.DayOff,
			ObservedDate: rule.ObservedDate, BridgeDate: rule.BridgeDate, Notes: rule.Notes,
			CreatedByName: rule.CreatedByName, CreatedAt: domain.ISO(rule.CreatedAt), UpdatedAt: domain.ISO(rule.UpdatedAt),
		})
	}
	return result
}
