package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/database"
	"controle-horas/backend-go/internal/domain"
)

// RefreshTokenRecord is a row of auth_refresh_tokens (TokenHash is the hex SHA-256 of the JWT).
type RefreshTokenRecord struct {
	ID        string
	FamilyID  string
	UserID    string
	TokenHash string
	ExpiresAt time.Time
}

// BiometricCredentialRecord is a row of mobile_biometric_credentials.
type BiometricCredentialRecord struct {
	ID         string
	UserID     string
	SecretHash string
}

// PasswordResetTokenRecord is a row of password_reset_tokens.
type PasswordResetTokenRecord struct {
	ID        string
	UserID    string
	TokenHash string
	ExpiresAt time.Time
}

// Repository ports AuthRepository with identical SQL semantics.
type Repository struct{ db database.DB }

func NewRepository(db database.DB) *Repository { return &Repository{db: db} }

// WithDB binds the repository to a transaction (its own transactions become savepoints).
func (r *Repository) WithDB(db database.DB) *Repository { return &Repository{db: db} }

func createRefreshToken(ctx context.Context, db database.DBTX, record RefreshTokenRecord) error {
	_, err := db.Exec(ctx,
		`INSERT INTO auth_refresh_tokens(id,family_id,user_id,token_hash,expires_at)
		 VALUES ($1,$2,$3,$4,$5)`,
		record.ID, record.FamilyID, record.UserID, record.TokenHash, record.ExpiresAt)
	return err
}

func (r *Repository) CreateRefreshToken(ctx context.Context, record RefreshTokenRecord) error {
	return createRefreshToken(ctx, r.db, record)
}

func (r *Repository) CreateBiometricCredential(ctx context.Context, record BiometricCredentialRecord) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO mobile_biometric_credentials(id,user_id,secret_hash)
		 VALUES ($1,$2,$3)`,
		record.ID, record.UserID, record.SecretHash)
	return err
}

// UseBiometricCredential marks an active credential as used and returns its owner, or "" when the
// id, secret hash and current email of the owner do not all match.
func (r *Repository) UseBiometricCredential(ctx context.Context, id, secretHash, email string) (string, error) {
	var userID string
	err := r.db.QueryRow(ctx,
		`UPDATE mobile_biometric_credentials credential SET last_used_at=NOW()
		 FROM users user_account
		 WHERE credential.id=$1 AND credential.secret_hash=$2
		   AND credential.revoked_at IS NULL
		   AND user_account.id=credential.user_id AND user_account.email=$3
		 RETURNING credential.user_id`,
		id, secretHash, email).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return userID, err
}

func (r *Repository) RevokeBiometricCredential(ctx context.Context, id, userID string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE mobile_biometric_credentials SET revoked_at=COALESCE(revoked_at,NOW())
		 WHERE id=$1 AND user_id=$2`, id, userID)
	return err
}

func revokeAllBiometricCredentials(ctx context.Context, db database.DBTX, userID string) error {
	_, err := db.Exec(ctx,
		`UPDATE mobile_biometric_credentials SET revoked_at=COALESCE(revoked_at,NOW())
		 WHERE user_id=$1`, userID)
	return err
}

func (r *Repository) RevokeAllBiometricCredentials(ctx context.Context, userID string) error {
	return revokeAllBiometricCredentials(ctx, r.db, userID)
}

// RotateRefreshToken locks the current token row, validates it and replaces it by next.
//   - missing row, hash mismatch or expires_at <= now: 401 "Refresh token is invalid or expired";
//   - already revoked (a rotated token presented again): the whole family is revoked, that change
//     is COMMITTED, and 401 REFRESH_TOKEN_REUSE is returned.
//
// Because the row is locked, two concurrent rotations of one token serialize: the first wins and
// the second is treated as reuse, which also revokes the token the winner just received (TS too).
func (r *Repository) RotateRefreshToken(ctx context.Context, currentID, tokenHash string, next RefreshTokenRecord, now time.Time) (string, error) {
	var userID string
	reused := false
	err := database.WithTx(ctx, r.db, func(tx pgx.Tx) error {
		var familyID, storedHash string
		var expiresAt time.Time
		var revokedAt *time.Time
		err := tx.QueryRow(ctx,
			`SELECT family_id,user_id,token_hash,expires_at,revoked_at FROM auth_refresh_tokens WHERE id=$1 FOR UPDATE`,
			currentID).Scan(&familyID, &userID, &storedHash, &expiresAt, &revokedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.UnauthorizedWithMessage(MessageRefreshInvalid)
		}
		if err != nil {
			return err
		}
		// node-postgres yields millisecond Dates: compare at that precision.
		if strings.TrimSpace(storedHash) != tokenHash || !domain.TruncateMillis(expiresAt).After(now) {
			return apperr.UnauthorizedWithMessage(MessageRefreshInvalid)
		}
		if revokedAt != nil {
			reused = true
			_, err := tx.Exec(ctx, `UPDATE auth_refresh_tokens SET revoked_at=COALESCE(revoked_at,NOW()) WHERE family_id=$1`, familyID)
			return err
		}
		if err := createRefreshToken(ctx, tx, next); err != nil {
			return err
		}
		_, err = tx.Exec(ctx,
			`UPDATE auth_refresh_tokens SET revoked_at=NOW(),last_used_at=NOW(),replaced_by_id=$2 WHERE id=$1`,
			currentID, next.ID)
		return err
	})
	if err != nil {
		if _, ok := apperr.As(err); ok {
			return "", err
		}
		return "", fmt.Errorf("rotate refresh token: %w", err)
	}
	if reused {
		return "", apperr.RefreshTokenReuse()
	}
	return userID, nil
}

