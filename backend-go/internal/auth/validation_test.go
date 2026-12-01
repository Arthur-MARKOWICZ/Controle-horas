package auth_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"controle-horas/backend-go/internal/auth"
)

func body(t *testing.T, raw string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestRequestValidation_MatchesFastifyAjv(t *testing.T) {
	strongPattern := `must match pattern "^(?=.*[A-Za-z])(?=.*\d).+$"`
	cases := []struct {
		name    string
		parse   func(any) error
		body    string
		message string
	}{
		{"login requires email", func(v any) error { _, err := auth.ParseLoginBody(v); return err }, `{}`, "must have required property 'email'"},
		{"login requires password", func(v any) error { _, err := auth.ParseLoginBody(v); return err }, `{"email":"a@b.co"}`, "must have required property 'password'"},
		{"login email format", func(v any) error { _, err := auth.ParseLoginBody(v); return err }, `{"email":"a@b","password":"x"}`, `must match format "email"`},
		{"login email with spaces", func(v any) error { _, err := auth.ParseLoginBody(v); return err }, `{"email":" a@b.co","password":"x"}`, `must match format "email"`},
		{"login empty password", func(v any) error { _, err := auth.ParseLoginBody(v); return err }, `{"email":"a@b.co","password":""}`, "must NOT have fewer than 1 characters"},
		{"login numeric email", func(v any) error { _, err := auth.ParseLoginBody(v); return err }, `{"email":123,"password":true}`, `must match format "email"`},
		{"login long password", func(v any) error { _, err := auth.ParseLoginBody(v); return err }, `{"email":"a@b.co","password":"` + strings.Repeat("x", 73) + `"}`, "must NOT have more than 72 characters"},
		{"register weak password", func(v any) error { _, err := auth.ParseRegisterBody(v); return err }, `{"name":"Weak","email":"weak@example.com","password":"password"}`, strongPattern},
		{"register name first", func(v any) error { _, err := auth.ParseRegisterBody(v); return err }, `{"email":"a@b.co","password":"Password1"}`, "must have required property 'name'"},
		{"register long name", func(v any) error { _, err := auth.ParseRegisterBody(v); return err }, `{"name":"` + strings.Repeat("n", 121) + `","email":"a@b.co","password":"Password1"}`, "must NOT have more than 120 characters"},
		{"reset short token", func(v any) error { _, err := auth.ParsePasswordResetConfirmBody(v); return err }, `{"token":"abc","newPassword":"Password1"}`, "must NOT have fewer than 32 characters"},
		{"reset weak password", func(v any) error { _, err := auth.ParsePasswordResetConfirmBody(v); return err }, `{"token":"` + strings.Repeat("a", 43) + `","newPassword":"12345678"}`, strongPattern},
		{"reset request email", func(v any) error { _, err := auth.ParsePasswordResetRequestBody(v); return err }, `{"email":"nope"}`, `must match format "email"`},
		{"change password requires current", func(v any) error { _, err := auth.ParseChangePasswordBody(v); return err }, `{"newPassword":"Password1"}`, "must have required property 'currentPassword'"},
		{"biometric secret length", func(v any) error { _, err := auth.ParseBiometricLoginBody(v); return err },
			`{"email":"a@b.co","credentialId":"00000000-0000-4000-8000-000000000009","credentialSecret":"short"}`, "must NOT have fewer than 43 characters"},
		{"biometric credential id", func(v any) error { _, err := auth.ParseBiometricLoginBody(v); return err },
			`{"email":"a@b.co","credentialId":"x","credentialSecret":"` + strings.Repeat("s", 43) + `"}`, `must match format "uuid"`},
		{"mobile refresh empty", func(v any) error { _, err := auth.ParseMobileRefreshBody(v); return err }, `{"refreshToken":""}`, "must NOT have fewer than 1 characters"},
		{"mobile refresh not object", func(v any) error { _, err := auth.ParseMobileRefreshBody(v); return err }, `"token"`, "must be object"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			assertAppError(t, testCase.parse(body(t, testCase.body)), http.StatusBadRequest, testCase.message)
		})
	}
}

func TestRequestValidation_ReturnsCoercedInputs(t *testing.T) {
	login, err := auth.ParseLoginBody(body(t, `{"email":"A@B.CO","password":12345,"extra":"ignored"}`))
	if err != nil || login.Email != "A@B.CO" || login.Password != "12345" {
		t.Fatalf("login %+v %v", login, err)
	}
	register, err := auth.ParseRegisterBody(body(t, `{"name":" Ana ","email":"a@b.co","password":"Password1"}`))
	if err != nil || register != (auth.RegisterInput{Name: " Ana ", Email: "a@b.co", Password: "Password1"}) {
		t.Fatalf("register %+v %v", register, err)
	}
	biometric, err := auth.ParseBiometricLoginBody(body(t, `{"email":"a@b.co","credentialId":"00000000-0000-4000-8000-000000000009","credentialSecret":"`+strings.Repeat("s", 43)+`"}`))
	if err != nil || biometric.CredentialID != "00000000-0000-4000-8000-000000000009" {
		t.Fatalf("biometric %+v %v", biometric, err)
	}
	change, err := auth.ParseChangePasswordBody(body(t, `{"currentPassword":"old","newPassword":"Password1"}`))
	if err != nil || change.CurrentPassword != "old" || change.NewPassword != "Password1" {
		t.Fatalf("change %+v %v", change, err)
	}
	confirm, err := auth.ParsePasswordResetConfirmBody(body(t, `{"token":"`+strings.Repeat("t", 43)+`","newPassword":"Password1"}`))
	if err != nil || len(confirm.Token) != 43 {
		t.Fatalf("confirm %+v %v", confirm, err)
	}
	email, err := auth.ParsePasswordResetRequestBody(body(t, `{"email":"a@b.co"}`))
	if err != nil || email != "a@b.co" {
		t.Fatalf("email %q %v", email, err)
	}
	refresh, err := auth.ParseMobileRefreshBody(body(t, `{"refreshToken":"abc"}`))
	if err != nil || refresh != "abc" {
		t.Fatalf("refresh %q %v", refresh, err)
	}
	if auth.MobileLogoutRefreshToken(body(t, `{"refreshToken":"abc"}`)) != "abc" || auth.MobileLogoutRefreshToken(nil) != "" ||
		auth.MobileLogoutRefreshToken(body(t, `{"refreshToken":5}`)) != "" {
		t.Fatal("mobile logout token")
	}
	if err := auth.ValidateCredentialIDParam("00000000-0000-4000-8000-000000000009"); err != nil {
		t.Fatal(err)
	}
	assertAppError(t, auth.ValidateCredentialIDParam("nope"), http.StatusBadRequest, `must match format "uuid"`)
}
