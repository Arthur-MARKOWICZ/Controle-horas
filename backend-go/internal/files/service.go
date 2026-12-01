// Package files ports backend/src/modules/files/file-service.ts: CSV/XLSX import templates, the
// work-log import (CSV via encoding/csv, XLSX via excelize) and the XLSX/PDF history exports
// (excelize and go-pdf/fpdf). The heavy libraries live only in this package.
package files

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/timeutil"
	"controle-horas/backend-go/internal/worklogs"
)

// Limits of an import file (file-service.ts and the multipart limit in app.ts).
const (
	MaxFileBytes = 2 * 1024 * 1024
	MaxDataRows  = 5000
)

// HTTP metadata of the file routes (app.ts). Fastify sends these content types verbatim (no charset).
const (
	ContentTypeCSV  = "text/csv"
	ContentTypeXLSX = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	ContentTypePDF  = "application/pdf"

	TemplateCSVFilename  = "work-logs-template.csv"
	TemplateXLSXFilename = "work-logs-template.xlsx"
	ExportXLSXFilename   = "historico-horas.xlsx"
	ExportPDFFilename    = "historico-horas.pdf"

	// MessageAdminOnly is the 403 of the /api/migrations/* routes (requireAdminFor in app.ts).
	MessageAdminOnly = "Only administrators can import work logs"
	// MessageImportFinished is the envelope message of POST /api/migrations/import.
	MessageImportFinished = "Import finished"
)

// ContentDisposition returns the Content-Disposition header value used by every file route.
func ContentDisposition(filename string) string {
	return `attachment; filename="` + filename + `"`
}

// Messages identical to file-service.ts.
const (
	MessageFileRequired    = "File is required"
	MessageFileTooLarge    = apperr.MessageFileTooLarge // "File exceeds maximum size of 2 MB"
	MessageInvalidXLSX     = "Invalid XLSX file content"
	MessageInvalidCSV      = "Invalid CSV file content"
	MessageUnsupportedType = "Unsupported file type. Use .csv or .xlsx"
	MessageTooManyRows     = "File exceeds maximum of 5000 data rows"
	MessageInvalidHeader   = "Invalid header. Expected: email,date,entry_at,exit_at,close_reason"
	MessageUnreadableXLSX  = "Unable to read the XLSX file. Check that it is not corrupted or password-protected, then try again."
	MessageEmptyXLSX       = "XLSX file is empty"
	MessageEmailRequired   = "email is required"
	MessageExitBeforeEntry = "exit_at must be after or equal to entry_at"
	MessageInvalidReason   = "close_reason must be PAUSE, LUNCH or EXIT"

	messageDateFormat      = "date must follow format DD/MM/YYYY"
	messageTimeFormat      = "must follow format HH:mm (24-hour)"
	messageUserNotFound    = "User not found for email: "
	messageImportForbidden = "No permission to import records for email: "
)

// Layout of the generated files.
const (
	historyExportLimit    = 90 // the exports call history.get(user, start, end, 90, 0)
	historyExportOffset   = 0
	templateSheet         = "work_logs"
	exportSheet           = "Historico"
	templateColumnWidth   = 32
	exportColumnWidth     = 24
	expectedHeaderColumns = 5
)

var expectedHeader = []string{"email", "date", "entry_at", "exit_at", "close_reason"}

// UserFinder looks a user up by exact (already normalized) email, nil when absent.
// users.Repository implements it.
type UserFinder interface {
	FindUserByEmail(ctx context.Context, email string) (*domain.User, error)
}

// AccessChecker is UserService.canAccess. users.Service implements it.
type AccessChecker interface {
	CanAccess(ctx context.Context, actor, target domain.User) (bool, error)
}

// WorkLogImporter persists validated rows, one savepoint per row (worklogs.Repository).
type WorkLogImporter interface {
	ImportClosedWorkLogs(ctx context.Context, rows []worklogs.ImportedWorkLog) (map[int]string, error)
}

// HistoryReader is history.Service.Get.
type HistoryReader interface {
	Get(ctx context.Context, user domain.User, startDate, endDate string, limit, offset int) (domain.HistoryResponse, error)
}

