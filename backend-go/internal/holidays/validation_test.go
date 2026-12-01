package holidays_test

import (
	"encoding/json"
	"testing"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidays"
)

func decode(t *testing.T, raw string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return value
}

func TestParseManualHolidayBody_MatchesAjv(t *testing.T) {
	input, err := holidays.ParseManualHolidayBody(decode(t, `{"date":"2026-09-07","name":"Padroeira","scope":"MUNICIPAL","subdivisionCode":null}`))
	if err != nil || input.Date != "2026-09-07" || input.Scope != domain.ScopeMunicipal {
		t.Fatalf("got %+v %v", input, err)
	}
	if input.SubdivisionCode != nil && *input.SubdivisionCode != "" {
		t.Fatalf("null subdivisionCode coerced to %q", *input.SubdivisionCode)
	}
	_, err = holidays.ParseManualHolidayBody(decode(t, `{"date":"07/09/2026","name":"x","scope":"MUNICIPAL"}`))
	if appError, ok := apperr.As(err); !ok || appError.Message != `must match format "date"` {
		t.Fatalf("got %v", err)
	}
}

func TestParseRuleBody_NullableArray(t *testing.T) {
	input, err := holidays.ParseRuleBody(decode(t, `{"userIds":null,"dayOff":true}`))
	if err != nil || input.UserIDs != nil || input.DayOff == nil || !*input.DayOff {
		t.Fatalf("got %+v %v", input, err)
	}
	_, err = holidays.ParseRuleBody(decode(t, `{"userIds":[],"dayOff":true}`))
	if appError, ok := apperr.As(err); !ok || appError.Message != "must NOT have fewer than 1 items; must be null; must match a schema in anyOf" {
		t.Fatalf("got %v", err)
	}
}

func TestParseSyncBody_YearBounds(t *testing.T) {
	year, err := holidays.ParseSyncBody(decode(t, `{"year":2026}`))
	if err != nil || year != 2026 {
		t.Fatalf("got %d %v", year, err)
	}
	_, err = holidays.ParseSyncBody(decode(t, `{"year":1800}`))
	if appError, ok := apperr.As(err); !ok || appError.Message != "must be >= 1900" {
		t.Fatalf("got %v", err)
	}
}

func TestParseQuery_RequiredDates(t *testing.T) {
	query, err := holidays.ParseQuery(map[string]any{"startDate": "2026-01-01", "endDate": "2026-01-31"})
	if err != nil || query.StartDate != "2026-01-01" || query.UserID != "" {
		t.Fatalf("got %+v %v", query, err)
	}
	_, err = holidays.ParseQuery(map[string]any{"endDate": "2026-01-31"})
	if appError, ok := apperr.As(err); !ok || appError.Message != "must have required property 'startDate'" {
		t.Fatalf("got %v", err)
	}
}

func TestValidateUUIDParam(t *testing.T) {
	if err := holidays.ValidateUUIDParam("not-a-uuid"); err == nil {
		t.Fatal("expected error")
	}
}
