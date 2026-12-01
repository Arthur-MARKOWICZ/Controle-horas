package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/domain"
)

const jsonContentType = "application/json; charset=utf-8"

// Fastify empty-JSON-body message (FST_ERR_CTP_EMPTY_JSON_BODY).
const messageEmptyJSONBody = "Body cannot be empty when content-type is set to 'application/json'"

// Fastify unsupported media type (FST_ERR_CTP_INVALID_MEDIA_TYPE) when Content-Type is missing.
const messageUnsupportedMediaType = "Unsupported Media Type: undefined"

type statusError struct {
	status  int
	message string
}

func (e statusError) Error() string { return e.message }

func errTooLarge() error {
	return statusError{status: http.StatusRequestEntityTooLarge, message: apperr.MessageFileTooLarge}
}

func errRateLimited(retryAfter string) error {
	return statusError{status: http.StatusTooManyRequests, message: "Rate limit exceeded, retry in " + retryAfter}
}

func errRouteNotFound(method, url string) error {
	return statusError{status: http.StatusNotFound, message: "Route " + method + ":" + url + " not found"}
}

func errUnsupportedMedia(contentType string) error {
	if contentType == "" {
		return statusError{status: http.StatusUnsupportedMediaType, message: messageUnsupportedMediaType}
	}
	return statusError{status: http.StatusUnsupportedMediaType, message: "Unsupported Media Type: " + contentType}
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	payload, err := domain.MarshalJSON(value)
	if err != nil {
		writer.Header().Set("Content-Type", jsonContentType)
		writer.WriteHeader(http.StatusInternalServerError)
		fallback, _ := domain.MarshalJSON(domain.Fail(apperr.MessageUnexpected))
		_, _ = writer.Write(fallback)
		return
	}
	writer.Header().Set("Content-Type", jsonContentType)
	writer.WriteHeader(status)
	_, _ = writer.Write(payload)
}

func writeOK(writer http.ResponseWriter, status int, message string, data any) {
	writeJSON(writer, status, domain.OK(message, data))
}

func writeError(writer http.ResponseWriter, request *http.Request, logger *slog.Logger, err error) {
	status, message := mapError(err)
	if status >= 500 && logger != nil {
		logger.ErrorContext(request.Context(), "Unhandled request error", "err", err, "method", request.Method, "url", request.URL.RequestURI())
	}
	writeJSON(writer, status, domain.Fail(message))
}

func mapError(err error) (int, string) {
	var status statusError
	if errors.As(err, &status) {
		return status.status, status.message
	}
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) {
		return http.StatusBadRequest, err.Error()
	}
	var unmarshalType *json.UnmarshalTypeError
	if errors.As(err, &unmarshalType) {
		return http.StatusBadRequest, err.Error()
	}
	var maxBytes *http.MaxBytesError
	if errors.As(err, &maxBytes) {
		return http.StatusRequestEntityTooLarge, apperr.MessageFileTooLarge
	}
	return apperr.HTTPStatusAndMessage(err)
}
