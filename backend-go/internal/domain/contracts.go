package domain

// Public response contracts. Field order follows the object literals built by the TS services
// (JSON.stringify keeps insertion order), nullable fields are pointers (serialize as null),
// slices must be non-nil (serialize as [] instead of null), instants are ISO strings built with ISO().

type WorkLogResponse struct {
	ID          string  `json:"id"`
	EntryAt     string  `json:"entryAt"`
	ExitAt      *string `json:"exitAt"`
	CloseReason *string `json:"closeReason"`
}

type NextAction string

const (
	NextEntry       NextAction = "ENTRY"
	NextPauseOrExit NextAction = "PAUSE_OR_EXIT"
	NextResume      NextAction = "RESUME"
)

type DashboardResponse struct {
	Date                 string              `json:"date"`
	WorkStartDate        *string             `json:"workStartDate"`
	DailyWorkloadMinutes int                 `json:"dailyWorkloadMinutes"`
	StandardEntryTime    *string             `json:"standardEntryTime"`
	StandardExitTime     *string             `json:"standardExitTime"`
	LunchEnabled         bool                `json:"lunchEnabled"`
	LunchDurationMinutes int                 `json:"lunchDurationMinutes"`
	WorkDays             []WorkDay           `json:"workDays"`
	NextAction           NextAction          `json:"nextAction"`
	ExpectedExitAt       *string             `json:"expectedExitAt"`
	WorkedMinutesToday   int                 `json:"workedMinutesToday"`
	PausedMinutesToday   int                 `json:"pausedMinutesToday"`
	BalanceMinutesToday  int                 `json:"balanceMinutesToday"`
	CreditedMinutesToday int                 `json:"creditedMinutesToday"`
	HourBankMinutes      int                 `json:"hourBankMinutes"`
	WorkLogs             []WorkLogResponse   `json:"workLogs"`
	ScheduleConfigured   bool                `json:"scheduleConfigured"`
	Holiday              *HolidayDayResponse `json:"holiday"`
	WorkedOnHoliday      bool                `json:"workedOnHoliday"`
}

type HistoryDayResponse struct {
	Date            string              `json:"date"`
	FirstEntryAt    *string             `json:"firstEntryAt"`
	LastExitAt      *string             `json:"lastExitAt"`
	WorkedMinutes   int                 `json:"workedMinutes"`
	PausedMinutes   int                 `json:"pausedMinutes"`
	BalanceMinutes  int                 `json:"balanceMinutes"`
	CreditedMinutes int                 `json:"creditedMinutes"`
	IsComplete      bool                `json:"isComplete"`
	WorkLogs        []WorkLogResponse   `json:"workLogs"`
	Holiday         *HolidayDayResponse `json:"holiday"`
	WorkedOnHoliday bool                `json:"workedOnHoliday"`
}

type Pagination struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
	Total  int `json:"total"`
}

// HistoryResponse — check the literal order in history-service.ts before building it.
type HistoryResponse struct {
	StartDate           string               `json:"startDate"`
	EndDate             string               `json:"endDate"`
	TotalWorkedMinutes  int                  `json:"totalWorkedMinutes"`
	TotalBalanceMinutes int                  `json:"totalBalanceMinutes"`
	HourBankMinutes     int                  `json:"hourBankMinutes"`
	WorkedDayTotals     WorkedDayTotals      `json:"workedDayTotals"`
	Days                []HistoryDayResponse `json:"days"`
	Pagination          Pagination           `json:"pagination"`
}

type HourBankRecalculationResponse struct {
	PreviousHourBankMinutes int `json:"previousHourBankMinutes"`
	HourBankMinutes         int `json:"hourBankMinutes"`
}

type OutsideScheduleWorkDayResponse struct {
	Date          string            `json:"date"`
	WorkedMinutes int               `json:"workedMinutes"`
	WorkLogs      []WorkLogResponse `json:"workLogs"`
}

type OutsideScheduleWorkDaysResponse struct {
	Days       []OutsideScheduleWorkDayResponse `json:"days"`
	Pagination Pagination                       `json:"pagination"`
}

