package httpapi_test

import (
	"net/http"
	"testing"
	"time"

	"controle-horas/backend-go/internal/timeutil"
)

// lastWorkday is the most recent Monday-Friday before today (in São Paulo), as YYYY-MM-DD.
func lastWorkday() string {
	day := time.Now().In(timeutil.SaoPaulo).AddDate(0, 0, -1)
	for day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
		day = day.AddDate(0, 0, -1)
	}
	return day.Format("2006-01-02")
}

func tokenOf(t *testing.T, handler http.Handler, email string) string {
	t.Helper()
	recorder := loginMobile(t, handler, email)
	if recorder.Code != http.StatusOK {
		t.Fatalf("login %s: %d %s", email, recorder.Code, recorder.Body.String())
	}
	return jsonObject(t, decodeEnvelope(t, recorder).Data)["token"].(string)
}

func TestHTTP_JustificationFlow(t *testing.T) {
	handler := newServer(t).handler
	adminToken, _, _ := registerMobile(t, handler, "just-admin@example.com")
	setSchedule(t, handler, adminToken)
	schedule := map[string]any{
		"standardEntryTime": "08:00", "standardExitTime": "17:00", "lunchEnabled": true, "lunchDurationMinutes": 60,
		"workDays": []string{"MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY"}, "workStartDate": "2020-01-01",
	}
	withManager := func(managerID string) map[string]any {
		extra := map[string]any{"managerId": managerID}
		for key, value := range schedule {
			extra[key] = value
		}
		return extra
	}
	managerID := createUser(t, handler, adminToken, "just-manager@example.com", "MANAGER", schedule)
	createUser(t, handler, adminToken, "just-outsider@example.com", "MANAGER", schedule)
	createUser(t, handler, adminToken, "just-employee@example.com", "USER", withManager(managerID))
	managerToken := tokenOf(t, handler, "just-manager@example.com")
	outsiderToken := tokenOf(t, handler, "just-outsider@example.com")
	employeeToken := tokenOf(t, handler, "just-employee@example.com")
	date := lastWorkday()
	body := map[string]any{"date": date, "text": "consulta médica", "requestedMinutes": 240}

	created := do(t, handler, http.MethodPost, "/api/users/me/justifications", body, authHeader(employeeToken))
	if created.Code != http.StatusCreated {
		t.Fatalf("create %d %s", created.Code, created.Body.String())
	}
	item := jsonObject(t, decodeEnvelope(t, created).Data)
	if item["status"] != "PENDING" || item["approvedMinutes"] != nil {
		t.Fatalf("created %+v", item)
	}
	id := item["id"].(string)

	if duplicate := do(t, handler, http.MethodPost, "/api/users/me/justifications", body, authHeader(employeeToken)); duplicate.Code != http.StatusConflict {
		t.Fatalf("duplicate %d", duplicate.Code)
	}
	if invalid := do(t, handler, http.MethodPost, "/api/users/me/justifications", map[string]any{"date": date}, authHeader(employeeToken)); invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid body %d", invalid.Code)
	}

	approvePath := "/api/justifications/" + id + "/approve"
	for name, token := range map[string]string{"employee": employeeToken, "manager outside the team": outsiderToken} {
		if forbidden := do(t, handler, http.MethodPost, approvePath, map[string]any{"approvedMinutes": 60}, authHeader(token)); forbidden.Code != http.StatusForbidden {
			t.Fatalf("%s approve %d", name, forbidden.Code)
		}
	}
	if pending := do(t, handler, http.MethodGet, "/api/justifications/pending", nil, authHeader(employeeToken)); pending.Code != http.StatusForbidden {
		t.Fatalf("employee queue %d", pending.Code)
	}
	queue := do(t, handler, http.MethodGet, "/api/justifications/pending", nil, authHeader(managerToken))
	if queue.Code != http.StatusOK || len(jsonArray(t, decodeEnvelope(t, queue).Data)) != 1 {
		t.Fatalf("manager queue %d %s", queue.Code, queue.Body.String())
	}
	if empty := do(t, handler, http.MethodGet, "/api/justifications/pending", nil, authHeader(outsiderToken)); len(jsonArray(t, decodeEnvelope(t, empty).Data)) != 0 {
		t.Fatalf("outsider must see an empty queue: %s", empty.Body.String())
	}

	approved := do(t, handler, http.MethodPost, approvePath, map[string]any{"approvedMinutes": 120}, authHeader(managerToken))
	if approved.Code != http.StatusOK {
		t.Fatalf("approve %d %s", approved.Code, approved.Body.String())
	}
	decided := jsonObject(t, decodeEnvelope(t, approved).Data)
	if decided["status"] != "APPROVED" || decided["approvedMinutes"] != float64(120) || decided["requestedMinutes"] != float64(240) {
		t.Fatalf("decided %+v", decided)
	}
	if again := do(t, handler, http.MethodPost, approvePath, map[string]any{"approvedMinutes": 120}, authHeader(managerToken)); again.Code != http.StatusConflict {
		t.Fatalf("second decision %d", again.Code)
	}

	history := do(t, handler, http.MethodGet, "/api/history?startDate="+date+"&endDate="+date, nil, authHeader(employeeToken))
	days := jsonObject(t, decodeEnvelope(t, history).Data)["days"].([]any)
	if history.Code != http.StatusOK || len(days) != 1 {
		t.Fatalf("history %d %s", history.Code, history.Body.String())
	}
	day := days[0].(map[string]any)
	if day["creditedMinutes"] != float64(120) || day["balanceMinutes"] != float64(-360) {
		t.Fatalf("credited day %+v", day)
	}

	// A rejected request can be sent again for the same date.
	otherDay := time.Now().In(timeutil.SaoPaulo).AddDate(0, 0, -30).Format("2006-01-02")
	for otherDay != "" {
		parsed, _ := time.Parse("2006-01-02", otherDay)
		if parsed.Weekday() != time.Saturday && parsed.Weekday() != time.Sunday {
			break
		}
		otherDay = parsed.AddDate(0, 0, -1).Format("2006-01-02")
	}
	second := do(t, handler, http.MethodPost, "/api/users/me/justifications", map[string]any{"date": otherDay, "text": "atestado", "requestedMinutes": 60}, authHeader(employeeToken))
	secondID := jsonObject(t, decodeEnvelope(t, second).Data)["id"].(string)
	if rejected := do(t, handler, http.MethodPost, "/api/justifications/"+secondID+"/reject", map[string]any{"note": "sem comprovante"}, authHeader(managerToken)); rejected.Code != http.StatusOK {
		t.Fatalf("reject %d %s", rejected.Code, rejected.Body.String())
	}
	if resend := do(t, handler, http.MethodPost, "/api/users/me/justifications", map[string]any{"date": otherDay, "text": "atestado anexado", "requestedMinutes": 60}, authHeader(employeeToken)); resend.Code != http.StatusCreated {
		t.Fatalf("resend after rejection %d %s", resend.Code, resend.Body.String())
	}
	own := do(t, handler, http.MethodGet, "/api/users/me/justifications", nil, authHeader(employeeToken))
	if got := len(jsonArray(t, decodeEnvelope(t, own).Data)); own.Code != http.StatusOK || got != 3 {
		t.Fatalf("own list %d items %s", got, own.Body.String())
	}

	// The root admin has nobody above: approved at once, decided by themselves.
	auto := do(t, handler, http.MethodPost, "/api/users/me/justifications", body, authHeader(adminToken))
	autoItem := jsonObject(t, decodeEnvelope(t, auto).Data)
	if auto.Code != http.StatusCreated || autoItem["status"] != "APPROVED" || autoItem["decidedById"] != autoItem["userId"] {
		t.Fatalf("root admin %d %+v", auto.Code, autoItem)
	}
}
