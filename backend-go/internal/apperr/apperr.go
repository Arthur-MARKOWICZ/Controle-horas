// Package apperr ports backend/src/shared/errors.ts and the status/message part of the
// global Fastify error handler in backend/src/app.ts.
package apperr

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
)

// Error codes, identical to the TypeScript classes.
const (
	CodeValidation          = "VALIDATION_ERROR"
	CodeInvalidCredentials  = "INVALID_CREDENTIALS"
	CodeUnauthorized        = "UNAUTHORIZED"
	CodeForbidden           = "FORBIDDEN"
	CodeAccountDeactivated  = "ACCOUNT_DEACTIVATED"
	CodeNotFound            = "NOT_FOUND"
	CodeConflict            = "CONFLICT"
	CodeRefreshTokenReuse   = "REFRESH_TOKEN_REUSE"
	CodeExternalServiceFail = "EXTERNAL_SERVICE_ERROR"
)

// Messages used by the global error handler for errors that are not *Error.
const (
	MessageUnexpected     = "An unexpected error occurred"
	MessageUniqueConflict = "The operation conflicts with existing data."
	MessageFileTooLarge   = "File exceeds maximum size of 2 MB"
)

// PostgreSQL SQLSTATE for unique_violation.
const uniqueViolation = "23505"

// Error is the Go equivalent of AppError: a message safe to show to the client plus its HTTP status.
type Error struct {
	Message    string
	StatusCode int
	Code       string
}

func (e *Error) Error() string { return e.Message }

func newError(message string, status int, code string) *Error {
	return &Error{Message: message, StatusCode: status, Code: code}
}

func Validation(message string) *Error {
	return newError(message, http.StatusBadRequest, CodeValidation)
}

func InvalidCredentials() *Error {
	return newError("Invalid email or password", http.StatusUnauthorized, CodeInvalidCredentials)
}

func Unauthorized() *Error { return UnauthorizedWithMessage("Authentication is required") }

func UnauthorizedWithMessage(message string) *Error {
	return newError(message, http.StatusUnauthorized, CodeUnauthorized)
}

func Forbidden() *Error {
	return ForbiddenWithMessage("You do not have permission to perform this operation")
}

func ForbiddenWithMessage(message string) *Error {
	return newError(message, http.StatusForbidden, CodeForbidden)
}

func AccountDeactivated() *Error {
	return newError("Account is deactivated", http.StatusForbidden, CodeAccountDeactivated)
}

func NotFound(message string) *Error { return newError(message, http.StatusNotFound, CodeNotFound) }

func Conflict(message string) *Error { return newError(message, http.StatusConflict, CodeConflict) }

func RefreshTokenReuse() *Error {
	return newError("Refresh token reuse detected", http.StatusUnauthorized, CodeRefreshTokenReuse)
}

func ExternalService(message string) *Error {
	return newError(message, http.StatusBadGateway, CodeExternalServiceFail)
}

// As unwraps err looking for an *Error.
func As(err error) (*Error, bool) {
	var appError *Error
	if errors.As(err, &appError) {
		return appError, true
	}
	return nil, false
}

// IsCode reports whether err wraps an *Error with the given code.
func IsCode(err error, code string) bool {
	appError, ok := As(err)
	return ok && appError.Code == code
}

// IsUniqueViolation reports whether err wraps a PostgreSQL unique_violation (23505).
func IsUniqueViolation(err error) bool {
	var pgError *pgconn.PgError
	return errors.As(err, &pgError) && pgError.Code == uniqueViolation
}

// HTTPStatusAndMessage maps any error returned by a service to the status and message of the
// response envelope, like the global error handler in app.ts. Request validation (400) and
// oversized uploads (413) are decided by the HTTP layer before reaching here.
func HTTPStatusAndMessage(err error) (int, string) {
	if appError, ok := As(err); ok {
		return appError.StatusCode, appError.Message
	}
	if IsUniqueViolation(err) {
		return http.StatusConflict, MessageUniqueConflict
	}
	return http.StatusInternalServerError, MessageUnexpected
}
