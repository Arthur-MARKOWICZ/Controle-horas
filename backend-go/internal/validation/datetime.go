package validation

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// timeFormat is TIME of ajv-formats: HH:MM:SS[.frac][z|±HH[[:]MM]], case-insensitive.
var timeFormat = regexp.MustCompile(`^(\d\d):(\d\d):(\d\d(?:\.\d+)?)([zZ]|([+-])(\d\d)(?::?(\d\d))?)?$`)

// splitDateTime is str.split(/t|\s/i): it must yield exactly two parts.
func splitDateTime(value string) (string, string, bool) {
	index := -1
	for position, character := range value {
		if character == 't' || character == 'T' || isJSWhitespace(character) {
			if index >= 0 {
				return "", "", false
			}
			index = position
		}
	}
	if index < 0 {
		return "", "", false
	}
	_, size := firstRune(value[index:])
	return value[:index], value[index+size:], true
}

func firstRune(value string) (rune, int) {
	for _, character := range value {
		return character, len(string(character))
	}
	return 0, 0
}

// IsDateTime is the "date-time" format of ajv-formats in full mode (strict time zone): a valid
// date, a separator (t or whitespace), a valid time with mandatory zone; 23:59:60 UTC is a leap second.
func IsDateTime(value string) bool {
	datePart, timePart, ok := splitDateTime(value)
	return ok && IsDate(datePart) && isTime(timePart, true)
}

func isTime(value string, strictTimeZone bool) bool {
	match := timeFormat.FindStringSubmatch(value)
	if match == nil {
		return false
	}
	hour, _ := strconv.Atoi(match[1])
	minute, _ := strconv.Atoi(match[2])
	second, _ := strconv.ParseFloat(match[3], 64)
	zone := match[4]
	sign := 1
	if match[5] == "-" {
		sign = -1
	}
	zoneHour, _ := strconv.Atoi(match[6])
	zoneMinute, _ := strconv.Atoi(match[7])
	if zoneHour > 23 || zoneMinute > 59 || (strictTimeZone && zone == "") {
		return false
	}
	if hour <= 23 && minute <= 59 && second < 60 {
		return true
	}
	utcMinute := minute - zoneMinute*sign
	utcHour := hour - zoneHour*sign
	if utcMinute < 0 {
		utcHour--
	}
	return (utcHour == 23 || utcHour == -1) && (utcMinute == 59 || utcMinute == -1) && second < 61
}

// ParseJSDate is new Date(value) for a string that already passed the "date-time" format, which is
// what the administrative work-log routes do after validation. V8 accepts every such string except
// a leap second (:60) and an offset without minutes (+03); those return false, like an Invalid Date.
// Fractions are truncated to milliseconds.
func ParseJSDate(value string) (time.Time, bool) {
	if !IsDateTime(value) {
		return time.Time{}, false
	}
	datePart, timePart, _ := splitDateTime(value)
	match := timeFormat.FindStringSubmatch(timePart)
	year, _ := strconv.Atoi(datePart[0:4])
	month, _ := strconv.Atoi(datePart[5:7])
	day, _ := strconv.Atoi(datePart[8:10])
	hour, _ := strconv.Atoi(match[1])
	minute, _ := strconv.Atoi(match[2])
	secondText, fraction, _ := strings.Cut(match[3], ".")
	second, _ := strconv.Atoi(secondText)
	if second >= 60 {
		return time.Time{}, false
	}
	milliseconds := 0
	if fraction != "" {
		fraction = (fraction + "00")[:3]
		milliseconds, _ = strconv.Atoi(fraction)
	}
	offset := 0
	if zone := match[4]; zone != "z" && zone != "Z" {
		if match[7] == "" {
			return time.Time{}, false
		}
		zoneHour, _ := strconv.Atoi(match[6])
		zoneMinute, _ := strconv.Atoi(match[7])
		offset = zoneHour*3600 + zoneMinute*60
		if match[5] == "-" {
			offset = -offset
		}
	}
	instant := time.Date(year, time.Month(month), day, hour, minute, second, milliseconds*int(time.Millisecond), time.UTC)
	return instant.Add(-time.Duration(offset) * time.Second), true
}
