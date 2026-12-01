// Package validation reproduces, for the JSON Schema keywords used by the routes of app.ts, how
// Fastify 5 validates params, querystrings and JSON bodies with its default Ajv options. It was
// moved here from internal/users so every domain (auth, users, holidays, work logs) shares it.
package validation

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"controle-horas/backend-go/internal/apperr"
)

// The engine reproduces how Fastify 5
// validates a JSON body with its default Ajv options: coerceTypes 'array', removeAdditional true and
// allErrors false. The 400 message is what the global error handler builds: the Ajv messages of
// error.validation joined with "; " (no instance path).
//
// Behaviours kept on purpose (all verified against the TS stack):
//   - additionalProperties false silently REMOVES unknown properties; it never rejects them;
//   - scalars are coerced: null -> "" / 0 / false, numbers and booleans -> strings, "true"/"false"
//     and 1/0 -> booleans, numeric strings (" 30 ", "1e1", "0x1e") -> integers, a scalar -> [scalar]
//     and a one-element array -> its element;
//   - anyOf [X, null] coerces in the first branch, so "" (and null) end up as null;
//   - minLength/maxLength count code points; patterns and formats are ASCII-only.
//
// The only known divergence: a body that is a one-element array wrapping an object is rejected with
// "must be object" (Ajv would validate the inner object but hand the original array to the handler).

// Rule is the JSON Schema of one property.
type Rule struct {
	Type        string // "string" | "integer" | "boolean" | "array"
	Nullable    bool   // anyOf: [rule, { type: 'null' }]
	MinLength   int    // 0: no limit
	MaxLength   int    // 0: no limit
	Pattern     *Pattern
	Format      string // "email" | "uuid" | "date" | "date-time"
	Enum        []string
	Minimum     *float64
	Maximum     *float64
	UniqueItems bool
	MinItems    int // 0: no limit
	MaxItems    int // 0: no limit
	Items       *Rule
}

// Pattern is a schema pattern: Source is the text quoted in the error message, Match implements it
// (Go's regexp has no look-ahead, so strongPassword is a function).
type Pattern struct {
	Source string
	Match  func(string) bool
}

// Property is a named Rule; the order of ObjectSchema.Properties is the validation order.
type Property struct {
	Name string
	Rule Rule
}

// ObjectSchema is { type: 'object', additionalProperties: false, required, properties }.
type ObjectSchema struct {
	Required   []string
	Properties []Property
}

// Types accepted by Rule.Type.
const (
	TypeString  = "string"
	TypeInteger = "integer"
	TypeBoolean = "boolean"
	TypeArray   = "array"
)

const (
	typeString  = TypeString
	typeInteger = TypeInteger
	typeBoolean = TypeBoolean
	typeArray   = TypeArray
)

// Validate checks a decoded JSON value (json.Unmarshal into any) and returns the cleaned object:
// only declared properties, with coerced values. Errors are *apperr.Error validation errors.
func (schema ObjectSchema) Validate(body any) (map[string]any, error) {
	object, ok := body.(map[string]any)
	if !ok {
		return nil, apperr.Validation("must be object")
	}
	for _, name := range schema.Required {
		if _, present := object[name]; !present {
			return nil, apperr.Validation("must have required property '" + name + "'")
		}
	}
	result := make(map[string]any, len(schema.Properties))
	for _, property := range schema.Properties {
		value, present := object[property.Name]
		if !present {
			continue
		}
		coerced, messages := property.Rule.check(value)
		if len(messages) > 0 {
			return nil, apperr.Validation(strings.Join(messages, "; "))
		}
		result[property.Name] = coerced
	}
	return result, nil
}

// ValidateString validates a single string (a path parameter) against rule.
func ValidateString(value string, rule Rule) error {
	if _, messages := rule.check(value); len(messages) > 0 {
		return apperr.Validation(strings.Join(messages, "; "))
	}
	return nil
}

func (rule Rule) check(value any) (any, []string) {
	if !rule.Nullable {
		coerced, message := rule.checkValue(value)
		if message != "" {
			return nil, []string{message}
		}
		return coerced, nil
	}
	coerced, message := rule.checkValue(value)
	if message == "" {
		return coerced, nil
	}
	// The first branch coerced the data in place before failing; the null branch sees that value.
	candidate := value
	if converted, ok := coerce(value, rule.Type); ok {
		candidate = converted
	}
	// coerceTypes 'array' unwraps a one-element array before the null branch coerces it, so an
	// array branch that turned null (or "") into [""] still ends up as null.
	if list, ok := candidate.([]any); ok && len(list) == 1 {
		candidate = list[0]
		if rule.Items != nil {
			if converted, ok := coerce(candidate, rule.Items.Type); ok {
				candidate = converted
			}
		}
	}
	if candidate == nil || candidate == "" || candidate == float64(0) || candidate == false {
		return nil, nil
	}
	return nil, []string{message, "must be null", "must match a schema in anyOf"}
}

