package httpapi

import (
	"net/http"
	"time"

	"controle-horas/backend-go/internal/worklogs"
)

func (s *Server) registerWorkLogs(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/dashboard/today", s.getDashboardToday)
	for _, action := range worklogs.Actions {
		action := action
		mux.HandleFunc("POST /api/work-logs/"+string(action), func(writer http.ResponseWriter, request *http.Request) {
			s.postWorkLogAction(writer, request, action)
		})
	}
}

func (s *Server) getDashboardToday(writer http.ResponseWriter, request *http.Request) {
	user, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.workLogs.Dashboard(request.Context(), user)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Dashboard retrieved successfully", data)
}

func (s *Server) postWorkLogAction(writer http.ResponseWriter, request *http.Request, action worklogs.Action) {
	user, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.workLogs.Register(request.Context(), user, action)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, workLogSuccessMessage[action], data)
}

func parseAdminTimes(body any) (time.Time, time.Time, error) {
	return worklogs.ParseAdministrativeBody(body)
}

func validateWorkLogID(workLogID string) error {
	return worklogs.ValidateWorkLogIDParam(workLogID)
}