type HolidayDayResponse struct {
	HolidayID string `json:"holidayId"`
	// Date this entry falls on; differs from HolidayDate when the day off was moved or bridged.
	Date            string         `json:"date"`
	HolidayDate     string         `json:"holidayDate"`
	Name            string         `json:"name"`
	Scope           HolidayScope   `json:"scope"`
	Source          HolidaySource  `json:"source"`
	SubdivisionCode *string        `json:"subdivisionCode"`
	DayOff          bool           `json:"dayOff"`
	Kind            HolidayDayKind `json:"kind"`
	// Rule that decided DayOff, or nil when the scope default applied.
	RuleID           *string `json:"ruleId"`
	RuleObservedDate *string `json:"ruleObservedDate"`
	RuleBridgeDate   *string `json:"ruleBridgeDate"`
}

type HolidayRuleResponse struct {
	ID            string  `json:"id"`
	HolidayID     string  `json:"holidayId"`
	HolidayDate   string  `json:"holidayDate"`
	HolidayName   string  `json:"holidayName"`
	UserID        *string `json:"userId"`
	UserName      *string `json:"userName"`
	DayOff        bool    `json:"dayOff"`
	ObservedDate  *string `json:"observedDate"`
	BridgeDate    *string `json:"bridgeDate"`
	Notes         *string `json:"notes"`
	CreatedByName string  `json:"createdByName"`
	CreatedAt     string  `json:"createdAt"`
	UpdatedAt     string  `json:"updatedAt"`
}

type HolidayCalendarResponse struct {
	StartDate string               `json:"startDate"`
	EndDate   string               `json:"endDate"`
	Days      []HolidayDayResponse `json:"days"`
}

type HolidaySyncResponse struct {
	Year         int    `json:"year"`
	CountryCode  string `json:"countryCode"`
	HolidayCount int    `json:"holidayCount"`
	SyncedAt     string `json:"syncedAt"`
}

// HolidayCalendarDay is one date of a holiday calendar, which may not be the date of the holiday
// that caused it (HolidayCalendarDay in shared/holiday-calendar.ts). It lives here so contracts can
// build responses without importing holidaycal; holidaycal.Day is an alias.
type HolidayCalendarDay struct {
	Date             string
	Holiday          Holiday
	DayOff           bool
	Kind             HolidayDayKind
	RuleID           *string
	RuleObservedDate *string
	RuleBridgeDate   *string
}

// HolidayResponse ports holidayResponse(day).
func HolidayResponse(day HolidayCalendarDay) HolidayDayResponse {
	return HolidayDayResponse{
		HolidayID:        day.Holiday.ID,
		Date:             day.Date,
		HolidayDate:      day.Holiday.Date,
		Name:             day.Holiday.Name,
		Scope:            day.Holiday.Scope,
		Source:           day.Holiday.Source,
		SubdivisionCode:  day.Holiday.SubdivisionCode,
		DayOff:           day.DayOff,
		Kind:             day.Kind,
		RuleID:           day.RuleID,
		RuleObservedDate: day.RuleObservedDate,
		RuleBridgeDate:   day.RuleBridgeDate,
	}
}

// HolidayResponsePtr maps a nullable calendar day (calendar.DayOn) to a nullable response.
func HolidayResponsePtr(day *HolidayCalendarDay) *HolidayDayResponse {
	if day == nil {
		return nil
	}
	response := HolidayResponse(*day)
	return &response
}

// WorkLogToResponse ports workLogResponse(log).
func WorkLogToResponse(log WorkLog) WorkLogResponse {
	var closeReason *string
	if log.CloseReason != nil {
		value := string(*log.CloseReason)
		closeReason = &value
	}
	return WorkLogResponse{ID: log.ID, EntryAt: ISO(log.EntryAt), ExitAt: ISOPtr(log.ExitAt), CloseReason: closeReason}
}

// WorkLogResponses maps a slice, always returning a non-nil slice.
func WorkLogResponses(logs []WorkLog) []WorkLogResponse {
	result := make([]WorkLogResponse, 0, len(logs))
	for _, log := range logs {
		result = append(result, WorkLogToResponse(log))
	}
	return result
}
