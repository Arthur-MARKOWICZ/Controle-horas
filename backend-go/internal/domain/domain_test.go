package domain

import (
	"reflect"
	"testing"
	"time"
)

func mustParse(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func pointer[T any](value T) *T { return &value }

func TestISOMatchesJavaScriptToISOString(t *testing.T) {
	cases := []struct{ input, want string }{
		{"2026-07-14T11:30:00Z", "2026-07-14T11:30:00.000Z"},
		{"2026-07-14T08:30:00-03:00", "2026-07-14T11:30:00.000Z"},
		{"2026-07-14T11:30:00.123456789Z", "2026-07-14T11:30:00.123Z"},
		{"2026-07-14T11:30:00.999999Z", "2026-07-14T11:30:00.999Z"},
		{"2018-11-04T00:30:00-02:00", "2018-11-04T02:30:00.000Z"},
		{"0001-01-01T00:00:00Z", "0001-01-01T00:00:00.000Z"},
	}
	for _, testCase := range cases {
		if got := ISO(mustParse(t, testCase.input)); got != testCase.want {
			t.Errorf("ISO(%s) = %s, want %s", testCase.input, got, testCase.want)
		}
	}
}

func TestISOPtrKeepsNull(t *testing.T) {
	if ISOPtr(nil) != nil {
		t.Fatal("nil must stay nil")
	}
	instant := mustParse(t, "2026-07-14T11:30:00Z")
	if *ISOPtr(&instant) != "2026-07-14T11:30:00.000Z" {
		t.Fatal("unexpected ISOPtr value")
	}
}

func TestTruncateMillis(t *testing.T) {
	instant := mustParse(t, "2026-07-14T11:30:00.123987Z")
	if got := TruncateMillis(instant); !got.Equal(mustParse(t, "2026-07-14T11:30:00.123Z")) {
		t.Fatalf("got %v", got)
	}
	if TruncateMillisPtr(nil) != nil {
		t.Fatal("nil must stay nil")
	}
}

func TestNormalizeWorkDays(t *testing.T) {
	cases := []struct {
		name  string
		input *string
		want  []WorkDay
	}{
		{"null", nil, []WorkDay{}},
		{"empty", pointer(""), []WorkDay{}},
		{"valid", pointer("MONDAY,FRIDAY"), []WorkDay{Monday, Friday}},
		{"drops unknown and untrimmed", pointer("MONDAY, TUESDAY,FUNDAY,SUNDAY"), []WorkDay{Monday, Sunday}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := NormalizeWorkDays(testCase.input)
			if got == nil || !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("got %#v, want %#v", got, testCase.want)
			}
		})
	}
	if JoinWorkDays([]WorkDay{Monday, Tuesday}) != "MONDAY,TUESDAY" || JoinWorkDays(nil) != "" {
		t.Fatal("JoinWorkDays mismatch")
	}
}

func TestEnumPredicates(t *testing.T) {
	if !IsUserRole("MANAGER") || IsUserRole("manager") || !IsCloseReason("LUNCH") || IsCloseReason("") || !IsWorkDay("SUNDAY") {
		t.Fatal("enum predicate mismatch")
	}
}

func TestEnvelopeSerializesLikeTheTypeScriptAPI(t *testing.T) {
	body, err := MarshalJSON(OK("Done <ok> & fine", map[string]int{"value": 1}))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"success":true,"message":"Done <ok> & fine","data":{"value":1}}` {
		t.Fatalf("got %s", body)
	}
	body, _ = MarshalJSON(Fail("User not found"))
	if string(body) != `{"success":false,"message":"User not found","data":null}` {
		t.Fatalf("got %s", body)
	}
}

func TestWorkLogResponse(t *testing.T) {
	open := WorkLog{ID: "1", EntryAt: mustParse(t, "2026-07-14T11:00:00Z")}
	body, _ := MarshalJSON(WorkLogToResponse(open))
	if string(body) != `{"id":"1","entryAt":"2026-07-14T11:00:00.000Z","exitAt":null,"closeReason":null}` {
		t.Fatalf("got %s", body)
	}
	exit := mustParse(t, "2026-07-14T15:00:00.5Z")
	closed := WorkLog{ID: "2", EntryAt: open.EntryAt, ExitAt: &exit, CloseReason: pointer(CloseLunch)}
	body, _ = MarshalJSON(WorkLogToResponse(closed))
	if string(body) != `{"id":"2","entryAt":"2026-07-14T11:00:00.000Z","exitAt":"2026-07-14T15:00:00.500Z","closeReason":"LUNCH"}` {
		t.Fatalf("got %s", body)
	}
	body, _ = MarshalJSON(WorkLogResponses(nil))
	if string(body) != `[]` {
		t.Fatalf("empty list must serialize as [], got %s", body)
	}
}

func TestHolidayResponse(t *testing.T) {
	day := HolidayCalendarDay{
		Date: "2026-09-08", DayOff: true, Kind: KindObserved, RuleID: pointer("rule-1"), RuleObservedDate: pointer("2026-09-08"),
		Holiday: Holiday{ID: "h1", Date: "2026-09-07", Name: "Independência", Scope: ScopeNational, Source: SourceNager, CountryCode: "BR"},
	}
	body, _ := MarshalJSON(HolidayResponse(day))
	want := `{"holidayId":"h1","date":"2026-09-08","holidayDate":"2026-09-07","name":"Independência","scope":"NATIONAL","source":"NAGER",` +
		`"subdivisionCode":null,"dayOff":true,"kind":"OBSERVED","ruleId":"rule-1","ruleObservedDate":"2026-09-08","ruleBridgeDate":null}`
	if string(body) != want {
		t.Fatalf("got  %s\nwant %s", body, want)
	}
	if HolidayResponsePtr(nil) != nil || HolidayResponsePtr(&day).HolidayID != "h1" {
		t.Fatal("HolidayResponsePtr mismatch")
	}
}

func TestDashboardFieldNamesAndOrder(t *testing.T) {
	body, _ := MarshalJSON(DashboardResponse{Date: "2026-07-14", WorkDays: []WorkDay{}, NextAction: NextEntry, WorkLogs: []WorkLogResponse{}})
	want := `{"date":"2026-07-14","workStartDate":null,"dailyWorkloadMinutes":0,"standardEntryTime":null,"standardExitTime":null,` +
		`"lunchEnabled":false,"lunchDurationMinutes":0,"workDays":[],"nextAction":"ENTRY","expectedExitAt":null,` +
		`"workedMinutesToday":0,"pausedMinutesToday":0,"balanceMinutesToday":0,"creditedMinutesToday":0,"hourBankMinutes":0,"workLogs":[],` +
		`"scheduleConfigured":false,"holiday":null,"workedOnHoliday":false}`
	if string(body) != want {
		t.Fatalf("got  %s\nwant %s", body, want)
	}
}

func TestHistoryFieldNames(t *testing.T) {
	body, _ := MarshalJSON(HistoryResponse{StartDate: "a", EndDate: "b", Days: []HistoryDayResponse{}, Pagination: Pagination{Limit: 90}})
	want := `{"startDate":"a","endDate":"b","totalWorkedMinutes":0,"totalBalanceMinutes":0,"hourBankMinutes":0,` +
		`"workedDayTotals":{"total":0,"inSchedule":0,"outsideSchedule":0},"days":[],"pagination":{"limit":90,"offset":0,"total":0}}`
	if string(body) != want {
		t.Fatalf("got  %s\nwant %s", body, want)
	}
}
