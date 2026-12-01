// Package auth ports backend/src/modules/auth/auth-service.ts, the authenticate preHandler of
// app.ts and backend/src/database/repositories/auth-repository.ts.
//
// Sessions: access JWT (sub, jti, type=access) signed with JWT_ACCESS_SECRET; refresh JWT (sub, jti,
// type=refresh, family) signed with JWT_REFRESH_SECRET, rotated on every use. Only the SHA-256 of a
// refresh token, biometric secret or reset token is stored.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/url"
	"time"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/ids"
	"controle-horas/backend-go/internal/users"
)

// Messages identical to auth-service.ts / auth-repository.ts.
const (
	MessageAccessInvalid        = "Access token is invalid or expired"
	MessageRefreshInvalid       = "Refresh token is invalid or expired"
	MessageRefreshMismatch      = "Refresh token is invalid"
	MessageRefreshRequired      = "Refresh token is required" // used by the HTTP layer (missing cookie)
	MessageBiometricInvalid     = "Biometric credentials are invalid"
	MessageResetNotConfigured   = "Password reset email is not configured"
	MessageResetInvalid         = "Password reset link is invalid or expired"
	PasswordResetTokenLifetime  = 30 * time.Minute
	randomSecretBytes           = 32
	passwordResetPathWithParams = "/reset-password?token="
)

// Store is what Service needs from the auth repository (*Repository implements it).
type Store interface {
	CreateRefreshToken(ctx context.Context, record RefreshTokenRecord) error
	CreateBiometricCredential(ctx context.Context, record BiometricCredentialRecord) error
	UseBiometricCredential(ctx context.Context, id, secretHash, email string) (string, error)
	RevokeBiometricCredential(ctx context.Context, id, userID string) error
	RevokeAllBiometricCredentials(ctx context.Context, userID string) error
	RotateRefreshToken(ctx context.Context, currentID, tokenHash string, next RefreshTokenRecord, now time.Time) (string, error)
	RevokeRefreshFamily(ctx context.Context, id, tokenHash string) error
	CleanupRefreshTokens(ctx context.Context) error
	UpdatePassword(ctx context.Context, userID, passwordHash string) error
	RevokeAllRefreshTokens(ctx context.Context, userID string) error
	CreatePasswordResetToken(ctx context.Context, record PasswordResetTokenRecord) error
	ResetPasswordWithToken(ctx context.Context, tokenHash, passwordHash string) (bool, error)
	RevokeAllPasswordResetTokens(ctx context.Context, userID string) error
	CleanupPasswordResetTokens(ctx context.Context) error
}

var _ Store = (*Repository)(nil)

// UserStore is the part of the user repository auth uses (*users.Repository implements it).
type UserStore interface {
	FindUserByEmail(ctx context.Context, email string) (*domain.User, error)
	EmailExists(ctx context.Context, email string) (bool, error)
	CreateUser(ctx context.Context, input users.NewUser) (domain.User, error)
}

// UserLookup is UserService.byId (*users.Service implements it): 404 "User not found" when missing.
type UserLookup interface {
	ByID(ctx context.Context, id string) (domain.User, error)
}

var (
	_ UserStore  = (*users.Repository)(nil)
	_ UserLookup = (*users.Service)(nil)
)

// PasswordResetEmailSender ports PasswordResetEmailSender (see internal/mail for SMTP).
type PasswordResetEmailSender interface {
	SendPasswordReset(ctx context.Context, recipient, resetURL string) error
}

// Options are the configuration values AuthService receives in TS. EmailSender nil or PublicAppURL
// "" disables password reset, like the null arguments of the TS constructor.
type Options struct {
	AccessSecret      string
	RefreshSecret     string
	AccessTTLSeconds  int
	RefreshTTLSeconds int
	BcryptRounds      int
	EmailSender       PasswordResetEmailSender
	PublicAppURL      string
}

// Service ports AuthService.
type Service struct {
	store    Store
	userRepo UserStore
	users    UserLookup
	clock    clock.Clock
	access   *Codec
	refresh  *Codec
	denylist *Denylist
	options  Options
}

func NewService(store Store, userRepo UserStore, userLookup UserLookup, clk clock.Clock, options Options) *Service {
	return &Service{
		store: store, userRepo: userRepo, users: userLookup, clock: clk,
		access: NewCodec(options.AccessSecret), refresh: NewCodec(options.RefreshSecret),
		denylist: NewDenylist(clk), options: options,
	}
}

