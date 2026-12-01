package auth_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/auth"
	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/users"
)

// Ports "AuthService characterization" of backend/tests/service-characterization.test.ts.

var serviceNow = testutil.MustTime("2026-07-14T15:00:00.123Z")

var sha256Hex = regexp.MustCompile(`^[a-f0-9]{64}$`)

func fixtureUser(modify ...func(*domain.User)) domain.User {
	user := domain.User{
		ID: userID, Name: "Root", Email: "root@example.com", PasswordHash: "hash", Role: domain.RoleAdmin,
		WorkDays: []domain.WorkDay{}, CreatedAt: serviceNow, UpdatedAt: serviceNow,
	}
	for _, apply := range modify {
		apply(&user)
	}
	return user
}

var passwordHash = func() string {
	hash, err := bcrypt.GenerateFromPassword([]byte("Password123"), bcrypt.MinCost)
	if err != nil {
		panic(err)
	}
	return string(hash)
}()

func withPassword(user *domain.User) { user.PasswordHash = passwordHash }

// fakeAuthStore implements auth.Store and records calls.
type fakeAuthStore struct {
	calls            []string
	refreshTokens    []auth.RefreshTokenRecord
	biometrics       []auth.BiometricCredentialRecord
	resetTokens      []auth.PasswordResetTokenRecord
	biometricUser    string
	biometricArgs    []string
	rotateUser       string
	rotateErr        error
	rotateArgs       []any
	familyArgs       [][2]string
	revokedBiometric [][2]string
	updatedPassword  [2]string
	resetResult      bool
	resetArgs        [2]string
}

func (f *fakeAuthStore) record(call string) { f.calls = append(f.calls, call) }

func (f *fakeAuthStore) CreateRefreshToken(_ context.Context, record auth.RefreshTokenRecord) error {
	f.record("CreateRefreshToken")
	f.refreshTokens = append(f.refreshTokens, record)
	return nil
}

func (f *fakeAuthStore) CreateBiometricCredential(_ context.Context, record auth.BiometricCredentialRecord) error {
	f.biometrics = append(f.biometrics, record)
	return nil
}

func (f *fakeAuthStore) UseBiometricCredential(_ context.Context, id, secretHash, email string) (string, error) {
	f.biometricArgs = []string{id, secretHash, email}
	return f.biometricUser, nil
}

func (f *fakeAuthStore) RevokeBiometricCredential(_ context.Context, id, owner string) error {
	f.revokedBiometric = append(f.revokedBiometric, [2]string{id, owner})
	return nil
}

func (f *fakeAuthStore) RevokeAllBiometricCredentials(_ context.Context, owner string) error {
	f.record("RevokeAllBiometricCredentials:" + owner)
	return nil
}

func (f *fakeAuthStore) RotateRefreshToken(_ context.Context, currentID, tokenHash string, next auth.RefreshTokenRecord, now time.Time) (string, error) {
	f.rotateArgs = []any{currentID, tokenHash, next, now}
	return f.rotateUser, f.rotateErr
}

func (f *fakeAuthStore) RevokeRefreshFamily(_ context.Context, id, tokenHash string) error {
	f.familyArgs = append(f.familyArgs, [2]string{id, tokenHash})
	return errors.New("database down: logout must stay idempotent")
}

func (f *fakeAuthStore) CleanupRefreshTokens(context.Context) error {
	f.record("CleanupRefreshTokens")
	return nil
}

func (f *fakeAuthStore) UpdatePassword(_ context.Context, owner, hash string) error {
	f.record("UpdatePassword")
	f.updatedPassword = [2]string{owner, hash}
	return nil
}

func (f *fakeAuthStore) RevokeAllRefreshTokens(_ context.Context, owner string) error {
	f.record("RevokeAllRefreshTokens:" + owner)
	return nil
}

func (f *fakeAuthStore) CreatePasswordResetToken(_ context.Context, record auth.PasswordResetTokenRecord) error {
	f.record("CreatePasswordResetToken")
	f.resetTokens = append(f.resetTokens, record)
	return nil
}