// checkValue applies the type (with coercion) and then the keywords in Ajv's order.
func (rule Rule) checkValue(value any) (any, string) {
	coerced, ok := coerce(value, rule.Type)
	if !ok {
		return nil, "must be " + rule.Type
	}
	if len(rule.Enum) > 0 && !inEnum(coerced, rule.Enum) {
		return nil, "must be equal to one of the allowed values"
	}
	switch rule.Type {
	case typeInteger:
		number := coerced.(float64)
		if rule.Maximum != nil && !(number <= *rule.Maximum) {
			return nil, "must be <= " + jsNumberString(*rule.Maximum)
		}
		if rule.Minimum != nil && !(number >= *rule.Minimum) {
			return nil, "must be >= " + jsNumberString(*rule.Minimum)
		}
	case typeString:
		text := coerced.(string)
		length := utf8.RuneCountInString(text)
		if rule.MaxLength > 0 && length > rule.MaxLength {
			return nil, "must NOT have more than " + strconv.Itoa(rule.MaxLength) + " characters"
		}
		if rule.MinLength > 0 && length < rule.MinLength {
			return nil, "must NOT have fewer than " + strconv.Itoa(rule.MinLength) + " characters"
		}
		if rule.Pattern != nil && !rule.Pattern.Match(text) {
			return nil, `must match pattern "` + rule.Pattern.Source + `"`
		}
		if rule.Format != "" && !matchesFormat(rule.Format, text) {
			return nil, `must match format "` + rule.Format + `"`
		}
	case typeArray:
		items := coerced.([]any)
		if rule.MaxItems > 0 && len(items) > rule.MaxItems {
			return nil, "must NOT have more than " + strconv.Itoa(rule.MaxItems) + " items"
		}
		if rule.MinItems > 0 && len(items) < rule.MinItems {
			return nil, "must NOT have fewer than " + strconv.Itoa(rule.MinItems) + " items"
		}
		if rule.Items != nil {
			for index, item := range items {
				checked, message := rule.Items.checkValue(item)
				if message != "" {
					return nil, message
				}
				items[index] = checked
			}
		}
		if rule.UniqueItems {
			if message := duplicateItems(items); message != "" {
				return nil, message
			}
		}
	}
	return coerced, ""
}

// coerce ports Ajv's coerceData for coerceTypes: 'array'.
func coerce(value any, target string) (any, bool) {
	if list, ok := value.([]any); ok && len(list) == 1 && target != typeArray {
		value = list[0]
	}
	switch target {
	case typeString:
		switch typed := value.(type) {
		case string:
			return typed, true
		case float64:
			return jsNumberString(typed), true
		case bool:
			return strconv.FormatBool(typed), true
		case nil:
			return "", true
		}
	case typeInteger:
		switch typed := value.(type) {
		case float64:
			return typed, typed == math.Trunc(typed) || math.IsInf(typed, 0)
		case bool:
			if typed {
				return float64(1), true
			}
			return float64(0), true
		case nil:
			return float64(0), true
		case string:
			number, ok := jsStringToNumber(typed)
			if typed == "" || !ok || (number != math.Trunc(number) && !math.IsInf(number, 0)) {
				return nil, false
			}
			return number, true
		}
	case typeBoolean:
		switch value {
		case true, "true", float64(1):
			return true, true
		case false, "false", float64(0), nil:
			return false, true
		}
	case typeArray:
		switch typed := value.(type) {
		case []any:
			return typed, true
		case string, float64, bool, nil:
			return []any{typed}, true
		}
	}
	return nil, false
}

func inEnum(value any, allowed []string) bool {
	text, ok := value.(string)
	if !ok {
		return false
	}
	for _, candidate := range allowed {
		if candidate == text {
			return true
		}
	}
	return false
}

// duplicateItems reproduces Ajv's uniqueItems loop (from the end) and its message.
func duplicateItems(items []any) string {
	seen := map[any]int{}
	for index := len(items) - 1; index >= 0; index-- {
		key := items[index]
		switch key.(type) {
		case string, float64, bool, nil:
		default:
			continue
		}
		if later, found := seen[key]; found {
			return "must NOT have duplicate items (items ## " + strconv.Itoa(later) + " and " + strconv.Itoa(index) + " are identical)"
		}
		seen[key] = index
	}
	return ""
}

