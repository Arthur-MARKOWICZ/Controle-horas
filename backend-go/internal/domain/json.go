package domain

import (
	"bytes"
	"encoding/json"
	"time"
)

// ISOLayout reproduces JavaScript's Date.prototype.toISOString(): UTC, millisecond precision
// (truncated, never rounded), literal "Z".
const ISOLayout = "2006-01-02T15:04:05.000Z"

// ISO formats an instant like JS toISOString().
func ISO(instant time.Time) string { return instant.UTC().Format(ISOLayout) }

// ISOPtr formats a nullable instant; nil stays nil and serializes as JSON null.
func ISOPtr(instant *time.Time) *string {
	if instant == nil {
		return nil
	}
	value := ISO(*instant)
	return &value
}

// TruncateMillis drops sub-millisecond precision. PostgreSQL TIMESTAMPTZ has microseconds,
// but node-postgres produced JS Dates with milliseconds: every instant scanned from the
// database must go through this so minute arithmetic matches the TS API.
func TruncateMillis(instant time.Time) time.Time { return instant.Truncate(time.Millisecond) }

// TruncateMillisPtr is TruncateMillis for nullable instants.
func TruncateMillisPtr(instant *time.Time) *time.Time {
	if instant == nil {
		return nil
	}
	value := TruncateMillis(*instant)
	return &value
}

// Envelope is the public response wrapper { success, message, data }.
type Envelope struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

// OK ports ok(message, data).
func OK(message string, data any) Envelope {
	return Envelope{Success: true, Message: message, Data: data}
}

// Fail builds the error envelope { success: false, message, data: null }.
func Fail(message string) Envelope { return Envelope{Success: false, Message: message, Data: nil} }

// MarshalJSON serializes like JSON.stringify: no HTML escaping of <, > and & and no trailing
// newline. Use it (never json.Marshal) for response bodies.
func MarshalJSON(value any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buffer.Bytes(), []byte("\n")), nil
}
