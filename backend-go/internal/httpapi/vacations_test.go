package httpapi_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/timeutil"
)

// daysFromToday is a São Paulo civil date `offset` days from today.
func daysFromToday(offset int) string {
	return time.Now().In(timeutil.SaoPaulo).AddDate(0, 0, offset).Format("2006-01-02")
}

// workdayBefore is the closest Monday-Friday strictly before date.
func workdayBefore(date string) string {
	day, _ := time.Parse("2006-01-02", date)
	for {
		day = day.AddDate(0, 0, -1)
		if day.Weekday() != time.Saturday && day.Weekday() != time.Sunday {
			return day.Format("2006-01-02")
		}
	}
}

func TestHTTP_VacationRequestFlow(t *testing.T) {
	handler := newServer(t).handler
	adminToken, _, _ := registerMobile(t, handler, "vac-admin@example.com")
	setSchedule(t, handler, adminToken)
	schedule := map[string]any{
		"standardEntryTime": "08:00", "standardExitTime": "17:00", "lunchEnabled": true, "lunchDurationMinutes": 60,
		"workDays": []string{"MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY"}, "workStartDate": "2020-01-01",
	}
	managerID := createUser(t, handler, adminToken, "vac-manager@example.com", "MANAGER", schedule)
	createUser(t, handler, adminToken, "vac-outsider@example.com", "MANAGER", schedule)
	createUser(t, handler, adminToken, "vac-child-admin@example.com", "ADMIN", schedule)
	extra := map[string]any{"managerId": managerID}
	for key, value := range schedule {
		extra[key] = value
	}
	createUser(t, handler, adminToken, "vac-employee@example.com", "USER", extra)
	managerToken := tokenOf(t, handler, "vac-manager@example.com")
	outsiderToken := tokenOf(t, handler, "vac-outsider@example.com")
	childAdminToken := tokenOf(t, handler, "vac-child-admin@example.com")
	employeeToken := tokenOf(t, handler, "vac-employee@example.com")

	start, end := daysFromToday(10), daysFromToday(14)
	body := map[string]any{"startDate": start, "endDate": end, "note": "viagem"}

	created := do(t, handler, http.MethodPost, "/api/users/me/vacations", body, authHeader(employeeToken))
	if created.Code != http.StatusCreated {
		t.Fatalf("create %d %s", created.Code, created.Body.String())
	}
	item := jsonObject(t, decodeEnvelope(t, created).Data)
	if item["status"] != "PENDING" || item["decidedById"] != nil || item["startDate"] != start {
		t.Fatalf("created %+v", item)
	}
	id := item["id"].(string)

	t.Run("validation and overlap", func(t *testing.T) {
		overlapping := map[string]any{"startDate": daysFromToday(12), "endDate": daysFromToday(20)}
		if got := do(t, handler, http.MethodPost, "/api/users/me/vacations", overlapping, authHeader(employeeToken)); got.Code != http.StatusConflict {
			t.Fatalf("overlap %d", got.Code)
		}
		past := map[string]any{"startDate": daysFromToday(-1), "endDate": daysFromToday(3)}
		if got := do(t, handler, http.MethodPost, "/api/users/me/vacations", past, authHeader(employeeToken)); got.Code != http.StatusBadRequest {
			t.Fatalf("past start %d", got.Code)
		}
		inverted := map[string]any{"startDate": daysFromToday(30), "endDate": daysFromToday(25)}
		if got := do(t, handler, http.MethodPost, "/api/users/me/vacations", inverted, authHeader(employeeToken)); got.Code != http.StatusBadRequest {
			t.Fatalf("inverted %d", got.Code)
		}
		if got := do(t, handler, http.MethodPost, "/api/users/me/vacations", map[string]any{"startDate": start}, authHeader(employeeToken)); got.Code != http.StatusBadRequest {
			t.Fatalf("missing end %d", got.Code)
		}
	})

	t.Run("permissions follow the visibility", func(t *testing.T) {
		approve := "/api/vacations/" + id + "/approve"
		for name, token := range map[string]string{"employee": employeeToken, "manager outside the team": outsiderToken} {
			if got := do(t, handler, http.MethodPost, approve, nil, authHeader(token)); got.Code != http.StatusForbidden {
				t.Fatalf("%s approve %d", name, got.Code)
			}
		}
		if got := do(t, handler, http.MethodGet, "/api/vacations/pending", nil, authHeader(employeeToken)); got.Code != http.StatusForbidden {
			t.Fatalf("employee queue %d", got.Code)
		}
		queue := do(t, handler, http.MethodGet, "/api/vacations/pending", nil, authHeader(managerToken))
		if queue.Code != http.StatusOK || len(jsonArray(t, decodeEnvelope(t, queue).Data)) != 1 {
			t.Fatalf("manager queue %d %s", queue.Code, queue.Body.String())
		}
		if empty := do(t, handler, http.MethodGet, "/api/vacations/pending", nil, authHeader(outsiderToken)); len(jsonArray(t, decodeEnvelope(t, empty).Data)) != 0 {
			t.Fatalf("outsider queue %s", empty.Body.String())
		}
		if bad := do(t, handler, http.MethodPost, "/api/vacations/not-a-uuid/approve", nil, authHeader(managerToken)); bad.Code != http.StatusBadRequest {
			t.Fatalf("bad id %d", bad.Code)
		}
	})

	t.Run("approval, the calendar and cancellation", func(t *testing.T) {
		approved := do(t, handler, http.MethodPost, "/api/vacations/"+id+"/approve", nil, authHeader(managerToken))
		decided := jsonObject(t, decodeEnvelope(t, approved).Data)
		if approved.Code != http.StatusOK || decided["status"] != "APPROVED" || decided["decidedById"] == nil {
			t.Fatalf("approve %d %+v", approved.Code, decided)
		}
		if again := do(t, handler, http.MethodPost, "/api/vacations/"+id+"/reject", nil, authHeader(managerToken)); again.Code != http.StatusConflict {
			t.Fatalf("second decision %d", again.Code)
		}
		calendar := do(t, handler, http.MethodGet, "/api/holidays?startDate="+start+"&endDate="+end, nil, authHeader(employeeToken))
		days := jsonObject(t, decodeEnvelope(t, calendar).Data)["days"].([]any)
		if calendar.Code != http.StatusOK || len(days) != 5 {
			t.Fatalf("calendar %d %s", calendar.Code, calendar.Body.String())
		}
		first := days[0].(map[string]any)
		if first["kind"] != "VACATION" || first["name"] != "Férias" || first["dayOff"] != true {
			t.Fatalf("vacation day %+v", first)
		}
		if got := do(t, handler, http.MethodPost, "/api/vacations/"+id+"/cancel", nil, authHeader(outsiderToken)); got.Code != http.StatusForbidden {
			t.Fatalf("cancel by another user %d", got.Code)
		}
		cancelled := do(t, handler, http.MethodPost, "/api/vacations/"+id+"/cancel", nil, authHeader(employeeToken))
		if cancelled.Code != http.StatusOK || jsonObject(t, decodeEnvelope(t, cancelled).Data)["status"] != "CANCELLED" {
			t.Fatalf("cancel %d %s", cancelled.Code, cancelled.Body.String())
		}
		calendar = do(t, handler, http.MethodGet, "/api/holidays?startDate="+start+"&endDate="+end, nil, authHeader(employeeToken))
		if got := len(jsonObject(t, decodeEnvelope(t, calendar).Data)["days"].([]any)); got != 0 {
			t.Fatalf("a cancelled vacation left %d days in the calendar", got)
		}
		if again := do(t, handler, http.MethodPost, "/api/vacations/"+id+"/cancel", nil, authHeader(employeeToken)); again.Code != http.StatusConflict {
			t.Fatalf("cancel twice %d", again.Code)
		}
	})

	t.Run("a started period cannot be cancelled", func(t *testing.T) {
		today := map[string]any{"startDate": daysFromToday(0), "endDate": daysFromToday(2)}
		started := do(t, handler, http.MethodPost, "/api/users/me/vacations", today, authHeader(employeeToken))
		if started.Code != http.StatusCreated {
			t.Fatalf("create today %d %s", started.Code, started.Body.String())
		}
		startedID := jsonObject(t, decodeEnvelope(t, started).Data)["id"].(string)
		if got := do(t, handler, http.MethodPost, "/api/vacations/"+startedID+"/cancel", nil, authHeader(employeeToken)); got.Code != http.StatusBadRequest {
			t.Fatalf("cancel started %d", got.Code)
		}
	})

	t.Run("any admin is approved at once", func(t *testing.T) {
		for name, token := range map[string]string{"root admin": adminToken, "admin with a creator": childAdminToken} {
			response := do(t, handler, http.MethodPost, "/api/users/me/vacations", map[string]any{"startDate": daysFromToday(40), "endDate": daysFromToday(44)}, authHeader(token))
			got := jsonObject(t, decodeEnvelope(t, response).Data)
			if response.Code != http.StatusCreated || got["status"] != "APPROVED" || got["decidedById"] != got["userId"] {
				t.Fatalf("%s: %d %+v", name, response.Code, got)
			}
		}
	})
}

