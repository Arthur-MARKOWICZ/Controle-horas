package worklogs

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/database"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/ids"
)

// ImportedWorkLog is one validated row of an import file (ImportedWorkLog in TS).
type ImportedWorkLog struct {
	RowNumber   int
	UserID      string
	EntryAt     time.Time
	ExitAt      time.Time
	CloseReason domain.CloseReason
}

// WorkScheduleVersion is the set of work days in effect from EffectiveFrom ("YYYY-MM-DD") on.
type WorkScheduleVersion struct {
	EffectiveFrom string
	WorkDays      []domain.WorkDay
}

// Repository ports WorkLogRepository (work-log-repository.ts) with identical SQL semantics.
type Repository struct{ db database.DB }

func NewRepository(db database.DB) *Repository { return &Repository{db: db} }

// WithDB binds the repository to a transaction (its own transactions become savepoints).
func (r *Repository) WithDB(db database.DB) *Repository { return &Repository{db: db} }

const workLogColumns = `id, user_id, entry_at, exit_at, close_reason, created_at, updated_at`

const advisoryLockSQL = `SELECT pg_advisory_xact_lock(hashtext($1))`

const overlapSQL = `SELECT id FROM work_logs WHERE user_id = $1 AND entry_at < $3
  AND (exit_at IS NULL OR exit_at > $2) LIMIT 1`

// workedDayTotalsSQL is WORKED_DAY_TOTALS_SQL: counts the distinct local dates touched by closed
// logs, classified by the schedule version in effect on each date.
const workedDayTotalsSQL = `
  WITH worked_dates AS (
    SELECT DISTINCT day.date::DATE AS worked_date
    FROM work_logs log
    CROSS JOIN LATERAL generate_series(
      (log.entry_at AT TIME ZONE 'America/Sao_Paulo')::DATE,
      ((log.exit_at - INTERVAL '1 microsecond') AT TIME ZONE 'America/Sao_Paulo')::DATE,
      INTERVAL '1 day'
    ) AS day(date)
    WHERE log.user_id = $1 AND log.exit_at IS NOT NULL AND log.exit_at > log.entry_at
  ), classified AS (
    SELECT worked_date,
      CASE EXTRACT(ISODOW FROM worked_date)::INTEGER
        WHEN 1 THEN 'MONDAY' WHEN 2 THEN 'TUESDAY' WHEN 3 THEN 'WEDNESDAY'
        WHEN 4 THEN 'THURSDAY' WHEN 5 THEN 'FRIDAY' WHEN 6 THEN 'SATURDAY'
        ELSE 'SUNDAY'
      END = ANY(string_to_array(COALESCE(schedule.work_days, ''), ',')) AS in_schedule
    FROM worked_dates
    LEFT JOIN LATERAL (
      SELECT work_days FROM user_work_schedule_versions
      WHERE user_id = $1 AND effective_from <= worked_dates.worked_date
      ORDER BY effective_from DESC LIMIT 1
    ) schedule ON TRUE
  ), totals AS (
    SELECT COUNT(*)::INTEGER AS total,
      COUNT(*) FILTER (WHERE in_schedule)::INTEGER AS in_schedule,
      COUNT(*) FILTER (WHERE NOT in_schedule)::INTEGER AS outside_schedule
    FROM classified
  )
  UPDATE users SET
    total_worked_days = (SELECT total FROM totals),
    scheduled_worked_days = (SELECT in_schedule FROM totals),
    outside_schedule_worked_days = (SELECT outside_schedule FROM totals),
    updated_at = NOW()
  WHERE id = $1
  RETURNING total_worked_days, scheduled_worked_days, outside_schedule_worked_days`

// FindOpenWorkLog returns the open log of userID, or nil.
func (r *Repository) FindOpenWorkLog(ctx context.Context, userID string) (*domain.WorkLog, error) {
	return findOne(ctx, r.db, `SELECT `+workLogColumns+` FROM work_logs
       WHERE user_id = $1 AND exit_at IS NULL ORDER BY entry_at DESC LIMIT 1`, userID)
}

