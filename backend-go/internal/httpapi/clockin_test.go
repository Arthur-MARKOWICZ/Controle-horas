package httpapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"controle-horas/backend-go/internal/auth"
	"controle-horas/backend-go/internal/ids"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/worklogs"
)

func TestHTTP_HealthReadyAndUnknownRoute(t *testing.T) {
	handler := newServer(t).handler
	for _, path := range []string{"/health", "/actuator/health", "/ready"} {
		recorder := do(t, handler, http.MethodGet, path, nil, nil)
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, recorder.Code, recorder.Body.String())
		}
		if recorder.Header().Get("Content-Type") != "application/json; charset=utf-8" {
			t.Fatalf("%s content-type", path)
		}
		if recorder.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("%s missing helmet header", path)
		}
		var body map[string]string
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil || body["status"] != "UP" {
			t.Fatalf("%s body %s", path, recorder.Body.String())
		}
	}
	missing := do(t, handler, http.MethodGet, "/nope?x=1", nil, nil)
	env := decodeEnvelope(t, missing)
	if missing.Code != http.StatusNotFound || env.Success || env.Message != "Route GET:/nope?x=1 not found" {
		t.Fatalf("404: %d %+v", missing.Code, env)
	}
	docs := do(t, handler, http.MethodGet, "/v3/api-docs", nil, nil)
	if docs.Code != http.StatusOK {
		t.Fatalf("openapi %d", docs.Code)
	}
	redirect := do(t, handler, http.MethodGet, "/swagger-ui.html", nil, nil)
	if redirect.Code != http.StatusFound || redirect.Header().Get("Location") != "/swagger-ui/" {
		t.Fatalf("swagger redirect %d %s", redirect.Code, redirect.Header().Get("Location"))
	}
}

func TestHTTP_RegisterCookieClockInAndDashboard(t *testing.T) {
	handler := newServer(t).handler
	register := do(t, handler, http.MethodPost, "/api/auth/register", map[string]string{
		"name": "Web User", "email": "web-clock@example.com", "password": testPassword,
	}, nil)
	if register.Code != http.StatusCreated {
		t.Fatalf("register %d %s", register.Code, register.Body.String())
	}
	env := decodeEnvelope(t, register)
	if env.Message != "User registered successfully" {
		t.Fatalf("message %q", env.Message)
	}
	session := jsonObject(t, env.Data)
	if _, exists := session["refreshToken"]; exists {
		t.Fatal("web register must omit refreshToken")
	}
	setCookie := register.Header().Get("Set-Cookie")
	if setCookie == "" || !containsAll(setCookie, "HttpOnly", "SameSite=Strict", "Path=/api/auth") {
		t.Fatalf("cookie %q", setCookie)
	}
	token := session["token"].(string)
	setSchedule(t, handler, token)

	actions := []struct {
		path, message string
	}{
		{"/api/work-logs/entry", "Entry registered successfully"},
		{"/api/work-logs/pause", "Pause registered successfully"},
		{"/api/work-logs/resume", "Resume registered successfully"},
		{"/api/work-logs/lunch", "Lunch registered successfully"},
		{"/api/work-logs/resume", "Resume registered successfully"},
		{"/api/work-logs/exit", "Exit registered successfully"},
	}
	for _, action := range actions {
		recorder := do(t, handler, http.MethodPost, action.path, nil, authHeader(token))
		got := decodeEnvelope(t, recorder)
		if recorder.Code != http.StatusOK || got.Message != action.message {
			t.Fatalf("%s: %d %q", action.path, recorder.Code, got.Message)
		}
		keys := jsonKeys(got.Data)
		want := []string{
			"date", "workStartDate", "dailyWorkloadMinutes", "standardEntryTime", "standardExitTime",
			"lunchEnabled", "lunchDurationMinutes", "workDays", "nextAction", "expectedExitAt",
			"workedMinutesToday", "pausedMinutesToday", "balanceMinutesToday", "creditedMinutesToday", "hourBankMinutes",
			"workLogs", "scheduleConfigured", "holiday", "workedOnHoliday",
		}
		if !equalStrings(keys, want) {
			t.Fatalf("%s keys %v", action.path, keys)
		}
	}
	dashboard := do(t, handler, http.MethodGet, "/api/dashboard/today", nil, authHeader(token))
	if dashboard.Code != http.StatusOK || decodeEnvelope(t, dashboard).Message != "Dashboard retrieved successfully" {
		t.Fatalf("dashboard %d %s", dashboard.Code, dashboard.Body.String())
	}
	date := todaySaoPaulo()
	history := do(t, handler, http.MethodGet, "/api/history?startDate="+date+"&endDate="+date, nil, authHeader(token))
	if history.Code != http.StatusOK {
		t.Fatalf("history %d %s", history.Code, history.Body.String())
	}
	days, _ := jsonObject(t, decodeEnvelope(t, history).Data)["days"].([]any)
	if len(days) != 1 {
		t.Fatalf("history days %d", len(days))
	}
}

