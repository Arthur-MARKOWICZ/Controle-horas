package users_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/users"
)

func decode(t *testing.T, raw string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return value
}

// Expected results were captured from Fastify 5 + @fastify/ajv-compiler (coerceTypes: 'array',
// removeAdditional: true, allErrors: false) with the schemas of app.ts and the message joining of
// the global error handler.
func TestScheduleSchema_MatchesFastifyAjv(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		want    map[string]any
		message string
	}{
		{"null schedule fields stay null", `{"standardEntryTime":null,"workStartDate":null}`, map[string]any{"standardEntryTime": nil, "workStartDate": nil}, ""},
		{"empty time coerces to null", `{"standardEntryTime":""}`, map[string]any{"standardEntryTime": nil}, ""},
		{"single element array is unwrapped", `{"standardEntryTime":["08:00"]}`, map[string]any{"standardEntryTime": "08:00"}, ""},
		{"time pattern does not check ranges", `{"standardEntryTime":"25:99"}`, map[string]any{"standardEntryTime": "25:99"}, ""},
		{"invalid time pattern", `{"standardEntryTime":"8:00"}`, nil,
			`must match pattern "^\d{2}:\d{2}(?::\d{2})?$"; must be null; must match a schema in anyOf`},
		{"number time is stringified", `{"standardEntryTime":800}`, nil,
			`must match pattern "^\d{2}:\d{2}(?::\d{2})?$"; must be null; must match a schema in anyOf`},
		{"null booleans and integers coerce", `{"lunchEnabled":null,"lunchDurationMinutes":null}`, map[string]any{"lunchEnabled": false, "lunchDurationMinutes": float64(0)}, ""},
		{"string booleans and integers coerce", `{"lunchEnabled":"true","lunchDurationMinutes":" 30 "}`, map[string]any{"lunchEnabled": true, "lunchDurationMinutes": float64(30)}, ""},
		{"exponent string integer", `{"lunchDurationMinutes":"1e1"}`, map[string]any{"lunchDurationMinutes": float64(10)}, ""},
		{"hex string integer", `{"lunchDurationMinutes":"0x1e"}`, map[string]any{"lunchDurationMinutes": float64(30)}, ""},
		{"blank string integer is zero", `{"lunchDurationMinutes":" "}`, map[string]any{"lunchDurationMinutes": float64(0)}, ""},
		{"empty string integer", `{"lunchDurationMinutes":""}`, nil, "must be integer"},
		{"boolean integer", `{"lunchDurationMinutes":true}`, map[string]any{"lunchDurationMinutes": float64(1)}, ""},
		{"non numeric integer", `{"lunchDurationMinutes":"abc"}`, nil, "must be integer"},
		{"fractional integer", `{"extra":1,"lunchDurationMinutes":30.5}`, nil, "must be integer"},
		{"maximum", `{"lunchDurationMinutes":241}`, nil, "must be <= 240"},
		{"minimum", `{"lunchDurationMinutes":-1}`, nil, "must be >= 0"},
		{"numeric booleans", `{"lunchEnabled":1}`, map[string]any{"lunchEnabled": true}, ""},
		{"zero boolean", `{"lunchEnabled":0}`, map[string]any{"lunchEnabled": false}, ""},
		{"string one is not boolean", `{"lunchEnabled":"1"}`, nil, "must be boolean"},
		{"yes is not boolean", `{"lunchEnabled":"yes"}`, nil, "must be boolean"},
		{"scalar becomes array", `{"workDays":"MONDAY"}`, map[string]any{"workDays": []any{"MONDAY"}}, ""},
		{"null array becomes [null]", `{"workDays":null}`, nil, "must be equal to one of the allowed values"},
		{"duplicate days", `{"workDays":["MONDAY","MONDAY"]}`, nil, "must NOT have duplicate items (items ## 1 and 0 are identical)"},
		{"duplicate days reports later index first", `{"workDays":["MONDAY","TUESDAY","MONDAY"]}`, nil, "must NOT have duplicate items (items ## 2 and 0 are identical)"},
		{"items before uniqueness", `{"workDays":["X","X"]}`, nil, "must be equal to one of the allowed values"},
		{"empty days", `{"workDays":[]}`, map[string]any{"workDays": []any{}}, ""},
		{"object is not array", `{"workDays":{}}`, nil, "must be array"},
		{"impossible date", `{"workStartDate":"2026-02-30"}`, nil, `must match format "date"; must be null; must match a schema in anyOf`},
		{"leap day", `{"workStartDate":"2028-02-29"}`, map[string]any{"workStartDate": "2028-02-29"}, ""},
		{"false date", `{"workStartDate":false}`, nil, `must match format "date"; must be null; must match a schema in anyOf`},
		{"zero date", `{"workStartDate":0}`, nil, `must match format "date"; must be null; must match a schema in anyOf`},
		{"array body", `[]`, nil, "must be object"},
		{"null body", `null`, nil, "must be object"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := users.ScheduleSchema.Validate(decode(t, testCase.body))
			assertValidation(t, got, err, testCase.want, testCase.message)
		})
	}
}

