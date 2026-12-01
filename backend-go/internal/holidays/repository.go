package holidays

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/database"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/ids"
)

// MessageManualHolidayConflict is the 409 of a manual holiday whose name already exists on that date.
const MessageManualHolidayConflict = "A holiday with this name already exists on this date"

const maxSyncFailureMessageLength = 255

// SyncStatus is holiday_year_syncs.status.
type SyncStatus string

const (
	SyncSuccess SyncStatus = "SUCCESS"
	SyncFailed  SyncStatus = "FAILED"
)

// YearSync is one row of holiday_year_syncs (HolidayYearSync).
type YearSync struct {
	Year         int
	Status       SyncStatus
	HolidayCount int
	SyncedAt     time.Time
}

// ResolvedHoliday is a holiday in a period together with the rule that wins for one user, if any.
// Every Rule* field is nil when no rule applies.
type ResolvedHoliday struct {
	Holiday          domain.Holiday
	RuleID           *string
	RuleUserID       *string
	RuleDayOff       *bool
	RuleObservedDate *string
	RuleBridgeDate   *string
}

// Rule is a holiday_rules row joined with its holiday and target user (HolidayRule).
// UserID is nil for an organization-wide rule.
type Rule struct {
	ID             string
	OrganizationID string
	HolidayID      string
	HolidayDate    string
	HolidayName    string
	UserID         *string
	UserName       *string
	DayOff         bool
	ObservedDate   *string
	BridgeDate     *string
	Notes          *string
	CreatedByID    *string
	CreatedByName  string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// RuleRecord is what upsertHolidayRules writes (HolidayRuleInput of the repository).
type RuleRecord struct {
	OrganizationID string
	HolidayID      string
	UserID         *string
	DayOff         bool
	ObservedDate   *string
	BridgeDate     *string
	Notes          *string
	CreatedByID    string
	CreatedByName  string
}

// ManualHolidayRecord is what createManualHoliday writes (ManualHolidayInput of the repository).
type ManualHolidayRecord struct {
	OrganizationID  string
	CountryCode     string
	SubdivisionCode *string
	Date            string
	Name            string
	Scope           domain.HolidayScope
	CreatedByID     string
}

// Repository ports HolidayRepository (holiday-repository.ts) with the same SQL.
type Repository struct{ db database.DB }

func NewRepository(db database.DB) *Repository { return &Repository{db: db} }

// WithDB binds the repository to a transaction.
func (r *Repository) WithDB(db database.DB) *Repository { return &Repository{db: db} }

var (
	_ Store     = (*Repository)(nil)
	_ SyncStore = (*Repository)(nil)
)

const holidayColumns = `id, organization_id, country_code, subdivision_code, date::TEXT AS date, name, scope, source`

const holidayRuleColumns = `
  rule.id, rule.organization_id, rule.holiday_id, rule.user_id, rule.day_off, rule.notes,
  rule.observed_date::TEXT AS observed_date, rule.bridge_date::TEXT AS bridge_date,
  rule.created_by_id, rule.created_by_name, rule.created_at, rule.updated_at,
  holiday.date::TEXT AS holiday_date, holiday.name AS holiday_name, target.name AS user_name`

const holidayRuleJoins = `
  FROM holiday_rules rule
  JOIN holidays holiday ON holiday.id = rule.holiday_id
  LEFT JOIN users target ON target.id = rule.user_id`

const yearSyncColumns = `year,status,holiday_count,synced_at`

func (r *Repository) FindHolidayYearSyncs(ctx context.Context, countryCode string, years []int) ([]YearSync, error) {
	if len(years) == 0 {
		return []YearSync{}, nil
	}
	rows, err := r.db.Query(ctx,
		`SELECT `+yearSyncColumns+` FROM holiday_year_syncs
		 WHERE country_code=$1 AND year = ANY($2::INTEGER[]) ORDER BY year ASC`,
		countryCode, years)
	if err != nil {
		return nil, fmt.Errorf("find holiday year syncs: %w", err)
	}
	result, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (YearSync, error) { return scanYearSync(row) })
	if err != nil {
		return nil, fmt.Errorf("find holiday year syncs: %w", err)
	}
	return result, nil
}