// RevokeRefreshFamily revokes every token of the family of (id, tokenHash); unknown pairs are ignored.
func (r *Repository) RevokeRefreshFamily(ctx context.Context, id, tokenHash string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE auth_refresh_tokens SET revoked_at=COALESCE(revoked_at,NOW())
		 WHERE family_id=(SELECT family_id FROM auth_refresh_tokens WHERE id=$1 AND token_hash=$2)`,
		id, tokenHash)
	return err
}

// CleanupRefreshTokens deletes tokens expired for 7 days or revoked for 30 days (database clock).
func (r *Repository) CleanupRefreshTokens(ctx context.Context) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM auth_refresh_tokens
		 WHERE expires_at < NOW() - INTERVAL '7 days' OR revoked_at < NOW() - INTERVAL '30 days'`)
	return err
}

func updatePassword(ctx context.Context, db database.DBTX, userID, passwordHash string) error {
	_, err := db.Exec(ctx, `UPDATE users SET password_hash=$2,updated_at=NOW() WHERE id=$1`, userID, passwordHash)
	return err
}

func (r *Repository) UpdatePassword(ctx context.Context, userID, passwordHash string) error {
	return updatePassword(ctx, r.db, userID, passwordHash)
}

func revokeAllRefreshTokens(ctx context.Context, db database.DBTX, userID string) error {
	_, err := db.Exec(ctx, `UPDATE auth_refresh_tokens SET revoked_at=COALESCE(revoked_at,NOW()) WHERE user_id=$1`, userID)
	return err
}

func (r *Repository) RevokeAllRefreshTokens(ctx context.Context, userID string) error {
	return revokeAllRefreshTokens(ctx, r.db, userID)
}

func (r *Repository) CreatePasswordResetToken(ctx context.Context, record PasswordResetTokenRecord) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO password_reset_tokens(id,user_id,token_hash,expires_at)
		 VALUES ($1,$2,$3,$4)`,
		record.ID, record.UserID, record.TokenHash, record.ExpiresAt)
	return err
}

// ResetPasswordWithToken consumes an unused, unexpired (database clock) token and, in the same
// transaction, sets the password and revokes every refresh token and biometric credential.
// Returns false when the token is unknown, used or expired.
func (r *Repository) ResetPasswordWithToken(ctx context.Context, tokenHash, passwordHash string) (bool, error) {
	reset := false
	err := database.WithTx(ctx, r.db, func(tx pgx.Tx) error {
		var userID string
		err := tx.QueryRow(ctx,
			`UPDATE password_reset_tokens SET used_at=NOW()
			 WHERE token_hash=$1 AND used_at IS NULL AND expires_at > NOW()
			 RETURNING user_id`, tokenHash).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := updatePassword(ctx, tx, userID, passwordHash); err != nil {
			return err
		}
		if err := revokeAllRefreshTokens(ctx, tx, userID); err != nil {
			return err
		}
		if err := revokeAllBiometricCredentials(ctx, tx, userID); err != nil {
			return err
		}
		reset = true
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("reset password: %w", err)
	}
	return reset, nil
}

func (r *Repository) RevokeAllPasswordResetTokens(ctx context.Context, userID string) error {
	_, err := r.db.Exec(ctx, `UPDATE password_reset_tokens SET used_at=COALESCE(used_at,NOW()) WHERE user_id=$1`, userID)
	return err
}

// CleanupPasswordResetTokens deletes tokens expired or used more than a day ago.
func (r *Repository) CleanupPasswordResetTokens(ctx context.Context) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM password_reset_tokens WHERE expires_at < NOW() - INTERVAL '1 day' OR used_at < NOW() - INTERVAL '1 day'`)
	return err
}
