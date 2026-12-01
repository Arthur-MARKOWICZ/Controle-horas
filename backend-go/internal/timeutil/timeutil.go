// Package timeutil ports backend/src/shared/time.ts: civil-date arithmetic in
// America/Sao_Paulo, including partition of work intervals at local midnight.
//
// Civil dates are "YYYY-MM-DD" strings; instants are time.Time. Every function reproduces the
// TypeScript algorithm (including its Date.UTC quirks) so both backends produce the same numbers.
package timeutil

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"time"
	_ "time/tzdata" // embeds the IANA database so America/Sao_Paulo works in minimal images

	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidaycal"
)

const SaoPauloTimeZone = "America/Sao_Paulo"

// SaoPaulo is the only location the API uses (config enforces TIME_ZONE=America/Sao_Paulo).
var SaoPaulo = mustLoadLocation(SaoPauloTimeZone)

func mustLoadLocation(name string) *time.Location {
	location, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return location
}

// Errors returned by BrazilianDateTimeToInstant, with the exact TS messages.
var (
	ErrDateTimeFormat        = errors.New("must follow format DD/MM/YYYY HH:mm")
	ErrInvalidDateTime       = errors.New("must be a valid date and time")
	ErrInvalidDateTimeInZone = errors.New("must be a valid date and time in the configured timezone")
)

const minuteMillis = 60_000

var (
	datePattern              = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	brazilianDateTimePattern = regexp.MustCompile(`^(\d{2})/(\d{2})/(\d{4}) (\d{2}):(\d{2})$`)
	weekDays                 = []domain.WorkDay{domain.Sunday, domain.Monday, domain.Tuesday, domain.Wednesday, domain.Thursday, domain.Friday, domain.Saturday}
)

// jsDateUTC reproduces Date.UTC: month is 1-based here, out-of-range fields are normalized and
// years 0..99 are interpreted as 1900..1999.
func jsDateUTC(year, month, day, hour, minute int) time.Time {
	if year >= 0 && year <= 99 {
		year += 1900
	}
	return time.Date(year, time.Month(month), day, hour, minute, 0, 0, time.UTC)
}

// offsetAt is the zone offset in effect at instant.
func offsetAt(instant time.Time, location *time.Location) time.Duration {
	_, seconds := instant.In(location).Zone()
	return time.Duration(seconds) * time.Second
}

// fromNaive converts a wall-clock time written as UTC into the instant in location, using the
// same two-pass correction as the TS code.
func fromNaive(naive time.Time, location *time.Location) time.Time {
	result := naive.Add(-offsetAt(naive, location))
	return naive.Add(-offsetAt(result, location))
}

func parseDate(date string) (int, int, int, error) {
	if !datePattern.MatchString(date) {
		return 0, 0, 0, fmt.Errorf("Invalid date: %s", date)
	}
	year, _ := strconv.Atoi(date[0:4])
	month, _ := strconv.Atoi(date[5:7])
	day, _ := strconv.Atoi(date[8:10])
	return year, month, day, nil
}

func formatDate(instant time.Time) string {
	return fmt.Sprintf("%04d-%02d-%02d", instant.Year(), int(instant.Month()), instant.Day())
}

// LocalDateStart returns the instant of local midnight of date in location.
//
// On the old Brazilian DST-start days (local midnight did not exist) this returns 23:00 of the
// previous local day, exactly like the TS implementation.
func LocalDateStart(date string, location *time.Location) (time.Time, error) {
	year, month, day, err := parseDate(date)
	if err != nil {
		return time.Time{}, err
	}
	return fromNaive(jsDateUTC(year, month, day, 0, 0), location), nil
}

// MustLocalDateStart panics on an invalid date. Use only with dates already validated.
func MustLocalDateStart(date string, location *time.Location) time.Time {
	result, err := LocalDateStart(date, location)
	if err != nil {
		panic(err)
	}
	return result
}