func (f *fakeAuthStore) ResetPasswordWithToken(_ context.Context, tokenHash, hash string) (bool, error) {
	f.resetArgs = [2]string{tokenHash, hash}
	return f.resetResult, nil
}

func (f *fakeAuthStore) RevokeAllPasswordResetTokens(_ context.Context, owner string) error {
	f.record("RevokeAllPasswordResetTokens:" + owner)
	return nil
}

func (f *fakeAuthStore) CleanupPasswordResetTokens(context.Context) error {
	f.record("CleanupPasswordResetTokens")
	return nil
}

// fakeUsers implements auth.UserStore and auth.UserLookup.
type fakeUsers struct {
	byEmail map[string]domain.User
	byID    map[string]domain.User
	exists  bool
	created []users.NewUser
}

func (f *fakeUsers) FindUserByEmail(_ context.Context, email string) (*domain.User, error) {
	if user, ok := f.byEmail[email]; ok {
		return &user, nil
	}
	return nil, nil
}

func (f *fakeUsers) EmailExists(context.Context, string) (bool, error) { return f.exists, nil }

func (f *fakeUsers) CreateUser(_ context.Context, input users.NewUser) (domain.User, error) {
	f.created = append(f.created, input)
	return fixtureUser(func(user *domain.User) { user.Name, user.Email = input.Name, input.Email }), nil
}

func (f *fakeUsers) ByID(_ context.Context, id string) (domain.User, error) {
	if user, ok := f.byID[id]; ok {
		return user, nil
	}
	return domain.User{}, apperr.NotFound("User not found")
}

type fakeSender struct {
	recipient, resetURL string
}

func (f *fakeSender) SendPasswordReset(_ context.Context, recipient, resetURL string) error {
	f.recipient, f.resetURL = recipient, resetURL
	return nil
}

type fixture struct {
	service *auth.Service
	store   *fakeAuthStore
	users   *fakeUsers
	sender  *fakeSender
	clock   *clock.Fake
}

func newFixture(modify ...func(*auth.Options)) fixture {
	store := &fakeAuthStore{}
	known := fixtureUser(withPassword)
	people := &fakeUsers{byEmail: map[string]domain.User{known.Email: known}, byID: map[string]domain.User{known.ID: known}}
	sender := &fakeSender{}
	clk := clock.NewFake(serviceNow)
	options := auth.Options{
		AccessSecret: accessSecret, RefreshSecret: refreshSecret, AccessTTLSeconds: 900, RefreshTTLSeconds: 2_592_000,
		BcryptRounds: bcrypt.MinCost, EmailSender: sender, PublicAppURL: "https://app.example.com",
	}
	for _, apply := range modify {
		apply(&options)
	}
	return fixture{service: auth.NewService(store, people, people, clk, options), store: store, users: people, sender: sender, clock: clk}
}