// OpenWorkLog inserts an open log. A second open log violates uk_work_logs_one_open_per_user and
// becomes 409 with the TS message; that index is what serializes concurrent entries.
func (r *Repository) OpenWorkLog(ctx context.Context, userID string, entryAt time.Time) error {
	// Same per-user lock as the close path, so entry and exit of one user are serialized and an
	// instant taken before a concurrent close committed cannot create an overlapping log.
	err := database.WithTx(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, advisoryLockSQL, userID); err != nil {
			return err
		}
		var open, beforePreviousExit bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM work_logs WHERE user_id = $1 AND exit_at IS NULL),
			        EXISTS (SELECT 1 FROM work_logs WHERE user_id = $1 AND exit_at > $2)`,
			userID, entryAt).Scan(&open, &beforePreviousExit); err != nil {
			return err
		}
		if open {
			return apperr.Conflict(MessageEntryAlreadyOpen)
		}
		if beforePreviousExit {
			return apperr.Conflict(MessageEntryBeforePreviousExit)
		}
		_, err := tx.Exec(ctx,
			`INSERT INTO work_logs (id, user_id, entry_at, created_at, updated_at) VALUES ($1, $2, $3, NOW(), NOW())`,
			ids.New(), userID, entryAt)
		return err
	})
	// The unique partial index stays as the last line of defence.
	if apperr.IsUniqueViolation(err) {
		return apperr.Conflict(MessageEntryAlreadyOpen)
	}
	if _, ok := apperr.As(err); ok {
		return err
	}
	if err != nil {
		return fmt.Errorf("open work log: %w", err)
	}
	return nil
}

// CloseOpenWorkLog closes the open log of userID with reason at exitAt and recalculates the
// worked-day totals in the same transaction. Returns false when there was no open log.
func (r *Repository) CloseOpenWorkLog(ctx context.Context, userID string, exitAt time.Time, reason domain.CloseReason) (bool, error) {
	closed := false
	err := database.WithTx(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, advisoryLockSQL, userID); err != nil {
			return err
		}
		var openID string
		var openEntryAt time.Time
		err := tx.QueryRow(ctx,
			`SELECT id, entry_at FROM work_logs WHERE user_id = $1 AND exit_at IS NULL
         ORDER BY entry_at DESC LIMIT 1 FOR UPDATE`, userID).Scan(&openID, &openEntryAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if exitAt.Before(openEntryAt) {
			return apperr.Conflict(MessageExitBeforeOpenEntry)
		}
		if _, err := tx.Exec(ctx,
			`UPDATE work_logs SET exit_at = $2, close_reason = $3, updated_at = NOW() WHERE id = $1`,
			openID, exitAt, string(reason)); err != nil {
			return err
		}
		closed = true
		if closed {
			if _, err := recalculateWorkedDayTotals(ctx, tx, userID); err != nil {
				return err
			}
		}
		return nil
	})
	if _, ok := apperr.As(err); ok {
		return false, err
	}
	if err != nil {
		return false, fmt.Errorf("close open work log: %w", err)
	}
	return closed, nil
}

// CreateClosedWorkLog inserts a closed EXIT log after checking for overlaps (409).
func (r *Repository) CreateClosedWorkLog(ctx context.Context, userID string, entryAt, exitAt time.Time) (domain.WorkLog, error) {
	id := ids.New()
	err := database.WithTx(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, advisoryLockSQL, userID); err != nil {
			return err
		}
		if err := checkOverlap(ctx, tx, userID, entryAt, exitAt); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO work_logs (id, user_id, entry_at, exit_at, close_reason, created_at, updated_at)
         VALUES ($1, $2, $3, $4, 'EXIT', NOW(), NOW())`, id, userID, entryAt, exitAt); err != nil {
			return err
		}
		_, err := recalculateWorkedDayTotals(ctx, tx, userID)
		return err
	})
	if err != nil {
		return domain.WorkLog{}, wrap("create closed work log", err)
	}
	log, err := findOne(ctx, r.db, `SELECT `+workLogColumns+` FROM work_logs WHERE id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return domain.WorkLog{}, fmt.Errorf("find created work log: %w", err)
	}
	if log == nil {
		return domain.WorkLog{}, errors.New("created work log not found")
	}
	return *log, nil
}

// UpdateClosedWorkLog rewrites a closed log (close reason becomes EXIT). Nil when it does not
// exist for userID; 409 when it is open or the new period overlaps another log.
func (r *Repository) UpdateClosedWorkLog(ctx context.Context, userID, id string, entryAt, exitAt time.Time) (*domain.WorkLog, error) {
	var updated *domain.WorkLog
	err := database.WithTx(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, advisoryLockSQL, userID); err != nil {
			return err
		}
		existing, err := findOne(ctx, tx, `SELECT `+workLogColumns+` FROM work_logs WHERE id = $1 AND user_id = $2 FOR UPDATE`, id, userID)
		if err != nil || existing == nil {
			return err
		}
		if existing.ExitAt == nil {
			return apperr.Conflict(MessageOpenLogCannotEdit)
		}
		var overlapping string
		err = tx.QueryRow(ctx, `SELECT id FROM work_logs WHERE user_id = $1 AND id <> $2 AND entry_at < $4
         AND (exit_at IS NULL OR exit_at > $3) LIMIT 1`, userID, id, entryAt, exitAt).Scan(&overlapping)
		if err == nil {
			return apperr.Conflict(MessageOverlappingWorkLog)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		updated, err = findOne(ctx, tx, `UPDATE work_logs SET entry_at = $3, exit_at = $4, close_reason = 'EXIT', updated_at = NOW()
         WHERE id = $1 AND user_id = $2
         RETURNING `+workLogColumns, id, userID, entryAt, exitAt)
		if err != nil {
			return err
		}
		_, err = recalculateWorkedDayTotals(ctx, tx, userID)
		return err
	})
	if err != nil {
		return nil, wrap("update closed work log", err)
	}
	return updated, nil
}

// DeleteClosedWorkLog deletes a closed log. False when it does not exist for userID; 409 when open.
func (r *Repository) DeleteClosedWorkLog(ctx context.Context, userID, id string) (bool, error) {
	deleted := false
	err := database.WithTx(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, advisoryLockSQL, userID); err != nil {
			return err
		}
		existing, err := findOne(ctx, tx, `SELECT `+workLogColumns+` FROM work_logs WHERE id = $1 AND user_id = $2 FOR UPDATE`, id, userID)
		if err != nil || existing == nil {
			return err
		}
		if existing.ExitAt == nil {
			return apperr.Conflict(MessageOpenLogCannotDelete)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM work_logs WHERE id = $1 AND user_id = $2`, id, userID); err != nil {
			return err
		}
		if _, err := recalculateWorkedDayTotals(ctx, tx, userID); err != nil {
			return err
		}
		deleted = true
		return nil
	})
	if err != nil {
		return false, wrap("delete closed work log", err)
	}
	return deleted, nil
}