// A vacation in the past cannot be requested, so the effect on the balance is exercised by storing
// approved periods directly and reading the results the API computes.
func TestHTTP_VacationDayOffInTheCalculation(t *testing.T) {
	server := newServer(t)
	handler := server.handler
	adminToken, _, _ := registerMobile(t, handler, "vac-calc-admin@example.com")
	setSchedule(t, handler, adminToken)
	schedule := map[string]any{
		"standardEntryTime": "08:00", "standardExitTime": "17:00", "lunchEnabled": true, "lunchDurationMinutes": 60,
		"workDays": []string{"MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY"}, "workStartDate": "2020-01-01",
	}
	employeeID := createUser(t, handler, adminToken, "vac-calc-employee@example.com", "USER", schedule)
	employeeToken := tokenOf(t, handler, "vac-calc-employee@example.com")

	absent := lastWorkday()          // vacation APPROVED, no records
	worked := workdayBefore(absent)  // vacation APPROVED, with records
	pending := workdayBefore(worked) // vacation PENDING, no records
	insert := func(date, status string) {
		t.Helper()
		decided := "NULL, NULL"
		if status == "APPROVED" {
			decided = "'" + employeeID + "', NOW()"
		}
		if _, err := server.db.Exec(context.Background(), `INSERT INTO vacations
			(id, user_id, start_date, end_date, status, decided_by_id, decided_at)
			VALUES (gen_random_uuid(), $1, $2, $2, $3, `+decided+`)`, employeeID, date, status); err != nil {
			t.Fatal(err)
		}
	}
	dayOf := func(date string) map[string]any {
		t.Helper()
		response := do(t, handler, http.MethodGet, "/api/history?startDate="+date+"&endDate="+date, nil, authHeader(employeeToken))
		days := jsonObject(t, decodeEnvelope(t, response).Data)["days"].([]any)
		if response.Code != http.StatusOK || len(days) != 1 {
			t.Fatalf("history %s: %d %s", date, response.Code, response.Body.String())
		}
		return days[0].(map[string]any)
	}
	hourBank := func() float64 {
		t.Helper()
		response := do(t, handler, http.MethodGet, "/api/dashboard/today", nil, authHeader(employeeToken))
		return jsonObject(t, decodeEnvelope(t, response).Data)["hourBankMinutes"].(float64)
	}

	before := hourBank()
	if day := dayOf(absent); day["balanceMinutes"] != float64(-480) || day["holiday"] != nil {
		t.Fatalf("without vacation the day is an absence: %+v", day)
	}
	insert(pending, "PENDING")
	if day := dayOf(pending); day["balanceMinutes"] != float64(-480) || day["holiday"] != nil {
		t.Fatalf("a pending vacation must not change the day: %+v", day)
	}

	insert(absent, "APPROVED")
	day := dayOf(absent)
	holiday, _ := day["holiday"].(map[string]any)
	if day["balanceMinutes"] != float64(0) || day["workedOnHoliday"] != false || holiday["kind"] != "VACATION" || holiday["dayOff"] != true {
		t.Fatalf("an approved vacation day: %+v", day)
	}
	if after := hourBank(); after-before != 480 {
		t.Fatalf("hour bank changed by %v, want +480 (the absence is gone)", after-before)
	}

	t.Run("a justification on a vacation day has no deficit", func(t *testing.T) {
		response := do(t, handler, http.MethodPost, "/api/users/me/justifications", map[string]any{"date": absent, "text": "consulta", "requestedMinutes": 60}, authHeader(employeeToken))
		if response.Code != http.StatusBadRequest {
			t.Fatalf("justify vacation day %d %s", response.Code, response.Body.String())
		}
	})

	t.Run("work on a vacation day is extra time", func(t *testing.T) {
		insert(worked, "APPROVED")
		day, _ := time.ParseInLocation("2006-01-02", worked, timeutil.SaoPaulo)
		testutil.InsertWorkLog(t, server.db, testutil.WorkLogParams{
			UserID: employeeID, EntryAt: day.Add(9 * time.Hour), ExitAt: testutil.Ptr(day.Add(11 * time.Hour)),
		})
		got := dayOf(worked)
		if got["workedMinutes"] != float64(120) || got["balanceMinutes"] != float64(120) || got["workedOnHoliday"] != true {
			t.Fatalf("worked on vacation: %+v", got)
		}
	})
}
