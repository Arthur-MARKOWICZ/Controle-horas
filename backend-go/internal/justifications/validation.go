package justifications

import "controle-horas/backend-go/internal/validation"

const (
	maxTextLength    = 500
	maxMinutesPerDay = 1440
)

var minutesRule = validation.Rule{Type: validation.TypeInteger, Minimum: floatPtr(1), Maximum: floatPtr(maxMinutesPerDay)}

var createSchema = validation.ObjectSchema{
	Required: []string{"date", "text", "requestedMinutes"},
	Properties: []validation.Property{
		{Name: "date", Rule: validation.Rule{Type: validation.TypeString, Format: "date"}},
		{Name: "text", Rule: validation.Rule{Type: validation.TypeString, MinLength: 1, MaxLength: maxTextLength}},
		{Name: "requestedMinutes", Rule: minutesRule},
	},
}

var approveSchema = validation.ObjectSchema{
	Required:   []string{"approvedMinutes"},
	Properties: []validation.Property{{Name: "approvedMinutes", Rule: minutesRule}},
}

var rejectSchema = validation.ObjectSchema{
	Properties: []validation.Property{
		{Name: "note", Rule: validation.Rule{Type: validation.TypeString, MaxLength: maxTextLength}},
	},
}

// CreateInput is a validated POST body of a new justification.
type CreateInput struct {
	Date             string
	Text             string
	RequestedMinutes int
}

// ParseCreateBody validates the body of a new justification.
func ParseCreateBody(body any) (CreateInput, error) {
	values, err := createSchema.Validate(body)
	if err != nil {
		return CreateInput{}, err
	}
	text, _ := values["text"].(string)
	date, _ := values["date"].(string)
	minutes, _ := values["requestedMinutes"].(float64)
	return CreateInput{Date: date, Text: validation.TrimSpace(text), RequestedMinutes: int(minutes)}, nil
}

// ParseApproveBody returns approvedMinutes.
func ParseApproveBody(body any) (int, error) {
	values, err := approveSchema.Validate(body)
	if err != nil {
		return 0, err
	}
	minutes, _ := values["approvedMinutes"].(float64)
	return int(minutes), nil
}

// ParseRejectBody returns the optional note ("" when absent).
func ParseRejectBody(body any) (string, error) {
	values, err := rejectSchema.Validate(body)
	if err != nil {
		return "", err
	}
	note, _ := values["note"].(string)
	return validation.TrimSpace(note), nil
}

func floatPtr(value float64) *float64 { return &value }