// FindWorkLogsInRange returns logs whose entry is in [start, end), ordered by entry.
func (r *Repository) FindWorkLogsInRange(ctx context.Context, userID string, start, end time.Time) ([]domain.WorkLog, error) {
	return findMany(ctx, r.db, `SELECT `+workLogColumns+` FROM work_logs
       WHERE user_id = $1 AND entry_at >= $2 AND entry_at < $3 ORDER BY entry_at ASC`, userID, start, end)
}

// FindWorkLogsOverlappingRange returns logs (open ones included) intersecting [start, end).
func (r *Repository) FindWorkLogsOverlappingRange(ctx context.Context, userID string, start, end time.Time) ([]domain.WorkLog, error) {
	return findMany(ctx, r.db, `SELECT `+workLogColumns+` FROM work_logs
       WHERE user_id = $1 AND entry_at < $3 AND (exit_at IS NULL OR exit_at > $2) ORDER BY entry_at ASC`, userID, start, end)
}

// FindWorkLogsUntil returns logs whose entry is in [start, end); a nil start means no lower bound.
func (r *Repository) FindWorkLogsUntil(ctx context.Context, userID string, start *time.Time, end time.Time) ([]domain.WorkLog, error) {
	return findMany(ctx, r.db, `SELECT `+workLogColumns+` FROM work_logs
       WHERE user_id = $1 AND ($2::timestamptz IS NULL OR entry_at >= $2::timestamptz) AND entry_at < $3
       ORDER BY entry_at ASC`, userID, start, end)
}

// FindApprovedCredits maps each date in [fromDate, untilDate] to the minutes approved by justifications.
func (r *Repository) FindApprovedCredits(ctx context.Context, userID, fromDate, untilDate string) (map[string]int, error) {
	rows, err := r.db.Query(ctx, `SELECT justification_date::TEXT, approved_minutes FROM hour_justifications
       WHERE user_id = $1 AND status = 'APPROVED' AND justification_date BETWEEN $2::date AND $3::date`,
		userID, fromDate, untilDate)
	if err != nil {
		return nil, fmt.Errorf("find approved credits: %w", err)
	}
	defer rows.Close()
	credits := map[string]int{}
	for rows.Next() {
		var date string
		var minutes int
		if err := rows.Scan(&date, &minutes); err != nil {
			return nil, fmt.Errorf("scan approved credit: %w", err)
		}
		credits[date] = minutes
	}
	return credits, rows.Err()
}