var (
	emailFormat = regexp.MustCompile("^[a-zA-Z0-9!#$%&'*+/=?^_`{|}~-]+(?:\\.[a-zA-Z0-9!#$%&'*+/=?^_`{|}~-]+)*@(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?\\.)+[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?$")
	uuidFormat  = regexp.MustCompile(`^(?:urn:uuid:)?[0-9a-fA-F]{8}-(?:[0-9a-fA-F]{4}-){3}[0-9a-fA-F]{12}$`)
	dateFormat  = regexp.MustCompile(`^(\d\d\d\d)-(\d\d)-(\d\d)$`)
	daysInMonth = [...]int{0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
)

// matchesFormat ports the "full" formats of ajv-formats used by the routes.
func matchesFormat(format, value string) bool {
	switch format {
	case "email":
		return emailFormat.MatchString(value)
	case "uuid":
		return uuidFormat.MatchString(value)
	case "date":
		return IsDate(value)
	case "date-time":
		return IsDateTime(value)
	}
	return false
}

// IsDate is the "date" format of ajv-formats (full mode): YYYY-MM-DD with a real day of month.
func IsDate(value string) bool {
	match := dateFormat.FindStringSubmatch(value)
	if match == nil {
		return false
	}
	year, _ := strconv.Atoi(match[1])
	month, _ := strconv.Atoi(match[2])
	day, _ := strconv.Atoi(match[3])
	if month < 1 || month > 12 || day < 1 {
		return false
	}
	limit := daysInMonth[month]
	if month == 2 && year%4 == 0 && (year%100 != 0 || year%400 == 0) {
		limit = 29
	}
	return day <= limit
}

// jsNumberString is String(number) for the values that can reach a message or a coercion.
func jsNumberString(value float64) string {
	switch {
	case math.IsInf(value, 1):
		return "Infinity"
	case math.IsInf(value, -1):
		return "-Infinity"
	case math.IsNaN(value):
		return "NaN"
	case value == math.Trunc(value) && math.Abs(value) < 1e21:
		return strconv.FormatFloat(value, 'f', -1, 64)
	}
	if math.Abs(value) >= 1e21 || math.Abs(value) < 1e-6 {
		text := strconv.FormatFloat(value, 'e', -1, 64)
		mantissa, exponent, _ := strings.Cut(text, "e")
		sign := exponent[:1]
		digits := strings.TrimLeft(exponent[1:], "0")
		return mantissa + "e" + sign + digits
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

var (
	decimalLiteral = regexp.MustCompile(`^[+-]?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?$`)
	radixLiteral   = regexp.MustCompile(`^0([xXoObB])([0-9a-fA-F]+)$`)
)

// jsStringToNumber is +string (ToNumber): JS trimming, decimal, Infinity and 0x/0o/0b literals.
func jsStringToNumber(value string) (float64, bool) {
	trimmed := TrimSpace(value)
	switch trimmed {
	case "":
		return 0, true
	case "Infinity", "+Infinity":
		return math.Inf(1), true
	case "-Infinity":
		return math.Inf(-1), true
	}
	if decimalLiteral.MatchString(trimmed) {
		number, err := strconv.ParseFloat(trimmed, 64)
		if err != nil && !strings.Contains(err.Error(), "range") {
			return 0, false
		}
		return number, true
	}
	if match := radixLiteral.FindStringSubmatch(trimmed); match != nil {
		base := map[byte]int{'x': 16, 'X': 16, 'o': 8, 'O': 8, 'b': 2, 'B': 2}[match[1][0]]
		number, err := strconv.ParseUint(match[2], base, 64)
		if err != nil {
			return 0, false
		}
		return float64(number), true
	}
	return 0, false
}

// TrimSpace is String.prototype.trim: it strips the ECMAScript WhiteSpace and LineTerminator
// characters (which include U+FEFF but not U+0085, unlike strings.TrimSpace).
func TrimSpace(value string) string { return strings.TrimFunc(value, isJSWhitespace) }

// IsJSLineTerminator reports the characters "." does not match in a JS regular expression.
func IsJSLineTerminator(character rune) bool { return isJSLineTerminator(character) }

func isJSWhitespace(character rune) bool {
	switch character {
	case '\t', '\n', '\v', '\f', '\r', ' ', '\u00a0', '\u1680', '\u2028', '\u2029', '\u202f', '\u205f', '\u3000', '\ufeff':
		return true
	}
	return character >= '\u2000' && character <= '\u200a'
}

// isJSLineTerminator reports the characters "." does not match in a JS regular expression.
func isJSLineTerminator(character rune) bool {
	return character == '\n' || character == '\r' || character == '\u2028' || character == '\u2029'
}
