package httpapi

import (
	"net/http"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/files"
)

func (s *Server) registerFiles(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/migrations/template.csv", s.templateCSV)
	mux.HandleFunc("GET /api/migrations/template.xlsx", s.templateXLSX)
	mux.HandleFunc("POST /api/migrations/import", s.importWorkLogs)
}

func (s *Server) requireImportAdmin(request *http.Request) (domain.User, error) {
	actor, err := s.actor(request)
	if err != nil {
		return domain.User{}, err
	}
	if actor.Role != domain.RoleAdmin {
		return domain.User{}, apperr.ForbiddenWithMessage(files.MessageAdminOnly)
	}
	return actor, nil
}

func (s *Server) templateCSV(writer http.ResponseWriter, request *http.Request) {
	if _, err := s.requireImportAdmin(request); err != nil {
		s.fail(writer, request, err)
		return
	}
	writeFile(writer, files.ContentTypeCSV, files.TemplateCSVFilename, s.files.CSVTemplate())
}

func (s *Server) templateXLSX(writer http.ResponseWriter, request *http.Request) {
	if _, err := s.requireImportAdmin(request); err != nil {
		s.fail(writer, request, err)
		return
	}
	content, err := s.files.XLSXTemplate()
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	writeFile(writer, files.ContentTypeXLSX, files.TemplateXLSXFilename, content)
}

func (s *Server) importWorkLogs(writer http.ResponseWriter, request *http.Request) {
	actor, err := s.requireImportAdmin(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	filename, content, err := readImportFile(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.files.ImportFile(request.Context(), actor, filename, content)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, files.MessageImportFinished, data)
}