// SessionResponse is the session body. RefreshToken is appended last by the TS code and only when
// requested; it is omitted from the JSON when empty.
type SessionResponse struct {
	Token                 string          `json:"token"`
	UserID                string          `json:"userId"`
	Name                  string          `json:"name"`
	Email                 string          `json:"email"`
	Role                  domain.UserRole `json:"role"`
	AccessTokenExpiresAt  string          `json:"accessTokenExpiresAt"`
	RefreshTokenExpiresAt string          `json:"refreshTokenExpiresAt"`
	RefreshToken          string          `json:"refreshToken,omitempty"`
}

// WithoutRefresh ports withoutRefresh of app.ts: the web routes put the refresh token in the
// refresh_token cookie and never in the JSON body.
func (s SessionResponse) WithoutRefresh() (SessionResponse, string) {
	refreshToken := s.RefreshToken
	s.RefreshToken = ""
	return s, refreshToken
}

// BiometricCredentialResponse is returned once, when the credential is created.
type BiometricCredentialResponse struct {
	CredentialID     string `json:"credentialId"`
	CredentialSecret string `json:"credentialSecret"`
	Email            string `json:"email"`
}

// RegisterInput is the validated body of the register routes.
type RegisterInput struct{ Name, Email, Password string }

// LoginInput is the validated body of the login routes.
type LoginInput struct{ Email, Password string }

// BiometricLoginInput is the validated body of POST /api/auth/mobile/biometric-login.
type BiometricLoginInput struct{ Email, CredentialID, CredentialSecret string }

// HashToken is the hex SHA-256 stored instead of refresh tokens, biometric secrets and reset tokens.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// randomSecret is randomBytes(32).toString('base64url'): 43 characters.
func randomSecret() string {
	bytes := make([]byte, randomSecretBytes)
	if _, err := rand.Read(bytes); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(bytes)
}

func (s *Service) now() time.Time { return domain.TruncateMillis(s.clock.Now()) }

// Register ports register: public sign-up creates a root ADMIN (created_by NULL, new organization).
func (s *Service) Register(ctx context.Context, input RegisterInput, includeRefresh bool) (SessionResponse, error) {
	email := users.NormalizeEmail(input.Email)
	exists, err := s.userRepo.EmailExists(ctx, email)
	if err != nil {
		return SessionResponse{}, err
	}
	if exists {
		return SessionResponse{}, apperr.Conflict(users.MessageEmailRegistered)
	}
	passwordHash, err := users.HashPassword(input.Password, s.options.BcryptRounds)
	if err != nil {
		return SessionResponse{}, err
	}
	user, err := s.userRepo.CreateUser(ctx, users.NewUser{
		Name: users.TrimSpace(input.Name), Email: email, PasswordHash: passwordHash, Role: domain.RoleAdmin,
		WorkDays: []domain.WorkDay{},
	})
	if err != nil {
		return SessionResponse{}, err
	}
	return s.createSession(ctx, user, includeRefresh)
}

// Login ports login. Unknown email and wrong password give the same 401.
func (s *Service) Login(ctx context.Context, input LoginInput, includeRefresh bool) (SessionResponse, error) {
	user, err := s.userRepo.FindUserByEmail(ctx, users.NormalizeEmail(input.Email))
	if err != nil {
		return SessionResponse{}, err
	}
	if user == nil || !users.PasswordMatches(input.Password, user.PasswordHash) {
		return SessionResponse{}, apperr.InvalidCredentials()
	}
	if _, err := s.RequireActive(*user); err != nil {
		return SessionResponse{}, err
	}
	return s.createSession(ctx, *user, includeRefresh)
}

// CreateBiometricCredential ports createBiometricCredential: a random per-device secret, returned
// once; only its SHA-256 is stored.
func (s *Service) CreateBiometricCredential(ctx context.Context, user domain.User) (BiometricCredentialResponse, error) {
	credentialID, credentialSecret := ids.New(), randomSecret()
	err := s.store.CreateBiometricCredential(ctx, BiometricCredentialRecord{
		ID: credentialID, UserID: user.ID, SecretHash: HashToken(credentialSecret),
	})
	if err != nil {
		return BiometricCredentialResponse{}, err
	}
	return BiometricCredentialResponse{CredentialID: credentialID, CredentialSecret: credentialSecret, Email: user.Email}, nil
}

// BiometricLogin ports biometricLogin: exchanges a device credential for a normal session.
func (s *Service) BiometricLogin(ctx context.Context, input BiometricLoginInput, includeRefresh bool) (SessionResponse, error) {
	userID, err := s.store.UseBiometricCredential(ctx, input.CredentialID, HashToken(input.CredentialSecret), users.NormalizeEmail(input.Email))
	if err != nil {
		return SessionResponse{}, err
	}
	if userID == "" {
		return SessionResponse{}, apperr.UnauthorizedWithMessage(MessageBiometricInvalid)
	}
	user, err := s.users.ByID(ctx, userID)
	if err != nil {
		return SessionResponse{}, err
	}
	if user.DeactivatedAt != nil {
		return SessionResponse{}, apperr.UnauthorizedWithMessage(MessageBiometricInvalid)
	}
	return s.createSession(ctx, user, includeRefresh)
}