// BrazilianDateTimeToInstant parses "DD/MM/YYYY HH:mm" as wall-clock time in location.
func BrazilianDateTimeToInstant(value string, location *time.Location) (time.Time, error) {
	match := brazilianDateTimePattern.FindStringSubmatch(value)
	if match == nil {
		return time.Time{}, ErrDateTimeFormat
	}
	day, _ := strconv.Atoi(match[1])
	month, _ := strconv.Atoi(match[2])
	year, _ := strconv.Atoi(match[3])
	hour, _ := strconv.Atoi(match[4])
	minute, _ := strconv.Atoi(match[5])
	calendarDate := jsDateUTC(year, month, day, 0, 0)
	if calendarDate.Year() != year || int(calendarDate.Month()) != month || calendarDate.Day() != day || hour > 23 || minute > 59 {
		return time.Time{}, ErrInvalidDateTime
	}

	result := fromNaive(jsDateUTC(year, month, day, hour, minute), location)
	local := result.In(location)
	if local.Year() != year || int(local.Month()) != month || local.Day() != day || local.Hour() != hour || local.Minute() != minute {
		return time.Time{}, ErrInvalidDateTimeInZone
	}
	return result, nil
}

// LocalDateOf returns the civil date of instant in location.
func LocalDateOf(instant time.Time, location *time.Location) string {
	return formatDate(instant.In(location))
}

// AddDays adds amount calendar days to date.
func AddDays(date string, amount int) (string, error) {
	year, month, day, err := parseDate(date)
	if err != nil {
		return "", err
	}
	return formatDate(jsDateUTC(year, month, day+amount, 0, 0)), nil
}

// MustAddDays panics on an invalid date. Use only with dates already validated.
func MustAddDays(date string, amount int) string {
	result, err := AddDays(date, amount)
	if err != nil {
		panic(err)
	}
	return result
}

// CompareDates orders two "YYYY-MM-DD" dates (negative, zero, positive).
func CompareDates(left, right string) int {
	switch {
	case left < right:
		return -1
	case left > right:
		return 1
	}
	return 0
}

// DaysBetween returns end - start in days.
func DaysBetween(start, end string) (int, error) {
	startInstant, err := LocalDateStart(start, time.UTC)
	if err != nil {
		return 0, err
	}
	endInstant, err := LocalDateStart(end, time.UTC)
	if err != nil {
		return 0, err
	}
	days := float64(endInstant.UnixMilli()-startInstant.UnixMilli()) / 86_400_000
	return int(math.Floor(days + 0.5)), nil // Math.round
}

// EachDate lists every date from start to end inclusive; empty (non-nil) when start > end.
func EachDate(start, end string) ([]string, error) {
	dates := []string{}
	for date := start; CompareDates(date, end) <= 0; {
		dates = append(dates, date)
		next, err := AddDays(date, 1)
		if err != nil {
			return nil, err
		}
		date = next
	}
	return dates, nil
}

// WorkDayOf returns the weekday of date, or "" when date is not "YYYY-MM-DD".
func WorkDayOf(date string) domain.WorkDay {
	year, month, day, err := parseDate(date)
	if err != nil {
		return ""
	}
	return weekDays[jsDateUTC(year, month, day, 0, 0).Weekday()]
}

func IsWorkDay(date string, workDays []domain.WorkDay) bool {
	workDay := WorkDayOf(date)
	for _, candidate := range workDays {
		if candidate == workDay {
			return true
		}
	}
	return false
}

// EffectiveWorkload is the number of minutes the user is expected to work on date.
//
// calendar is required on purpose: this is the single function every balance, absence and
// hour-bank figure goes through. Pass holidaycal.Empty explicitly when there are no holidays.
func EffectiveWorkload(date string, dailyMinutes int, workDays []domain.WorkDay, calendar holidaycal.Calendar) int {
	if dailyMinutes <= 0 {
		return 0
	}
	if calendar.IsDayOff(date) {
		return 0
	}
	if IsWorkDay(date, workDays) {
		return dailyMinutes
	}
	return 0
}

// MinutesBetween returns the whole minutes from start to end (never negative), at millisecond
// precision like JS Dates.
func MinutesBetween(start, end time.Time) int {
	millis := end.UnixMilli() - start.UnixMilli()
	if millis <= 0 {
		return 0
	}
	return int(millis / minuteMillis)
}

