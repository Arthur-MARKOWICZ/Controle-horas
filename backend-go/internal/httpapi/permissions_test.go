package httpapi_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"testing"
)

func TestHTTP_AdminWorkLogsAndHourBank(t *testing.T) {
	handler := newServer(t).handler
	adminToken, _, _ := registerMobile(t, handler, "adjustments-admin@example.com")
	childID := createUser(t, handler, adminToken, "adjustments-employee@example.com", "USER", nil)

	created := do(t, handler, http.MethodPost, "/api/users/"+childID+"/work-logs", map[string]string{
		"entryAt": "2026-07-13T11:00:00.000Z", "exitAt": "2026-07-13T20:00:00.000Z",
	}, authHeader(adminToken))
	if created.Code != http.StatusOK {
		t.Fatalf("create log %d %s", created.Code, created.Body.String())
	}
	data := jsonObject(t, decodeEnvelope(t, created).Data)
	if data["closeReason"] != "EXIT" || data["entryAt"] != "2026-07-13T11:00:00.000Z" {
		t.Fatalf("log %+v", data)
	}
	workLogID := data["id"].(string)

	overlap := do(t, handler, http.MethodPost, "/api/users/"+childID+"/work-logs", map[string]string{
		"entryAt": "2026-07-13T19:00:00.000Z", "exitAt": "2026-07-13T21:00:00.000Z",
	}, authHeader(adminToken))
	if overlap.Code != http.StatusConflict {
		t.Fatalf("overlap %d", overlap.Code)
	}

	recalculated := do(t, handler, http.MethodPost, "/api/users/"+childID+"/hour-bank/recalculate", nil, authHeader(adminToken))
	if recalculated.Code != http.StatusOK {
		t.Fatalf("hour bank %d %s", recalculated.Code, recalculated.Body.String())
	}

	employee := loginMobile(t, handler, "adjustments-employee@example.com")
	employeeToken := jsonObject(t, decodeEnvelope(t, employee).Data)["token"].(string)
	forbidden := do(t, handler, http.MethodPost, "/api/users/"+childID+"/work-logs", map[string]string{
		"entryAt": "2026-07-14T11:00:00.000Z", "exitAt": "2026-07-14T20:00:00.000Z",
	}, authHeader(employeeToken))
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("employee admin log %d", forbidden.Code)
	}
	hourBankForbidden := do(t, handler, http.MethodPost, "/api/users/"+childID+"/hour-bank/recalculate", nil, authHeader(employeeToken))
	if hourBankForbidden.Code != http.StatusForbidden {
		t.Fatalf("employee hour bank %d", hourBankForbidden.Code)
	}

	deleted := do(t, handler, http.MethodDelete, "/api/users/"+childID+"/work-logs/"+workLogID, nil, authHeader(adminToken))
	if deleted.Code != http.StatusOK {
		t.Fatalf("delete %d %s", deleted.Code, deleted.Body.String())
	}
}

func TestHTTP_ManagerHourBankAndImportExport(t *testing.T) {
	handler := newServer(t).handler
	adminToken, _, _ := registerMobile(t, handler, "hour-bank-admin@example.com")
	createUser(t, handler, adminToken, "hour-bank-manager@example.com", "MANAGER", nil)
	manager := loginMobile(t, handler, "hour-bank-manager@example.com")
	managerToken := jsonObject(t, decodeEnvelope(t, manager).Data)["token"].(string)
	employeeID := createUser(t, handler, managerToken, "hour-bank-employee@example.com", "USER", nil)

	recalculated := do(t, handler, http.MethodPost, "/api/users/"+employeeID+"/hour-bank/recalculate", nil, authHeader(managerToken))
	if recalculated.Code != http.StatusOK {
		t.Fatalf("manager hour bank %d %s", recalculated.Code, recalculated.Body.String())
	}
	worked := do(t, handler, http.MethodPost, "/api/users/"+employeeID+"/worked-days/recalculate", nil, authHeader(managerToken))
	if worked.Code != http.StatusOK {
		t.Fatalf("manager worked days %d %s", worked.Code, worked.Body.String())
	}

	csv := do(t, handler, http.MethodGet, "/api/migrations/template.csv", nil, authHeader(adminToken))
	if csv.Code != http.StatusOK || csv.Header().Get("Content-Type") != "text/csv" {
		t.Fatalf("csv template %d %s", csv.Code, csv.Header().Get("Content-Type"))
	}
	if disp := csv.Header().Get("Content-Disposition"); disp != `attachment; filename="work-logs-template.csv"` {
		t.Fatalf("csv disposition %q", disp)
	}
	xlsx := do(t, handler, http.MethodGet, "/api/migrations/template.xlsx", nil, authHeader(adminToken))
	if xlsx.Code != http.StatusOK || xlsx.Header().Get("Content-Type") != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
		t.Fatalf("xlsx template %d %s", xlsx.Code, xlsx.Header().Get("Content-Type"))
	}

	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	part, err := writer.CreateFormFile("file", "smoke.csv")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("email,date,entry_at,exit_at,close_reason\nhour-bank-employee@example.com,05/01/2026,08:00,17:00,EXIT\n"))
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptestRequest(t, http.MethodPost, "/api/migrations/import", buffer.Bytes(), authHeader(adminToken))
	request.Header.Set("Content-Type", writer.FormDataContentType())
	imported := httptestDo(t, handler, request)
	if imported.Code != http.StatusOK {
		t.Fatalf("import %d %s", imported.Code, imported.Body.String())
	}
	result := jsonObject(t, decodeEnvelope(t, imported).Data)
	if result["importedCount"] != float64(1) {
		t.Fatalf("import result %+v", result)
	}

	date := "2026-01-05"
	export := do(t, handler, http.MethodGet, "/api/history/export.xlsx?startDate="+date+"&endDate="+date, nil, authHeader(adminToken))
	if export.Code != http.StatusOK || export.Header().Get("Content-Type") != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
		t.Fatalf("export xlsx %d %s", export.Code, export.Header().Get("Content-Type"))
	}
	if export.Header().Get("Content-Disposition") != `attachment; filename="historico-horas.xlsx"` {
		t.Fatalf("export disposition %q", export.Header().Get("Content-Disposition"))
	}
	pdf := do(t, handler, http.MethodGet, "/api/history/export.pdf?startDate="+date+"&endDate="+date, nil, authHeader(adminToken))
	if pdf.Code != http.StatusOK || pdf.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("export pdf %d %s", pdf.Code, pdf.Header().Get("Content-Type"))
	}

	holidaysForbidden := do(t, handler, http.MethodPost, "/api/holidays/sync", map[string]any{"year": 2026}, authHeader(managerToken))
	if holidaysForbidden.Code != http.StatusForbidden {
		t.Fatalf("manager sync %d", holidaysForbidden.Code)
	}
	synced := do(t, handler, http.MethodPost, "/api/holidays/sync", map[string]any{"year": 2026}, authHeader(adminToken))
	if synced.Code != http.StatusOK {
		t.Fatalf("admin sync %d %s", synced.Code, synced.Body.String())
	}
}