// RevokeBiometricCredential ports revokeBiometricCredential; a credential of another user is
// silently left alone.
func (s *Service) RevokeBiometricCredential(ctx context.Context, user domain.User, credentialID string) error {
	return s.store.RevokeBiometricCredential(ctx, credentialID, user.ID)
}

// Refresh ports refresh: verifies the refresh JWT, rotates it inside its family and issues a new
// access token. Reusing a rotated token revokes the whole family (401 REFRESH_TOKEN_REUSE).
func (s *Service) Refresh(ctx context.Context, token string, includeRefresh bool) (SessionResponse, error) {
	now := s.now()
	claims, err := s.refresh.Verify(token, now)
	if err != nil || claims.Type != TokenRefresh || claims.Family == "" {
		return SessionResponse{}, apperr.UnauthorizedWithMessage(MessageRefreshInvalid)
	}
	next, err := s.signRefresh(claims.Subject, claims.Family, now)
	if err != nil {
		return SessionResponse{}, err
	}
	userID, err := s.store.RotateRefreshToken(ctx, claims.ID, HashToken(token), next.record, now)
	if err != nil {
		return SessionResponse{}, err
	}
	if userID != claims.Subject {
		return SessionResponse{}, apperr.UnauthorizedWithMessage(MessageRefreshMismatch)
	}
	user, err := s.users.ByID(ctx, userID)
	if err != nil {
		return SessionResponse{}, err
	}
	if user.DeactivatedAt != nil {
		return SessionResponse{}, apperr.UnauthorizedWithMessage(MessageRefreshMismatch)
	}
	access, err := s.signAccess(user.ID, now)
	if err != nil {
		return SessionResponse{}, err
	}
	return response(user, access, next.signedToken, includeRefresh), nil
}

// Logout ports logout: denylists the access token jti until its exp and revokes the family of the
// refresh token. Never fails (invalid tokens are already unusable; errors are swallowed like in TS).
// Empty strings stand for null.
func (s *Service) Logout(ctx context.Context, accessToken, refreshToken string) {
	now := s.now()
	if accessToken != "" {
		if claims, err := s.access.Verify(accessToken, now); err == nil && claims.Type == TokenAccess && claims.ExpiresAt != nil && *claims.ExpiresAt != 0 {
			s.denylist.Revoke(claims.ID, *claims.ExpiresAt)
		}
	}
	if refreshToken != "" {
		if claims, err := s.refresh.Verify(refreshToken, now); err == nil && claims.Type == TokenRefresh {
			_ = s.store.RevokeRefreshFamily(ctx, claims.ID, HashToken(refreshToken))
		}
	}
}

// RequireActive ports requireActive: deactivated accounts authenticate through no path.
func (s *Service) RequireActive(user domain.User) (domain.User, error) {
	if user.DeactivatedAt != nil {
		return domain.User{}, apperr.AccountDeactivated()
	}
	return user, nil
}

// VerifyAccess ports verifyAccess.
func (s *Service) VerifyAccess(token string) (Claims, error) {
	claims, err := s.access.Verify(token, s.now())
	if err != nil || claims.Type != TokenAccess || s.denylist.Has(claims.ID) {
		return Claims{}, apperr.UnauthorizedWithMessage(MessageAccessInvalid)
	}
	return claims, nil
}

// Authenticate ports the authenticate preHandler: bearerToken is the value returned by BearerToken
// ("" when the header is missing). A valid token of a deleted user yields 404 "User not found";
// a deactivated account yields 403 ACCOUNT_DEACTIVATED.
func (s *Service) Authenticate(ctx context.Context, bearerToken string) (domain.User, error) {
	if bearerToken == "" {
		return domain.User{}, apperr.Unauthorized()
	}
	claims, err := s.VerifyAccess(bearerToken)
	if err != nil {
		return domain.User{}, err
	}
	user, err := s.users.ByID(ctx, claims.Subject)
	if err != nil {
		return domain.User{}, err
	}
	return s.RequireActive(user)
}

// ChangePassword ports changePassword: requires the current password, then revokes every refresh
// session and biometric credential. The route then logs out the presented tokens.
func (s *Service) ChangePassword(ctx context.Context, user domain.User, currentPassword, newPassword string) error {
	if !users.PasswordMatches(currentPassword, user.PasswordHash) {
		return apperr.InvalidCredentials()
	}
	passwordHash, err := users.HashPassword(newPassword, s.options.BcryptRounds)
	if err != nil {
		return err
	}
	if err := s.store.UpdatePassword(ctx, user.ID, passwordHash); err != nil {
		return err
	}
	if err := s.store.RevokeAllRefreshTokens(ctx, user.ID); err != nil {
		return err
	}
	return s.store.RevokeAllBiometricCredentials(ctx, user.ID)
}