func byEntry(logs []domain.WorkLog) []domain.WorkLog {
	ordered := append([]domain.WorkLog(nil), logs...)
	sort.SliceStable(ordered, func(left, right int) bool { return ordered[left].EntryAt.Before(ordered[right].EntryAt) })
	return ordered
}

// GroupLogsByEntryDate groups logs by the local date of their entry, each group sorted by entry.
// Map iteration order is random: sort the keys when order matters.
func GroupLogsByEntryDate(logs []domain.WorkLog, location *time.Location) map[string][]domain.WorkLog {
	grouped := map[string][]domain.WorkLog{}
	for _, log := range logs {
		date := LocalDateOf(log.EntryAt, location)
		grouped[date] = append(grouped[date], log)
	}
	for date, dayLogs := range grouped {
		grouped[date] = byEntry(dayLogs)
	}
	return grouped
}

func partitionedMinutesByDate(logs []domain.WorkLog, location *time.Location, openUntil *time.Time) map[string]int {
	result := map[string]int{}
	for _, log := range logs {
		end := log.ExitAt
		if end == nil {
			end = openUntil
		}
		if end == nil || !end.After(log.EntryAt) {
			continue
		}
		cursor := log.EntryAt
		for cursor.Before(*end) {
			date := LocalDateOf(cursor, location)
			midnight := MustLocalDateStart(MustAddDays(date, 1), location)
			if !midnight.After(cursor) {
				// Only on a DST-start day whose midnight did not exist: the TS loop never terminates
				// here. Advance to the real first instant of the next date instead.
				midnight = nextZoneStart(cursor, location)
			}
			segmentEnd := *end
			if midnight.Before(segmentEnd) {
				segmentEnd = midnight
			}
			if minutes := MinutesBetween(cursor, segmentEnd); minutes > 0 {
				result[date] += minutes
			}
			cursor = segmentEnd
		}
	}
	return result
}

func nextZoneStart(cursor time.Time, location *time.Location) time.Time {
	_, zoneEnd := cursor.In(location).ZoneBounds()
	if zoneEnd.IsZero() || !zoneEnd.After(cursor) {
		return cursor.Add(time.Minute)
	}
	return zoneEnd
}

// ClosedMinutesByDate sums closed intervals per local date, splitting them at local midnight.
// Open sessions are ignored.
func ClosedMinutesByDate(logs []domain.WorkLog, location *time.Location) map[string]int {
	return partitionedMinutesByDate(logs, location, nil)
}

// MinutesByDateIncludingOpen is ClosedMinutesByDate where open sessions count until now.
func MinutesByDateIncludingOpen(logs []domain.WorkLog, location *time.Location, now time.Time) map[string]int {
	return partitionedMinutesByDate(logs, location, &now)
}

// PausedMinutes sums gaps after a PAUSE or LUNCH close until the next entry.
func PausedMinutes(logs []domain.WorkLog) int {
	ordered := byEntry(logs)
	total := 0
	for index := 0; index < len(ordered)-1; index++ {
		current, next := ordered[index], ordered[index+1]
		if current.ExitAt != nil && current.CloseReason != nil &&
			(*current.CloseReason == domain.ClosePause || *current.CloseReason == domain.CloseLunch) {
			total += MinutesBetween(*current.ExitAt, next.EntryAt)
		}
	}
	return total
}

// IsDayComplete is true when every log is closed and the latest exit is not a PAUSE or LUNCH.
func IsDayComplete(logs []domain.WorkLog) bool {
	if len(logs) == 0 {
		return false
	}
	var last *domain.WorkLog
	for index := range logs {
		if logs[index].ExitAt == nil {
			return false
		}
		// Strictly later wins, so ties keep the first log in input order (stable sort in TS).
		if last == nil || logs[index].ExitAt.After(*last.ExitAt) {
			last = &logs[index]
		}
	}
	if last.CloseReason == nil {
		return true
	}
	return *last.CloseReason != domain.ClosePause && *last.CloseReason != domain.CloseLunch
}