var _ WorkLogImporter = (*worklogs.Repository)(nil)

// Service ports FileService.
type Service struct {
	users    UserFinder
	access   AccessChecker
	logs     WorkLogImporter
	history  HistoryReader
	location *time.Location
}

// NewService wires the service; location is timeutil.SaoPaulo in the API (nil defaults to it).
func NewService(users UserFinder, access AccessChecker, logs WorkLogImporter, history HistoryReader, location *time.Location) *Service {
	if location == nil {
		location = timeutil.SaoPaulo
	}
	return &Service{users: users, access: access, logs: logs, history: history, location: location}
}

// ImportError is one entry of ImportResult.Errors.
type ImportError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

// ImportResult is the data of POST /api/migrations/import, in the TS literal order.
type ImportResult struct {
	ImportedCount int           `json:"importedCount"`
	ErrorCount    int           `json:"errorCount"`
	Errors        []ImportError `json:"errors"`
}

// rawRow is RawImportRow: Date/EntryAt/ExitAt are already the String(value) the TS validates.
type rawRow struct {
	rowNumber   int
	email       string
	date        string
	entryAt     string
	exitAt      string
	closeReason string
}

// ImportFile validates and imports a CSV or XLSX file. File-level problems are 400 errors (see the
// Message* constants); row problems are collected in the result, sorted by row, and the valid rows
// are imported even when others fail. A structurally broken CSV (inconsistent column count,
// unclosed quote) returns a plain error, i.e. HTTP 500, exactly like the CsvError of csv-parse.
func (s *Service) ImportFile(ctx context.Context, actor domain.User, filename string, content []byte) (ImportResult, error) {
	if len(content) == 0 {
		return ImportResult{}, apperr.Validation(MessageFileRequired)
	}
	if len(content) > MaxFileBytes {
		return ImportResult{}, apperr.Validation(MessageFileTooLarge)
	}
	lower := strings.ToLower(filename)
	isZip := len(content) >= 2 && content[0] == 0x50 && content[1] == 0x4b
	isXLSX, isCSV := strings.HasSuffix(lower, ".xlsx"), strings.HasSuffix(lower, ".csv")
	switch {
	case isXLSX && !isZip:
		return ImportResult{}, apperr.Validation(MessageInvalidXLSX)
	case isCSV && isZip:
		return ImportResult{}, apperr.Validation(MessageInvalidCSV)
	case !isCSV && !isXLSX:
		return ImportResult{}, apperr.Validation(MessageUnsupportedType)
	}
	var rows []rawRow
	var err error
	if isCSV {
		rows, err = parseCSV(content)
	} else {
		rows, err = parseXLSX(content)
	}
	if err != nil {
		return ImportResult{}, err
	}
	if len(rows) > MaxDataRows {
		return ImportResult{}, apperr.Validation(MessageTooManyRows)
	}

	valid := make([]worklogs.ImportedWorkLog, 0, len(rows))
	rowErrors := []ImportError{}
	for _, row := range rows {
		imported, err := s.validateRow(ctx, actor, row)
		if err != nil {
			if ctx.Err() != nil {
				return ImportResult{}, ctx.Err()
			}
			rowErrors = append(rowErrors, ImportError{Row: row.rowNumber, Message: rowErrorMessage(err)})
			continue
		}
		valid = append(valid, imported)
	}
	databaseErrors, err := s.logs.ImportClosedWorkLogs(ctx, valid)
	if err != nil {
		return ImportResult{}, err
	}
	failedRows := make([]int, 0, len(databaseErrors))
	for row := range databaseErrors {
		failedRows = append(failedRows, row)
	}
	sort.Ints(failedRows)
	for _, row := range failedRows {
		rowErrors = append(rowErrors, ImportError{Row: row, Message: databaseErrors[row]})
	}
	sort.SliceStable(rowErrors, func(left, right int) bool { return rowErrors[left].Row < rowErrors[right].Row })
	return ImportResult{ImportedCount: len(valid) - len(databaseErrors), ErrorCount: len(rowErrors), Errors: rowErrors}, nil
}

