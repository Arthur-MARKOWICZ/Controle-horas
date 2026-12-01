package testutil

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"controle-horas/backend-go/internal/database"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/ids"
)

// DefaultPassword is the plain password behind the default PasswordHash of UserParams.
const DefaultPassword = "Password123"

var (
	emailSequence atomic.Int64
	hashOnce      sync.Once
	defaultHash   string
)

// DefaultPasswordHash is a bcrypt hash of DefaultPassword (minimum cost, computed once).
func DefaultPasswordHash() string {
	hashOnce.Do(func() {
		hash, err := bcrypt.GenerateFromPassword([]byte(DefaultPassword), bcrypt.MinCost)
		if err != nil {
			panic(err)
		}
		defaultHash = string(hash)
	})
	return defaultHash
}

// UserParams describes a user row. Start from ScheduledUser() or UnscheduledUser() and change fields.
type UserParams struct {
	ID                   string // empty: random UUID
	Name                 string
	Email                string // empty: unique user-<n>@example.com
	PasswordHash         string // empty: DefaultPasswordHash()
	Role                 domain.UserRole
	ManagerID            *string
	CreatedByID          *string
	WorkStartDate        *string // "YYYY-MM-DD"
	DailyWorkloadMinutes int
	StandardEntryTime    *string // "HH:MM"
	StandardExitTime     *string
	LunchEnabled         bool
	LunchDurationMinutes int
	WorkDays             []domain.WorkDay
	HourBankMinutes      int
	DeactivatedAt        *time.Time
	CreatedAt            *time.Time // nil: NOW()
}

// ScheduledUser is a root ADMIN working Monday-Friday 08:00-17:00 with 60 min lunch (480 min net),
// like the fixture of service-characterization.test.ts.
func ScheduledUser() UserParams {
	return UserParams{
		Name: "Test User", Role: domain.RoleAdmin, WorkStartDate: Ptr("2026-07-01"),
		DailyWorkloadMinutes: 480, StandardEntryTime: Ptr("08:00"), StandardExitTime: Ptr("17:00"),
		LunchEnabled: true, LunchDurationMinutes: 60,
		WorkDays: []domain.WorkDay{domain.Monday, domain.Tuesday, domain.Wednesday, domain.Thursday, domain.Friday},
	}
}

// UnscheduledUser matches a freshly registered account: no schedule, no work days, no lunch.
func UnscheduledUser() UserParams {
	return UserParams{Name: "Test User", Role: domain.RoleAdmin, WorkDays: []domain.WorkDay{}}
}

// InsertUser inserts the user plus its initial user_work_schedule_versions row (effective
// 0001-01-01), like UserRepository.createUser, and returns it as the repositories would.
func InsertUser(t testing.TB, db database.DBTX, params UserParams) domain.User {
	t.Helper()
	ctx := context.Background()
	if params.ID == "" {
		params.ID = ids.New()
	}
	if params.Email == "" {
		params.Email = fmt.Sprintf("user-%d@example.com", emailSequence.Add(1))
	}
	if params.PasswordHash == "" {
		params.PasswordHash = DefaultPasswordHash()
	}
	if params.Role == "" {
		params.Role = domain.RoleAdmin
	}
	// createUser stores '' (not NULL) for an empty schedule; saveUser is the one that writes NULL.
	workDays := domain.JoinWorkDays(params.WorkDays)
	_, err := db.Exec(ctx,
		`INSERT INTO users (
		   id, name, email, password_hash, role, manager_id, created_by_id, work_start_date,
		   daily_workload_minutes, standard_entry_time, standard_exit_time,
		   lunch_enabled, lunch_duration_minutes, work_days, hour_bank_minutes, deactivated_at, created_at, updated_at
		 ) VALUES ($1,$2,$3,$4,$5,$6,$7,$8::date,$9,$10::time,$11::time,$12,$13,$14,$15,$16,
		           COALESCE($17, NOW()), COALESCE($17, NOW()))`,
		params.ID, params.Name, params.Email, params.PasswordHash, string(params.Role), params.ManagerID,
		params.CreatedByID, params.WorkStartDate, params.DailyWorkloadMinutes, params.StandardEntryTime,
		params.StandardExitTime, params.LunchEnabled, params.LunchDurationMinutes, workDays,
		params.HourBankMinutes, params.DeactivatedAt, params.CreatedAt)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	_, err = db.Exec(ctx,
		`INSERT INTO user_work_schedule_versions(user_id, effective_from, work_days) VALUES ($1, DATE '0001-01-01', $2)`,
		params.ID, workDays)
	if err != nil {
		t.Fatalf("insert work schedule version: %v", err)
	}
	return FindUser(t, db, params.ID)
}

