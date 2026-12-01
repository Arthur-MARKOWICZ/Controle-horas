package users

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/database"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/ids"
)

// NewUser mirrors NewUser of user-repository.ts. Times are "HH:MM[:SS]", dates "YYYY-MM-DD".
type NewUser struct {
	Name                 string
	Email                string
	PasswordHash         string
	Role                 domain.UserRole
	ManagerID            *string
	CreatedByID          *string
	WorkStartDate        *string
	DailyWorkloadMinutes int
	StandardEntryTime    *string
	StandardExitTime     *string
	LunchEnabled         bool
	LunchDurationMinutes int
	WorkDays             []domain.WorkDay
}

// Repository ports UserRepository with identical SQL semantics.
type Repository struct{ db database.DB }

func NewRepository(db database.DB) *Repository { return &Repository{db: db} }

// WithDB binds the repository to a transaction (its own transactions become savepoints).
func (r *Repository) WithDB(db database.DB) *Repository { return &Repository{db: db} }

const userColumns = `
  u.id, u.name, u.email, u.password_hash, u.role, u.manager_id,
  manager.name AS manager_name, u.created_by_id, u.daily_workload_minutes,
  u.standard_entry_time::text, u.standard_exit_time::text, u.lunch_enabled,
  u.lunch_duration_minutes, u.work_days, u.work_start_date::text, u.hour_bank_minutes,
  u.total_worked_days, u.scheduled_worked_days, u.outside_schedule_worked_days, u.deactivated_at, u.created_at, u.updated_at`

const userFrom = ` FROM users u LEFT JOIN users manager ON manager.id = u.manager_id`

func scanUser(row pgx.Row) (domain.User, error) {
	var user domain.User
	var role string
	var workDays *string
	err := row.Scan(&user.ID, &user.Name, &user.Email, &user.PasswordHash, &role, &user.ManagerID,
		&user.ManagerName, &user.CreatedByID, &user.DailyWorkloadMinutes, &user.StandardEntryTime,
		&user.StandardExitTime, &user.LunchEnabled, &user.LunchDurationMinutes, &workDays, &user.WorkStartDate,
		&user.HourBankMinutes, &user.WorkedDayTotals.Total, &user.WorkedDayTotals.InSchedule,
		&user.WorkedDayTotals.OutsideSchedule, &user.DeactivatedAt, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		return domain.User{}, err
	}
	user.Role = domain.UserRole(role)
	user.WorkDays = domain.NormalizeWorkDays(workDays)
	user.DeactivatedAt = domain.TruncateMillisPtr(user.DeactivatedAt)
	user.CreatedAt = domain.TruncateMillis(user.CreatedAt)
	user.UpdatedAt = domain.TruncateMillis(user.UpdatedAt)
	return user, nil
}

func findOne(ctx context.Context, db database.DBTX, where string, argument any) (*domain.User, error) {
	user, err := scanUser(db.QueryRow(ctx, `SELECT `+userColumns+userFrom+` WHERE `+where, argument))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *Repository) findMany(ctx context.Context, sql string, arguments ...any) ([]domain.User, error) {
	rows, err := r.db.Query(ctx, sql, arguments...)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.User, error) { return scanUser(row) })
	if err != nil {
		return nil, err
	}
	if found == nil {
		found = []domain.User{}
	}
	return found, nil
}

// FindUserByEmail returns nil when no user has exactly this email (callers normalize it).
func (r *Repository) FindUserByEmail(ctx context.Context, email string) (*domain.User, error) {
	return findOne(ctx, r.db, `u.email = $1`, email)
}

// FindUserByID returns nil when the user does not exist. id must be a UUID (PostgreSQL rejects
// anything else with 22P02, which becomes a 500 like in TS).
func (r *Repository) FindUserByID(ctx context.Context, id string) (*domain.User, error) {
	return findOne(ctx, r.db, `u.id = $1`, id)
}

func (r *Repository) EmailExists(ctx context.Context, email string) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email = $1) AS exists`, email).Scan(&exists)
	return exists, err
}

// CreateUser inserts the user and its initial schedule version (effective 0001-01-01) in one
// transaction. A unique violation becomes 409 "Email is already registered". work_days is stored
// as ” (not NULL) when empty, like the TS code.
func (r *Repository) CreateUser(ctx context.Context, input NewUser) (domain.User, error) {
	id := ids.New()
	workDays := domain.JoinWorkDays(input.WorkDays)
	err := database.WithTx(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`INSERT INTO users (
			   id, name, email, password_hash, role, manager_id, created_by_id, work_start_date,
			   daily_workload_minutes, standard_entry_time, standard_exit_time,
			   lunch_enabled, lunch_duration_minutes, work_days, created_at, updated_at
			 ) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::date,$9,$10::time,$11::time,$12,$13,$14,NOW(),NOW())`,
			id, input.Name, input.Email, input.PasswordHash, string(input.Role), input.ManagerID, input.CreatedByID,
			input.WorkStartDate, input.DailyWorkloadMinutes, input.StandardEntryTime, input.StandardExitTime,
			input.LunchEnabled, input.LunchDurationMinutes, workDays); err != nil {
			return err
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO user_work_schedule_versions(user_id,effective_from,work_days)
			 VALUES ($1,DATE '0001-01-01',$2)`, id, workDays)
		return err
	})
	if err != nil {
		if apperr.IsUniqueViolation(err) {
			return domain.User{}, apperr.Conflict(MessageEmailRegistered)
		}
		return domain.User{}, fmt.Errorf("create user: %w", err)
	}
	return r.mustFind(ctx, id)
}

