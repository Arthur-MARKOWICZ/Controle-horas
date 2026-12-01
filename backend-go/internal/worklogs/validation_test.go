package worklogs_test

import (
	"encoding/json"
	"testing"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/worklogs"
)

func TestParseAdministrativeBody_DateTimeFormat(t *testing.T) {
	var body any
	if err := json.Unmarshal([]byte(`{"entryAt":"2026-07-13T11:00:00.000Z","exitAt":"2026-07-13T20:00:00.000Z"}`), &body); err != nil {
		t.Fatal(err)
	}
	entry, exit, err := worklogs.ParseAdministrativeBody(body)
	if err != nil || entry.UTC().Format("2006-01-02T15:04:05.000Z") != "2026-07-13T11:00:00.000Z" {
		t.Fatalf("got %v %v %v", entry, exit, err)
	}
	if err := json.Unmarshal([]byte(`{"entryAt":"13/07/2026","exitAt":"2026-07-13T20:00:00.000Z"}`), &body); err != nil {
		t.Fatal(err)
	}
	_, _, err = worklogs.ParseAdministrativeBody(body)
	if appError, ok := apperr.As(err); !ok || appError.Message != `must match format "date-time"` {
		t.Fatalf("got %v", err)
	}
}

func TestValidateWorkLogIDParam(t *testing.T) {
	if err := worklogs.ValidateWorkLogIDParam("nope"); err == nil {
		t.Fatal("expected error")
	}
}
