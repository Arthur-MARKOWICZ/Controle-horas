package httpapi

import (
	"net/http"

	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/justifications"
	"controle-horas/backend-go/internal/validation"
)

func (s *Server) registerJustifications(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/users/me/justifications", s.createJustification)
	mux.HandleFunc("GET /api/users/me/justifications", s.listOwnJustifications)
	mux.HandleFunc("GET /api/justifications/pending", s.listPendingJustifications)
	mux.HandleFunc("POST /api/justifications/{justificationId}/approve", s.approveJustification)
	mux.HandleFunc("POST /api/justifications/{justificationId}/reject", s.rejectJustification)
}

func (s *Server) createJustification(writer http.ResponseWriter, request *http.Request) {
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
	input, err := justifications.ParseCreateBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.justifications.Create(request.Context(), user, input)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusCreated, "Justification created successfully", data)
}

func (s *Server) listOwnJustifications(writer http.ResponseWriter, request *http.Request) {
	user, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.justifications.ListOwn(request.Context(), user)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Justifications retrieved successfully", data)
}

func (s *Server) listPendingJustifications(writer http.ResponseWriter, request *http.Request) {
	actor, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.justifications.ListPending(request.Context(), actor)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Pending justifications retrieved successfully", data)
}

func (s *Server) approveJustification(writer http.ResponseWriter, request *http.Request) {
	actor, id, ok := s.decisionContext(writer, request)
	if !ok {
		return
	}
	body, err := readJSONBody(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	approved, err := justifications.ParseApproveBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.justifications.Approve(request.Context(), actor, id, approved)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Justification approved successfully", data)
}

func (s *Server) rejectJustification(writer http.ResponseWriter, request *http.Request) {
	actor, id, ok := s.decisionContext(writer, request)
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
	note, err := justifications.ParseRejectBody(body)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.justifications.Reject(request.Context(), actor, id, note)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "Justification rejected successfully", data)
}

func (s *Server) decisionContext(writer http.ResponseWriter, request *http.Request) (actor domain.User, id string, ok bool) {
	actor, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return actor, "", false
	}
	id = request.PathValue("justificationId")
	if err := validation.ValidateString(id, validation.Rule{Type: validation.TypeString, Format: "uuid"}); err != nil {
		s.fail(writer, request, err)
		return actor, "", false
	}
	return actor, id, true
}
