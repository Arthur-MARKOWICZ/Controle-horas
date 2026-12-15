package justifications

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/database"
	"controle-horas/backend-go/internal/domain"
)

const columns = `j.id, j.user_id, u.name, j.justification_date::TEXT, j.text, j.requested_minutes,
  j.approved_minutes, j.status, j.decided_by_id, j.decided_at, j.decision_note, j.created_at`

const from = ` FROM hour_justifications j JOIN users u ON u.id = j.user_id`

// Repository stores hour justifications with parameterized SQL.
type Repository struct{ db database.DB }

func NewRepository(db database.DB) *Repository { return &Repository{db: db} }

// Create inserts a justification; a second active one for the same user and date is a 409.
func (r *Repository) Create(ctx context.Context, item Justification) error {
	_, err := r.db.Exec(ctx, `INSERT INTO hour_justifications
	  (id, user_id, justification_date, text, requested_minutes, approved_minutes, status, decided_by_id, decided_at)
	  VALUES ($1, $2, $3::date, $4, $5, $6, $7, $8, $9)`,
		item.ID, item.UserID, item.Date, item.Text, item.RequestedMinutes, item.ApprovedMinutes,
		string(item.Status), item.DecidedByID, item.DecidedAt)
	if apperr.IsUniqueViolation(err) {
		return apperr.Conflict(MessageAlreadyActive)
	}
	if err != nil {
		return fmt.Errorf("create justification: %w", err)
	}
	return nil
}

// ByID returns nil when it does not exist.
func (r *Repository) ByID(ctx context.Context, id string) (*Justification, error) {
	row := r.db.QueryRow(ctx, `SELECT `+columns+from+` WHERE j.id = $1`, id)
	item, err := scan(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find justification: %w", err)
	}
	return &item, nil
}

// ListByUser returns every justification of userID, newest first.
func (r *Repository) ListByUser(ctx context.Context, userID string) ([]Justification, error) {
	return r.list(ctx, `SELECT `+columns+from+` WHERE j.user_id = $1 ORDER BY j.created_at DESC`, userID)
}

// ListPendingFor returns the PENDING justifications of the users actor may decide for: the creation
// tree of an ADMIN or the direct team of a MANAGER, never the actor's own.
func (r *Repository) ListPendingFor(ctx context.Context, actor domain.User) ([]Justification, error) {
	return r.list(ctx, `SELECT `+columns+from+`
	  WHERE j.status = 'PENDING' AND j.user_id <> $1 AND (
	    ($2 = 'ADMIN' AND j.user_id IN (
	      WITH RECURSIVE tree AS (
	        SELECT id FROM users WHERE id = $1
	        UNION ALL
	        SELECT child.id FROM users child JOIN tree parent ON child.created_by_id = parent.id
	      ) SELECT id FROM tree))
	    OR ($2 = 'MANAGER' AND u.manager_id = $1))
	  ORDER BY j.created_at ASC`, actor.ID, string(actor.Role))
}

// Decide stores a decision only while the justification is still PENDING; false means it was not.
func (r *Repository) Decide(ctx context.Context, id string, status Status, approved *int, decidedBy string, at time.Time, note *string) (bool, error) {
	tag, err := r.db.Exec(ctx, `UPDATE hour_justifications
	  SET status = $2, approved_minutes = $3, decided_by_id = $4, decided_at = $5, decision_note = $6
	  WHERE id = $1 AND status = 'PENDING'`, id, string(status), approved, decidedBy, at, note)
	if err != nil {
		return false, fmt.Errorf("decide justification: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *Repository) list(ctx context.Context, sql string, arguments ...any) ([]Justification, error) {
	rows, err := r.db.Query(ctx, sql, arguments...)
	if err != nil {
		return nil, fmt.Errorf("list justifications: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Justification, error) { return scan(row) })
	if err != nil {
		return nil, fmt.Errorf("list justifications: %w", err)
	}
	if items == nil {
		items = []Justification{}
	}
	return items, nil
}

func scan(row pgx.Row) (Justification, error) {
	var item Justification
	var status string
	err := row.Scan(&item.ID, &item.UserID, &item.UserName, &item.Date, &item.Text, &item.RequestedMinutes,
		&item.ApprovedMinutes, &status, &item.DecidedByID, &item.DecidedAt, &item.DecisionNote, &item.CreatedAt)
	item.Status = Status(status)
	return item, err
}
