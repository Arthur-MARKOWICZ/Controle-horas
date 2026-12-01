package history

import (
	"strconv"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/validation"
)

// MessagePaginationIntegers is integerQuery of app.ts.
const MessagePaginationIntegers = "Pagination values must be integers"

// Number.isSafeInteger bound (2^53 - 1).
const maxSafeInteger = 9007199254740991

// IntegerQuery ports integerQuery(value, fallback): missing → fallback; otherwise a whole decimal
// number inside Number.isSafeInteger. Fastify query values are strings; the HTTP layer passes them here.
func IntegerQuery(value *string, fallback int) (int, error) {
	if value == nil {
		return fallback, nil
	}
	raw := *value
	if raw == "" || !isDecimalInteger(raw) {
		return 0, apperr.Validation(MessagePaginationIntegers)
	}
	parsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || parsed > maxSafeInteger || parsed < -maxSafeInteger {
		return 0, apperr.Validation(MessagePaginationIntegers)
	}
	return int(parsed), nil
}

func isDecimalInteger(value string) bool {
	if value[0] == '-' {
		value = value[1:]
		if value == "" {
			return false
		}
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
}

// DateQueryRule is the "date" format used by holiday querystrings; history itself does not run Ajv
// on startDate/endDate (the service validates YYYY-MM-DD).
var DateQueryRule = validation.Rule{Type: validation.TypeString, Format: "date"}
