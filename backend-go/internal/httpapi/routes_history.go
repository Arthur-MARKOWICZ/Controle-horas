package httpapi

import (
	"net/http"

	"controle-horas/backend-go/internal/files"
)

func (s *Server) registerHistory(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/history", s.getHistory)
	mux.HandleFunc("GET /api/history/export.xlsx", s.exportHistoryXLSX)
	mux.HandleFunc("GET /api/history/export.pdf", s.exportHistoryPDF)
}

func (s *Server) getHistory(writer http.ResponseWriter, request *http.Request) {
	user, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	start, end, limit, offset, err := historyRange(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	data, err := s.history.Get(request.Context(), user, start, end, limit, offset)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	s.ok(writer, http.StatusOK, "History retrieved successfully", data)
}

func (s *Server) exportHistoryXLSX(writer http.ResponseWriter, request *http.Request) {
	user, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	start, end, _, _, err := historyRange(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	content, err := s.files.ExportExcel(request.Context(), user, start, end)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	writeFile(writer, files.ContentTypeXLSX, files.ExportXLSXFilename, content)
}

func (s *Server) exportHistoryPDF(writer http.ResponseWriter, request *http.Request) {
	user, err := s.actor(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	start, end, _, _, err := historyRange(request)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	content, err := s.files.ExportPDF(request.Context(), user, start, end)
	if err != nil {
		s.fail(writer, request, err)
		return
	}
	writeFile(writer, files.ContentTypePDF, files.ExportPDFFilename, content)
}

func writeFile(writer http.ResponseWriter, contentType, filename string, content []byte) {
	writer.Header().Set("Content-Type", contentType)
	writer.Header().Set("Content-Disposition", files.ContentDisposition(filename))
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(content)
}