// SaveUser updates the editable columns and, when the work days change, upserts a schedule version
// effective tomorrow in America/Sao_Paulo. work_days is stored as NULL when empty.
func (r *Repository) SaveUser(ctx context.Context, user domain.User) (domain.User, error) {
	workDays := domain.JoinWorkDays(user.WorkDays)
	var storedWorkDays *string
	if workDays != "" {
		storedWorkDays = &workDays
	}
	err := database.WithTx(ctx, r.db, func(tx pgx.Tx) error {
		var current *string
		if err := tx.QueryRow(ctx, `SELECT work_days FROM users WHERE id=$1 FOR UPDATE`, user.ID).Scan(&current); err != nil &&
			!errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE users SET name=$2, email=$3, role=$4, manager_id=$5, work_start_date=$6::date,
			 daily_workload_minutes=$7, standard_entry_time=$8::time, standard_exit_time=$9::time,
			 lunch_enabled=$10, lunch_duration_minutes=$11, work_days=$12, updated_at=NOW()
			 WHERE id=$1`,
			user.ID, user.Name, user.Email, string(user.Role), user.ManagerID, user.WorkStartDate,
			user.DailyWorkloadMinutes, user.StandardEntryTime, user.StandardExitTime, user.LunchEnabled,
			user.LunchDurationMinutes, storedWorkDays); err != nil {
			return err
		}
		previous := ""
		if current != nil {
			previous = *current
		}
		if previous == workDays {
			return nil
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO user_work_schedule_versions(user_id,effective_from,work_days)
			 VALUES ($1,(NOW() AT TIME ZONE 'America/Sao_Paulo')::DATE + 1,$2)
			 ON CONFLICT (user_id,effective_from) DO UPDATE SET work_days=EXCLUDED.work_days`,
			user.ID, workDays)
		return err
	})
	if err != nil {
		if apperr.IsUniqueViolation(err) {
			return domain.User{}, apperr.Conflict(MessageEmailRegistered)
		}
		return domain.User{}, fmt.Errorf("save user: %w", err)
	}
	return r.mustFind(ctx, user.ID)
}

// SetDeactivated marks (or unmarks) the account as deactivated and returns the updated user.
func (r *Repository) SetDeactivated(ctx context.Context, id string, deactivated bool) (domain.User, error) {
	_, err := r.db.Exec(ctx,
		`UPDATE users SET deactivated_at = CASE WHEN $2 THEN COALESCE(deactivated_at, NOW()) ELSE NULL END, updated_at = NOW()
		 WHERE id = $1`, id, deactivated)
	if err != nil {
		return domain.User{}, err
	}
	return r.mustFind(ctx, id)
}

// CountActiveDirectReports counts reports whose manager_id is managerID and who are not deactivated.
func (r *Repository) CountActiveDirectReports(ctx context.Context, managerID string) (int, error) {
	var total int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) AS total FROM users WHERE manager_id = $1 AND deactivated_at IS NULL`, managerID).Scan(&total)
	return total, err
}

func (r *Repository) mustFind(ctx context.Context, id string) (domain.User, error) {
	user, err := r.FindUserByID(ctx, id)
	if err != nil {
		return domain.User{}, err
	}
	if user == nil {
		return domain.User{}, fmt.Errorf("user %s vanished after write", id)
	}
	return *user, nil
}

// ListCreatedSubtree returns rootID and everyone created below it, ordered by name.
func (r *Repository) ListCreatedSubtree(ctx context.Context, rootID string) ([]domain.User, error) {
	return r.findMany(ctx,
		`WITH RECURSIVE tree AS (
		   SELECT id FROM users WHERE id = $1
		   UNION ALL
		   SELECT child.id FROM users child JOIN tree parent ON child.created_by_id = parent.id
		 )
		 SELECT `+userColumns+userFrom+`
		 JOIN tree ON tree.id = u.id ORDER BY u.name ASC`, rootID)
}

// ListManagerTeam returns the manager and its direct reports, ordered by name.
func (r *Repository) ListManagerTeam(ctx context.Context, managerID string) ([]domain.User, error) {
	return r.findMany(ctx,
		`SELECT `+userColumns+userFrom+` WHERE u.id = $1 OR u.manager_id = $1 ORDER BY u.name ASC`, managerID)
}

// IsInCreatedSubtree reports whether rootID is targetID or one of its creators (transitively).
func (r *Repository) IsInCreatedSubtree(ctx context.Context, rootID, targetID string) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		`WITH RECURSIVE ancestors AS (
		   SELECT id, created_by_id FROM users WHERE id = $2
		   UNION ALL
		   SELECT parent.id, parent.created_by_id FROM users parent
		   JOIN ancestors child ON child.created_by_id = parent.id
		 ) SELECT EXISTS(SELECT 1 FROM ancestors WHERE id = $1) AS exists`,
		rootID, targetID).Scan(&exists)
	return exists, err
}

// FindOrganizationRootID returns the root of the creation tree of userID (nil when the user does not
// exist), walking at most 64 levels like the TS query.
func (r *Repository) FindOrganizationRootID(ctx context.Context, userID string) (*string, error) {
	var id string
	err := r.db.QueryRow(ctx,
		`WITH RECURSIVE ancestors AS (
		   SELECT id, created_by_id, 0 AS depth FROM users WHERE id=$1
		   UNION ALL
		   SELECT parent.id, parent.created_by_id, child.depth + 1
		   FROM users parent JOIN ancestors child ON child.created_by_id = parent.id
		   WHERE child.depth < 64
		 )
		 SELECT id FROM ancestors ORDER BY (created_by_id IS NOT NULL) ASC, depth DESC LIMIT 1`,
		userID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}
