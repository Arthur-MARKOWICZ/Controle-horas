package httpapi

import (
	"net/http"
)

// OpenAPI gaps vs Fastify @fastify/swagger + @fastify/swagger-ui:
//   - this document is a static summary of the routes, not generated from live Ajv schemas;
//   - /swagger-ui/ is a minimal HTML page that points at /v3/api-docs (Swagger UI assets are not bundled).

func (s *Server) registerOpenAPI(mux *http.ServeMux) {
	if !s.cfg.OpenAPIEnabled {
		return
	}
	mux.HandleFunc("GET /v3/api-docs", s.openAPISpec)
	mux.HandleFunc("GET /swagger-ui.html", s.swaggerRedirect)
	mux.HandleFunc("GET /swagger-ui/", s.swaggerUI)
	mux.HandleFunc("GET /swagger-ui", s.swaggerRedirect)
}

func (s *Server) openAPISpec(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, openAPIDocument())
}

func (s *Server) swaggerRedirect(writer http.ResponseWriter, request *http.Request) {
	http.Redirect(writer, request, "/swagger-ui/", http.StatusFound)
}

func (s *Server) swaggerUI(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write([]byte(`<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><title>Controle de Horas API</title></head>
<body>
<p>Swagger UI assets are not bundled in the Go port. The OpenAPI document is at <a href="/v3/api-docs">/v3/api-docs</a>.</p>
</body></html>`))
}