// ReplaceSyncedHolidayYear persists one synced year atomically. The advisory lock plus the
// re-check inside the transaction make concurrent requests for the same year write only once;
// force (administrative resync) skips the re-check and upserts again.
func (r *Repository) ReplaceSyncedHolidayYear(ctx context.Context, countryCode string, year int, provided []ProvidedHoliday, force bool) (YearSync, error) {
	var result YearSync
	err := database.WithTx(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, fmt.Sprintf("holiday-sync-%s-%d", countryCode, year)); err != nil {
			return err
		}
		if !force {
			existing, err := scanYearSync(tx.QueryRow(ctx,
				`SELECT `+yearSyncColumns+` FROM holiday_year_syncs
				 WHERE country_code=$1 AND year=$2 AND status='SUCCESS'`, countryCode, year))
			if err == nil {
				result = existing
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		for _, holiday := range provided {
			_, err := tx.Exec(ctx,
				`INSERT INTO holidays(id,organization_id,country_code,subdivision_code,date,name,scope,source,external_key,created_at,updated_at)
				 VALUES ($1,NULL,$2,$3,$4::DATE,$5,$6,'NAGER',$7,NOW(),NOW())
				 ON CONFLICT (country_code,date,(COALESCE(subdivision_code,'')),external_key) WHERE source='NAGER'
				 DO UPDATE SET name=EXCLUDED.name,scope=EXCLUDED.scope,updated_at=NOW()`,
				ids.New(), countryCode, holiday.SubdivisionCode, holiday.Date, holiday.Name, string(holiday.Scope), holiday.ExternalKey)
			if err != nil {
				return err
			}
		}
		saved, err := scanYearSync(tx.QueryRow(ctx,
			`INSERT INTO holiday_year_syncs(country_code,year,status,holiday_count,attempts,error_message,synced_at)
			 VALUES ($1,$2,'SUCCESS',$3,1,NULL,NOW())
			 ON CONFLICT (country_code,year) DO UPDATE SET
			   status='SUCCESS', holiday_count=EXCLUDED.holiday_count,
			   attempts=holiday_year_syncs.attempts + 1, error_message=NULL, synced_at=NOW()
			 RETURNING `+yearSyncColumns, countryCode, year, len(provided)))
		result = saved
		return err
	})
	if err != nil {
		return YearSync{}, fmt.Errorf("replace synced holiday year: %w", err)
	}
	return result, nil
}