func hashOf(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func assertAppError(t *testing.T, err error, status int, message string) {
	t.Helper()
	appError, ok := apperr.As(err)
	if !ok || appError.StatusCode != status || appError.Message != message {
		t.Fatalf("got %v, want %d %q", err, status, message)
	}
}

func TestAuthService_Login(t *testing.T) {
	t.Run("rejects an unknown email without disclosing which field failed", func(t *testing.T) {
		_, err := newFixture().service.Login(context.Background(), auth.LoginInput{Email: "x@y.com", Password: "Password123"}, true)
		assertAppError(t, err, http.StatusUnauthorized, "Invalid email or password")
	})
	t.Run("rejects an invalid password with the same message", func(t *testing.T) {
		_, err := newFixture().service.Login(context.Background(), auth.LoginInput{Email: "root@example.com", Password: "wrong"}, true)
		assertAppError(t, err, http.StatusUnauthorized, "Invalid email or password")
	})
	t.Run("refuses to open a session for a deactivated account even with the right password", func(t *testing.T) {
		f := newFixture()
		deactivated := fixtureUser(withPassword, func(user *domain.User) { user.DeactivatedAt = &serviceNow })
		f.users.byEmail[deactivated.Email] = deactivated
		_, err := f.service.Login(context.Background(), auth.LoginInput{Email: "root@example.com", Password: "Password123"}, true)
		assertAppError(t, err, http.StatusForbidden, "Account is deactivated")
		if !apperr.IsCode(err, apperr.CodeAccountDeactivated) {
			t.Fatalf("code %v", err)
		}
		if len(f.store.refreshTokens) != 0 {
			t.Fatal("must not create a session")
		}
	})
	t.Run("returns both tokens to the mobile flow", func(t *testing.T) {
		f := newFixture()
		session, err := f.service.Login(context.Background(), auth.LoginInput{Email: " ROOT@example.com ", Password: "Password123"}, true)
		if err != nil || session.Token == "" || session.RefreshToken == "" {
			t.Fatalf("got %+v, %v", session, err)
		}
		if strings.Join(f.store.calls, ",") != "CleanupRefreshTokens,CreateRefreshToken" {
			t.Fatalf("calls %v", f.store.calls)
		}
		record := f.store.refreshTokens[0]
		if record.TokenHash != hashOf(session.RefreshToken) || record.UserID != userID || record.FamilyID == "" ||
			!record.ExpiresAt.Equal(testutil.MustTime("2026-08-13T15:00:00.123Z")) {
			t.Fatalf("record %+v", record)
		}
		if session.AccessTokenExpiresAt != "2026-07-14T15:15:00.123Z" || session.RefreshTokenExpiresAt != "2026-08-13T15:00:00.123Z" {
			t.Fatalf("expirations %+v", session)
		}
		claims, err := auth.NewCodec(accessSecret).Verify(session.Token, serviceNow)
		if err != nil || claims.Type != "access" || claims.Subject != userID || *claims.ExpiresAt != 1784042100 {
			t.Fatalf("access claims %+v %v", claims, err)
		}
		refresh, err := auth.NewCodec(refreshSecret).Verify(session.RefreshToken, serviceNow)
		if err != nil || refresh.Type != "refresh" || refresh.Family != record.FamilyID || refresh.ID != record.ID {
			t.Fatalf("refresh claims %+v %v", refresh, err)
		}
	})
	t.Run("omits refresh token when requested by an internal caller", func(t *testing.T) {
		session, err := newFixture().service.Login(context.Background(), auth.LoginInput{Email: "root@example.com", Password: "Password123"}, false)
		if err != nil || session.RefreshToken != "" {
			t.Fatalf("got %+v, %v", session, err)
		}
		body, _ := domain.MarshalJSON(session)
		if strings.Contains(string(body), "refreshToken\"") {
			t.Fatalf("refreshToken must be absent: %s", body)
		}
	})
}

func TestSessionResponse_JSONMatchesTS(t *testing.T) {
	session := auth.SessionResponse{
		Token: "a", UserID: "u", Name: "n", Email: "e", Role: domain.RoleUser,
		AccessTokenExpiresAt: "x", RefreshTokenExpiresAt: "y", RefreshToken: "r",
	}
	body, _ := domain.MarshalJSON(session)
	want := `{"token":"a","userId":"u","name":"n","email":"e","role":"USER","accessTokenExpiresAt":"x","refreshTokenExpiresAt":"y","refreshToken":"r"}`
	if string(body) != want {
		t.Fatalf("got %s", body)
	}
	web, refreshToken := session.WithoutRefresh()
	body, _ = domain.MarshalJSON(web)
	if refreshToken != "r" || string(body) != `{"token":"a","userId":"u","name":"n","email":"e","role":"USER","accessTokenExpiresAt":"x","refreshTokenExpiresAt":"y"}` {
		t.Fatalf("web %s %s", body, refreshToken)
	}
}

func TestAuthService_Register(t *testing.T) {
	t.Run("rejects duplicate public registration", func(t *testing.T) {
		f := newFixture()
		f.users.exists = true
		_, err := f.service.Register(context.Background(), auth.RegisterInput{Name: "A", Email: "a@b.com", Password: "Password123"}, true)
		assertAppError(t, err, http.StatusConflict, "Email is already registered")
	})
	t.Run("creates public registrations as root ADMIN", func(t *testing.T) {
		f := newFixture()
		session, err := f.service.Register(context.Background(), auth.RegisterInput{Name: "  Ana  ", Email: " A@B.com ", Password: "Password123"}, true)
		if err != nil || session.RefreshToken == "" {
			t.Fatalf("got %+v %v", session, err)
		}
		created := f.users.created[0]
		if created.Role != domain.RoleAdmin || created.CreatedByID != nil || created.ManagerID != nil || created.Name != "Ana" ||
			created.Email != "a@b.com" || created.WorkDays == nil || len(created.WorkDays) != 0 || created.DailyWorkloadMinutes != 0 {
			t.Fatalf("created %+v", created)
		}
		if bcrypt.CompareHashAndPassword([]byte(created.PasswordHash), []byte("Password123")) != nil {
			t.Fatal("password must be hashed")
		}
	})
}

func TestAuthService_Biometrics(t *testing.T) {
	t.Run("creates a random biometric secret and persists only its SHA-256 hash", func(t *testing.T) {
		f := newFixture()
		result, err := f.service.CreateBiometricCredential(context.Background(), fixtureUser())
		if err != nil || len(result.CredentialSecret) != 43 || result.Email != "root@example.com" {
			t.Fatalf("got %+v %v", result, err)
		}
		stored := f.store.biometrics[0]
		if stored.ID != result.CredentialID || stored.UserID != userID || !sha256Hex.MatchString(stored.SecretHash) ||
			stored.SecretHash != hashOf(result.CredentialSecret) {
			t.Fatalf("stored %+v", stored)
		}
		again, _ := f.service.CreateBiometricCredential(context.Background(), fixtureUser())
		if again.CredentialSecret == result.CredentialSecret || again.CredentialID == result.CredentialID {
			t.Fatal("secrets must be random")
		}
	})
	t.Run("creates a normal rotating session from valid biometric credentials", func(t *testing.T) {
		f := newFixture()
		f.store.biometricUser = userID
		session, err := f.service.BiometricLogin(context.Background(), auth.BiometricLoginInput{
			Email: " ROOT@example.com ", CredentialID: "00000000-0000-4000-8000-000000000009", CredentialSecret: strings.Repeat("s", 43),
		}, true)
		if err != nil || session.RefreshToken == "" {
			t.Fatalf("got %+v %v", session, err)
		}
		args := f.store.biometricArgs
		if args[0] != "00000000-0000-4000-8000-000000000009" || args[1] != hashOf(strings.Repeat("s", 43)) || args[2] != "root@example.com" {
			t.Fatalf("args %v", args)
		}
	})
	t.Run("returns the same unauthorized response for an invalid biometric credential", func(t *testing.T) {
		_, err := newFixture().service.BiometricLogin(context.Background(), auth.BiometricLoginInput{
			Email: "root@example.com", CredentialID: "00000000-0000-4000-8000-000000000009", CredentialSecret: strings.Repeat("s", 43),
		}, true)
		assertAppError(t, err, http.StatusUnauthorized, "Biometric credentials are invalid")
	})
	t.Run("hides deactivation behind invalid biometric credentials", func(t *testing.T) {
		f := newFixture()
		f.store.biometricUser = userID
		f.users.byID[userID] = fixtureUser(func(user *domain.User) { user.DeactivatedAt = &serviceNow })
		_, err := f.service.BiometricLogin(context.Background(), auth.BiometricLoginInput{
			Email: "root@example.com", CredentialID: "00000000-0000-4000-8000-000000000009", CredentialSecret: strings.Repeat("s", 43),
		}, true)
		assertAppError(t, err, http.StatusUnauthorized, "Biometric credentials are invalid")
		if apperr.IsCode(err, apperr.CodeAccountDeactivated) {
			t.Fatal("must not leak ACCOUNT_DEACTIVATED")
		}
		if len(f.store.refreshTokens) != 0 {
			t.Fatal("must not create a session")
		}
	})
	t.Run("revokes only the biometric credential owned by the current user", func(t *testing.T) {
		f := newFixture()
		if err := f.service.RevokeBiometricCredential(context.Background(), fixtureUser(), "credential-id"); err != nil {
			t.Fatal(err)
		}
		if f.store.revokedBiometric[0] != [2]string{"credential-id", userID} {
			t.Fatalf("revoked %v", f.store.revokedBiometric)
		}
	})
}

func TestAuthService_Refresh(t *testing.T) {
	refreshToken := func(f fixture, payload auth.TokenPayload) string {
		token, err := auth.NewCodec(refreshSecret).Sign(payload, f.clock.Now(), 2_592_000)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	valid := auth.TokenPayload{Subject: userID, ID: "11111111-1111-4111-8111-111111111111", Type: auth.TokenRefresh, Family: "22222222-2222-4222-8222-222222222222"}

	t.Run("rotates within the same family", func(t *testing.T) {
		f := newFixture()
		f.store.rotateUser = userID
		token := refreshToken(f, valid)
		session, err := f.service.Refresh(context.Background(), token, true)
		if err != nil || session.RefreshToken == "" || session.RefreshToken == token {
			t.Fatalf("got %+v %v", session, err)
		}
		next := f.store.rotateArgs[2].(auth.RefreshTokenRecord)
		if f.store.rotateArgs[0] != valid.ID || f.store.rotateArgs[1] != hashOf(token) || next.FamilyID != valid.Family ||
			next.TokenHash != hashOf(session.RefreshToken) || !f.store.rotateArgs[3].(time.Time).Equal(serviceNow) {
			t.Fatalf("rotate args %+v", f.store.rotateArgs)
		}
		if len(f.store.calls) != 0 {
			t.Fatalf("refresh must not clean up or insert directly: %v", f.store.calls)
		}
	})

	invalid := []struct {
		name    string
		token   func(fixture) string
		message string
	}{
		{"rejects a malformed refresh token", func(fixture) string { return "bad" }, "Refresh token is invalid or expired"},
		{"rejects an access token", func(f fixture) string {
			token, _ := auth.NewCodec(accessSecret).Sign(auth.TokenPayload{Subject: userID, ID: "x", Type: auth.TokenAccess}, f.clock.Now(), 900)
			return token
		}, "Refresh token is invalid or expired"},
		{"rejects a refresh-signed token of access type", func(f fixture) string {
			return refreshToken(f, auth.TokenPayload{Subject: userID, ID: "x", Type: auth.TokenAccess, Family: "f"})
		}, "Refresh token is invalid or expired"},
		{"rejects a refresh token without family", func(f fixture) string {
			return refreshToken(f, auth.TokenPayload{Subject: userID, ID: "x", Type: auth.TokenRefresh})
		}, "Refresh token is invalid or expired"},
		{"rejects an expired refresh token", func(f fixture) string {
			token, _ := auth.NewCodec(refreshSecret).Sign(valid, f.clock.Now().Add(-31*24*time.Hour), 2_592_000)
			return token
		}, "Refresh token is invalid or expired"},
		{"rejects a token whose row belongs to another user", func(f fixture) string {
			f.store.rotateUser = "00000000-0000-4000-8000-000000000099"
			return refreshToken(f, valid)
		}, "Refresh token is invalid"},
	}
	for _, testCase := range invalid {
		t.Run(testCase.name, func(t *testing.T) {
			f := newFixture()
			_, err := f.service.Refresh(context.Background(), testCase.token(f), true)
			assertAppError(t, err, http.StatusUnauthorized, testCase.message)
		})
	}

	t.Run("propagates reuse detection", func(t *testing.T) {
		f := newFixture()
		f.store.rotateErr = apperr.RefreshTokenReuse()
		_, err := f.service.Refresh(context.Background(), refreshToken(f, valid), true)
		if !apperr.IsCode(err, apperr.CodeRefreshTokenReuse) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("does not refresh the session of a deactivated account", func(t *testing.T) {
		f := newFixture()
		f.store.rotateUser = userID
		f.users.byID[userID] = fixtureUser(func(user *domain.User) { user.DeactivatedAt = &serviceNow })
		_, err := f.service.Refresh(context.Background(), refreshToken(f, valid), true)
		assertAppError(t, err, http.StatusUnauthorized, "Refresh token is invalid")
		if !apperr.IsCode(err, apperr.CodeUnauthorized) {
			t.Fatalf("must not leak ACCOUNT_DEACTIVATED: %v", err)
		}
		if f.store.rotateArgs == nil {
			t.Fatal("must rotate before checking deactivation")
		}
	})
}

func TestAuthService_AccessTokens(t *testing.T) {
	accessToken := func(f fixture, tokenType string) string {
		token, err := auth.NewCodec(accessSecret).Sign(auth.TokenPayload{Subject: userID, ID: "jti", Type: tokenType}, f.clock.Now(), 900)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	t.Run("authenticates a valid bearer token", func(t *testing.T) {
		f := newFixture()
		user, err := f.service.Authenticate(context.Background(), accessToken(f, auth.TokenAccess))
		if err != nil || user.ID != userID {
			t.Fatalf("got %+v %v", user, err)
		}
	})
	t.Run("rejects requests authenticated as a deactivated account", func(t *testing.T) {
		f := newFixture()
		deactivated := fixtureUser(func(user *domain.User) { user.DeactivatedAt = &serviceNow })
		got, err := f.service.RequireActive(deactivated)
		assertAppError(t, err, http.StatusForbidden, "Account is deactivated")
		if !apperr.IsCode(err, apperr.CodeAccountDeactivated) || got.ID != "" {
			t.Fatalf("got %+v %v", got, err)
		}
		active := fixtureUser()
		got, err = f.service.RequireActive(active)
		if err != nil || got.ID != active.ID {
			t.Fatalf("active %+v %v", got, err)
		}
		f.users.byID[userID] = deactivated
		_, err = f.service.Authenticate(context.Background(), accessToken(f, auth.TokenAccess))
		assertAppError(t, err, http.StatusForbidden, "Account is deactivated")
	})
	t.Run("missing token", func(t *testing.T) {
		_, err := newFixture().service.Authenticate(context.Background(), "")
		assertAppError(t, err, http.StatusUnauthorized, "Authentication is required")
	})
	t.Run("rejects access tokens with refresh type", func(t *testing.T) {
		f := newFixture()
		_, err := f.service.VerifyAccess(accessToken(f, auth.TokenRefresh))
		assertAppError(t, err, http.StatusUnauthorized, "Access token is invalid or expired")
	})
	t.Run("rejects an expired access token", func(t *testing.T) {
		f := newFixture()
		token := accessToken(f, auth.TokenAccess)
		f.clock.Advance(901 * time.Second)
		_, err := f.service.Authenticate(context.Background(), token)
		assertAppError(t, err, http.StatusUnauthorized, "Access token is invalid or expired")
	})
	t.Run("deleted user is not found", func(t *testing.T) {
		f := newFixture()
		delete(f.users.byID, userID)
		_, err := f.service.Authenticate(context.Background(), accessToken(f, auth.TokenAccess))
		assertAppError(t, err, http.StatusNotFound, "User not found")
	})
	t.Run("denies an access token after logout", func(t *testing.T) {
		f := newFixture()
		token := accessToken(f, auth.TokenAccess)
		f.service.Logout(context.Background(), token, "")
		_, err := f.service.VerifyAccess(token)
		assertAppError(t, err, http.StatusUnauthorized, "Access token is invalid or expired")
	})
	t.Run("revokes the refresh family during logout and stays idempotent", func(t *testing.T) {
		f := newFixture()
		token, _ := auth.NewCodec(refreshSecret).Sign(auth.TokenPayload{Subject: userID, ID: "refresh-id", Type: auth.TokenRefresh, Family: "family"}, f.clock.Now(), 900)
		f.service.Logout(context.Background(), "garbage", token)
		if len(f.store.familyArgs) != 1 || f.store.familyArgs[0] != [2]string{"refresh-id", hashOf(token)} {
			t.Fatalf("family args %v", f.store.familyArgs)
		}
		f.service.Logout(context.Background(), "", "garbage")
		if len(f.store.familyArgs) != 1 {
			t.Fatal("an invalid refresh token must be ignored")
		}
	})
}

func TestAuthService_Passwords(t *testing.T) {
	t.Run("changes the password only after validating the current password and revokes all sessions", func(t *testing.T) {
		f := newFixture()
		err := f.service.ChangePassword(context.Background(), fixtureUser(withPassword), "wrong", "NewPassword123")
		assertAppError(t, err, http.StatusUnauthorized, "Invalid email or password")
		if err := f.service.ChangePassword(context.Background(), fixtureUser(withPassword), "Password123", "NewPassword123"); err != nil {
			t.Fatal(err)
		}
		if strings.Join(f.store.calls, ",") != "UpdatePassword,RevokeAllRefreshTokens:"+userID+",RevokeAllBiometricCredentials:"+userID {
			t.Fatalf("calls %v", f.store.calls)
		}
		if f.store.updatedPassword[0] != userID || bcrypt.CompareHashAndPassword([]byte(f.store.updatedPassword[1]), []byte("NewPassword123")) != nil {
			t.Fatal("new password must be stored hashed")
		}
	})
	t.Run("creates a hashed, expiring reset token and sends only its link by email", func(t *testing.T) {
		f := newFixture()
		if err := f.service.RequestPasswordReset(context.Background(), "ROOT@example.com"); err != nil {
			t.Fatal(err)
		}
		if strings.Join(f.store.calls, ",") != "CleanupPasswordResetTokens,CreatePasswordResetToken" {
			t.Fatalf("calls %v", f.store.calls)
		}
		record := f.store.resetTokens[0]
		token := strings.TrimPrefix(f.sender.resetURL, "https://app.example.com/reset-password?token=")
		if f.sender.recipient != "root@example.com" || len(token) != 43 || record.TokenHash != hashOf(token) ||
			!record.ExpiresAt.Equal(serviceNow.Add(30*time.Minute)) || record.UserID != userID {
			t.Fatalf("record %+v url %s", record, f.sender.resetURL)
		}
	})
	t.Run("unknown email is silently ignored", func(t *testing.T) {
		f := newFixture()
		if err := f.service.RequestPasswordReset(context.Background(), "nobody@example.com"); err != nil || len(f.store.calls) != 0 || f.sender.resetURL != "" {
			t.Fatalf("got %v calls %v", err, f.store.calls)
		}
	})
	t.Run("does not send a password reset link to a deactivated account", func(t *testing.T) {
		f := newFixture()
		f.users.byEmail["root@example.com"] = fixtureUser(func(user *domain.User) { user.DeactivatedAt = &serviceNow })
		if err := f.service.RequestPasswordReset(context.Background(), "root@example.com"); err != nil || len(f.store.calls) != 0 || f.sender.resetURL != "" {
			t.Fatalf("got %v calls %v url %q", err, f.store.calls, f.sender.resetURL)
		}
	})
	t.Run("reset requires email configuration", func(t *testing.T) {
		for _, f := range []fixture{
			newFixture(func(options *auth.Options) { options.EmailSender = nil }),
			newFixture(func(options *auth.Options) { options.PublicAppURL = "" }),
		} {
			err := f.service.RequestPasswordReset(context.Background(), "root@example.com")
			assertAppError(t, err, http.StatusBadRequest, "Password reset email is not configured")
		}
	})
	t.Run("accepts a valid reset only once and revokes every refresh session", func(t *testing.T) {
		f := newFixture()
		f.store.resetResult = true
		if err := f.service.ResetPassword(context.Background(), strings.Repeat("a", 43), "NewPassword123"); err != nil {
			t.Fatal(err)
		}
		if f.store.resetArgs[0] != hashOf(strings.Repeat("a", 43)) || bcrypt.CompareHashAndPassword([]byte(f.store.resetArgs[1]), []byte("NewPassword123")) != nil {
			t.Fatalf("reset args %v", f.store.resetArgs)
		}
		f.store.resetResult = false
		err := f.service.ResetPassword(context.Background(), strings.Repeat("a", 43), "NewPassword123")
		assertAppError(t, err, http.StatusBadRequest, "Password reset link is invalid or expired")
	})
}

func TestPasswordsLongerThan72BytesBehaveLikeBcryptjs(t *testing.T) {
	long := strings.Repeat("ã", 40) + "1" // 81 bytes, 41 characters: accepted by the schema
	hash, err := users.HashPassword(long, bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if !users.PasswordMatches(long, hash) || !users.PasswordMatches(long[:72]+"anything", hash) {
		t.Fatal("bcryptjs compares only the first 72 bytes")
	}
}
