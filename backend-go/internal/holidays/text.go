package holidays

import (
	"regexp"
	"strings"
	"unicode/utf16"
)

// Patterns shared by the service and the provider, identical to the TS regular expressions.
var (
	datePattern        = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	subdivisionPattern = regexp.MustCompile(`^[A-Z]{2}-[A-Z0-9]{1,7}$`)
)

// isJSWhitespace reports the characters String.prototype.trim removes (WhiteSpace + LineTerminator).
// It differs from unicode.IsSpace on U+FEFF (JS trims it) and U+0085 (JS keeps it).
func isJSWhitespace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x00a0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// trimJS ports String.prototype.trim.
func trimJS(value string) string { return strings.TrimFunc(value, isJSWhitespace) }

// lengthJS ports String.prototype.length (UTF-16 code units).
func lengthJS(value string) int { return len(utf16.Encode([]rune(value))) }

// sliceJS ports value.slice(0, limit), counting UTF-16 code units. Unlike JS it never splits a
// surrogate pair: a character that would be cut in half is dropped whole.
func sliceJS(value string, limit int) string {
	units := 0
	for index, r := range value {
		size := 1
		if r >= 0x10000 {
			size = 2
		}
		if units+size > limit {
			return value[:index]
		}
		units += size
	}
	return value
}
