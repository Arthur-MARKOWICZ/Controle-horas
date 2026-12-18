package vacations

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/database"
	"controle-horas/backend-go/internal/domain"
)

const exclusionViolation = "23P01"

const columns = `v.id, v.user_id, u.name, v.start_date::TEXT, v.end_date::TEXT, v.note, v.status,
  v.decided_by_id, v.decided_at, v.decision_note, v.created_at`

const from = ` FROM vacations v JOIN users u ON u.id = v.user_id`

// Repository stores vacations with parameterized SQL.
type Repository struct{ db database.DB }

func NewRepository(db database.DB) *Repository { return &Repository{db: db} }

// Create inserts a vacation; an overlapping active period of the same user is a 409.
func (r *Repository) Create(ctx context.Context, item Vacation) error {
	_, err := r.db.Exec(ctx, `INSERT INTO vacations
	  (id, user_id, start_date, end_date, note, status, decided_by_id, decided_at)
	  VALUES ($1, $2, $3::date, $4::date, $5, $6, $7, $8)`,
		item.ID, item.UserID, item.StartDate, item.EndDate, item.Note, string(item.Status), item.DecidedByID, item.DecidedAt)
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) && pgError.Code == exclusionViolation {
		return apperr.Conflict(MessageOverlap)
	}
	if err != nil {
		return fmt.Errorf("create vacation: %w", err)
	}
	return nil
}

// ByID returns nil when it does not exist.
func (r *Repository) ByID(ctx context.Context, id string) (*Vacation, error) {
	item, err := scan(r.db.QueryRow(ctx, `SELECT `+columns+from+` WHERE v.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find vacation: %w", err)
	}
	return &item, nil
}

// ListByUser returns every vacation of userID, newest first.
func (r *Repository) ListByUser(ctx context.Context, userID string) ([]Vacation, error) {
	return r.list(ctx, `SELECT `+columns+from+` WHERE v.user_id = $1 ORDER BY v.created_at DESC`, userID)
}

// ListPendingFor returns the PENDING vacations of the users actor may decide for: the creation tree
// of an ADMIN or the direct team of a MANAGER. An ADMIN's own requests are approved on creation, so
// they never reach the queue.
func (r *Repository) ListPendingFor(ctx context.Context, actor domain.User) ([]Vacation, error) {
	return r.list(ctx, `SELECT `+columns+from+`
	  WHERE v.status = 'PENDING' AND v.user_id <> $1 AND (
	    ($2 = 'ADMIN' AND v.user_id IN (
	      WITH RECURSIVE tree AS (
	        SELECT id FROM users WHERE id = $1
	        UNION ALL
	        SELECT child.id FROM users child JOIN tree parent ON child.created_by_id = parent.id
	      ) SELECT id FROM tree))
	    OR ($2 = 'MANAGER' AND u.manager_id = $1))
	  ORDER BY v.created_at ASC`, actor.ID, string(actor.Role))
}

// Decide stores a decision only while the vacation is still PENDING; false means it was not.
func (r *Repository) Decide(ctx context.Context, id string, status Status, decidedBy string, at time.Time, note *string) (bool, error) {
	tag, err := r.db.Exec(ctx, `UPDATE vacations
	  SET status = $2, decided_by_id = $3, decided_at = $4, decision_note = $5
	  WHERE id = $1 AND status = 'PENDING'`, id, string(status), decidedBy, at, note)
	if err != nil {
		return false, fmt.Errorf("decide vacation: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// Cancel cancels an active vacation that starts after today; false means it could not be.
func (r *Repository) Cancel(ctx context.Context, id, today string) (bool, error) {
	tag, err := r.db.Exec(ctx, `UPDATE vacations SET status = 'CANCELLED'
	  WHERE id = $1 AND status IN ('PENDING', 'APPROVED') AND start_date > $2::date`, id, today)
	if err != nil {
		return false, fmt.Errorf("cancel vacation: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// ApprovedOverlapping returns the APPROVED vacations of userID that touch [startDate, endDate].
func (r *Repository) ApprovedOverlapping(ctx context.Context, userID, startDate, endDate string) ([]Vacation, error) {
	return r.list(ctx, `SELECT `+columns+from+`
	  WHERE v.user_id = $1 AND v.status = 'APPROVED' AND v.start_date <= $3::date AND v.end_date >= $2::date
	  ORDER BY v.start_date`, userID, startDate, endDate)
}

func (r *Repository) list(ctx context.Context, sql string, arguments ...any) ([]Vacation, error) {
	rows, err := r.db.Query(ctx, sql, arguments...)
	if err != nil {
		return nil, fmt.Errorf("list vacations: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Vacation, error) { return scan(row) })
	if err != nil {
		return nil, fmt.Errorf("list vacations: %w", err)
	}
	if items == nil {
		items = []Vacation{}
	}
	return items, nil
}

func scan(row pgx.Row) (Vacation, error) {
	var item Vacation
	var status string
	err := row.Scan(&item.ID, &item.UserID, &item.UserName, &item.StartDate, &item.EndDate, &item.Note, &status,
		&item.DecidedByID, &item.DecidedAt, &item.DecisionNote, &item.CreatedAt)
	item.Status = Status(status)
	return item, err
}
