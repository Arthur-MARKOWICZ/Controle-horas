package apperr

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestConstructorsCarryStatusCodeAndMessage(t *testing.T) {
	cases := []struct {
		name    string
		err     *Error
		status  int
		code    string
		message string
	}{
		{"validation", Validation("name is required"), 400, "VALIDATION_ERROR", "name is required"},
		{"invalid credentials", InvalidCredentials(), 401, "INVALID_CREDENTIALS", "Invalid email or password"},
		{"unauthorized default", Unauthorized(), 401, "UNAUTHORIZED", "Authentication is required"},
		{"unauthorized custom", UnauthorizedWithMessage("Token expired"), 401, "UNAUTHORIZED", "Token expired"},
		{"forbidden default", Forbidden(), 403, "FORBIDDEN", "You do not have permission to perform this operation"},
		{"forbidden custom", ForbiddenWithMessage("Only admins"), 403, "FORBIDDEN", "Only admins"},
		{"account deactivated", AccountDeactivated(), 403, "ACCOUNT_DEACTIVATED", "Account is deactivated"},
		{"not found", NotFound("User not found"), 404, "NOT_FOUND", "User not found"},
		{"conflict", Conflict("Email is already registered"), 409, "CONFLICT", "Email is already registered"},
		{"refresh reuse", RefreshTokenReuse(), 401, "REFRESH_TOKEN_REUSE", "Refresh token reuse detected"},
		{"external", ExternalService("Holiday provider unavailable"), 502, "EXTERNAL_SERVICE_ERROR", "Holiday provider unavailable"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if testCase.err.StatusCode != testCase.status || testCase.err.Code != testCase.code || testCase.err.Error() != testCase.message {
				t.Fatalf("got %+v", testCase.err)
			}
		})
	}
}

func TestAsFindsWrappedErrors(t *testing.T) {
	wrapped := fmt.Errorf("saving user: %w", NotFound("User not found"))
	appError, ok := As(wrapped)
	if !ok || appError.StatusCode != http.StatusNotFound {
		t.Fatalf("As(wrapped) = %v, %v", appError, ok)
	}
	if _, ok := As(errors.New("plain")); ok {
		t.Fatal("plain error must not be an app error")
	}
}

func TestIsCodeComparesTheErrorCode(t *testing.T) {
	if !IsCode(fmt.Errorf("x: %w", Conflict("c")), "CONFLICT") || IsCode(Conflict("c"), "NOT_FOUND") {
		t.Fatal("IsCode mismatch")
	}
}

func TestHTTPStatusAndMessage(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		status  int
		message string
	}{
		{"app error", Validation("limit must be between 1 and 90"), 400, "limit must be between 1 and 90"},
		{"wrapped app error", fmt.Errorf("ctx: %w", Forbidden()), 403, "You do not have permission to perform this operation"},
		{"unique violation", &pgconn.PgError{Code: "23505"}, 409, "The operation conflicts with existing data."},
		{"wrapped unique violation", fmt.Errorf("insert: %w", &pgconn.PgError{Code: "23505"}), 409, "The operation conflicts with existing data."},
		{"other database error", &pgconn.PgError{Code: "23503"}, 500, "An unexpected error occurred"},
		{"unknown error", errors.New("boom"), 500, "An unexpected error occurred"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			status, message := HTTPStatusAndMessage(testCase.err)
			if status != testCase.status || message != testCase.message {
				t.Fatalf("got %d %q", status, message)
			}
		})
	}
}

func TestIsUniqueViolation(t *testing.T) {
	if !IsUniqueViolation(fmt.Errorf("w: %w", &pgconn.PgError{Code: "23505"})) {
		t.Fatal("expected unique violation")
	}
	if IsUniqueViolation(errors.New("23505")) {
		t.Fatal("plain error is not a unique violation")
	}
}