func TestHTTP_ConcurrentEntriesOneSuccess(t *testing.T) {
	handler := newServer(t).handler
	token, _, _ := registerMobile(t, handler, "race@example.com")
	const workers = 30
	codes := make([]int, workers)
	var wait sync.WaitGroup
	wait.Add(workers)
	for i := 0; i < workers; i++ {
		go func(index int) {
			defer wait.Done()
			recorder := do(t, handler, http.MethodPost, "/api/work-logs/entry", nil, authHeader(token))
			codes[index] = recorder.Code
		}(i)
	}
	wait.Wait()
	ok, conflict := 0, 0
	for _, code := range codes {
		switch code {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict++
		}
	}
	if ok != 1 || conflict != workers-1 {
		t.Fatalf("codes ok=%d conflict=%d all=%v", ok, conflict, codes)
	}
}

func TestHTTP_WorkLogRaceMessagesOverHTTP(t *testing.T) {
	fx := newServer(t)
	handler, db := fx.handler, fx.db
	token, _, userID := registerMobile(t, handler, "order@example.com")
	testutil.InsertWorkLog(t, db, testutil.WorkLogParams{
		UserID: userID, EntryAt: testutil.MustTime("2026-07-14T11:00:00Z"),
		ExitAt: testutil.Ptr(time.Now().UTC().Add(2 * time.Hour)),
	})
	entry := do(t, handler, http.MethodPost, "/api/work-logs/entry", nil, authHeader(token))
	env := decodeEnvelope(t, entry)
	if entry.Code != http.StatusConflict || env.Message != worklogs.MessageEntryBeforePreviousExit {
		t.Fatalf("entry-before-exit: %d %q", entry.Code, env.Message)
	}

	token, _, userID = registerMobile(t, handler, "exit-order@example.com")
	testutil.InsertWorkLog(t, db, testutil.WorkLogParams{
		UserID: userID, EntryAt: time.Now().UTC().Add(2 * time.Hour),
	})
	exit := do(t, handler, http.MethodPost, "/api/work-logs/exit", nil, authHeader(token))
	env = decodeEnvelope(t, exit)
	if exit.Code != http.StatusConflict || env.Message != worklogs.MessageExitBeforeOpenEntry {
		t.Fatalf("exit-before-entry: %d %q", exit.Code, env.Message)
	}
}