func openAPIDocument() map[string]any {
	jsonResponse := map[string]any{
		"type":     "object",
		"required": []string{"success", "message", "data"},
		"properties": map[string]any{
			"success": map[string]any{"type": "boolean"},
			"message": map[string]any{"type": "string"},
			"data":    map[string]any{},
		},
	}
	envelope := map[string]any{"200": jsonResponse, "201": jsonResponse}
	return map[string]any{
		"openapi": "3.0.3",
		"info":    map[string]any{"title": "Controle de Horas API", "version": "1.0.0"},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"bearerAuth": map[string]any{"type": "http", "scheme": "bearer", "bearerFormat": "JWT"},
			},
		},
		"paths": map[string]any{
			"/health":                                getPath("Liveness", envelope),
			"/actuator/health":                       getPath("Spring-compatible liveness", envelope),
			"/ready":                                 getPath("Readiness (database ping)", envelope),
			"/api/auth/register":                     postPath("Register (web cookie)", false, envelope),
			"/api/auth/login":                        postPath("Login (web cookie)", false, envelope),
			"/api/auth/refresh":                      postPath("Refresh (web cookie)", false, envelope),
			"/api/auth/logout":                       postPath("Logout (web)", false, envelope),
			"/api/auth/mobile/register":              postPath("Register (mobile)", false, envelope),
			"/api/auth/mobile/login":                 postPath("Login (mobile)", false, envelope),
			"/api/auth/mobile/refresh":               postPath("Refresh (mobile)", false, envelope),
			"/api/auth/mobile/logout":                postPath("Logout (mobile)", false, envelope),
			"/api/auth/mobile/biometric-credentials": postPath("Create biometric credential", true, envelope),
			"/api/auth/mobile/biometric-credentials/{credentialId}": map[string]any{
				"delete": op("Revoke biometric credential", true, envelope),
			},
			"/api/auth/mobile/biometric-login": postPath("Biometric login", false, envelope),
			"/api/auth/password-reset/request": postPath("Request password reset", false, envelope),
			"/api/auth/password-reset/confirm": postPath("Confirm password reset", false, envelope),
			"/api/auth/password":               postPath("Change password", true, envelope),
			"/api/users/me":                    getPathAuth("Current user", envelope),
			"/api/users/me/daily-workload":     map[string]any{"put": op("Update own schedule", true, envelope)},
			"/api/users": map[string]any{
				"get":  op("List users", true, envelope),
				"post": op("Create user", true, envelope),
			},
			"/api/users/{userId}":                            map[string]any{"put": op("Update user", true, envelope)},
			"/api/users/{userId}/manager":                    map[string]any{"put": op("Assign manager", true, envelope)},
			"/api/users/{userId}/deactivate":                 postPath("Deactivate user", true, envelope),
			"/api/users/{userId}/reactivate":                 postPath("Reactivate user", true, envelope),
			"/api/users/{userId}/dashboard":                  getPathAuth("User dashboard", envelope),
			"/api/users/{userId}/history":                    getPathAuth("User history", envelope),
			"/api/users/{userId}/work-logs":                  postPath("Create administrative work log", true, envelope),
			"/api/users/{userId}/work-logs/{workLogId}":      map[string]any{"put": op("Update administrative work log", true, envelope), "delete": op("Delete administrative work log", true, envelope)},
			"/api/users/{userId}/hour-bank/recalculate":      postPath("Recalculate hour bank", true, envelope),
			"/api/users/{userId}/worked-days/recalculate":    postPath("Recalculate worked-day totals", true, envelope),
			"/api/users/{userId}/outside-schedule-work-days": getPathAuth("Outside-schedule work days", envelope),
			"/api/dashboard/today":                           getPathAuth("Today's dashboard", envelope),
			"/api/work-logs/entry":                           postPath("Clock in", true, envelope),
			"/api/work-logs/pause":                           postPath("Pause", true, envelope),
			"/api/work-logs/lunch":                           postPath("Lunch", true, envelope),
			"/api/work-logs/resume":                          postPath("Resume", true, envelope),
			"/api/work-logs/exit":                            postPath("Clock out", true, envelope),
			"/api/users/me/justifications":                   map[string]any{"get": op("List own justifications", true, envelope), "post": op("Create hour justification", true, envelope)},
			"/api/justifications/pending":                    getPathAuth("Pending justifications of the team", envelope),
			"/api/justifications/{justificationId}/approve":  postPath("Approve justification with adjusted minutes", true, envelope),
			"/api/justifications/{justificationId}/reject":   postPath("Reject justification", true, envelope),
			"/api/users/me/vacations":                        map[string]any{"get": op("List own vacations", true, envelope), "post": op("Request vacation", true, envelope)},
			"/api/vacations/pending":                         getPathAuth("Pending vacations of the team", envelope),
			"/api/vacations/{vacationId}/approve":            postPath("Approve vacation", true, envelope),
			"/api/vacations/{vacationId}/reject":             postPath("Reject vacation", true, envelope),
			"/api/vacations/{vacationId}/cancel":             postPath("Cancel own vacation before it starts", true, envelope),
			"/api/history":                                   getPathAuth("History", envelope),
			"/api/history/export.xlsx":                       getPathAuth("Export history XLSX", envelope),
			"/api/history/export.pdf":                        getPathAuth("Export history PDF", envelope),
			"/api/holidays":                                  map[string]any{"get": op("Holiday calendar", true, envelope), "post": op("Create company/municipal holiday", true, envelope)},
			"/api/holidays/rules":                            getPathAuth("List holiday rules", envelope),
			"/api/holidays/rules/{ruleId}":                   map[string]any{"delete": op("Delete holiday rule", true, envelope)},
			"/api/holidays/{holidayId}":                      map[string]any{"delete": op("Delete holiday", true, envelope)},
			"/api/holidays/{holidayId}/rule":                 map[string]any{"put": op("Save holiday rule", true, envelope)},
			"/api/holidays/sync":                             postPath("Synchronize holidays", true, envelope),
			"/api/migrations/template.csv":                   getPathAuth("CSV import template", envelope),
			"/api/migrations/template.xlsx":                  getPathAuth("XLSX import template", envelope),
			"/api/migrations/import":                         postPath("Import work logs", true, envelope),
		},
	}
}

func getPath(summary string, envelope map[string]any) map[string]any {
	return map[string]any{"get": map[string]any{"summary": summary, "responses": envelope}}
}

func getPathAuth(summary string, envelope map[string]any) map[string]any {
	return map[string]any{"get": op(summary, true, envelope)}
}

func postPath(summary string, secured bool, envelope map[string]any) map[string]any {
	return map[string]any{"post": op(summary, secured, envelope)}
}

func op(summary string, secured bool, envelope map[string]any) map[string]any {
	operation := map[string]any{"summary": summary, "responses": envelope}
	if secured {
		operation["security"] = []map[string]any{{"bearerAuth": []any{}}}
	}
	return operation
}
