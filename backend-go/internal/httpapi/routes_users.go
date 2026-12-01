package httpapi

import (
	"net/http"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/history"
	"controle-horas/backend-go/internal/users"
)

func (s *Server) registerUsers(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/users/me", s.getCurrentUser)
	mux.HandleFunc("PUT /api/users/me/daily-workload", s.putOwnSchedule)
	mux.HandleFunc("GET /api/users", s.listUsers)
	mux.HandleFunc("POST /api/users", s.createUser)
	mux.HandleFunc("PUT /api/users/{userId}", s.updateUser)
	mux.HandleFunc("PUT /api/users/{userId}/manager", s.assignManager)
	mux.HandleFunc("POST /api/users/{userId}/deactivate", s.deactivateUser)
	mux.HandleFunc("POST /api/users/{userId}/reactivate", s.reactivateUser)
	mux.HandleFunc("GET /api/users/{userId}/dashboard", s.getUserDashboard)
	mux.HandleFunc("GET /api/users/{userId}/history", s.getUserHistory)
	mux.HandleFunc("GET /api/users/{userId}/outside-schedule-work-days", s.getOutsideScheduleDays)
	mux.HandleFunc("POST /api/users/{userId}/hour-bank/recalculate", s.recalculateHourBank)
	mux.HandleFunc("POST /api/users/{userId}/worked-days/recalculate", s.recalculateWorkedDays)
	mux.HandleFunc("POST /api/users/{userId}/work-logs", s.createAdminWorkLog)
	mux.HandleFunc("PUT /api/users/{userId}/work-logs/{workLogId}", s.updateAdminWorkLog)
	mux.HandleFunc("DELETE /api/users/{userId}/work-logs/{workLogId}", s.deleteAdminWorkLog)
}

func (s *Server) requireUserID(writer http.ResponseWriter, request *http.Request) (string, bool) {
	userID := request.PathValue("userId")
	if err := users.ValidateUserIDParam(userID); err != nil {
		s.fail(writer, request, err)
		return "", false
	}
	return userID, true
}

func (s *Server) getCurrentUser(writer http.ResponseWriter, request *http.Request) {
	user, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Current user retrieved successfully", s.users.CurrentUser(user))
}

func (s *Server) putOwnSchedule(writer http.ResponseWriter, request *http.Request) {
	user, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	input, err := users.ParseScheduleBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.users.UpdateOwnSchedule(request.Context(), user, input)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Daily workload updated successfully", data)
}

func (s *Server) listUsers(writer http.ResponseWriter, request *http.Request) {
	actor, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.users.List(request.Context(), actor)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Users retrieved successfully", data)
}

func (s *Server) createUser(writer http.ResponseWriter, request *http.Request) {
	actor, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	input, err := users.ParseManagedUserBody(body, true)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.users.Create(request.Context(), actor, input)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusCreated, "User created successfully", data)
}

func (s *Server) updateUser(writer http.ResponseWriter, request *http.Request) {
	userID, ok := s.requireUserID(writer, request)
	if !ok {
		return
	}
	actor, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	input, err := users.ParseManagedUserBody(body, false)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.users.Update(request.Context(), actor, userID, input)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "User updated successfully", data)
}

func (s *Server) assignManager(writer http.ResponseWriter, request *http.Request) {
	userID, ok := s.requireUserID(writer, request)
	if !ok {
		return
	}
	actor, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	managerID, err := users.ParseAssignManagerBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.users.AssignManager(request.Context(), actor, userID, managerID)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Manager assigned successfully", data)
}

func (s *Server) deactivateUser(writer http.ResponseWriter, request *http.Request) {
	userID, ok := s.requireUserID(writer, request)
	if !ok {
		return
	}
	actor, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.users.Deactivate(request.Context(), actor, userID)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "User deactivated successfully", data)
}

func (s *Server) reactivateUser(writer http.ResponseWriter, request *http.Request) {
	userID, ok := s.requireUserID(writer, request)
	if !ok {
		return
	}
	actor, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.users.Reactivate(request.Context(), actor, userID)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "User reactivated successfully", data)
}

func (s *Server) getUserDashboard(writer http.ResponseWriter, request *http.Request) {
	userID, ok := s.requireUserID(writer, request)
	if !ok {
		return
	}
	actor, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	target, err := s.users.RequireAccess(request.Context(), actor, userID)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.workLogs.Dashboard(request.Context(), target)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Dashboard retrieved successfully", data)
}