func TestManagedUserSchema_MatchesFastifyAjv(t *testing.T) {
	longEmail := strings.Repeat("a", 300)
	cases := []struct {
		name    string
		body    string
		want    map[string]any
		message string
	}{
		{"weak password", `{"name":"A","email":"a@b.co","password":"password","role":"USER"}`, nil, `must match pattern "^(?=.*[A-Za-z])(?=.*\d).+$"`},
		{"password with newline", `{"name":"A","email":"a@b.co","password":"abc12345\n","role":"USER"}`, nil, `must match pattern "^(?=.*[A-Za-z])(?=.*\d).+$"`},
		{"lowercase role", `{"name":"A","email":"a@b.co","password":"Password1","role":"user"}`, nil, "must be equal to one of the allowed values"},
		{"numeric role", `{"name":"A","email":"a@b.co","password":"Pässwörd1ñ","role":1}`, nil, "must be equal to one of the allowed values"},
		{"null role", `{"name":"A","email":"a@b.co","password":"Password1","role":null}`, nil, "must be equal to one of the allowed values"},
		{"array role", `{"name":"A","email":"a@b.co","password":"Password1","role":["USER"]}`, map[string]any{"name": "A", "email": "a@b.co", "password": "Password1", "role": "USER"}, ""},
		{"invalid manager id", `{"name":"A","email":"a@b.co","password":"Password1","role":"USER","managerId":"x"}`, nil, `must match format "uuid"; must be null; must match a schema in anyOf`},
		{"max length before format", `{"name":"A","email":"` + longEmail + `","password":"","role":"X"}`, nil, "must NOT have more than 255 characters"},
		{"min length before pattern", `{"name":"A","email":"a@b.co","password":"","role":"USER"}`, nil, "must NOT have fewer than 8 characters"},
		{"null name", `{"name":null,"email":"a@b.co","password":12345678,"role":"USER"}`, nil, "must NOT have fewer than 1 characters"},
		{"empty name", `{"name":"","email":"a@b.co","password":"Password1","role":"USER"}`, nil, "must NOT have fewer than 1 characters"},
		{"object name", `{"name":{},"email":"a@b.co","password":"Password1","role":"USER"}`, nil, "must be string"},
		{"missing name first", `{"email":"a@b.co"}`, nil, "must have required property 'name'"},
		{"emoji is one character", `{"name":"😀","email":"a@b.co","password":"Password1","role":"USER"}`, map[string]any{"name": "😀", "email": "a@b.co", "password": "Password1", "role": "USER"}, ""},
		{"uppercase uuid and seconds", `{"name":"A","email":"A@B.CO","password":"Password1","role":"USER","standardEntryTime":"08:00:00","managerId":"00000000-0000-4000-8000-00000000000A","x":1}`,
			map[string]any{"name": "A", "email": "A@B.CO", "password": "Password1", "role": "USER", "standardEntryTime": "08:00:00", "managerId": "00000000-0000-4000-8000-00000000000A"}, ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := users.ManagedUserSchema(true).Validate(decode(t, testCase.body))
			assertValidation(t, got, err, testCase.want, testCase.message)
		})
	}

	t.Run("update requires only name", func(t *testing.T) {
		got, err := users.ManagedUserSchema(false).Validate(decode(t, `{"name":"B"}`))
		assertValidation(t, got, err, map[string]any{"name": "B"}, "")
	})
}