// FindUser loads a user with the same columns and mapping as UserRepository (DATE/TIME as text,
// timestamps truncated to milliseconds). Fails the test when it does not exist.
func FindUser(t testing.TB, db database.DBTX, id string) domain.User {
	t.Helper()
	var user domain.User
	var role string
	var workDays *string
	err := db.QueryRow(context.Background(),
		`SELECT u.id, u.name, u.email, u.password_hash, u.role, u.manager_id, manager.name AS manager_name,
		        u.created_by_id, u.daily_workload_minutes, u.standard_entry_time::text, u.standard_exit_time::text,
		        u.lunch_enabled, u.lunch_duration_minutes, u.work_days, u.work_start_date::text, u.hour_bank_minutes,
		        u.total_worked_days, u.scheduled_worked_days, u.outside_schedule_worked_days, u.deactivated_at, u.created_at, u.updated_at
		   FROM users u LEFT JOIN users manager ON manager.id = u.manager_id
		  WHERE u.id = $1`, id).Scan(
		&user.ID, &user.Name, &user.Email, &user.PasswordHash, &role, &user.ManagerID, &user.ManagerName,
		&user.CreatedByID, &user.DailyWorkloadMinutes, &user.StandardEntryTime, &user.StandardExitTime,
		&user.LunchEnabled, &user.LunchDurationMinutes, &workDays, &user.WorkStartDate, &user.HourBankMinutes,
		&user.WorkedDayTotals.Total, &user.WorkedDayTotals.InSchedule, &user.WorkedDayTotals.OutsideSchedule,
		&user.DeactivatedAt, &user.CreatedAt, &user.UpdatedAt)
	if err != nil {
		t.Fatalf("find user %s: %v", id, err)
	}
	user.Role = domain.UserRole(role)
	user.WorkDays = domain.NormalizeWorkDays(workDays)
	user.DeactivatedAt = domain.TruncateMillisPtr(user.DeactivatedAt)
	user.CreatedAt = domain.TruncateMillis(user.CreatedAt)
	user.UpdatedAt = domain.TruncateMillis(user.UpdatedAt)
	return user
}

// WorkLogParams describes a work_logs row. CloseReason defaults to EXIT when ExitAt is set.
type WorkLogParams struct {
	ID          string // empty: random UUID
	UserID      string
	EntryAt     time.Time
	ExitAt      *time.Time
	CloseReason *domain.CloseReason
}

// InsertWorkLog inserts a work log and returns it as the repositories would.
func InsertWorkLog(t testing.TB, db database.DBTX, params WorkLogParams) domain.WorkLog {
	t.Helper()
	if params.ID == "" {
		params.ID = ids.New()
	}
	if params.ExitAt != nil && params.CloseReason == nil {
		params.CloseReason = Ptr(domain.CloseExit)
	}
	var reason *string
	if params.CloseReason != nil {
		reason = Ptr(string(*params.CloseReason))
	}
	log := domain.WorkLog{ID: params.ID, UserID: params.UserID, EntryAt: params.EntryAt, ExitAt: params.ExitAt}
	err := db.QueryRow(context.Background(),
		`INSERT INTO work_logs (id, user_id, entry_at, exit_at, close_reason, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, NOW(), NOW())
		 RETURNING entry_at, exit_at, close_reason, created_at, updated_at`,
		params.ID, params.UserID, params.EntryAt, params.ExitAt, reason,
	).Scan(&log.EntryAt, &log.ExitAt, &reason, &log.CreatedAt, &log.UpdatedAt)
	if err != nil {
		t.Fatalf("insert work log: %v", err)
	}
	if reason != nil {
		log.CloseReason = Ptr(domain.CloseReason(*reason))
	}
	log.EntryAt = domain.TruncateMillis(log.EntryAt)
	log.ExitAt = domain.TruncateMillisPtr(log.ExitAt)
	log.CreatedAt = domain.TruncateMillis(log.CreatedAt)
	log.UpdatedAt = domain.TruncateMillis(log.UpdatedAt)
	return log
}
