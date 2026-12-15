package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"controle-horas/backend-go/internal/config"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidays"
	"controle-horas/backend-go/internal/httpapi"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/timeutil"
)

const testPassword = "Password123"

type stubHolidayProvider struct{}

func (stubHolidayProvider) FetchYear(_ context.Context, _ int, _ string) ([]holidays.ProvidedHoliday, error) {
	return []holidays.ProvidedHoliday{
		{Date: "2026-09-07", Name: "Independência do Brasil", ExternalKey: "Independence Day", Scope: domain.ScopeNational},
	}, nil
}

func testConfig() config.Config {
	return config.Config{
		DatabasePoolMax:               5,
		JWTAccessSecret:               "integration-access-secret-that-is-long-enough",
		JWTRefreshSecret:              "integration-refresh-secret-that-is-long-enough",
		JWTAccessTTLSeconds:           900,
		JWTRefreshTTLSeconds:          2_592_000,
		BcryptRounds:                  4,
		CookieSecure:                  false,
		CORSAllowedOrigins:            []string{},
		TimeZone:                      "America/Sao_Paulo",
		Port:                          8080,
		NodeEnv:                       "test",
		OpenAPIEnabled:                true,
		LogLevel:                      "silent",
		NagerBaseURL:                  "https://holidays.invalid",
		NagerTimeoutMs:                1_000,
		HolidaySyncRateLimitPerMinute: 1_000,
	}
}

type fixture struct {
	handler http.Handler
	db      *pgxpool.Pool
	cfg     config.Config
}

func newServer(t *testing.T) fixture {
	t.Helper()
	return newServerConfig(t, testConfig())
}

func newServerConfig(t *testing.T, cfg config.Config) fixture {
	t.Helper()
	db := testutil.NewDB(t)
	server, err := httpapi.New(cfg, db, httpapi.Options{
		Logger:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		HolidayProvider: stubHolidayProvider{},
	})
	if err != nil {
		t.Fatal(err)
	}
	return fixture{handler: server.Handler(), db: db, cfg: cfg}
}

type envelope struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func do(t *testing.T, handler http.Handler, method, path string, body any, header http.Header) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	request := httptest.NewRequest(method, path, reader)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, values := range header {
		for _, value := range values {
			request.Header.Add(name, value)
		}
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func authHeader(token string) http.Header {
	header := http.Header{}
	header.Set("Authorization", "Bearer "+token)
	return header
}

func decodeEnvelope(t *testing.T, recorder *httptest.ResponseRecorder) envelope {
	t.Helper()
	if contentType := recorder.Header().Get("Content-Type"); contentType != "application/json; charset=utf-8" {
		t.Fatalf("content-type %q", contentType)
	}
	var result envelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode %s: %v", recorder.Body.String(), err)
	}
	return result
}

func registerMobile(t *testing.T, handler http.Handler, email string) (token, refresh, userID string) {
	t.Helper()
	recorder := do(t, handler, http.MethodPost, "/api/auth/mobile/register", map[string]string{
		"name": email, "email": email, "password": testPassword,
	}, nil)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("register %s: %d %s", email, recorder.Code, recorder.Body.String())
	}
	var payload struct {
		Token        string `json:"token"`
		RefreshToken string `json:"refreshToken"`
		UserID       string `json:"userId"`
	}
	if err := json.Unmarshal(decodeEnvelope(t, recorder).Data, &payload); err != nil {
		t.Fatal(err)
	}
	return payload.Token, payload.RefreshToken, payload.UserID
}

func loginMobile(t *testing.T, handler http.Handler, email string) *httptest.ResponseRecorder {
	t.Helper()
	return do(t, handler, http.MethodPost, "/api/auth/mobile/login", map[string]string{
		"email": email, "password": testPassword,
	}, nil)
}

func jsonObject(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	var object map[string]any
	if err := json.Unmarshal(raw, &object); err != nil {
		t.Fatal(err)
	}
	return object
}

func jsonKeys(raw json.RawMessage) []string {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil
	}
	var keys []string
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return keys
		}
		keys = append(keys, key.(string))
		var skip any
		if err := decoder.Decode(&skip); err != nil {
			return keys
		}
	}
	return keys
}

func cookieHeader(recorder *httptest.ResponseRecorder) string {
	cookies := recorder.Result().Cookies()
	parts := make([]string, 0, len(cookies))
	for _, cookie := range cookies {
		if cookie.Value != "" {
			parts = append(parts, cookie.Name+"="+cookie.Value)
		}
	}
	return strings.Join(parts, "; ")
}

func setSchedule(t *testing.T, handler http.Handler, token string) {
	t.Helper()
	recorder := do(t, handler, http.MethodPut, "/api/users/me/daily-workload", map[string]any{
		"standardEntryTime": "08:00", "standardExitTime": "17:00", "lunchEnabled": true,
		"lunchDurationMinutes": 60, "workDays": []string{"MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY"},
	}, authHeader(token))
	if recorder.Code != http.StatusOK {
		t.Fatalf("schedule: %d %s", recorder.Code, recorder.Body.String())
	}
}

func createUser(t *testing.T, handler http.Handler, token, email, role string, extra map[string]any) string {
	t.Helper()
	payload := map[string]any{"name": email, "email": email, "password": testPassword, "role": role}
	for key, value := range extra {
		payload[key] = value
	}
	recorder := do(t, handler, http.MethodPost, "/api/users", payload, authHeader(token))
	if recorder.Code != http.StatusCreated {
		t.Fatalf("create %s: %d %s", email, recorder.Code, recorder.Body.String())
	}
	return jsonObject(t, decodeEnvelope(t, recorder).Data)["id"].(string)
}

func todaySaoPaulo() string {
	return time.Now().In(timeutil.SaoPaulo).Format("2006-01-02")
}

func httptestRequest(t *testing.T, method, path string, body []byte, header http.Header) *http.Request {
	t.Helper()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request := httptest.NewRequest(method, path, reader)
	for name, values := range header {
		for _, value := range values {
			request.Header.Add(name, value)
		}
	}
	return request
}

func httptestDo(t *testing.T, handler http.Handler, request *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func jsonArray(t *testing.T, raw json.RawMessage) []any {
	t.Helper()
	var items []any
	if err := json.Unmarshal(raw, &items); err != nil {
		t.Fatal(err)
	}
	return items
}
