package holidays_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidays"
	"controle-horas/backend-go/internal/testutil"
)

// Ports backend/tests/nager-holiday-provider.test.ts. Every case runs against httptest.Server:
// the real provider is never reached.

type recordedRequest struct {
	path   string
	accept string
}

func nagerServer(t *testing.T, status int, body string) (*httptest.Server, *[]recordedRequest) {
	t.Helper()
	requests := &[]recordedRequest{}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		*requests = append(*requests, recordedRequest{path: request.URL.Path, accept: request.Header.Get("Accept")})
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(status)
		fmt.Fprint(writer, body)
	}))
	t.Cleanup(server.Close)
	return server, requests
}

func fetch(t *testing.T, status int, body string) ([]holidays.ProvidedHoliday, error) {
	t.Helper()
	server, _ := nagerServer(t, status, body)
	return holidays.NewNagerProvider(server.URL, time.Second).FetchYear(context.Background(), 2026, "BR")
}

func TestNagerProvider_RequestsTheYearEndpointOfTheConfiguredCountry(t *testing.T) {
	server, requests := nagerServer(t, http.StatusOK, `[]`)
	result, err := holidays.NewNagerProvider(server.URL, time.Second).FetchYear(context.Background(), 2026, "BR")
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || len(result) != 0 {
		t.Fatalf("result %#v", result)
	}
	want := []recordedRequest{{path: "/api/v3/PublicHolidays/2026/BR", accept: "application/json"}}
	if !reflect.DeepEqual(*requests, want) {
		t.Fatalf("requests %+v", *requests)
	}
}

func TestNagerProvider_Mapping(t *testing.T) {
	cases := []struct {
		name string
		body string
		want []holidays.ProvidedHoliday
	}{
		{
			name: "maps a country wide holiday to a national entry",
			body: `[{"date":"2026-09-07","localName":"Independência do Brasil","name":"Independence Day","global":true,"counties":null}]`,
			want: []holidays.ProvidedHoliday{{
				Date: "2026-09-07", Name: "Independência do Brasil", ExternalKey: "Independence Day",
				SubdivisionCode: nil, Scope: domain.ScopeNational,
			}},
		},
		{
			name: "expands counties into one subdivision entry each",
			body: `[{"date":"2026-07-09","localName":"Revolução","name":"Revolution","global":false,"counties":["BR-SP","BR-RJ"]}]`,
			want: []holidays.ProvidedHoliday{
				{Date: "2026-07-09", Name: "Revolução", ExternalKey: "Revolution", SubdivisionCode: testutil.Ptr("BR-SP"), Scope: domain.ScopeSubdivision},
				{Date: "2026-07-09", Name: "Revolução", ExternalKey: "Revolution", SubdivisionCode: testutil.Ptr("BR-RJ"), Scope: domain.ScopeSubdivision},
			},
		},
		{
			name: "treats an entry without counties as national even when it is not flagged global",
			body: `[{"date":"2026-01-01","localName":"Confraternização","name":"New Year","global":false,"counties":null}]`,
			want: []holidays.ProvidedHoliday{{Date: "2026-01-01", Name: "Confraternização", ExternalKey: "New Year", Scope: domain.ScopeNational}},
		},
		{
			name: "falls back to the english name when the localised name is missing",
			body: `[{"date":"2026-01-01","name":"New Year","global":true}]`,
			want: []holidays.ProvidedHoliday{{Date: "2026-01-01", Name: "New Year", ExternalKey: "New Year", Scope: domain.ScopeNational}},
		},
		{
			name: "discards malformed entries instead of failing the whole year",
			body: `[{"date":"not-a-date","name":"Broken","global":true},{"date":"2026-01-01","name":"","global":true},` +
				`{"date":"2026-09-07","localName":"Válido","name":"Valid","global":true},` +
				`{"date":20260101,"name":"Numeric date"},{"date":"2026-01-01","name":42},"text",7,[1]]`,
			want: []holidays.ProvidedHoliday{{Date: "2026-09-07", Name: "Válido", ExternalKey: "Valid", Scope: domain.ScopeNational}},
		},
		{
			name: "ignores county codes that do not look like subdivisions",
			body: `[{"date":"2026-07-09","localName":"Estadual","name":"Regional","global":false,"counties":["nope","BR-SP",7]}]`,
			want: []holidays.ProvidedHoliday{{Date: "2026-07-09", Name: "Estadual", ExternalKey: "Regional", SubdivisionCode: testutil.Ptr("BR-SP"), Scope: domain.ScopeSubdivision}},
		},
		{
			name: "falls back to national when every county is invalid",
			body: `[{"date":"2026-07-09","localName":"Estadual","name":"Regional","global":false,"counties":["nope"]}]`,
			want: []holidays.ProvidedHoliday{{Date: "2026-07-09", Name: "Estadual", ExternalKey: "Regional", Scope: domain.ScopeNational}},
		},
		{
			name: "a global holiday ignores its counties",
			body: `[{"date":"2026-07-09","localName":"X","name":"Y","global":true,"counties":["BR-SP"]}]`,
			want: []holidays.ProvidedHoliday{{Date: "2026-07-09", Name: "X", ExternalKey: "Y", Scope: domain.ScopeNational}},
		},
		{
			name: "trims names and truncates them to 160 characters",
			body: `[{"date":"2026-07-09","localName":"  ` + strings.Repeat("é", 200) + `  ","name":"  Key  ","global":true}]`,
			want: []holidays.ProvidedHoliday{{Date: "2026-07-09", Name: strings.Repeat("é", 160), ExternalKey: "Key", Scope: domain.ScopeNational}},
		},
		{
			name: "falls back to the english name when the localised name is blank",
			body: `[{"date":"2026-07-09","localName":"   ","name":"Key","global":true}]`,
			want: []holidays.ProvidedHoliday{{Date: "2026-07-09", Name: "Key", ExternalKey: "Key", Scope: domain.ScopeNational}},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			result, err := fetch(t, http.StatusOK, testCase.body)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(result, testCase.want) {
				t.Fatalf("got  %+v\nwant %+v", result, testCase.want)
			}
		})
	}
}