// RequestPasswordReset ports requestPasswordReset: unknown emails are ignored silently; a known one
// gets a 30-minute single-use link. Sender failures propagate (500), as in TS.
func (s *Service) RequestPasswordReset(ctx context.Context, email string) error {
	if s.options.EmailSender == nil || s.options.PublicAppURL == "" {
		return apperr.Validation(MessageResetNotConfigured)
	}
	user, err := s.userRepo.FindUserByEmail(ctx, users.NormalizeEmail(email))
	if err != nil || user == nil || user.DeactivatedAt != nil {
		return err
	}
	token := randomSecret()
	if err := s.store.CleanupPasswordResetTokens(ctx); err != nil {
		return err
	}
	err = s.store.CreatePasswordResetToken(ctx, PasswordResetTokenRecord{
		ID: ids.New(), UserID: user.ID, TokenHash: HashToken(token), ExpiresAt: s.now().Add(PasswordResetTokenLifetime),
	})
	if err != nil {
		return err
	}
	resetURL := s.options.PublicAppURL + passwordResetPathWithParams + url.QueryEscape(token)
	if err := s.options.EmailSender.SendPasswordReset(ctx, user.Email, resetURL); err != nil {
		return fmt.Errorf("send password reset email: %w", err)
	}
	return nil
}

// ResetPassword ports resetPassword. Expiry is checked against the database clock (NOW()).
func (s *Service) ResetPassword(ctx context.Context, token, newPassword string) error {
	passwordHash, err := users.HashPassword(newPassword, s.options.BcryptRounds)
	if err != nil {
		return err
	}
	reset, err := s.store.ResetPasswordWithToken(ctx, HashToken(token), passwordHash)
	if err != nil {
		return err
	}
	if !reset {
		return apperr.Validation(MessageResetInvalid)
	}
	return nil
}

type signedToken struct {
	token     string
	expiresAt time.Time
}

type signedRefresh struct {
	signedToken
	record RefreshTokenRecord
}

func (s *Service) createSession(ctx context.Context, user domain.User, includeRefresh bool) (SessionResponse, error) {
	if err := s.store.CleanupRefreshTokens(ctx); err != nil {
		return SessionResponse{}, err
	}
	now := s.now()
	access, err := s.signAccess(user.ID, now)
	if err != nil {
		return SessionResponse{}, err
	}
	refresh, err := s.signRefresh(user.ID, ids.New(), now)
	if err != nil {
		return SessionResponse{}, err
	}
	if err := s.store.CreateRefreshToken(ctx, refresh.record); err != nil {
		return SessionResponse{}, err
	}
	return response(user, access, refresh.signedToken, includeRefresh), nil
}

func (s *Service) signAccess(userID string, now time.Time) (signedToken, error) {
	token, err := s.access.Sign(TokenPayload{Subject: userID, ID: ids.New(), Type: TokenAccess}, now, s.options.AccessTTLSeconds)
	if err != nil {
		return signedToken{}, fmt.Errorf("sign access token: %w", err)
	}
	return signedToken{token: token, expiresAt: now.Add(time.Duration(s.options.AccessTTLSeconds) * time.Second)}, nil
}

func (s *Service) signRefresh(userID, familyID string, now time.Time) (signedRefresh, error) {
	id := ids.New()
	expiresAt := now.Add(time.Duration(s.options.RefreshTTLSeconds) * time.Second)
	token, err := s.refresh.Sign(TokenPayload{Subject: userID, ID: id, Type: TokenRefresh, Family: familyID}, now, s.options.RefreshTTLSeconds)
	if err != nil {
		return signedRefresh{}, fmt.Errorf("sign refresh token: %w", err)
	}
	return signedRefresh{
		signedToken: signedToken{token: token, expiresAt: expiresAt},
		record:      RefreshTokenRecord{ID: id, FamilyID: familyID, UserID: userID, TokenHash: HashToken(token), ExpiresAt: expiresAt},
	}, nil
}

func response(user domain.User, access, refresh signedToken, includeRefresh bool) SessionResponse {
	session := SessionResponse{
		Token: access.token, UserID: user.ID, Name: user.Name, Email: user.Email, Role: user.Role,
		AccessTokenExpiresAt: domain.ISO(access.expiresAt), RefreshTokenExpiresAt: domain.ISO(refresh.expiresAt),
	}
	if includeRefresh {
		session.RefreshToken = refresh.token
	}
	return session
}