func TestHTTP_ValidationAndCORS(t *testing.T) {
	cfg := testConfig()
	cfg.CORSAllowedOrigins = []string{"https://app.example.com"}
	handler := newServerConfig(t, cfg).handler
	adminToken, _, _ := registerMobile(t, handler, "validation-admin@example.com")

	weak := do(t, handler, http.MethodPost, "/api/auth/mobile/register", map[string]string{
		"name": "Weak", "email": "weak@example.com", "password": "password",
	}, nil)
	if weak.Code != http.StatusBadRequest || decodeEnvelope(t, weak).Success {
		t.Fatalf("weak %d %s", weak.Code, weak.Body.String())
	}
	if !containsAll(decodeEnvelope(t, weak).Message, "pattern") {
		t.Fatalf("weak message %q", decodeEnvelope(t, weak).Message)
	}

	invalidDate := do(t, handler, http.MethodGet, "/api/history?startDate=nome&endDate=2026-08-27", nil, authHeader(adminToken))
	if invalidDate.Code != http.StatusBadRequest {
		t.Fatalf("invalid date %d", invalidDate.Code)
	}
	invalidPagination := do(t, handler, http.MethodGet, "/api/history?startDate=2026-08-01&endDate=2026-08-27&limit=1;SELECT", nil, authHeader(adminToken))
	if invalidPagination.Code != http.StatusBadRequest || decodeEnvelope(t, invalidPagination).Message != "Pagination values must be integers" {
		t.Fatalf("pagination %d %s", invalidPagination.Code, invalidPagination.Body.String())
	}
	invalidID := do(t, handler, http.MethodGet, "/api/users/'%20OR%201=1--/dashboard", nil, authHeader(adminToken))
	if invalidID.Code != http.StatusBadRequest {
		t.Fatalf("invalid id %d %s", invalidID.Code, invalidID.Body.String())
	}

	me := do(t, handler, http.MethodGet, "/api/users/me", nil, authHeader(adminToken))
	keys := jsonKeys(decodeEnvelope(t, me).Data)
	for _, key := range keys {
		if key == "deactivatedAt" {
			t.Fatal("GET /api/users/me must not include deactivatedAt")
		}
	}

	preflight := httptestRequest(t, http.MethodOptions, "/api/auth/login", nil, http.Header{
		"Origin":                        []string{"https://app.example.com"},
		"Access-Control-Request-Method": []string{"POST"},
	})
	allowed := httptestDo(t, handler, preflight)
	if allowed.Code != http.StatusNoContent || allowed.Header().Get("Access-Control-Allow-Origin") != "https://app.example.com" {
		t.Fatalf("cors %d %v", allowed.Code, allowed.Header())
	}
	denied := httptestRequest(t, http.MethodOptions, "/api/auth/login", nil, http.Header{
		"Origin":                        []string{"https://evil.example"},
		"Access-Control-Request-Method": []string{"POST"},
	})
	blocked := httptestDo(t, handler, denied)
	if blocked.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("denied origin leaked %v", blocked.Header())
	}
}
