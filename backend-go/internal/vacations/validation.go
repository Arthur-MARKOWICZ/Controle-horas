package vacations

import "controle-horas/backend-go/internal/validation"

const maxNoteLength = 500

var noteRule = validation.Rule{Type: validation.TypeString, MaxLength: maxNoteLength}

var createSchema = validation.ObjectSchema{
	Required: []string{"startDate", "endDate"},
	Properties: []validation.Property{
		{Name: "startDate", Rule: validation.Rule{Type: validation.TypeString, Format: "date"}},
		{Name: "endDate", Rule: validation.Rule{Type: validation.TypeString, Format: "date"}},
		{Name: "note", Rule: noteRule},
	},
}

var rejectSchema = validation.ObjectSchema{Properties: []validation.Property{{Name: "note", Rule: noteRule}}}

// CreateInput is a validated POST body of a new vacation request.
type CreateInput struct {
	StartDate string
	EndDate   string
	Note      string
}

func ParseCreateBody(body any) (CreateInput, error) {
	values, err := createSchema.Validate(body)
	if err != nil {
		return CreateInput{}, err
	}
	start, _ := values["startDate"].(string)
	end, _ := values["endDate"].(string)
	note, _ := values["note"].(string)
	return CreateInput{StartDate: start, EndDate: end, Note: validation.TrimSpace(note)}, nil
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