func TestHTTP_TokenFailures(t *testing.T) {
	fx := newServer(t)
	handler, cfg := fx.handler, fx.cfg
	missing := do(t, handler, http.MethodGet, "/api/users/me", nil, nil)
	env := decodeEnvelope(t, missing)
	if missing.Code != http.StatusUnauthorized || env.Message != "Authentication is required" {
		t.Fatalf("missing: %d %q", missing.Code, env.Message)
	}
	invalid := do(t, handler, http.MethodGet, "/api/users/me", nil, authHeader("not-a-jwt"))
	env = decodeEnvelope(t, invalid)
	if invalid.Code != http.StatusUnauthorized || env.Message != auth.MessageAccessInvalid {
		t.Fatalf("invalid: %d %q", invalid.Code, env.Message)
	}
	token, _, userID := registerMobile(t, handler, "denylist@example.com")
	codec := auth.NewCodec(cfg.JWTAccessSecret)
	expired, err := codec.Sign(auth.TokenPayload{Subject: userID, ID: ids.New(), Type: auth.TokenAccess}, time.Now().Add(-2*time.Hour), 60)
	if err != nil {
		t.Fatal(err)
	}
	expiredRec := do(t, handler, http.MethodGet, "/api/users/me", nil, authHeader(expired))
	env = decodeEnvelope(t, expiredRec)
	if expiredRec.Code != http.StatusUnauthorized || env.Message != auth.MessageAccessInvalid {
		t.Fatalf("expired: %d %q", expiredRec.Code, env.Message)
	}
	logout := do(t, handler, http.MethodPost, "/api/auth/mobile/logout", map[string]string{}, authHeader(token))
	if logout.Code != http.StatusOK {
		t.Fatalf("logout %d", logout.Code)
	}
	denied := do(t, handler, http.MethodGet, "/api/users/me", nil, authHeader(token))
	env = decodeEnvelope(t, denied)
	if denied.Code != http.StatusUnauthorized || env.Message != auth.MessageAccessInvalid {
		t.Fatalf("denylisted: %d %q", denied.Code, env.Message)
	}
}

func TestHTTP_MobileRefreshAndWebRefreshCookie(t *testing.T) {
	handler := newServer(t).handler
	_, refresh, _ := registerMobile(t, handler, "mobile-refresh@example.com")
	rotated := do(t, handler, http.MethodPost, "/api/auth/mobile/refresh", map[string]string{"refreshToken": refresh}, nil)
	if rotated.Code != http.StatusOK || decodeEnvelope(t, rotated).Message != "Session refreshed successfully" {
		t.Fatalf("mobile refresh %d %s", rotated.Code, rotated.Body.String())
	}
	reuse := do(t, handler, http.MethodPost, "/api/auth/mobile/refresh", map[string]string{"refreshToken": refresh}, nil)
	if reuse.Code != http.StatusUnauthorized {
		t.Fatalf("reuse %d", reuse.Code)
	}

	register := do(t, handler, http.MethodPost, "/api/auth/register", map[string]string{
		"name": "Cookie User", "email": "cookie-refresh@example.com", "password": testPassword,
	}, nil)
	header := http.Header{}
	header.Set("Cookie", cookieHeader(register))
	refreshed := do(t, handler, http.MethodPost, "/api/auth/refresh", nil, header)
	if refreshed.Code != http.StatusOK {
		t.Fatalf("web refresh %d %s", refreshed.Code, refreshed.Body.String())
	}
	if jsonObject(t, decodeEnvelope(t, refreshed).Data)["refreshToken"] != nil {
		t.Fatal("web refresh must omit refreshToken")
	}
	logout := do(t, handler, http.MethodPost, "/api/auth/logout", nil, header)
	if logout.Code != http.StatusOK {
		t.Fatalf("logout %d", logout.Code)
	}
	cleared := logout.Header().Get("Set-Cookie")
	if cleared == "" || !containsAll(cleared, "Max-Age=0") {
		t.Fatalf("clear cookie %q", cleared)
	}
}

func TestHTTP_RateLimitLogin(t *testing.T) {
	handler := newServer(t).handler
	var recorderCode int
	var body envelope
	for attempt := 0; attempt < 11; attempt++ {
		recorder := do(t, handler, http.MethodPost, "/api/auth/login", map[string]string{
			"email": "rate-limit@example.com", "password": "wrong",
		}, nil)
		recorderCode = recorder.Code
		body = decodeEnvelope(t, recorder)
	}
	if recorderCode != http.StatusTooManyRequests || body.Success || string(body.Data) != "null" {
		t.Fatalf("429: %d %+v", recorderCode, body)
	}
}

func containsAll(value string, parts ...string) bool {
	for _, part := range parts {
		if !strings.Contains(value, part) {
			return false
		}
	}
	return true
}

func equalStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