func TestNagerProvider_LimitsEntriesPerYear(t *testing.T) {
	entries := make([]string, 0, 450)
	for index := range 450 {
		entries = append(entries, fmt.Sprintf(`{"date":"2026-01-01","name":"H%d","global":true}`, index))
	}
	result, err := fetch(t, http.StatusOK, "["+strings.Join(entries, ",")+"]")
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 400 {
		t.Fatalf("len %d", len(result))
	}
}

func TestNagerProvider_Failures(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		body    string
		message string
	}{
		{"reports a failing status as an external service error", http.StatusInternalServerError, `null`, "Holiday provider responded with status 500"},
		{"reports a non-array payload as an external service error", http.StatusOK, `{"unexpected":true}`, "Holiday provider returned an invalid payload"},
		{"reports invalid json as an external service error", http.StatusOK, `[{"date":`, "Holiday provider returned an invalid payload"},
		{"reports a null payload as an external service error", http.StatusOK, `null`, "Holiday provider returned an invalid payload"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := fetch(t, testCase.status, testCase.body)
			requireAppError(t, err, http.StatusBadGateway, testCase.message)
		})
	}
}

func TestNagerProvider_ReportsANetworkFailureAsAnExternalServiceError(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	url := server.URL
	server.Close()
	_, err := holidays.NewNagerProvider(url, time.Second).FetchYear(context.Background(), 2026, "BR")
	requireAppError(t, err, http.StatusBadGateway, "")
	if !strings.HasPrefix(err.Error(), "Holiday provider is unavailable: ") {
		t.Fatalf("message %q", err.Error())
	}
}

func TestNagerProvider_TimesOut(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		select {
		case <-release:
		case <-request.Context().Done():
		}
	}))
	t.Cleanup(func() { close(release); server.Close() })
	started := time.Now()
	_, err := holidays.NewNagerProvider(server.URL, 50*time.Millisecond).FetchYear(context.Background(), 2026, "BR")
	requireAppError(t, err, http.StatusBadGateway, "")
	if !strings.HasPrefix(err.Error(), "Holiday provider is unavailable: ") {
		t.Fatalf("message %q", err.Error())
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("took %v", elapsed)
	}
}
