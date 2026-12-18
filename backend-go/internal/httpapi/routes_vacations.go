package httpapi

import (
	"net/http"

	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/vacations"
	"controle-horas/backend-go/internal/validation"
)

func (s *Server) registerVacations(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/users/me/vacations", s.createVacation)
	mux.HandleFunc("GET /api/users/me/vacations", s.listOwnVacations)
	mux.HandleFunc("GET /api/vacations/pending", s.listPendingVacations)
	mux.HandleFunc("POST /api/vacations/{vacationId}/approve", s.approveVacation)
	mux.HandleFunc("POST /api/vacations/{vacationId}/reject", s.rejectVacation)
	mux.HandleFunc("POST /api/vacations/{vacationId}/cancel", s.cancelVacation)
}

func (s *Server) createVacation(writer http.ResponseWriter, request *http.Request) {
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
	input, err := vacations.ParseCreateBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.vacations.Create(request.Context(), user, input)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusCreated, "Vacation requested successfully", data)
}

func (s *Server) listOwnVacations(writer http.ResponseWriter, request *http.Request) {
	user, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.vacations.ListOwn(request.Context(), user)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Vacations retrieved successfully", data)
}

func (s *Server) listPendingVacations(writer http.ResponseWriter, request *http.Request) {
	actor, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.vacations.ListPending(request.Context(), actor)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Pending vacations retrieved successfully", data)
}

func (s *Server) approveVacation(writer http.ResponseWriter, request *http.Request) {
	actor, id, ok := s.vacationContext(writer, request)
	if !ok {
		return
	}
	data, err := s.vacations.Approve(request.Context(), actor, id)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Vacation approved successfully", data)
}

func (s *Server) rejectVacation(writer http.ResponseWriter, request *http.Request) {
	actor, id, ok := s.vacationContext(writer, request)
	if !ok {
		return
	}
	var body any = map[string]any{}
	if request.ContentLength != 0 {
		parsed, err := readJSONBody(request)
		if err != nil {
			s.fail(writer, request, err)
			return
		}
		body = parsed
	}
	note, err := vacations.ParseRejectBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.vacations.Reject(request.Context(), actor, id, note)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Vacation rejected successfully", data)
}

func (s *Server) cancelVacation(writer http.ResponseWriter, request *http.Request) {
	user, id, ok := s.vacationContext(writer, request)
	if !ok {
		return
	}
	data, err := s.vacations.Cancel(request.Context(), user, id)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Vacation cancelled successfully", data)
}

func (s *Server) vacationContext(writer http.ResponseWriter, request *http.Request) (actor domain.User, id string, ok bool) {
	actor, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return actor, "", false
	}
	id = request.PathValue("vacationId")
	if err := validation.ValidateString(id, validation.Rule{Type: validation.TypeString, Format: "uuid"}); err != nil {
		s.fail(writer, request, err)
		return actor, "", false
	}
	return actor, id, true
}