// FindClosedWorkLogs returns every closed log of userID ordered by entry.
func (r *Repository) FindClosedWorkLogs(ctx context.Context, userID string) ([]domain.WorkLog, error) {
	return findMany(ctx, r.db, `SELECT `+workLogColumns+` FROM work_logs
       WHERE user_id = $1 AND exit_at IS NOT NULL ORDER BY entry_at ASC`, userID)
}

// FindWorkScheduleVersions returns the schedule history of userID ordered by effective date.
func (r *Repository) FindWorkScheduleVersions(ctx context.Context, userID string) ([]WorkScheduleVersion, error) {
	rows, err := r.db.Query(ctx, `SELECT effective_from::TEXT, work_days FROM user_work_schedule_versions
       WHERE user_id = $1 ORDER BY effective_from ASC`, userID)
	if err != nil {
		return nil, fmt.Errorf("find work schedule versions: %w", err)
	}
	versions, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (WorkScheduleVersion, error) {
		var version WorkScheduleVersion
		var workDays *string
		if err := row.Scan(&version.EffectiveFrom, &workDays); err != nil {
			return version, err
		}
		version.WorkDays = domain.NormalizeWorkDays(workDays)
		return version, nil
	})
	if err != nil {
		return nil, fmt.Errorf("find work schedule versions: %w", err)
	}
	return versions, nil
}

// FindFirstWorkLog returns the earliest log of userID, or nil.
func (r *Repository) FindFirstWorkLog(ctx context.Context, userID string) (*domain.WorkLog, error) {
	return findOne(ctx, r.db, `SELECT `+workLogColumns+` FROM work_logs
       WHERE user_id = $1 ORDER BY entry_at ASC LIMIT 1`, userID)
}

// ReplaceHourBankMinutes stores the recalculated balance and returns the previous one.
func (r *Repository) ReplaceHourBankMinutes(ctx context.Context, userID string, hourBankMinutes int) (domain.HourBankRecalculationResponse, error) {
	var result domain.HourBankRecalculationResponse
	err := r.db.QueryRow(ctx,
		`WITH locked AS (
         SELECT hour_bank_minutes FROM users WHERE id = $1 FOR UPDATE
       ), updated AS (
         UPDATE users SET hour_bank_minutes = $2, updated_at = NOW() WHERE id = $1
         RETURNING hour_bank_minutes
       ) SELECT locked.hour_bank_minutes AS previous_hour_bank_minutes, updated.hour_bank_minutes
         FROM locked CROSS JOIN updated`, userID, hourBankMinutes,
	).Scan(&result.PreviousHourBankMinutes, &result.HourBankMinutes)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, errors.New("User not found while replacing hour bank balance")
	}
	if err != nil {
		return result, fmt.Errorf("replace hour bank minutes: %w", err)
	}
	return result, nil
}

// RecalculateWorkedDayTotals recomputes the persisted worked-day totals under the user lock.
func (r *Repository) RecalculateWorkedDayTotals(ctx context.Context, userID string) (domain.WorkedDayTotals, error) {
	var totals domain.WorkedDayTotals
	err := database.WithTx(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, advisoryLockSQL, userID); err != nil {
			return err
		}
		var err error
		totals, err = recalculateWorkedDayTotals(ctx, tx, userID)
		return err
	})
	if err != nil {
		return domain.WorkedDayTotals{}, fmt.Errorf("recalculate worked day totals: %w", err)
	}
	return totals, nil
}

