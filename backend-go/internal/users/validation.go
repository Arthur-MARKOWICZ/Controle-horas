package users

import (
	"strings"

	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/validation"
)

// Schema engine types, re-exported from internal/validation (where the engine now lives) so the
// users and auth schemas keep reading naturally.
type (
	Rule         = validation.Rule
	Pattern      = validation.Pattern
	Property     = validation.Property
	ObjectSchema = validation.ObjectSchema
)

const (
	typeString  = validation.TypeString
	typeInteger = validation.TypeInteger
	typeBoolean = validation.TypeBoolean
	typeArray   = validation.TypeArray
)

// ValidateString validates a single string (a path parameter) against rule.
func ValidateString(value string, rule Rule) error { return validation.ValidateString(value, rule) }

// TrimSpace is String.prototype.trim (see validation.TrimSpace).
func TrimSpace(value string) string { return validation.TrimSpace(value) }

// Field distinguishes a property absent from the body (Set false, TS undefined) from one sent with
// a value. For nullable properties Value is a pointer and nil means JSON null.
type Field[T any] struct {
	Set   bool
	Value T
}

// Present builds a Field that was sent with value.
func Present[T any](value T) Field[T] { return Field[T]{Set: true, Value: value} }

// ScheduleInput mirrors ScheduleInput of user-service.ts.
type ScheduleInput struct {
	StandardEntryTime    Field[*string]
	StandardExitTime     Field[*string]
	LunchEnabled         Field[bool]
	LunchDurationMinutes Field[int]
	WorkDays             Field[[]domain.WorkDay]
	WorkStartDate        Field[*string]
}

// ManagedUserInput mirrors ManagedUserInput. Password and Role use "" for absent: the service only
// tests their truthiness, exactly like the TS code.
type ManagedUserInput struct {
	ScheduleInput
	Name      string
	Email     Field[string]
	Password  string
	Role      string
	ManagerID Field[*string]
}

func float(value float64) *float64 { return &value }

// TimePattern is the pattern of standardEntryTime/standardExitTime in scheduleSchema.
var TimePattern = &Pattern{
	Source: `^\d{2}:\d{2}(?::\d{2})?$`,
	Match:  timeOfDay.MatchString,
}

