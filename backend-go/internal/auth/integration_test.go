package auth_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/auth"
	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/ids"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/users"
)

// Ports the auth cases of backend/tests/postgres-integration.test.ts at the service level.

type stack struct {
	db      *pgxpool.Pool
	auth    *auth.Service
	users   *users.Service
	clock   *clock.Fake
	sender  *fakeSender
	repo    *auth.Repository
	userRep *users.Repository
}

// newStack wires the real repositories. The clock starts at the real time because the cleanup and
// password-reset SQL use the database clock (NOW()), exactly like the TS code.
func newStack(t *testing.T) stack {
	t.Helper()
	db := testutil.NewDB(t)
	clk := clock.NewFake(time.Now())
	authRepository := auth.NewRepository(db)
	userRepository := users.NewRepository(db)
	userService := users.NewService(userRepository, authRepository, bcrypt.MinCost)
	sender := &fakeSender{}
	service := auth.NewService(authRepository, userRepository, userService, clk, auth.Options{
		AccessSecret: accessSecret, RefreshSecret: refreshSecret, AccessTTLSeconds: 900, RefreshTTLSeconds: 2_592_000,
		BcryptRounds: bcrypt.MinCost, EmailSender: sender, PublicAppURL: "https://app.example.com",
	})
	return stack{db: db, auth: service, users: userService, clock: clk, sender: sender, repo: authRepository, userRep: userRepository}
}