func (r *Repository) RecordHolidaySyncFailure(ctx context.Context, countryCode string, year int, message string) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO holiday_year_syncs(country_code,year,status,holiday_count,attempts,error_message,synced_at)
		 VALUES ($1,$2,'FAILED',0,1,$3,NOW())
		 ON CONFLICT (country_code,year) DO UPDATE SET
		   status='FAILED', attempts=holiday_year_syncs.attempts + 1,
		   error_message=EXCLUDED.error_message, synced_at=NOW()`,
		countryCode, year, sliceJS(message, maxSyncFailureMessageLength))
	if err != nil {
		return fmt.Errorf("record holiday sync failure: %w", err)
	}
	return nil
}

// FindResolvedHolidays returns the holidays in a period with the rule that wins for one user.
//
// The precedence "user rule beats organization rule beats no rule" is decided by the ORDER BY:
// false (a user rule) sorts before true (an organization rule) and DISTINCT ON keeps the first.
// A holiday outside the period still comes back when its rule moves or bridges a day into it.
// With startDate > endDate every BETWEEN is false and nothing comes back.
func (r *Repository) FindResolvedHolidays(ctx context.Context, countryCode, organizationID, userID, startDate, endDate string) ([]ResolvedHoliday, error) {
	rows, err := r.db.Query(ctx,
		`SELECT resolved.id, resolved.organization_id, resolved.country_code, resolved.subdivision_code,
		        resolved.date, resolved.name, resolved.scope, resolved.source,
		        resolved.rule_id, resolved.rule_user_id, resolved.rule_day_off,
		        resolved.rule_observed_date, resolved.rule_bridge_date
		 FROM (
		   SELECT DISTINCT ON (h.id)
		     h.id, h.organization_id, h.country_code, h.subdivision_code, h.date::TEXT AS date,
		     h.name, h.scope, h.source,
		     r.id AS rule_id, r.user_id AS rule_user_id, r.day_off AS rule_day_off,
		     r.observed_date::TEXT AS rule_observed_date, r.bridge_date::TEXT AS rule_bridge_date
		   FROM holidays h
		   LEFT JOIN holiday_rules r
		          ON r.holiday_id = h.id AND r.organization_id = $2
		         AND (r.user_id IS NULL OR r.user_id = $3)
		   WHERE h.country_code = $1
		     AND (h.organization_id IS NULL OR h.organization_id = $2)
		     AND (h.date BETWEEN $4::DATE AND $5::DATE
		          OR r.observed_date BETWEEN $4::DATE AND $5::DATE
		          OR r.bridge_date BETWEEN $4::DATE AND $5::DATE)
		   ORDER BY h.id, (r.user_id IS NULL) ASC NULLS LAST
		 ) resolved
		 ORDER BY resolved.date ASC, resolved.name ASC`,
		countryCode, organizationID, userID, startDate, endDate)
	if err != nil {
		return nil, fmt.Errorf("find resolved holidays: %w", err)
	}
	result, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ResolvedHoliday, error) {
		var resolved ResolvedHoliday
		holiday := &resolved.Holiday
		var scope, source string
		err := row.Scan(&holiday.ID, &holiday.OrganizationID, &holiday.CountryCode, &holiday.SubdivisionCode,
			&holiday.Date, &holiday.Name, &scope, &source,
			&resolved.RuleID, &resolved.RuleUserID, &resolved.RuleDayOff, &resolved.RuleObservedDate, &resolved.RuleBridgeDate)
		holiday.Scope, holiday.Source = domain.HolidayScope(scope), domain.HolidaySource(source)
		return resolved, err
	})
	if err != nil {
		return nil, fmt.Errorf("find resolved holidays: %w", err)
	}
	return result, nil
}

func (r *Repository) FindHolidayByID(ctx context.Context, id string) (*domain.Holiday, error) {
	return findHoliday(ctx, r.db, id)
}

// FindHolidayRules lists the rules of an organization, newest holiday first. A nil userIDs means
// every rule; a non-nil slice keeps the organization-wide rules plus the ones about those users.
func (r *Repository) FindHolidayRules(ctx context.Context, organizationID string, userIDs []string) ([]Rule, error) {
	var filter any
	if userIDs != nil {
		filter = userIDs
	}
	return findRules(ctx, r.db,
		`SELECT `+holidayRuleColumns+` `+holidayRuleJoins+`
		 WHERE rule.organization_id=$1
		   AND ($2::UUID[] IS NULL OR rule.user_id IS NULL OR rule.user_id = ANY($2::UUID[]))
		 ORDER BY holiday.date DESC, rule.created_at DESC`,
		organizationID, filter)
}

func (r *Repository) FindHolidayRuleByID(ctx context.Context, id string) (*Rule, error) {
	rules, err := findRules(ctx, r.db, `SELECT `+holidayRuleColumns+` `+holidayRuleJoins+` WHERE rule.id=$1`, id)
	if err != nil || len(rules) == 0 {
		return nil, err
	}
	return &rules[0], nil
}

// UpsertHolidayRules writes every rule in one transaction: an organization-wide rule is unique
// per (organization, holiday) and a user rule per (holiday, user), so a second write updates.
func (r *Repository) UpsertHolidayRules(ctx context.Context, inputs []RuleRecord) ([]Rule, error) {
	var saved []Rule
	err := database.WithTx(ctx, r.db, func(tx pgx.Tx) error {
		savedIDs := make([]string, 0, len(inputs))
		for _, input := range inputs {
			conflict := `ON CONFLICT (organization_id, holiday_id) WHERE user_id IS NULL`
			if input.UserID != nil {
				conflict = `ON CONFLICT (holiday_id, user_id) WHERE user_id IS NOT NULL`
			}
			var id string
			err := tx.QueryRow(ctx,
				`INSERT INTO holiday_rules(
				   id, organization_id, holiday_id, user_id, day_off, observed_date, bridge_date, notes,
				   created_by_id, created_by_name, created_at, updated_at)
				 VALUES ($1,$2,$3,$4,$5,$6::DATE,$7::DATE,$8,$9,$10,NOW(),NOW())
				 `+conflict+` DO UPDATE SET
				   day_off=EXCLUDED.day_off, observed_date=EXCLUDED.observed_date,
				   bridge_date=EXCLUDED.bridge_date, notes=EXCLUDED.notes,
				   created_by_id=EXCLUDED.created_by_id, created_by_name=EXCLUDED.created_by_name,
				   updated_at=NOW()
				 RETURNING id`,
				ids.New(), input.OrganizationID, input.HolidayID, input.UserID, input.DayOff,
				input.ObservedDate, input.BridgeDate, input.Notes, input.CreatedByID, input.CreatedByName,
			).Scan(&id)
			if err != nil {
				return err
			}
			savedIDs = append(savedIDs, id)
		}
		var err error
		saved, err = findRules(ctx, tx,
			`SELECT `+holidayRuleColumns+` `+holidayRuleJoins+` WHERE rule.id = ANY($1::UUID[])
			 ORDER BY holiday.date DESC, rule.created_at DESC`, savedIDs)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("upsert holiday rules: %w", err)
	}
	return saved, nil
}

func (r *Repository) DeleteHolidayRule(ctx context.Context, id, organizationID string) (bool, error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM holiday_rules WHERE id=$1 AND organization_id=$2`, id, organizationID)
	if err != nil {
		return false, fmt.Errorf("delete holiday rule: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// CreateManualHoliday registers a company holiday. A duplicated name on the same date (case
// insensitive, per organization) becomes a 409 with the TS message.
func (r *Repository) CreateManualHoliday(ctx context.Context, input ManualHolidayRecord) (domain.Holiday, error) {
	id := ids.New()
	_, err := r.db.Exec(ctx,
		`INSERT INTO holidays(
		   id, organization_id, country_code, subdivision_code, date, name, scope, source,
		   external_key, created_by_id, created_at, updated_at)
		 VALUES ($1,$2,$3,$4,$5::DATE,$6,$7,'MANUAL',NULL,$8,NOW(),NOW())`,
		id, input.OrganizationID, input.CountryCode, input.SubdivisionCode, input.Date, input.Name,
		string(input.Scope), input.CreatedByID)
	if err != nil {
		if apperr.IsUniqueViolation(err) {
			return domain.Holiday{}, apperr.Conflict(MessageManualHolidayConflict)
		}
		return domain.Holiday{}, fmt.Errorf("create manual holiday: %w", err)
	}
	holiday, err := findHoliday(ctx, r.db, id)
	if err != nil {
		return domain.Holiday{}, err
	}
	if holiday == nil {
		return domain.Holiday{}, fmt.Errorf("create manual holiday: %s vanished after insert", id)
	}
	return *holiday, nil
}

// DeleteManualHoliday removes only a manual holiday of the given organization; its rules cascade.
func (r *Repository) DeleteManualHoliday(ctx context.Context, id, organizationID string) (bool, error) {
	tag, err := r.db.Exec(ctx,
		`DELETE FROM holidays WHERE id=$1 AND organization_id=$2 AND source='MANUAL'`, id, organizationID)
	if err != nil {
		return false, fmt.Errorf("delete manual holiday: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func findHoliday(ctx context.Context, db database.DBTX, id string) (*domain.Holiday, error) {
	var holiday domain.Holiday
	var scope, source string
	err := db.QueryRow(ctx, `SELECT `+holidayColumns+` FROM holidays WHERE id=$1`, id).Scan(
		&holiday.ID, &holiday.OrganizationID, &holiday.CountryCode, &holiday.SubdivisionCode,
		&holiday.Date, &holiday.Name, &scope, &source)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find holiday: %w", err)
	}
	holiday.Scope, holiday.Source = domain.HolidayScope(scope), domain.HolidaySource(source)
	return &holiday, nil
}

func findRules(ctx context.Context, db database.DBTX, sql string, arguments ...any) ([]Rule, error) {
	rows, err := db.Query(ctx, sql, arguments...)
	if err != nil {
		return nil, fmt.Errorf("find holiday rules: %w", err)
	}
	result, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Rule, error) {
		var rule Rule
		err := row.Scan(&rule.ID, &rule.OrganizationID, &rule.HolidayID, &rule.UserID, &rule.DayOff, &rule.Notes,
			&rule.ObservedDate, &rule.BridgeDate, &rule.CreatedByID, &rule.CreatedByName, &rule.CreatedAt, &rule.UpdatedAt,
			&rule.HolidayDate, &rule.HolidayName, &rule.UserName)
		rule.CreatedAt, rule.UpdatedAt = domain.TruncateMillis(rule.CreatedAt), domain.TruncateMillis(rule.UpdatedAt)
		return rule, err
	})
	if err != nil {
		return nil, fmt.Errorf("find holiday rules: %w", err)
	}
	return result, nil
}

func scanYearSync(row pgx.Row) (YearSync, error) {
	var sync YearSync
	var status string
	if err := row.Scan(&sync.Year, &status, &sync.HolidayCount, &sync.SyncedAt); err != nil {
		return YearSync{}, err
	}
	sync.Status, sync.SyncedAt = SyncStatus(status), domain.TruncateMillis(sync.SyncedAt)
	return sync, nil
}