func (s *Server) getUserHistory(writer http.ResponseWriter, request *http.Request) {
	userID, ok := s.requireUserID(writer, request)
	if !ok {
		return
	}
	actor, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	target, err := s.users.RequireAccess(request.Context(), actor, userID)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	start, end, limit, offset, err := historyRange(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.history.Get(request.Context(), target, start, end, limit, offset)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "History retrieved successfully", data)
}

func (s *Server) requireHourBankAccess(request *http.Request, userID string) (domain.User, domain.User, error) {
	actor, err := s.actor(request)
	if err != nil {
		return domain.User{}, domain.User{}, err
	}
	if actor.Role != domain.RoleAdmin && actor.Role != domain.RoleManager {
		return domain.User{}, domain.User{}, apperr.ForbiddenWithMessage("Only administrators and managers can recalculate hour banks")
	}
	target, err := s.users.RequireAccess(request.Context(), actor, userID)
	return actor, target, err
}

func (s *Server) requireAdminWorkLogAccess(request *http.Request, userID string) (domain.User, error) {
	actor, err := s.actor(request)
	if err != nil {
		return domain.User{}, err
	}
	if actor.Role != domain.RoleAdmin {
		return domain.User{}, apperr.ForbiddenWithMessage("Only administrators can adjust work logs")
	}
	return s.users.RequireAccess(request.Context(), actor, userID)
}

func (s *Server) getOutsideScheduleDays(writer http.ResponseWriter, request *http.Request) {
	userID, ok := s.requireUserID(writer, request)
	if !ok {
		return
	}
	_, target, err := s.requireHourBankAccess(request, userID)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	limit, err := integerQuery(request, "limit", history.DefaultOutsideScheduleLimit)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	offset, err := integerQuery(request, "offset", 0)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.history.OutsideScheduleDays(request.Context(), target, limit, offset)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Outside schedule work days retrieved successfully", data)
}

func (s *Server) recalculateHourBank(writer http.ResponseWriter, request *http.Request) {
	userID, ok := s.requireUserID(writer, request)
	if !ok {
		return
	}
	_, target, err := s.requireHourBankAccess(request, userID)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.workLogs.RecalculateHourBank(request.Context(), target)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Hour bank recalculated successfully", data)
}

func (s *Server) recalculateWorkedDays(writer http.ResponseWriter, request *http.Request) {
	userID, ok := s.requireUserID(writer, request)
	if !ok {
		return
	}
	_, target, err := s.requireHourBankAccess(request, userID)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.workLogs.RecalculateWorkedDays(request.Context(), target)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Worked day totals recalculated successfully", data)
}

func (s *Server) createAdminWorkLog(writer http.ResponseWriter, request *http.Request) {
	userID, ok := s.requireUserID(writer, request)
	if !ok {
		return
	}
	target, err := s.requireAdminWorkLogAccess(request, userID)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	entryAt, exitAt, err := parseAdminTimes(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.workLogs.CreateAdministrative(request.Context(), target, entryAt, exitAt)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Work log created successfully", data)
}

func (s *Server) updateAdminWorkLog(writer http.ResponseWriter, request *http.Request) {
	userID, ok := s.requireUserID(writer, request)
	if !ok {
		return
	}
	workLogID := request.PathValue("workLogId")
	if err := validateWorkLogID(workLogID); err != nil {
		s.fail(writer, request, err)
		return
	}
	target, err := s.requireAdminWorkLogAccess(request, userID)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	entryAt, exitAt, err := parseAdminTimes(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.workLogs.UpdateAdministrative(request.Context(), target, workLogID, entryAt, exitAt)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Work log updated successfully", data)
}

func (s *Server) deleteAdminWorkLog(writer http.ResponseWriter, request *http.Request) {
	userID, ok := s.requireUserID(writer, request)
	if !ok {
		return
	}
	workLogID := request.PathValue("workLogId")
	if err := validateWorkLogID(workLogID); err != nil {
		s.fail(writer, request, err)
		return
	}
	target, err := s.requireAdminWorkLogAccess(request, userID)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	if err := s.workLogs.DeleteAdministrative(request.Context(), target, workLogID); err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Work log deleted successfully", nil)
}