// ImportClosedWorkLogs inserts every row in one transaction, each row inside its own savepoint, so
// a failing row (overlap, constraint) is skipped and reported by row number. Users are locked in
// sorted order (no deadlock between concurrent imports). Worked-day totals of every user that
// received a row are recalculated before commit.
func (r *Repository) ImportClosedWorkLogs(ctx context.Context, rows []ImportedWorkLog) (map[int]string, error) {
	rowErrors := map[int]string{}
	err := database.WithTx(ctx, r.db, func(tx pgx.Tx) error {
		userIDs := []string{}
		seen := map[string]bool{}
		for _, row := range rows {
			if !seen[row.UserID] {
				seen[row.UserID] = true
				userIDs = append(userIDs, row.UserID)
			}
		}
		sort.Strings(userIDs)
		for _, userID := range userIDs {
			if _, err := tx.Exec(ctx, advisoryLockSQL, userID); err != nil {
				return err
			}
		}
		importedUserIDs := []string{}
		imported := map[string]bool{}
		for _, row := range rows {
			rowErr := database.WithTx(ctx, tx, func(savepoint pgx.Tx) error {
				if err := checkOverlap(ctx, savepoint, row.UserID, row.EntryAt, row.ExitAt); err != nil {
					return err
				}
				_, err := savepoint.Exec(ctx,
					`INSERT INTO work_logs (id, user_id, entry_at, exit_at, close_reason, created_at, updated_at)
             VALUES ($1, $2, $3, $4, $5, NOW(), NOW())`,
					ids.New(), row.UserID, row.EntryAt, row.ExitAt, string(row.CloseReason))
				return err
			})
			if rowErr != nil {
				if ctx.Err() != nil {
					return rowErr
				}
				rowErrors[row.RowNumber] = rowErrorMessage(rowErr)
				continue
			}
			if !imported[row.UserID] {
				imported[row.UserID] = true
				importedUserIDs = append(importedUserIDs, row.UserID)
			}
		}
		for _, userID := range importedUserIDs {
			if _, err := recalculateWorkedDayTotals(ctx, tx, userID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("import closed work logs: %w", err)
	}
	return rowErrors, nil
}

// rowErrorMessage reproduces `error instanceof Error ? error.message : ...`: the AppError message
// or, for PostgreSQL errors, the server message alone (what node-postgres put in error.message).
func rowErrorMessage(err error) string {
	if appError, ok := apperr.As(err); ok {
		return appError.Message
	}
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) {
		return pgError.Message
	}
	return err.Error()
}

func checkOverlap(ctx context.Context, db database.DBTX, userID string, entryAt, exitAt time.Time) error {
	var overlapping string
	err := db.QueryRow(ctx, overlapSQL, userID, entryAt, exitAt).Scan(&overlapping)
	if err == nil {
		return apperr.Conflict(MessageOverlappingWorkLog)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return err
}

func recalculateWorkedDayTotals(ctx context.Context, db database.DBTX, userID string) (domain.WorkedDayTotals, error) {
	var totals domain.WorkedDayTotals
	err := db.QueryRow(ctx, workedDayTotalsSQL, userID).Scan(&totals.Total, &totals.InSchedule, &totals.OutsideSchedule)
	if errors.Is(err, pgx.ErrNoRows) {
		return totals, errors.New("User not found while recalculating worked day totals")
	}
	return totals, err
}

// wrap keeps *apperr.Error unwrapped-equal (callers use apperr.As) while adding context to others.
func wrap(operation string, err error) error {
	if _, ok := apperr.As(err); ok {
		return err
	}
	return fmt.Errorf("%s: %w", operation, err)
}

func findOne(ctx context.Context, db database.DBTX, sql string, arguments ...any) (*domain.WorkLog, error) {
	log, err := scanWorkLog(db.QueryRow(ctx, sql, arguments...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return log, nil
}

func findMany(ctx context.Context, db database.DBTX, sql string, arguments ...any) ([]domain.WorkLog, error) {
	rows, err := db.Query(ctx, sql, arguments...)
	if err != nil {
		return nil, err
	}
	logs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.WorkLog, error) {
		log, err := scanWorkLog(row)
		if err != nil {
			return domain.WorkLog{}, err
		}
		return *log, nil
	})
	if err != nil {
		return nil, err
	}
	if logs == nil {
		logs = []domain.WorkLog{}
	}
	return logs, nil
}

func scanWorkLog(row pgx.Row) (*domain.WorkLog, error) {
	var log domain.WorkLog
	var reason *string
	if err := row.Scan(&log.ID, &log.UserID, &log.EntryAt, &log.ExitAt, &reason, &log.CreatedAt, &log.UpdatedAt); err != nil {
		return nil, err
	}
	if reason != nil {
		value := domain.CloseReason(*reason)
		log.CloseReason = &value
	}
	log.EntryAt, log.ExitAt = domain.TruncateMillis(log.EntryAt), domain.TruncateMillisPtr(log.ExitAt)
	log.CreatedAt, log.UpdatedAt = domain.TruncateMillis(log.CreatedAt), domain.TruncateMillis(log.UpdatedAt)
	return &log, nil
}
