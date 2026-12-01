package httpapi

import (
	"net/http"
)

func (s *Server) registerHealth(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("GET /actuator/health", s.health)
	mux.HandleFunc("GET /ready", s.ready)
}

func (s *Server) health(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]string{"status": "UP"})
}

func (s *Server) ready(writer http.ResponseWriter, request *http.Request) {
	if err := s.pool.Ping(request.Context()); err != nil {
		s.fail(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]string{"status": "UP"})
}