func (s *Service) validateRow(ctx context.Context, actor domain.User, row rawRow) (worklogs.ImportedWorkLog, error) {
	email := strings.ToLower(strings.TrimSpace(row.email))
	if email == "" {
		return worklogs.ImportedWorkLog{}, apperr.Validation(MessageEmailRequired)
	}
	target, err := s.users.FindUserByEmail(ctx, email)
	if err != nil {
		return worklogs.ImportedWorkLog{}, err
	}
	if target == nil {
		return worklogs.ImportedWorkLog{}, apperr.NotFound(messageUserNotFound + email)
	}
	allowed, err := s.access.CanAccess(ctx, actor, *target)
	if err != nil {
		return worklogs.ImportedWorkLog{}, err
	}
	if !allowed {
		return worklogs.ImportedWorkLog{}, apperr.ForbiddenWithMessage(messageImportForbidden + email)
	}
	entryAt, err := s.parseInstant(row.date, row.entryAt, "entry_at")
	if err != nil {
		return worklogs.ImportedWorkLog{}, err
	}
	exitAt, err := s.parseInstant(row.date, row.exitAt, "exit_at")
	if err != nil {
		return worklogs.ImportedWorkLog{}, err
	}
	if exitAt.Before(entryAt) {
		return worklogs.ImportedWorkLog{}, apperr.Validation(MessageExitBeforeEntry)
	}
	reason := domain.CloseReason(strings.ToUpper(strings.TrimSpace(row.closeReason)))
	if reason == "" {
		reason = domain.CloseExit
	}
	if !isCloseReason(reason) {
		return worklogs.ImportedWorkLog{}, apperr.Validation(MessageInvalidReason)
	}
	return worklogs.ImportedWorkLog{RowNumber: row.rowNumber, UserID: target.ID, EntryAt: entryAt, ExitAt: exitAt, CloseReason: reason}, nil
}

func isCloseReason(reason domain.CloseReason) bool {
	for _, known := range domain.CloseReasons {
		if known == reason {
			return true
		}
	}
	return false
}

// parseInstant reproduces FileService.parseInstant, including its message quirk: a bad date reads
// "entry_at date must follow format DD/MM/YYYY".
func (s *Service) parseInstant(date, clock, field string) (time.Time, error) {
	dateText, timeText := strings.TrimSpace(date), strings.TrimSpace(clock)
	if !brazilianDatePattern.MatchString(dateText) {
		return time.Time{}, apperr.Validation(field + " " + messageDateFormat)
	}
	if !clockPattern.MatchString(timeText) {
		return time.Time{}, apperr.Validation(field + " " + messageTimeFormat)
	}
	instant, err := timeutil.BrazilianDateTimeToInstant(dateText+" "+timeText, s.location)
	if err != nil {
		return time.Time{}, apperr.Validation(field + " " + err.Error())
	}
	return instant, nil
}

// rowErrorMessage is `error instanceof Error ? error.message : 'Invalid row'`: the AppError message,
// the PostgreSQL server message (node-postgres' error.message) or the Go error text.
func rowErrorMessage(err error) string {
	if appError, ok := apperr.As(err); ok {
		return appError.Message
	}
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) {
		return pgError.Message
	}
	return err.Error()
}

func validateHeader(header []string) error {
	values := make([]string, expectedHeaderColumns)
	for index := range values {
		if index < len(header) {
			values[index] = strings.ToLower(strings.TrimSpace(header[index]))
		}
	}
	for index, want := range expectedHeader {
		if values[index] != want {
			return apperr.Validation(MessageInvalidHeader)
		}
	}
	return nil
}

// CSVTemplate returns the CSV import template (header plus two sample rows, LF, trailing newline).
func (s *Service) CSVTemplate() []byte {
	var builder strings.Builder
	for _, row := range templateRows {
		builder.WriteString(strings.Join(row, ","))
		builder.WriteString("\n")
	}
	return []byte(builder.String())
}

var templateRows = [][]string{
	expectedHeader,
	{"user@empresa.com", "14/07/2026", "08:30", "12:00", "PAUSE"},
	{"user@empresa.com", "14/07/2026", "13:00", "17:20", "EXIT"},
}

func wrap(context string, err error) error { return fmt.Errorf("%s: %w", context, err) }
