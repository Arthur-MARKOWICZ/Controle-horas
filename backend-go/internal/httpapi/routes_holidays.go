package httpapi

import (
	"net/http"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/holidays"
)

func (s *Server) registerHolidays(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/holidays", s.getHolidays)
	mux.HandleFunc("POST /api/holidays", s.createHoliday)
	mux.HandleFunc("GET /api/holidays/rules", s.listHolidayRules)
	mux.HandleFunc("PUT /api/holidays/{holidayId}/rule", s.saveHolidayRule)
	mux.HandleFunc("DELETE /api/holidays/rules/{ruleId}", s.deleteHolidayRule)
	mux.HandleFunc("DELETE /api/holidays/{holidayId}", s.deleteHoliday)
	mux.HandleFunc("POST /api/holidays/sync", s.syncHolidays)
}

func (s *Server) requireHolidayRuleAccess(request *http.Request) (domain.User, error) {
	actor, err := s.actor(request)
	if err != nil {
		return domain.User{}, err
	}
	if actor.Role != domain.RoleAdmin && actor.Role != domain.RoleManager {
		return domain.User{}, apperr.ForbiddenWithMessage(holidays.MessageRuleManagerOnly)
	}
	return actor, nil
}

func (s *Server) requireHolidayCatalogueAdmin(request *http.Request) (domain.User, error) {
	actor, err := s.actor(request)
	if err != nil {
		return domain.User{}, err
	}
	if actor.Role != domain.RoleAdmin {
		return domain.User{}, apperr.ForbiddenWithMessage(holidays.MessageCompanyHolidaysAdminOnly)
	}
	return actor, nil
}

func (s *Server) getHolidays(writer http.ResponseWriter, request *http.Request) {
	actor, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	query, err := holidays.ParseQuery(queryObject(request))
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	target := actor
	if query.UserID != "" {
		target, err = s.users.RequireAccess(request.Context(), actor, query.UserID)
		if err != nil {
			s.fail(writer, request, err)
			return
		}
	}
	data, err := s.holidays.Calendar(request.Context(), target, query.StartDate, query.EndDate)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Holidays retrieved successfully", data)
}

func (s *Server) listHolidayRules(writer http.ResponseWriter, request *http.Request) {
	actor, err := s.requireHolidayRuleAccess(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.holidays.ListRules(request.Context(), actor)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Holiday rules retrieved successfully", data)
}

func (s *Server) saveHolidayRule(writer http.ResponseWriter, request *http.Request) {
	holidayID := request.PathValue("holidayId")
	if err := holidays.ValidateUUIDParam(holidayID); err != nil {
		s.fail(writer, request, err)
		return
	}
	actor, err := s.requireHolidayRuleAccess(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	input, err := holidays.ParseRuleBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.holidays.SaveRule(request.Context(), actor, holidayID, input)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Holiday rule saved successfully", data)
}

func (s *Server) deleteHolidayRule(writer http.ResponseWriter, request *http.Request) {
	ruleID := request.PathValue("ruleId")
	if err := holidays.ValidateUUIDParam(ruleID); err != nil {
		s.fail(writer, request, err)
		return
	}
	actor, err := s.requireHolidayRuleAccess(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	if err := s.holidays.DeleteRule(request.Context(), actor, ruleID); err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Holiday rule deleted successfully", nil)
}

func (s *Server) createHoliday(writer http.ResponseWriter, request *http.Request) {
	actor, err := s.requireHolidayCatalogueAdmin(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	input, err := holidays.ParseManualHolidayBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.holidays.CreateHoliday(request.Context(), actor, input)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusCreated, "Holiday created successfully", data)
}

func (s *Server) deleteHoliday(writer http.ResponseWriter, request *http.Request) {
	holidayID := request.PathValue("holidayId")
	if err := holidays.ValidateUUIDParam(holidayID); err != nil {
		s.fail(writer, request, err)
		return
	}
	actor, err := s.requireHolidayCatalogueAdmin(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	if err := s.holidays.DeleteHoliday(request.Context(), actor, holidayID); err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Holiday deleted successfully", nil)
}

func (s *Server) syncHolidays(writer http.ResponseWriter, request *http.Request) {
	actor, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	if actor.Role != domain.RoleAdmin {
		s.fail(writer, request, apperr.ForbiddenWithMessage(holidays.MessageSyncAdminOnly))
		return
	}
	if !s.enforceHolidayRateLimit(writer, request) {
		return
	}
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	year, err := holidays.ParseSyncBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.holidays.Sync(request.Context(), year)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Holidays synchronized successfully", data)
}