// StrongPasswordPattern is '^(?=.*[A-Za-z])(?=.*\d).+$' (compiled by Ajv with the u flag): one ASCII
// letter, one ASCII digit and no line terminator.
var StrongPasswordPattern = &Pattern{
	Source: `^(?=.*[A-Za-z])(?=.*\d).+$`,
	Match: func(value string) bool {
		if value == "" || strings.ContainsFunc(value, validation.IsJSLineTerminator) {
			return false
		}
		hasLetter := strings.ContainsFunc(value, func(character rune) bool {
			return (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z')
		})
		hasDigit := strings.ContainsFunc(value, func(character rune) bool { return character >= '0' && character <= '9' })
		return hasLetter && hasDigit
	},
}

// Rules shared with the auth routes.
var (
	EmailRule          = Rule{Type: typeString, Format: "email", MaxLength: 255}
	NameRule           = Rule{Type: typeString, MinLength: 1, MaxLength: 120}
	StrongPasswordRule = Rule{Type: typeString, MinLength: 8, MaxLength: 72, Pattern: StrongPasswordPattern}
	UUIDRule           = Rule{Type: typeString, Format: "uuid"}
	NullableUUIDRule   = Rule{Type: typeString, Format: "uuid", Nullable: true}
)

var workDayNames = func() []string {
	names := make([]string, len(domain.WorkDays))
	for index, day := range domain.WorkDays {
		names[index] = string(day)
	}
	return names
}()

var scheduleProperties = []Property{
	{Name: "standardEntryTime", Rule: Rule{Type: typeString, Pattern: TimePattern, Nullable: true}},
	{Name: "standardExitTime", Rule: Rule{Type: typeString, Pattern: TimePattern, Nullable: true}},
	{Name: "lunchEnabled", Rule: Rule{Type: typeBoolean}},
	{Name: "lunchDurationMinutes", Rule: Rule{Type: typeInteger, Minimum: float(0), Maximum: float(240)}},
	{Name: "workDays", Rule: Rule{Type: typeArray, UniqueItems: true, Items: &Rule{Type: typeString, Enum: workDayNames}}},
	{Name: "workStartDate", Rule: Rule{Type: typeString, Format: "date", Nullable: true}},
}

// ScheduleSchema is scheduleSchema() of app.ts (PUT /api/users/me/daily-workload).
var ScheduleSchema = ObjectSchema{Properties: scheduleProperties}

// ManagedUserSchema is managedUserSchema(create) of app.ts (POST /api/users and PUT /api/users/:userId).
func ManagedUserSchema(create bool) ObjectSchema {
	required := []string{"name"}
	if create {
		required = []string{"name", "email", "password", "role"}
	}
	properties := append([]Property{}, scheduleProperties...)
	properties = append(properties,
		Property{Name: "name", Rule: NameRule},
		Property{Name: "email", Rule: EmailRule},
		Property{Name: "password", Rule: StrongPasswordRule},
		Property{Name: "role", Rule: Rule{Type: typeString, Enum: []string{"ADMIN", "MANAGER", "USER"}}},
		Property{Name: "managerId", Rule: NullableUUIDRule},
	)
	return ObjectSchema{Required: required, Properties: properties}
}

// AssignManagerSchema is the body of PUT /api/users/:userId/manager.
var AssignManagerSchema = ObjectSchema{
	Required:   []string{"managerId"},
	Properties: []Property{{Name: "managerId", Rule: NullableUUIDRule}},
}

// ValidateUserIDParam validates the :userId path parameter (idParams() in app.ts). Fastify checks
// params before the body.
func ValidateUserIDParam(userID string) error { return ValidateString(userID, UUIDRule) }

// ParseScheduleBody validates the body of PUT /api/users/me/daily-workload.
func ParseScheduleBody(body any) (ScheduleInput, error) {
	values, err := ScheduleSchema.Validate(body)
	if err != nil {
		return ScheduleInput{}, err
	}
	return scheduleInput(values), nil
}

// ParseManagedUserBody validates the body of POST /api/users (create) or PUT /api/users/:userId.
func ParseManagedUserBody(body any, create bool) (ManagedUserInput, error) {
	values, err := ManagedUserSchema(create).Validate(body)
	if err != nil {
		return ManagedUserInput{}, err
	}
	input := ManagedUserInput{ScheduleInput: scheduleInput(values)}
	input.Name, _ = values["name"].(string)
	if email, ok := values["email"].(string); ok {
		input.Email = Present(email)
	}
	input.Password, _ = values["password"].(string)
	input.Role, _ = values["role"].(string)
	if value, ok := values["managerId"]; ok {
		input.ManagerID = Present(nullableString(value))
	}
	return input, nil
}

// ParseAssignManagerBody validates the body of PUT /api/users/:userId/manager.
func ParseAssignManagerBody(body any) (*string, error) {
	values, err := AssignManagerSchema.Validate(body)
	if err != nil {
		return nil, err
	}
	return nullableString(values["managerId"]), nil
}

func scheduleInput(values map[string]any) ScheduleInput {
	var input ScheduleInput
	if value, ok := values["standardEntryTime"]; ok {
		input.StandardEntryTime = Present(nullableString(value))
	}
	if value, ok := values["standardExitTime"]; ok {
		input.StandardExitTime = Present(nullableString(value))
	}
	if value, ok := values["lunchEnabled"].(bool); ok {
		input.LunchEnabled = Present(value)
	}
	if value, ok := values["lunchDurationMinutes"].(float64); ok {
		input.LunchDurationMinutes = Present(int(value))
	}
	if value, ok := values["workDays"].([]any); ok {
		days := make([]domain.WorkDay, 0, len(value))
		for _, day := range value {
			name, _ := day.(string)
			days = append(days, domain.WorkDay(name))
		}
		input.WorkDays = Present(days)
	}
	if value, ok := values["workStartDate"]; ok {
		input.WorkStartDate = Present(nullableString(value))
	}
	return input
}

func nullableString(value any) *string {
	text, ok := value.(string)
	if !ok {
		return nil
	}
	return &text
}
