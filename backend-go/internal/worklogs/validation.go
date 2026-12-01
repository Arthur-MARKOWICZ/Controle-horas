package worklogs

import (
	"time"

	"controle-horas/backend-go/internal/validation"
)

// AdministrativeSchema is administrativeWorkLogSchema() of app.ts.
var AdministrativeSchema = validation.ObjectSchema{
	Required: []string{"entryAt", "exitAt"},
	Properties: []validation.Property{
		{Name: "entryAt", Rule: validation.Rule{Type: validation.TypeString, Format: "date-time"}},
		{Name: "exitAt", Rule: validation.Rule{Type: validation.TypeString, Format: "date-time"}},
	},
}

// ParseAdministrativeBody validates POST/PUT administrative work-log bodies. Fastify then does
// `new Date(entryAt)` / `new Date(exitAt)`; ParseJSDate is that conversion.
func ParseAdministrativeBody(body any) (entryAt, exitAt time.Time, err error) {
	values, err := AdministrativeSchema.Validate(body)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	entryAt, _ = validation.ParseJSDate(text(values, "entryAt"))
	exitAt, _ = validation.ParseJSDate(text(values, "exitAt"))
	return entryAt, exitAt, nil
}

// ValidateWorkLogIDParam validates :workLogId (workLogParams() in app.ts, after :userId).
func ValidateWorkLogIDParam(workLogID string) error {
	return validation.ValidateString(workLogID, validation.Rule{Type: validation.TypeString, Format: "uuid"})
}

func text(values map[string]any, name string) string {
	value, _ := values[name].(string)
	return value
}