func (s stack) register(t *testing.T, email string) auth.SessionResponse {
	t.Helper()
	session, err := s.auth.Register(context.Background(), auth.RegisterInput{Name: strings.Split(email, "@")[0], Email: email, Password: "Password123"}, true)
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func assertCode(t *testing.T, err error, code string) {
	t.Helper()
	if !apperr.IsCode(err, code) {
		t.Fatalf("got %v, want code %s", err, code)
	}
}

func TestIntegration_RegisterAndLogin(t *testing.T) {
	s := newStack(t)
	ctx := context.Background()
	session := s.register(t, "root@example.com")

	user, err := s.users.ByID(ctx, session.UserID)
	if err != nil || user.Role != "ADMIN" || user.CreatedByID != nil || user.ManagerID != nil {
		t.Fatalf("registered %+v %v", user, err)
	}
	_, err = s.auth.Register(ctx, auth.RegisterInput{Name: "Dup", Email: " ROOT@example.com", Password: "Password123"}, true)
	assertAppError(t, err, http.StatusConflict, "Email is already registered")

	login, err := s.auth.Login(ctx, auth.LoginInput{Email: "Root@Example.com", Password: "Password123"}, true)
	if err != nil || login.UserID != session.UserID {
		t.Fatalf("login %+v %v", login, err)
	}
	_, unknownErr := s.auth.Login(ctx, auth.LoginInput{Email: "nobody@example.com", Password: "Password123"}, true)
	_, wrongErr := s.auth.Login(ctx, auth.LoginInput{Email: "root@example.com", Password: "Wrong123"}, true)
	assertAppError(t, unknownErr, http.StatusUnauthorized, "Invalid email or password")
	assertAppError(t, wrongErr, http.StatusUnauthorized, "Invalid email or password")

	authenticated, err := s.auth.Authenticate(ctx, login.Token)
	if err != nil || authenticated.ID != session.UserID {
		t.Fatalf("authenticate %+v %v", authenticated, err)
	}

	var stored string
	if err := s.db.QueryRow(ctx, `SELECT token_hash FROM auth_refresh_tokens WHERE user_id=$1 LIMIT 1`, session.UserID).Scan(&stored); err != nil ||
		!sha256Hex.MatchString(stored) || strings.Contains(stored, ".") {
		t.Fatalf("stored hash %q %v", stored, err)
	}
}

func TestIntegration_RotatesRefreshTokensAndRevokesTheFamilyOnReuse(t *testing.T) {
	s := newStack(t)
	ctx := context.Background()
	first := s.register(t, "rotation@example.com")
	other := s.register(t, "other-family@example.com")

	s.clock.Advance(time.Second)
	rotated, err := s.auth.Refresh(ctx, first.RefreshToken, true)
	if err != nil || rotated.RefreshToken == first.RefreshToken {
		t.Fatalf("rotated %+v %v", rotated, err)
	}
	_, err = s.auth.Refresh(ctx, first.RefreshToken, true)
	assertCode(t, err, apperr.CodeRefreshTokenReuse)
	assertAppError(t, err, http.StatusUnauthorized, "Refresh token reuse detected")

	_, err = s.auth.Refresh(ctx, rotated.RefreshToken, true)
	assertCode(t, err, apperr.CodeRefreshTokenReuse)

	if _, err := s.auth.Refresh(ctx, other.RefreshToken, true); err != nil {
		t.Fatalf("another family must be untouched: %v", err)
	}
	var replacedBy *string
	if err := s.db.QueryRow(ctx, `SELECT replaced_by_id::text FROM auth_refresh_tokens WHERE token_hash=$1`, auth.HashToken(first.RefreshToken)).
		Scan(&replacedBy); err != nil || replacedBy == nil {
		t.Fatalf("replaced_by_id %v %v", replacedBy, err)
	}
}

func TestIntegration_RejectsExpiredAndUnknownRefreshTokens(t *testing.T) {
	s := newStack(t)
	ctx := context.Background()
	session := s.register(t, "expiry@example.com")

	t.Run("expired JWT", func(t *testing.T) {
		s.clock.Advance(2_592_001 * time.Second)
		defer s.clock.Advance(-2_592_001 * time.Second)
		_, err := s.auth.Refresh(ctx, session.RefreshToken, true)
		assertAppError(t, err, http.StatusUnauthorized, "Refresh token is invalid or expired")
	})
	t.Run("expired row with a still valid JWT", func(t *testing.T) {
		if _, err := s.db.Exec(ctx, `UPDATE auth_refresh_tokens SET expires_at = $2 WHERE token_hash=$1`,
			auth.HashToken(session.RefreshToken), s.clock.Now()); err != nil {
			t.Fatal(err)
		}
		_, err := s.auth.Refresh(ctx, session.RefreshToken, true)
		assertAppError(t, err, http.StatusUnauthorized, "Refresh token is invalid or expired")
	})
	t.Run("signed token never stored", func(t *testing.T) {
		token, _ := auth.NewCodec(refreshSecret).Sign(auth.TokenPayload{Subject: session.UserID, ID: ids.New(), Type: auth.TokenRefresh, Family: ids.New()}, s.clock.Now(), 900)
		_, err := s.auth.Refresh(ctx, token, true)
		assertAppError(t, err, http.StatusUnauthorized, "Refresh token is invalid or expired")
	})
}

func TestIntegration_ConcurrentRefreshOfTheSameTokenHasOneWinner(t *testing.T) {
	s := newStack(t)
	ctx := context.Background()
	session := s.register(t, "concurrent@example.com")

	const attempts = 5
	results := make([]auth.SessionResponse, attempts)
	errs := make([]error, attempts)
	var start, done sync.WaitGroup
	start.Add(1)
	for index := 0; index < attempts; index++ {
		done.Add(1)
		go func(index int) {
			defer done.Done()
			start.Wait()
			results[index], errs[index] = s.auth.Refresh(ctx, session.RefreshToken, true)
		}(index)
	}
	start.Done()
	done.Wait()

	winners := 0
	var winner auth.SessionResponse
	for index, err := range errs {
		if err == nil {
			winners++
			winner = results[index]
			continue
		}
		assertCode(t, err, apperr.CodeRefreshTokenReuse)
	}
	if winners != 1 {
		t.Fatalf("want exactly one winner, got %d (%v)", winners, errs)
	}
	// TS behaviour kept on purpose: the losers are treated as reuse, which revokes the family,
	// including the token the winner just received.
	_, err := s.auth.Refresh(ctx, winner.RefreshToken, true)
	assertCode(t, err, apperr.CodeRefreshTokenReuse)
}

func TestIntegration_LogoutRevokesAccessAndRefresh(t *testing.T) {
	s := newStack(t)
	ctx := context.Background()
	session := s.register(t, "logout@example.com")
	second, err := s.auth.Login(ctx, auth.LoginInput{Email: "logout@example.com", Password: "Password123"}, true)
	if err != nil {
		t.Fatal(err)
	}

	s.auth.Logout(ctx, session.Token, session.RefreshToken)
	_, err = s.auth.Authenticate(ctx, session.Token)
	assertAppError(t, err, http.StatusUnauthorized, "Access token is invalid or expired")
	_, err = s.auth.Refresh(ctx, session.RefreshToken, true)
	assertCode(t, err, apperr.CodeRefreshTokenReuse)

	if _, err := s.auth.Authenticate(ctx, second.Token); err != nil {
		t.Fatalf("other sessions survive a logout: %v", err)
	}
	if _, err := s.auth.Refresh(ctx, second.RefreshToken, true); err != nil {
		t.Fatalf("other refresh families survive a logout: %v", err)
	}
	s.auth.Logout(ctx, "", "")
	s.auth.Logout(ctx, "garbage", "garbage")
}

func TestIntegration_PasswordResetFlow(t *testing.T) {
	s := newStack(t)
	ctx := context.Background()
	session := s.register(t, "reset@example.com")
	credential, err := s.auth.CreateBiometricCredential(ctx, mustUser(t, s, session.UserID))
	if err != nil {
		t.Fatal(err)
	}

	if err := s.auth.RequestPasswordReset(ctx, " RESET@example.com "); err != nil {
		t.Fatal(err)
	}
	token := strings.TrimPrefix(s.sender.resetURL, "https://app.example.com/reset-password?token=")
	if s.sender.recipient != "reset@example.com" || len(token) != 43 {
		t.Fatalf("email %q %q", s.sender.recipient, s.sender.resetURL)
	}
	var storedHash string
	if err := s.db.QueryRow(ctx, `SELECT token_hash FROM password_reset_tokens WHERE user_id=$1`, session.UserID).Scan(&storedHash); err != nil ||
		storedHash != auth.HashToken(token) {
		t.Fatalf("stored %q %v", storedHash, err)
	}

	if err := s.auth.ResetPassword(ctx, token, "NewPassword123"); err != nil {
		t.Fatal(err)
	}
	err = s.auth.ResetPassword(ctx, token, "OtherPassword123")
	assertAppError(t, err, http.StatusBadRequest, "Password reset link is invalid or expired")

	_, err = s.auth.Login(ctx, auth.LoginInput{Email: "reset@example.com", Password: "Password123"}, true)
	assertAppError(t, err, http.StatusUnauthorized, "Invalid email or password")
	if _, err := s.auth.Login(ctx, auth.LoginInput{Email: "reset@example.com", Password: "NewPassword123"}, true); err != nil {
		t.Fatalf("login with the new password: %v", err)
	}
	_, err = s.auth.Refresh(ctx, session.RefreshToken, true)
	assertCode(t, err, apperr.CodeRefreshTokenReuse)
	// revokes every biometric credential during password reset
	_, err = s.auth.BiometricLogin(ctx, auth.BiometricLoginInput{Email: credential.Email, CredentialID: credential.CredentialID, CredentialSecret: credential.CredentialSecret}, true)
	assertAppError(t, err, http.StatusUnauthorized, "Biometric credentials are invalid")

	t.Run("expired token", func(t *testing.T) {
		expired := strings.Repeat("e", 43)
		if _, err := s.db.Exec(ctx, `INSERT INTO password_reset_tokens(id,user_id,token_hash,expires_at) VALUES ($1,$2,$3,NOW() - INTERVAL '1 second')`,
			ids.New(), session.UserID, auth.HashToken(expired)); err != nil {
			t.Fatal(err)
		}
		assertAppError(t, s.auth.ResetPassword(ctx, expired, "NewPassword123"), http.StatusBadRequest, "Password reset link is invalid or expired")
	})
	t.Run("unknown email sends nothing", func(t *testing.T) {
		s.sender.resetURL = ""
		if err := s.auth.RequestPasswordReset(ctx, "nobody@example.com"); err != nil || s.sender.resetURL != "" {
			t.Fatalf("got %v %q", err, s.sender.resetURL)
		}
	})
}

func TestIntegration_ChangePasswordRevokesEverySession(t *testing.T) {
	s := newStack(t)
	ctx := context.Background()
	session := s.register(t, "change@example.com")
	user := mustUser(t, s, session.UserID)
	credential, _ := s.auth.CreateBiometricCredential(ctx, user)

	assertAppError(t, s.auth.ChangePassword(ctx, user, "wrong", "NewPassword123"), http.StatusUnauthorized, "Invalid email or password")
	if err := s.auth.ChangePassword(ctx, user, "Password123", "NewPassword123"); err != nil {
		t.Fatal(err)
	}
	_, err := s.auth.Refresh(ctx, session.RefreshToken, true)
	assertCode(t, err, apperr.CodeRefreshTokenReuse)
	_, err = s.auth.BiometricLogin(ctx, auth.BiometricLoginInput{Email: credential.Email, CredentialID: credential.CredentialID, CredentialSecret: credential.CredentialSecret}, true)
	assertAppError(t, err, http.StatusUnauthorized, "Biometric credentials are invalid")
	if _, err := s.auth.Login(ctx, auth.LoginInput{Email: "change@example.com", Password: "NewPassword123"}, true); err != nil {
		t.Fatal(err)
	}
}

func TestIntegration_BiometricCredentialFlow(t *testing.T) {
	s := newStack(t)
	ctx := context.Background()
	session := s.register(t, "biometric@example.com")
	user := mustUser(t, s, session.UserID)
	credential, err := s.auth.CreateBiometricCredential(ctx, user)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := s.auth.CreateBiometricCredential(ctx, user)

	var secretHash string
	var lastUsed *time.Time
	if err := s.db.QueryRow(ctx, `SELECT secret_hash, last_used_at FROM mobile_biometric_credentials WHERE id=$1`, credential.CredentialID).
		Scan(&secretHash, &lastUsed); err != nil || !sha256Hex.MatchString(secretHash) || secretHash == credential.CredentialSecret || lastUsed != nil {
		t.Fatalf("stored %q %v %v", secretHash, lastUsed, err)
	}

	input := auth.BiometricLoginInput{Email: credential.Email, CredentialID: credential.CredentialID, CredentialSecret: credential.CredentialSecret}
	biometricSession, err := s.auth.BiometricLogin(ctx, input, true)
	if err != nil || biometricSession.UserID != session.UserID {
		t.Fatalf("biometric login %+v %v", biometricSession, err)
	}
	if err := s.db.QueryRow(ctx, `SELECT last_used_at FROM mobile_biometric_credentials WHERE id=$1`, credential.CredentialID).Scan(&lastUsed); err != nil || lastUsed == nil {
		t.Fatalf("last_used_at %v %v", lastUsed, err)
	}
	if _, err := s.auth.Refresh(ctx, biometricSession.RefreshToken, true); err != nil {
		t.Fatalf("biometric sessions rotate normally: %v", err)
	}
	if _, err := s.auth.BiometricLogin(ctx, input, true); err != nil {
		t.Fatalf("credential is reusable and independent of refresh rotation: %v", err)
	}

	for name, wrong := range map[string]auth.BiometricLoginInput{
		"wrong email":  {Email: "wrong@example.com", CredentialID: input.CredentialID, CredentialSecret: input.CredentialSecret},
		"wrong secret": {Email: input.Email, CredentialID: input.CredentialID, CredentialSecret: strings.Repeat("x", 43)},
	} {
		_, err := s.auth.BiometricLogin(ctx, wrong, true)
		if appError, ok := apperr.As(err); !ok || appError.Message != "Biometric credentials are invalid" {
			t.Fatalf("%s: %v", name, err)
		}
	}

	intruder := s.register(t, "intruder@example.com")
	if err := s.auth.RevokeBiometricCredential(ctx, mustUser(t, s, intruder.UserID), credential.CredentialID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.auth.BiometricLogin(ctx, input, true); err != nil {
		t.Fatalf("another user cannot revoke the credential: %v", err)
	}
	if err := s.auth.RevokeBiometricCredential(ctx, user, credential.CredentialID); err != nil {
		t.Fatal(err)
	}
	_, err = s.auth.BiometricLogin(ctx, input, true)
	assertAppError(t, err, http.StatusUnauthorized, "Biometric credentials are invalid")
	if _, err := s.auth.BiometricLogin(ctx, auth.BiometricLoginInput{Email: second.Email, CredentialID: second.CredentialID, CredentialSecret: second.CredentialSecret}, true); err != nil {
		t.Fatalf("revoking one credential keeps the others: %v", err)
	}

	t.Run("email change by an admin revokes biometrics", func(t *testing.T) {
		third, _ := s.auth.CreateBiometricCredential(ctx, user)
		if _, err := s.users.Update(ctx, user, user.ID, users.ManagedUserInput{Name: user.Name, Email: users.Present("renamed@example.com")}); err != nil {
			t.Fatal(err)
		}
		_, err := s.auth.BiometricLogin(ctx, auth.BiometricLoginInput{Email: "renamed@example.com", CredentialID: third.CredentialID, CredentialSecret: third.CredentialSecret}, true)
		assertAppError(t, err, http.StatusUnauthorized, "Biometric credentials are invalid")
	})
}

func TestIntegration_CleanupRemovesOldTokens(t *testing.T) {
	s := newStack(t)
	ctx := context.Background()
	session := s.register(t, "cleanup@example.com")
	if _, err := s.db.Exec(ctx, `UPDATE auth_refresh_tokens SET expires_at = NOW() - INTERVAL '8 days' WHERE user_id=$1`, session.UserID); err != nil {
		t.Fatal(err)
	}
	if err := s.repo.CleanupRefreshTokens(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM auth_refresh_tokens WHERE user_id=$1`, session.UserID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("count %d %v", count, err)
	}
	if err := s.repo.CleanupPasswordResetTokens(ctx); err != nil {
		t.Fatal(err)
	}
}

func mustUser(t *testing.T, s stack, id string) domain.User {
	t.Helper()
	found, err := s.users.ByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestIntegration_DeactivatedAccountCannotAuthenticate(t *testing.T) {
	s := newStack(t)
	ctx := context.Background()
	root := s.register(t, "deactivation-root@example.com")
	other := s.register(t, "deactivation-other@example.com")
	rootUser := mustUser(t, s, root.UserID)

	subAdmin, err := s.users.Create(ctx, rootUser, users.ManagedUserInput{
		Name: "Sub", Email: users.Present("deactivation-sub-admin@example.com"), Password: "Password123", Role: "ADMIN",
	})
	if err != nil {
		t.Fatal(err)
	}
	subSession, err := s.auth.Login(ctx, auth.LoginInput{Email: "deactivation-sub-admin@example.com", Password: "Password123"}, true)
	if err != nil {
		t.Fatal(err)
	}
	subUser := mustUser(t, s, subAdmin.ID)
	employee, err := s.users.Create(ctx, subUser, users.ManagedUserInput{
		Name: "Employee", Email: users.Present("deactivation-employee@example.com"), Password: "Password123", Role: "USER",
	})
	if err != nil {
		t.Fatal(err)
	}
	manager, err := s.users.Create(ctx, rootUser, users.ManagedUserInput{
		Name: "Manager", Email: users.Present("deactivation-manager@example.com"), Password: "Password123", Role: "MANAGER",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.users.Create(ctx, rootUser, users.ManagedUserInput{
		Name: "Report", Email: users.Present("deactivation-report@example.com"), Password: "Password123", Role: "USER",
		ManagerID: users.Present(&manager.ID),
	}); err != nil {
		t.Fatal(err)
	}

	employeeSession, err := s.auth.Login(ctx, auth.LoginInput{Email: "deactivation-employee@example.com", Password: "Password123"}, true)
	if err != nil {
		t.Fatal(err)
	}
	employeeUser := mustUser(t, s, employee.ID)
	credential, err := s.auth.CreateBiometricCredential(ctx, employeeUser)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.repo.CreatePasswordResetToken(ctx, auth.PasswordResetTokenRecord{
		ID: ids.New(), UserID: employee.ID, TokenHash: auth.HashToken("reset-secret"), ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	otherUser := mustUser(t, s, other.UserID)
	_, err = s.users.Deactivate(ctx, otherUser, employee.ID)
	assertAppError(t, err, http.StatusForbidden, "You do not have permission to access this user")
	_, err = s.users.Deactivate(ctx, subUser, root.UserID)
	assertAppError(t, err, http.StatusForbidden, "You do not have permission to access this user")
	_, err = s.users.Deactivate(ctx, rootUser, root.UserID)
	assertAppError(t, err, http.StatusBadRequest, "You cannot deactivate your own account")
	_, err = s.users.Deactivate(ctx, rootUser, manager.ID)
	assertAppError(t, err, http.StatusConflict, "Reassign this user team before deactivating")

	deactivated, err := s.users.Deactivate(ctx, rootUser, employee.ID)
	if err != nil || deactivated.DeactivatedAt == nil {
		t.Fatalf("deactivate %+v %v", deactivated, err)
	}

	var refreshRevoked, biometricRevoked, resetUsed int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM auth_refresh_tokens WHERE user_id=$1 AND revoked_at IS NOT NULL`, employee.ID).Scan(&refreshRevoked); err != nil || refreshRevoked == 0 {
		t.Fatalf("refresh revoked %d %v", refreshRevoked, err)
	}
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM mobile_biometric_credentials WHERE user_id=$1 AND revoked_at IS NOT NULL`, employee.ID).Scan(&biometricRevoked); err != nil || biometricRevoked == 0 {
		t.Fatalf("biometric revoked %d %v", biometricRevoked, err)
	}
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM password_reset_tokens WHERE user_id=$1 AND used_at IS NOT NULL`, employee.ID).Scan(&resetUsed); err != nil || resetUsed == 0 {
		t.Fatalf("reset used %d %v", resetUsed, err)
	}

	_, err = s.auth.Login(ctx, auth.LoginInput{Email: "deactivation-employee@example.com", Password: "Password123"}, true)
	assertAppError(t, err, http.StatusForbidden, "Account is deactivated")
	if !apperr.IsCode(err, apperr.CodeAccountDeactivated) {
		t.Fatalf("code %v", err)
	}
	_, err = s.auth.Authenticate(ctx, employeeSession.Token)
	assertAppError(t, err, http.StatusForbidden, "Account is deactivated")
	_, err = s.auth.Refresh(ctx, employeeSession.RefreshToken, true)
	// Deactivate revokes every refresh token first, so presenting the old one is reuse (401).
	assertCode(t, err, apperr.CodeRefreshTokenReuse)
	_, err = s.auth.BiometricLogin(ctx, auth.BiometricLoginInput{
		Email: credential.Email, CredentialID: credential.CredentialID, CredentialSecret: credential.CredentialSecret,
	}, true)
	assertAppError(t, err, http.StatusUnauthorized, "Biometric credentials are invalid")
	s.sender.resetURL = ""
	if err := s.auth.RequestPasswordReset(ctx, "deactivation-employee@example.com"); err != nil || s.sender.resetURL != "" {
		t.Fatalf("reset email %v %q", err, s.sender.resetURL)
	}

	listed, err := s.users.List(ctx, rootUser)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, user := range listed {
		if user.ID == employee.ID {
			found = user.DeactivatedAt != nil
		}
	}
	if !found {
		t.Fatal("list must include deactivatedAt")
	}

	reactivated, err := s.users.Reactivate(ctx, rootUser, employee.ID)
	if err != nil || reactivated.DeactivatedAt != nil {
		t.Fatalf("reactivate %+v %v", reactivated, err)
	}
	if _, err := s.auth.Login(ctx, auth.LoginInput{Email: "deactivation-employee@example.com", Password: "Password123"}, true); err != nil {
		t.Fatalf("login after reactivate: %v", err)
	}

	_, err = s.auth.Authenticate(ctx, subSession.Token)
	if err != nil {
		t.Fatalf("sub-admin session must survive: %v", err)
	}
}

func TestRepository_RevokeAllPasswordResetTokens(t *testing.T) {
	s := newStack(t)
	ctx := context.Background()
	session := s.register(t, "reset-revoke@example.com")
	fresh := ids.New()
	used := ids.New()
	if _, err := s.db.Exec(ctx,
		`INSERT INTO password_reset_tokens(id,user_id,token_hash,expires_at) VALUES ($1,$2,$3,NOW() + INTERVAL '1 hour')`,
		fresh, session.UserID, auth.HashToken("fresh")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(ctx,
		`INSERT INTO password_reset_tokens(id,user_id,token_hash,expires_at,used_at) VALUES ($1,$2,$3,NOW() + INTERVAL '1 hour', NOW() - INTERVAL '1 minute')`,
		used, session.UserID, auth.HashToken("used")); err != nil {
		t.Fatal(err)
	}
	if err := s.repo.RevokeAllPasswordResetTokens(ctx, session.UserID); err != nil {
		t.Fatal(err)
	}
	var unused int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM password_reset_tokens WHERE user_id=$1 AND used_at IS NULL`, session.UserID).Scan(&unused); err != nil || unused != 0 {
		t.Fatalf("unused %d %v", unused, err)
	}
}