func TestAssignManagerSchema_MatchesFastifyAjv(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		want    *string
		message string
	}{
		{"null", `{"managerId":null}`, nil, ""},
		{"empty string is null", `{"managerId":""}`, nil, ""},
		{"missing", `{}`, nil, "must have required property 'managerId'"},
		{"urn uuid accepted by the format", `{"managerId":"urn:uuid:00000000-0000-4000-8000-000000000001"}`, ptr("urn:uuid:00000000-0000-4000-8000-000000000001"), ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := users.ParseAssignManagerBody(decode(t, testCase.body))
			if testCase.message != "" {
				assertValidationError(t, err, testCase.message)
				return
			}
			if err != nil || !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("got %v, %v; want %v", got, err, testCase.want)
			}
		})
	}
}

func TestValidateUserIDParam(t *testing.T) {
	if err := users.ValidateUserIDParam("00000000-0000-4000-8000-000000000001"); err != nil {
		t.Fatal(err)
	}
	assertValidationError(t, users.ValidateUserIDParam("' OR 1=1--"), `must match format "uuid"`)
}

func TestParseScheduleBody_DistinguishesAbsentFromNull(t *testing.T) {
	input, err := users.ParseScheduleBody(decode(t, `{"standardEntryTime":null,"workDays":["MONDAY"],"lunchDurationMinutes":"30"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !input.StandardEntryTime.Set || input.StandardEntryTime.Value != nil {
		t.Fatalf("entry = %+v", input.StandardEntryTime)
	}
	if input.StandardExitTime.Set || input.WorkStartDate.Set || input.LunchEnabled.Set {
		t.Fatalf("absent fields marked as set: %+v", input)
	}
	if !input.LunchDurationMinutes.Set || input.LunchDurationMinutes.Value != 30 {
		t.Fatalf("lunch = %+v", input.LunchDurationMinutes)
	}
	if len(input.WorkDays.Value) != 1 || input.WorkDays.Value[0] != "MONDAY" {
		t.Fatalf("work days = %+v", input.WorkDays)
	}
}

func TestParseManagedUserBody(t *testing.T) {
	input, err := users.ParseManagedUserBody(decode(t, `{"name":" Ana ","email":"A@B.CO","password":"Password1","role":"USER","managerId":null}`), true)
	if err != nil {
		t.Fatal(err)
	}
	if input.Name != " Ana " || !input.Email.Set || input.Email.Value != "A@B.CO" || input.Password != "Password1" ||
		input.Role != "USER" || !input.ManagerID.Set || input.ManagerID.Value != nil {
		t.Fatalf("input = %+v", input)
	}
	update, err := users.ParseManagedUserBody(decode(t, `{"name":"Ana"}`), false)
	if err != nil || update.Email.Set || update.ManagerID.Set || update.Role != "" {
		t.Fatalf("update = %+v, %v", update, err)
	}
}

func assertValidation(t *testing.T, got map[string]any, err error, want map[string]any, message string) {
	t.Helper()
	if message != "" {
		assertValidationError(t, err, message)
		return
	}
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func assertValidationError(t *testing.T, err error, message string) {
	t.Helper()
	appError, ok := apperr.As(err)
	if !ok || appError.Code != apperr.CodeValidation || appError.Message != message {
		t.Fatalf("got %v, want validation error %q", err, message)
	}
}

func ptr[T any](value T) *T { return &value }
