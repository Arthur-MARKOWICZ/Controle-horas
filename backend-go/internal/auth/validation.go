package auth

import "controle-horas/backend-go/internal/users"

// Request validation of the auth routes, mirroring the JSON Schemas of app.ts with Fastify's Ajv
// semantics (see internal/validation). Every Parse function takes the decoded JSON body (json.Unmarshal
// into any) and returns a 400 *apperr.Error with the exact TS message on failure. Fastify validates
// path params before the body.

var (
	loginPasswordRule = users.Rule{Type: "string", MinLength: 1, MaxLength: 72}
	resetTokenRule    = users.Rule{Type: "string", MinLength: 32, MaxLength: 256}
	credentialSecret  = users.Rule{Type: "string", MinLength: 43, MaxLength: 43}
)

// RegisterSchema is registerSchema (POST /api/auth/register and /api/auth/mobile/register).
var RegisterSchema = users.ObjectSchema{
	Required: []string{"name", "email", "password"},
	Properties: []users.Property{
		{Name: "name", Rule: users.NameRule},
		{Name: "email", Rule: users.EmailRule},
		{Name: "password", Rule: users.StrongPasswordRule},
	},
}

// LoginSchema is loginSchema (POST /api/auth/login and /api/auth/mobile/login).
var LoginSchema = users.ObjectSchema{
	Required: []string{"email", "password"},
	Properties: []users.Property{
		{Name: "email", Rule: users.EmailRule},
		{Name: "password", Rule: loginPasswordRule},
	},
}

// PasswordResetRequestSchema is the body of POST /api/auth/password-reset/request.
var PasswordResetRequestSchema = users.ObjectSchema{
	Required:   []string{"email"},
	Properties: []users.Property{{Name: "email", Rule: users.EmailRule}},
}

// PasswordResetConfirmSchema is the body of POST /api/auth/password-reset/confirm.
var PasswordResetConfirmSchema = users.ObjectSchema{
	Required: []string{"token", "newPassword"},
	Properties: []users.Property{
		{Name: "token", Rule: resetTokenRule},
		{Name: "newPassword", Rule: users.StrongPasswordRule},
	},
}

// ChangePasswordSchema is the body of POST /api/auth/password.
var ChangePasswordSchema = users.ObjectSchema{
	Required: []string{"currentPassword", "newPassword"},
	Properties: []users.Property{
		{Name: "currentPassword", Rule: loginPasswordRule},
		{Name: "newPassword", Rule: users.StrongPasswordRule},
	},
}

// BiometricLoginSchema is the body of POST /api/auth/mobile/biometric-login.
var BiometricLoginSchema = users.ObjectSchema{
	Required: []string{"email", "credentialId", "credentialSecret"},
	Properties: []users.Property{
		{Name: "email", Rule: users.EmailRule},
		{Name: "credentialId", Rule: users.UUIDRule},
		{Name: "credentialSecret", Rule: credentialSecret},
	},
}

// MobileRefreshSchema is the body of POST /api/auth/mobile/refresh.
var MobileRefreshSchema = users.ObjectSchema{
	Required:   []string{"refreshToken"},
	Properties: []users.Property{{Name: "refreshToken", Rule: users.Rule{Type: "string", MinLength: 1}}},
}

// ChangePasswordInput is the validated body of POST /api/auth/password.
type ChangePasswordInput struct{ CurrentPassword, NewPassword string }

// PasswordResetConfirmInput is the validated body of POST /api/auth/password-reset/confirm.
type PasswordResetConfirmInput struct{ Token, NewPassword string }

func text(values map[string]any, name string) string {
	value, _ := values[name].(string)
	return value
}

func ParseRegisterBody(body any) (RegisterInput, error) {
	values, err := RegisterSchema.Validate(body)
	if err != nil {
		return RegisterInput{}, err
	}
	return RegisterInput{Name: text(values, "name"), Email: text(values, "email"), Password: text(values, "password")}, nil
}

func ParseLoginBody(body any) (LoginInput, error) {
	values, err := LoginSchema.Validate(body)
	if err != nil {
		return LoginInput{}, err
	}
	return LoginInput{Email: text(values, "email"), Password: text(values, "password")}, nil
}

// ParsePasswordResetRequestBody returns the email.
func ParsePasswordResetRequestBody(body any) (string, error) {
	values, err := PasswordResetRequestSchema.Validate(body)
	if err != nil {
		return "", err
	}
	return text(values, "email"), nil
}

func ParsePasswordResetConfirmBody(body any) (PasswordResetConfirmInput, error) {
	values, err := PasswordResetConfirmSchema.Validate(body)
	if err != nil {
		return PasswordResetConfirmInput{}, err
	}
	return PasswordResetConfirmInput{Token: text(values, "token"), NewPassword: text(values, "newPassword")}, nil
}

func ParseChangePasswordBody(body any) (ChangePasswordInput, error) {
	values, err := ChangePasswordSchema.Validate(body)
	if err != nil {
		return ChangePasswordInput{}, err
	}
	return ChangePasswordInput{CurrentPassword: text(values, "currentPassword"), NewPassword: text(values, "newPassword")}, nil
}

func ParseBiometricLoginBody(body any) (BiometricLoginInput, error) {
	values, err := BiometricLoginSchema.Validate(body)
	if err != nil {
		return BiometricLoginInput{}, err
	}
	return BiometricLoginInput{
		Email: text(values, "email"), CredentialID: text(values, "credentialId"), CredentialSecret: text(values, "credentialSecret"),
	}, nil
}

// ParseMobileRefreshBody returns the refresh token of POST /api/auth/mobile/refresh.
func ParseMobileRefreshBody(body any) (string, error) {
	values, err := MobileRefreshSchema.Validate(body)
	if err != nil {
		return "", err
	}
	return text(values, "refreshToken"), nil
}

// MobileLogoutRefreshToken is request.body?.refreshToken || null for POST /api/auth/mobile/logout,
// a route without schema: anything but a non-empty string is treated as absent ("").
func MobileLogoutRefreshToken(body any) string {
	object, _ := body.(map[string]any)
	token, _ := object["refreshToken"].(string)
	return token
}

// ValidateCredentialIDParam validates :credentialId of DELETE /api/auth/mobile/biometric-credentials/:credentialId.
func ValidateCredentialIDParam(credentialID string) error {
	return users.ValidateString(credentialID, users.UUIDRule)
}
