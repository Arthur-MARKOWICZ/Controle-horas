package validation_test

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/validation"
)

func decode(t *testing.T, raw string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return value
}

// Expected values were captured from @fastify/ajv-compiler 4 (the compiler Fastify 5 uses) with the
// holidayRuleSchema / manualHolidaySchema / administrativeWorkLogSchema shapes of app.ts.
func TestObjectSchema_NullableArrayAndItemLimits(t *testing.T) {
	schema := validation.ObjectSchema{Properties: []validation.Property{
		{Name: "arr", Rule: validation.Rule{
			Type: validation.TypeArray, Nullable: true, MinItems: 1, MaxItems: 2,
			Items: &validation.Rule{Type: validation.TypeString, Format: "uuid"},
		}},
		{Name: "str", Rule: validation.Rule{Type: validation.TypeString, Format: "date", Nullable: true}},
	}}
	const anyOf = "; must be null; must match a schema in anyOf"
	cases := []struct {
		name    string
		body    string
		want    map[string]any
		message string
	}{
		{"null array", `{"arr":null}`, map[string]any{"arr": nil}, ""},
		{"empty string array", `{"arr":""}`, map[string]any{"arr": nil}, ""},
		{"array of empty string", `{"arr":[""]}`, map[string]any{"arr": nil}, ""},
		{"zero array", `{"arr":0}`, nil, `must match format "uuid"` + anyOf},
		{"false array", `{"arr":false}`, nil, `must match format "uuid"` + anyOf},
		{"scalar array", `{"arr":"abc"}`, nil, `must match format "uuid"` + anyOf},
		{"empty array", `{"arr":[]}`, nil, "must NOT have fewer than 1 items" + anyOf},
		{"too many items", `{"arr":["a","b","c"]}`, nil, "must NOT have more than 2 items" + anyOf},
		{"valid array", `{"arr":["00000000-0000-4000-8000-000000000000"]}`,
			map[string]any{"arr": []any{"00000000-0000-4000-8000-000000000000"}}, ""},
		{"null date", `{"str":null}`, map[string]any{"str": nil}, ""},
		{"empty date", `{"str":""}`, map[string]any{"str": nil}, ""},
		{"zero date", `{"str":0}`, nil, `must match format "date"` + anyOf},
		{"wrapped date", `{"str":["2026-01-01"]}`, map[string]any{"str": "2026-01-01"}, ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := schema.Validate(decode(t, testCase.body))
			if testCase.message != "" {
				appError, ok := apperr.As(err)
				if !ok || appError.Message != testCase.message || appError.StatusCode != 400 {
					t.Fatalf("got %v, want 400 %q", err, testCase.message)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("got %#v, %v; want %#v", got, err, testCase.want)
			}
		})
	}
}

func TestIsDateTime_MatchesAjvFormats(t *testing.T) {
	cases := map[string]bool{
		"2026-11-30T08:00:00Z":                true,
		"2026-11-30T08:00:00":                 false,
		"2026-11-30 08:00:00Z":                true,
		"2026-11-30t08:00:00z":                true,
		"2026-11-30T23:59:60Z":                true,
		"2026-11-30T12:59:60Z":                false,
		"2026-11-30T23:59:60+01:00":           false,
		"2026-11-30T12:00:00+03":              true,
		"2026-11-30T12:00:00+0300":            true,
		"2026-11-30T12:00:00.123456789+03:00": true,
		"2026-11-30T24:00:00Z":                false,
		"2026-11-30T12:00Z":                   false,
		"2026-11-30T12:00:00+24:00":           false,
		"2026-11-30T12:00:00+23:59":           true,
		"2026-02-30T08:00:00Z":                false,
		"x":                                   false,
	}
	for value, want := range cases {
		if got := validation.IsDateTime(value); got != want {
			t.Errorf("IsDateTime(%q) = %v, want %v", value, got, want)
		}
	}
}

// Expected instants come from Node 24 (new Date(value).toISOString()).
func TestParseJSDate_MatchesV8(t *testing.T) {
	cases := map[string]string{
		"2026-11-30T08:00:00Z":                "2026-11-30T08:00:00.000Z",
		"2026-11-30t08:00:00Z":                "2026-11-30T08:00:00.000Z",
		"2026-11-30 08:00:00z":                "2026-11-30T08:00:00.000Z",
		"2026-11-30T23:59:60Z":                "",
		"2026-11-30T12:00:00+03":              "",
		"2026-11-30T12:00:00+0300":            "2026-11-30T09:00:00.000Z",
		"2026-11-30T12:00:00.123456789+03:00": "2026-11-30T09:00:00.123Z",
		"2026-11-30 12:00:00.5+03:00":         "2026-11-30T09:00:00.500Z",
		"2026-11-30T12:00:00.5-0330":          "2026-11-30T15:30:00.500Z",
		"2026-11-30T12:00:00+23:59":           "2026-11-29T12:01:00.000Z",
		"2026-11-30T12:00:00.9999Z":           "2026-11-30T12:00:00.999Z",
		"0000-01-01T00:00:00Z":                "0000-01-01T00:00:00.000Z",
		"not a date":                          "",
	}
	for value, want := range cases {
		instant, ok := validation.ParseJSDate(value)
		got := ""
		if ok {
			got = instant.UTC().Format("2006-01-02T15:04:05.000Z")
		}
		if got != want {
			t.Errorf("ParseJSDate(%q) = %q, want %q", value, got, want)
		}
		if !ok && !instant.Equal(time.Time{}) {
			t.Errorf("ParseJSDate(%q) must return the zero time on failure", value)
		}
	}
}

func TestValidateString(t *testing.T) {
	if err := validation.ValidateString("2026-01-01", validation.Rule{Type: validation.TypeString, Format: "date"}); err != nil {
		t.Fatal(err)
	}
	err := validation.ValidateString("nope", validation.Rule{Type: validation.TypeString, Format: "uuid"})
	if appError, ok := apperr.As(err); !ok || appError.Message != `must match format "uuid"` {
		t.Fatalf("got %v", err)
	}
	if validation.TrimSpace("\uFEFF a \u00a0") != "a" {
		t.Fatal("TrimSpace must strip JS whitespace")
	}
}
