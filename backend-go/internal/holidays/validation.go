package holidays

import (
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/validation"
)

// Request schemas of the holiday routes in app.ts (Ajv messages via internal/validation).

func float(value float64) *float64 { return &value }

func uuidRule() validation.Rule {
	return validation.Rule{Type: validation.TypeString, Format: "uuid"}
}

func dateRule(nullable bool) validation.Rule {
	return validation.Rule{Type: validation.TypeString, Format: "date", Nullable: nullable}
}

// QuerySchema is holidayQuerySchema() of app.ts (GET /api/holidays).
var QuerySchema = validation.ObjectSchema{
	Required: []string{"startDate", "endDate"},
	Properties: []validation.Property{
		{Name: "startDate", Rule: dateRule(false)},
		{Name: "endDate", Rule: dateRule(false)},
		{Name: "userId", Rule: uuidRule()},
	},
}

// ManualHolidaySchema is manualHolidaySchema() of app.ts (POST /api/holidays).
var ManualHolidaySchema = validation.ObjectSchema{
	Required: []string{"date", "name", "scope"},
	Properties: []validation.Property{
		{Name: "date", Rule: dateRule(false)},
		{Name: "name", Rule: validation.Rule{Type: validation.TypeString, MinLength: 1, MaxLength: 160}},
		{Name: "scope", Rule: validation.Rule{Type: validation.TypeString, Enum: []string{"MUNICIPAL", "COMPANY"}}},
		{Name: "subdivisionCode", Rule: validation.Rule{Type: validation.TypeString, MaxLength: 10, Nullable: true}},
	},
}

// RuleSchema is holidayRuleSchema() of app.ts (PUT /api/holidays/:holidayId/rule).
var RuleSchema = validation.ObjectSchema{
	Required: []string{"userIds", "dayOff"},
	Properties: []validation.Property{
		{Name: "userIds", Rule: validation.Rule{
			Type: validation.TypeArray, Nullable: true, MinItems: 1, MaxItems: 200,
			Items: &validation.Rule{Type: validation.TypeString, Format: "uuid"},
		}},
		{Name: "dayOff", Rule: validation.Rule{Type: validation.TypeBoolean}},
		{Name: "observedDate", Rule: dateRule(true)},
		{Name: "bridgeDate", Rule: dateRule(true)},
		{Name: "notes", Rule: validation.Rule{Type: validation.TypeString, MaxLength: 255, Nullable: true}},
	},
}

// SyncSchema is holidaySyncSchema() of app.ts (POST /api/holidays/sync).
var SyncSchema = validation.ObjectSchema{
	Required: []string{"year"},
	Properties: []validation.Property{
		{Name: "year", Rule: validation.Rule{Type: validation.TypeInteger, Minimum: float(1900), Maximum: float(2200)}},
	},
}

// HolidayQuery is the validated query of GET /api/holidays.
type HolidayQuery struct {
	StartDate string
	EndDate   string
	UserID    string // empty when omitted
}

// ParseQuery validates the querystring of GET /api/holidays.
func ParseQuery(query map[string]any) (HolidayQuery, error) {
	values, err := QuerySchema.Validate(query)
	if err != nil {
		return HolidayQuery{}, err
	}
	result := HolidayQuery{StartDate: stringField(values, "startDate"), EndDate: stringField(values, "endDate")}
	result.UserID = stringField(values, "userId")
	return result, nil
}

// ParseManualHolidayBody validates POST /api/holidays.
func ParseManualHolidayBody(body any) (ManualHolidayInput, error) {
	values, err := ManualHolidaySchema.Validate(body)
	if err != nil {
		return ManualHolidayInput{}, err
	}
	return ManualHolidayInput{
		Date:            stringField(values, "date"),
		Name:            stringField(values, "name"),
		Scope:           domain.HolidayScope(stringField(values, "scope")),
		SubdivisionCode: nullableString(values["subdivisionCode"]),
	}, nil
}

// ParseRuleBody validates PUT /api/holidays/:holidayId/rule.
func ParseRuleBody(body any) (RuleInput, error) {
	values, err := RuleSchema.Validate(body)
	if err != nil {
		return RuleInput{}, err
	}
	input := RuleInput{Notes: nullableString(values["notes"]), ObservedDate: nullableString(values["observedDate"]), BridgeDate: nullableString(values["bridgeDate"])}
	if value, ok := values["dayOff"].(bool); ok {
		input.DayOff = &value
	}
	if value, present := values["userIds"]; present {
		if value == nil {
			input.UserIDs = nil
		} else {
			items, _ := value.([]any)
			ids := make([]string, 0, len(items))
			for _, item := range items {
				ids = append(ids, item.(string))
			}
			input.UserIDs = ids
		}
	}
	return input, nil
}

// ParseSyncBody returns the year of POST /api/holidays/sync.
func ParseSyncBody(body any) (int, error) {
	values, err := SyncSchema.Validate(body)
	if err != nil {
		return 0, err
	}
	year, _ := values["year"].(float64)
	return int(year), nil
}

// ValidateUUIDParam validates a named UUID path parameter (uuidParams() in app.ts).
func ValidateUUIDParam(value string) error {
	return validation.ValidateString(value, uuidRule())
}

func stringField(values map[string]any, name string) string {
	value, _ := values[name].(string)
	return value
}

func nullableString(value any) *string {
	text, ok := value.(string)
	if !ok {
		return nil
	}
	return &text
}
