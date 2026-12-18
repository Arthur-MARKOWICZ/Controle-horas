// Package domain ports backend/src/domain/types.ts and backend/src/domain/contracts.ts.
//
// Entities (User, WorkLog, Holiday) are internal and carry no JSON tags; the *Response
// structs are the public contracts and serialize exactly like the TypeScript API.
package domain

import (
	"strings"
	"time"
)

type UserRole string

const (
	RoleAdmin   UserRole = "ADMIN"
	RoleManager UserRole = "MANAGER"
	RoleUser    UserRole = "USER"
)

var UserRoles = []UserRole{RoleAdmin, RoleManager, RoleUser}

type CloseReason string

const (
	ClosePause CloseReason = "PAUSE"
	CloseLunch CloseReason = "LUNCH"
	CloseExit  CloseReason = "EXIT"
)

var CloseReasons = []CloseReason{ClosePause, CloseLunch, CloseExit}

type WorkDay string

const (
	Monday    WorkDay = "MONDAY"
	Tuesday   WorkDay = "TUESDAY"
	Wednesday WorkDay = "WEDNESDAY"
	Thursday  WorkDay = "THURSDAY"
	Friday    WorkDay = "FRIDAY"
	Saturday  WorkDay = "SATURDAY"
	Sunday    WorkDay = "SUNDAY"
)

// WorkDays is the canonical order used by the API (Monday first).
var WorkDays = []WorkDay{Monday, Tuesday, Wednesday, Thursday, Friday, Saturday, Sunday}

type HolidayScope string

const (
	ScopeNational    HolidayScope = "NATIONAL"
	ScopeSubdivision HolidayScope = "SUBDIVISION"
	ScopeMunicipal   HolidayScope = "MUNICIPAL"
	ScopeCompany     HolidayScope = "COMPANY"
)

var HolidayScopes = []HolidayScope{ScopeNational, ScopeSubdivision, ScopeMunicipal, ScopeCompany}

// HolidayDayKind — HOLIDAY: the holiday itself. OBSERVED: the date its day off was moved to.
// BRIDGE: an extra day off next to it.
type HolidayDayKind string

const (
	KindHoliday  HolidayDayKind = "HOLIDAY"
	KindObserved HolidayDayKind = "OBSERVED"
	KindBridge   HolidayDayKind = "BRIDGE"
	// KindVacation is a day off of one user because of approved vacation, not a holiday.
	KindVacation HolidayDayKind = "VACATION"
)

var HolidayDayKinds = []HolidayDayKind{KindHoliday, KindObserved, KindBridge, KindVacation}

type HolidaySource string

const (
	SourceNager  HolidaySource = "NAGER"
	SourceManual HolidaySource = "MANUAL"
	// SourceVacation marks a calendar day that comes from a vacation, not from the holiday catalogue.
	SourceVacation HolidaySource = "VACATION"
)

var HolidaySources = []HolidaySource{SourceNager, SourceManual, SourceVacation}

// Holiday — Date is a civil date "YYYY-MM-DD".
type Holiday struct {
	ID              string
	OrganizationID  *string
	CountryCode     string
	SubdivisionCode *string
	Date            string
	Name            string
	Scope           HolidayScope
	Source          HolidaySource
}

// User — StandardEntryTime/StandardExitTime are PostgreSQL TIME rendered as text ("08:00:00"),
// exactly what node-postgres returned; WorkStartDate is "YYYY-MM-DD". WorkDays is never nil.
type User struct {
	ID                   string
	Name                 string
	Email                string
	PasswordHash         string
	Role                 UserRole
	ManagerID            *string
	ManagerName          *string
	CreatedByID          *string
	DailyWorkloadMinutes int
	StandardEntryTime    *string
	StandardExitTime     *string
	LunchEnabled         bool
	LunchDurationMinutes int
	WorkDays             []WorkDay
	WorkStartDate        *string
	HourBankMinutes      int
	WorkedDayTotals      WorkedDayTotals
	DeactivatedAt        *time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type WorkedDayTotals struct {
	Total           int `json:"total"`
	InSchedule      int `json:"inSchedule"`
	OutsideSchedule int `json:"outsideSchedule"`
}

// WorkLog — ExitAt and CloseReason are nil while the session is open.
type WorkLog struct {
	ID          string
	UserID      string
	EntryAt     time.Time
	ExitAt      *time.Time
	CloseReason *CloseReason
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// NormalizeWorkDays ports normalizeWorkDays: splits the comma-separated column and drops
// unknown values (no trimming, like the TS version). NULL (nil) or "" yields an empty, non-nil slice.
func NormalizeWorkDays(value *string) []WorkDay {
	result := []WorkDay{}
	if value == nil || *value == "" {
		return result
	}
	for _, part := range strings.Split(*value, ",") {
		if IsWorkDay(part) {
			result = append(result, WorkDay(part))
		}
	}
	return result
}

// JoinWorkDays is the inverse of NormalizeWorkDays (workDays.join(',') in TS).
func JoinWorkDays(days []WorkDay) string {
	parts := make([]string, len(days))
	for index, day := range days {
		parts[index] = string(day)
	}
	return strings.Join(parts, ",")
}

func IsWorkDay(value string) bool {
	for _, day := range WorkDays {
		if string(day) == value {
			return true
		}
	}
	return false
}

func IsUserRole(value string) bool {
	for _, role := range UserRoles {
		if string(role) == value {
			return true
		}
	}
	return false
}

func IsCloseReason(value string) bool {
	for _, reason := range CloseReasons {
		if string(reason) == value {
			return true
		}
	}
	return false
}
