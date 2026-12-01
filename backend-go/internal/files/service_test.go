package files_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/files"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/timeutil"
	"controle-horas/backend-go/internal/worklogs"
)

// Ports backend/tests/file-service.test.ts plus the edge cases of the CSV/XLSX parsers.

var ana = domain.User{
	ID: "user", Name: "Ana", Email: "ana@example.com", PasswordHash: "hash", Role: domain.RoleAdmin,
	WorkStartDate: testutil.Ptr("2026-07-01"), DailyWorkloadMinutes: 480, StandardEntryTime: testutil.Ptr("08:00"),
	StandardExitTime: testutil.Ptr("17:00"), WorkDays: []domain.WorkDay{domain.Monday},
}

func historyData() domain.HistoryResponse {
	return domain.HistoryResponse{
		StartDate: "2026-07-13", EndDate: "2026-07-13", TotalWorkedMinutes: 480, TotalBalanceMinutes: 0, HourBankMinutes: 30,
		Pagination: domain.Pagination{Limit: 90, Offset: 0, Total: 1},
		Days: []domain.HistoryDayResponse{{
			Date: "2026-07-13", FirstEntryAt: testutil.Ptr("2026-07-13T11:00:00.000Z"),
			LastExitAt: testutil.Ptr("2026-07-13T20:00:00.000Z"), WorkedMinutes: 480, IsComplete: true,
			WorkLogs: []domain.WorkLogResponse{},
		}},
	}
}

type fixture struct {
	service  *files.Service
	users    *fakeUsers
	access   *fakeAccess
	importer *fakeImporter
	history  *fakeHistory
}

func newFixture() *fixture {
	f := &fixture{
		users:    &fakeUsers{byEmail: map[string]*domain.User{ana.Email: &ana}},
		access:   &fakeAccess{denied: map[string]bool{}},
		importer: &fakeImporter{},
		history:  &fakeHistory{data: historyData()},
	}
	f.service = files.NewService(f.users, f.access, f.importer, f.history, timeutil.SaoPaulo)
	return f
}

func mustImport(t *testing.T, f *fixture, filename string, content []byte) files.ImportResult {
	t.Helper()
	result, err := f.service.ImportFile(context.Background(), ana, filename, content)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	return result
}

func TestFileService_GeneratesCSVAndXLSXTemplates(t *testing.T) {
	f := newFixture()
	csv := string(f.service.CSVTemplate())
	want := "email,date,entry_at,exit_at,close_reason\n" +
		"user@empresa.com,14/07/2026,08:30,12:00,PAUSE\n" +
		"user@empresa.com,14/07/2026,13:00,17:20,EXIT\n"
	if csv != want {
		t.Fatalf("csv template = %q", csv)
	}
	template, err := f.service.XLSXTemplate()
	if err != nil || !bytes.HasPrefix(template, []byte("PK")) {
		t.Fatalf("xlsx template: %v %q", err, template[:2])
	}
	sheet, rows := sheetRows(t, template)
	wantRows := [][]string{
		{"email", "date", "entry_at", "exit_at", "close_reason"},
		{"user@empresa.com", "14/07/2026", "08:30", "12:00", "PAUSE"},
		{"user@empresa.com", "14/07/2026", "13:00", "17:20", "EXIT"},
	}
	if sheet != "work_logs" || !reflect.DeepEqual(rows, wantRows) {
		t.Fatalf("sheet %q rows %q", sheet, rows)
	}

	// The template round-trips through the importer: the users' email is replaced by a known one.
	f.users.byEmail["user@empresa.com"] = &ana
	result := mustImport(t, f, "records.xlsx", template)
	if result.ImportedCount != 2 || result.ErrorCount != 0 {
		t.Fatalf("result %+v", result)
	}
	got := f.importer.calls[0]
	want2 := []worklogs.ImportedWorkLog{
		{RowNumber: 2, UserID: "user", EntryAt: testutil.MustTime("2026-07-14T11:30:00Z"), ExitAt: testutil.MustTime("2026-07-14T15:00:00Z"), CloseReason: domain.ClosePause},
		{RowNumber: 3, UserID: "user", EntryAt: testutil.MustTime("2026-07-14T16:00:00Z"), ExitAt: testutil.MustTime("2026-07-14T20:20:00Z"), CloseReason: domain.CloseExit},
	}
	if !reflect.DeepEqual(got, want2) {
		t.Fatalf("imported %+v", got)
	}
}

func TestFileService_XLSXTemplateStylesDatesAndTimes(t *testing.T) {
	template, err := newFixture().service.XLSXTemplate()
	if err != nil {
		t.Fatal(err)
	}
	file, err := excelize.OpenReader(bytes.NewReader(template))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	for cell, want := range map[string]string{"B2": "46217", "C2": "0.354166", "D3": "0.722222"} {
		raw, err := file.GetCellValue("work_logs", cell, excelize.Options{RawCellValue: true})
		if err != nil || !strings.HasPrefix(raw, want) {
			t.Fatalf("%s raw = %q (%v)", cell, raw, err)
		}
	}
	width, err := file.GetColWidth("work_logs", "E")
	if err != nil || width != 32 {
		t.Fatalf("width %v %v", width, err)
	}
}

func TestFileService_ImportsValidCSVRowsAndReturnsPerRowErrorsWithoutDiscardingValidData(t *testing.T) {
	f := newFixture()
	f.users.sequence = []*domain.User{&ana, nil}
	f.importer.errors = map[int]string{3: "Overlapping work log already exists for this period"}
	result := mustImport(t, f, "records.csv", csvFile(csvHeader,
		"ana@example.com,13/07/2026,08:00,17:00,EXIT",
		"missing@example.com,14/07/2026,08:00,17:00,EXIT"))
	want := files.ImportResult{ImportedCount: 0, ErrorCount: 2, Errors: []files.ImportError{
		{Row: 3, Message: "User not found for email: missing@example.com"},
		{Row: 3, Message: "Overlapping work log already exists for this period"},
	}}
	if !reflect.DeepEqual(result, want) {
		t.Fatalf("result %+v", result)
	}
	if rows := f.importer.calls[0]; len(rows) != 1 || rows[0].UserID != ana.ID || rows[0].CloseReason != domain.CloseExit {
		t.Fatalf("rows %+v", rows)
	}
}

func TestFileService_ImportsBrazilianDatesAsSaoPauloInstantsShortlyAfterMidnight(t *testing.T) {
	f := newFixture()
	mustImport(t, f, "records.csv", csvFile(csvHeader, "ana@example.com,14/07/2026,00:30,01:30,EXIT"))
	row := f.importer.calls[0][0]
	if domain.ISO(row.EntryAt) != "2026-07-14T03:30:00.000Z" || domain.ISO(row.ExitAt) != "2026-07-14T04:30:00.000Z" {
		t.Fatalf("row %+v", row)
	}
	if timeutil.LocalDateOf(row.EntryAt, timeutil.SaoPaulo) != "2026-07-14" {
		t.Fatal("local date")
	}
}

func TestFileService_RejectsInvalidBrazilianDateOr24HourTime(t *testing.T) {
	cases := []struct{ date, entryAt, exitAt, message string }{
		{"2026-07-14", "13:00", "17:00", "entry_at date must follow format DD/MM/YYYY"},
		{"31/02/2026", "13:00", "17:00", "entry_at must be a valid date and time"},
		{"14/07/2026", "24:00", "17:00", "entry_at must be a valid date and time"},
		{"14/07/2026", "01:00 PM", "17:00", "entry_at must follow format HH:mm (24-hour)"},
		{"14/07/2026", "13:00:30", "17:00", "entry_at must follow format HH:mm (24-hour)"},
		{"14/07/2026", "13:00", "", "exit_at must follow format HH:mm (24-hour)"},
		{"14/07/2026", "13:00", "12:59", "exit_at must be after or equal to entry_at"},
		{"0050/07/2026", "13:00", "17:00", "entry_at date must follow format DD/MM/YYYY"},
		{"14/07/0050", "13:00", "17:00", "entry_at must be a valid date and time"},
	}
	for _, testCase := range cases {
		t.Run(testCase.date+" "+testCase.entryAt+" "+testCase.exitAt, func(t *testing.T) {
			f := newFixture()
			result := mustImport(t, f, "records.csv", csvFile(csvHeader,
				fmt.Sprintf("ana@example.com,%s,%s,%s,EXIT", testCase.date, testCase.entryAt, testCase.exitAt)))
			want := files.ImportResult{ErrorCount: 1, Errors: []files.ImportError{{Row: 2, Message: testCase.message}}}
			if !reflect.DeepEqual(result, want) {
				t.Fatalf("result %+v", result)
			}
		})
	}
}

func TestFileService_RowValidation(t *testing.T) {
	cases := []struct {
		name, line, message string
		reason              domain.CloseReason
	}{
		{"email is required", "  ,14/07/2026,08:00,09:00,EXIT", "email is required", ""},
		{"email is trimmed and lowercased", " ANA@Example.com ,14/07/2026,08:00,09:00,EXIT", "", domain.CloseExit},
		{"empty close reason defaults to EXIT", "ana@example.com,14/07/2026,08:00,09:00,", "", domain.CloseExit},
		{"close reason is case-insensitive", "ana@example.com,14/07/2026,08:00,09:00, lunch ", "", domain.CloseLunch},
		{"unknown close reason", "ana@example.com,14/07/2026,08:00,09:00,BREAK", "close_reason must be PAUSE, LUNCH or EXIT", ""},
		{"exit equal to entry is accepted", "ana@example.com,14/07/2026,08:00,08:00,PAUSE", "", domain.ClosePause},
		{"forbidden user", "other@example.com,14/07/2026,08:00,09:00,EXIT", "No permission to import records for email: other@example.com", ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			f := newFixture()
			other := domain.User{ID: "other", Email: "other@example.com"}
			f.users.byEmail[other.Email] = &other
			f.access.denied[other.ID] = true
			result := mustImport(t, f, "records.csv", csvFile(csvHeader, testCase.line))
			if testCase.message != "" {
				want := files.ImportResult{ErrorCount: 1, Errors: []files.ImportError{{Row: 2, Message: testCase.message}}}
				if !reflect.DeepEqual(result, want) {
					t.Fatalf("result %+v", result)
				}
				return
			}
			if result.ImportedCount != 1 || f.importer.calls[0][0].CloseReason != testCase.reason {
				t.Fatalf("result %+v rows %+v", result, f.importer.calls)
			}
		})
	}
}

func TestFileService_LookupFailureBecomesARowError(t *testing.T) {
	f := newFixture()
	f.users.err = errors.New("connection reset")
	result := mustImport(t, f, "records.csv", csvFile(csvHeader, "ana@example.com,14/07/2026,08:00,09:00,EXIT"))
	if result.ErrorCount != 1 || result.Errors[0].Message != "connection reset" {
		t.Fatalf("result %+v", result)
	}
}

func TestFileService_EmptyImportStillCallsTheRepositoryAndSerializesErrorsAsArray(t *testing.T) {
	f := newFixture()
	result := mustImport(t, f, "records.csv", csvFile(csvHeader))
	body, err := domain.MarshalJSON(result)
	if err != nil || string(body) != `{"importedCount":0,"errorCount":0,"errors":[]}` {
		t.Fatalf("json %s %v", body, err)
	}
	if len(f.importer.calls) != 1 || len(f.importer.calls[0]) != 0 {
		t.Fatalf("calls %+v", f.importer.calls)
	}
}

func TestFileService_ErrorsAreSortedByRow(t *testing.T) {
	f := newFixture()
	f.importer.errors = map[int]string{2: "Overlapping work log already exists for this period"}
	result := mustImport(t, f, "records.csv", csvFile(csvHeader,
		"ana@example.com,14/07/2026,08:00,09:00,EXIT",
		"ana@example.com,bad,08:00,09:00,EXIT",
		"ana@example.com,14/07/2026,10:00,11:00,EXIT"))
	body, _ := domain.MarshalJSON(result)
	want := `{"importedCount":1,"errorCount":2,"errors":[` +
		`{"row":2,"message":"Overlapping work log already exists for this period"},` +
		`{"row":3,"message":"entry_at date must follow format DD/MM/YYYY"}]}`
	if string(body) != want {
		t.Fatalf("json %s", body)
	}
}

func TestFileService_RejectsInvalidImport(t *testing.T) {
	cases := []struct{ content, filename, message string }{
		{"", "records.csv", "File is required"},
		{"data", "records.txt", "Unsupported file type. Use .csv or .xlsx"},
		{"data", "records.xlsx", "Invalid XLSX file content"},
		{"PK", "records.csv", "Invalid CSV file content"},
		{"wrong,header\n", "records.csv", "Invalid header. Expected: email,date,entry_at,exit_at,close_reason"},
		{"PK", "RECORDS.XLSX", "Unable to read the XLSX file. Check that it is not corrupted or password-protected, then try again."},
		{"email;date;entry_at;exit_at;close_reason\n", "records.csv", "Invalid header. Expected: email,date,entry_at,exit_at,close_reason"},
		{"P", "records.xlsx", "Invalid XLSX file content"},
		{"\n\n", "records.csv", "Invalid header. Expected: email,date,entry_at,exit_at,close_reason"},
	}
	for _, testCase := range cases {
		t.Run(testCase.filename+" "+testCase.message, func(t *testing.T) {
			_, err := newFixture().service.ImportFile(context.Background(), ana, testCase.filename, []byte(testCase.content))
			assertValidation(t, err, testCase.message)
		})
	}
}

func assertValidation(t *testing.T, err error, message string) {
	t.Helper()
	appError, ok := apperr.As(err)
	if !ok || appError.StatusCode != http.StatusBadRequest || appError.Message != message {
		t.Fatalf("got %v, want 400 %q", err, message)
	}
}

func TestFileService_ReturnsAClearMessageWhenAnXLSXCannotBeRead(t *testing.T) {
	_, err := newFixture().service.ImportFile(context.Background(), ana, "corrupted.xlsx", []byte("PK"))
	assertValidation(t, err, "Unable to read the XLSX file. Check that it is not corrupted or password-protected, then try again.")
}

func TestFileService_SizeLimit(t *testing.T) {
	content := append([]byte(csvHeader+"\n"), bytes.Repeat([]byte(" "), files.MaxFileBytes)...)
	_, err := newFixture().service.ImportFile(context.Background(), ana, "big.csv", content)
	assertValidation(t, err, "File exceeds maximum size of 2 MB")

	exact := append([]byte(csvHeader+"\n"), bytes.Repeat([]byte("\n"), files.MaxFileBytes-len(csvHeader)-1)...)
	if len(exact) != files.MaxFileBytes {
		t.Fatal("fixture size")
	}
	if _, err := newFixture().service.ImportFile(context.Background(), ana, "exact.csv", exact); err != nil {
		t.Fatalf("2 MB exactly must be accepted: %v", err)
	}
}

func TestFileService_RowLimit(t *testing.T) {
	line := "ana@example.com,14/07/2026,08:00,09:00,EXIT"
	build := func(rows int, header string) []byte {
		lines := make([]string, 0, rows+1)
		lines = append(lines, header)
		for index := 0; index < rows; index++ {
			lines = append(lines, line)
		}
		return csvFile(lines...)
	}
	f := newFixture()
	result := mustImport(t, f, "max.csv", build(files.MaxDataRows, csvHeader))
	if result.ImportedCount != 5000 || len(f.users.calls) != 5000 {
		t.Fatalf("5000 rows: %+v", result.ImportedCount)
	}
	_, err := newFixture().service.ImportFile(context.Background(), ana, "over.csv", build(files.MaxDataRows+1, csvHeader))
	assertValidation(t, err, "File exceeds maximum of 5000 data rows")
	// The CSV limit fires while reading, before the header is checked.
	_, err = newFixture().service.ImportFile(context.Background(), ana, "over.csv", build(files.MaxDataRows+1, "wrong,header,a,b,c"))
	assertValidation(t, err, "File exceeds maximum of 5000 data rows")
	_, err = newFixture().service.ImportFile(context.Background(), ana, "at-limit.csv", build(files.MaxDataRows, "wrong,header,a,b,c"))
	assertValidation(t, err, "Invalid header. Expected: email,date,entry_at,exit_at,close_reason")
}

func TestFileService_CSVDialect(t *testing.T) {
	cases := []struct {
		name    string
		content string
		rows    []int
	}{
		{"BOM and CRLF", "\ufeff" + csvHeader + "\r\nana@example.com,14/07/2026,08:00,09:00,EXIT\r\n", []int{2}},
		{"bare CR", csvHeader + "\rana@example.com,14/07/2026,08:00,09:00,EXIT\r", []int{2}},
		{"no trailing newline", csvHeader + "\nana@example.com,14/07/2026,08:00,09:00,EXIT", []int{2}},
		{"upper-case padded header", " EMAIL , Date,ENTRY_AT,exit_at , Close_Reason\nana@example.com,14/07/2026,08:00,09:00,EXIT\n", []int{2}},
		{"quoted fields", csvHeader + "\n\"ana@example.com\",\"14/07/2026\", \"08:00\",\"09:00\",\"EXIT\"\n", []int{2}},
		// Blank and whitespace-only lines are skipped and do not count: row numbers follow records.
		{"blank lines skipped", csvHeader + "\n\n   \nana@example.com,14/07/2026,08:00,09:00,EXIT\n\nana@example.com,15/07/2026,08:00,09:00,EXIT\n", []int{2, 3}},
		{"extra columns kept consistent", csvHeader + ",notes\nana@example.com,14/07/2026,08:00,09:00,EXIT,x\n", []int{2}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			f := newFixture()
			result := mustImport(t, f, "records.csv", []byte(testCase.content))
			if result.ErrorCount != 0 || result.ImportedCount != len(testCase.rows) {
				t.Fatalf("result %+v", result)
			}
			for index, row := range f.importer.calls[0] {
				if row.RowNumber != testCase.rows[index] {
					t.Fatalf("row numbers %+v", f.importer.calls[0])
				}
			}
		})
	}
}

// csv-parse throws a CsvError (no statusCode) on structural problems; the TS error handler turns it
// into 500 "An unexpected error occurred". Preserved: the Go error is not an *apperr.Error.
func TestFileService_MalformedCSVIsAnUnexpectedError(t *testing.T) {
	for name, content := range map[string]string{
		"short row":        csvHeader + "\nana@example.com,14/07/2026\n",
		"long row":         csvHeader + "\nana@example.com,14/07/2026,08:00,09:00,EXIT,\n",
		"quote not closed": csvHeader + "\n\"ana@example.com,14/07/2026,08:00,09:00,EXIT\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := newFixture().service.ImportFile(context.Background(), ana, "records.csv", []byte(content))
			if err == nil {
				t.Fatal("expected error")
			}
			if status, message := apperr.HTTPStatusAndMessage(err); status != http.StatusInternalServerError || message != "An unexpected error occurred" {
				t.Fatalf("got %d %q (%v)", status, message, err)
			}
		})
	}
}

// --- XLSX import ---------------------------------------------------------------------------------

func newWorkbook(t *testing.T, rows [][]any) *excelize.File {
	t.Helper()
	file := excelize.NewFile()
	for rowIndex, row := range rows {
		for colIndex, value := range row {
			if value == nil {
				continue
			}
			cell, _ := excelize.CoordinatesToCellName(colIndex+1, rowIndex+1)
			if err := file.SetCellValue("Sheet1", cell, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	return file
}

func workbookBytes(t *testing.T, file *excelize.File) []byte {
	t.Helper()
	buffer, err := file.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func styleCells(t *testing.T, file *excelize.File, format string, cells ...string) {
	t.Helper()
	style, err := file.NewStyle(&excelize.Style{CustomNumFmt: &format})
	if err != nil {
		t.Fatal(err)
	}
	for _, cell := range cells {
		if err := file.SetCellStyle("Sheet1", cell, cell, style); err != nil {
			t.Fatal(err)
		}
	}
}

var xlsxHeader = []any{"email", "date", "entry_at", "exit_at", "close_reason"}

func TestFileService_XLSXRoundTripFromFilledTemplate(t *testing.T) {
	f := newFixture()
	template, err := f.service.XLSXTemplate()
	if err != nil {
		t.Fatal(err)
	}
	file, err := excelize.OpenReader(bytes.NewReader(template))
	if err != nil {
		t.Fatal(err)
	}
	// Fill: replace the sample emails, add a text row and an empty row in the middle.
	for _, cell := range []string{"A2", "A3"} {
		_ = file.SetCellStr("work_logs", cell, "ANA@example.com")
	}
	for cell, value := range map[string]string{"A5": "ana@example.com", "B5": "15/07/2026", "C5": "08:00", "D5": "12:00"} {
		_ = file.SetCellStr("work_logs", cell, value)
	}
	result := mustImport(t, f, "filled.xlsx", workbookBytes(t, file))
	if result.ImportedCount != 3 || result.ErrorCount != 0 {
		t.Fatalf("result %+v", result)
	}
	rows := f.importer.calls[0]
	if rows[2].RowNumber != 5 || domain.ISO(rows[2].EntryAt) != "2026-07-15T11:00:00.000Z" || rows[2].CloseReason != domain.CloseExit {
		t.Fatalf("rows %+v", rows)
	}
}

func TestFileService_XLSXCellValues(t *testing.T) {
	file := newWorkbook(t, [][]any{
		xlsxHeader,
		// 2: date and times as Excel serials with date formats (the template layout).
		{"ana@example.com", 46217.0, 0.5, 13.0 / 24, "lunch"},
		// 3: a full date-time in a time column keeps only its clock time.
		{"ana@example.com", "14/07/2026", 46217 + 14.0/24, 46217 + 15.0/24, nil},
		// 4: seconds in a time cell blank it out (TS returns '').
		{"ana@example.com", "14/07/2026", 16.0/24 + 30.0/86400, "17:00", nil},
		// 5: numbers without a date format are not dates.
		{"ana@example.com", 46217.0, "08:00", "09:00", nil},
		// 6: formula cells are objects in exceljs ("[object Object]").
		{"ana@example.com", nil, "08:00", "09:00", nil},
		// 7: empty row is skipped (not reported).
		{},
		// 8: an empty-string cell still makes the row count (exceljs hasValues).
		{"", nil, nil, nil, nil},
		// 9: a valid row after it.
		{"ana@example.com", "16/07/2026", "08:00", "09:00", "EXIT"},
	})
	styleCells(t, file, "dd/mm/yyyy", "B2", "B6")
	styleCells(t, file, "hh:mm", "C2", "D2")
	styleCells(t, file, "yyyy-mm-dd hh:mm", "C3", "D3")
	styleCells(t, file, "[h]:mm:ss", "C4")
	if err := file.SetCellFormula("Sheet1", "B6", "DATE(2026,7,14)"); err != nil {
		t.Fatal(err)
	}
	_ = file.SetCellStr("Sheet1", "A8", "")
	f := newFixture()
	result := mustImport(t, f, "cells.xlsx", workbookBytes(t, file))

	wantErrors := []files.ImportError{
		{Row: 4, Message: "entry_at must follow format HH:mm (24-hour)"},
		{Row: 5, Message: "entry_at date must follow format DD/MM/YYYY"},
		{Row: 6, Message: "entry_at date must follow format DD/MM/YYYY"},
		{Row: 8, Message: "email is required"},
	}
	if result.ImportedCount != 3 || !reflect.DeepEqual(result.Errors, wantErrors) {
		t.Fatalf("result %+v", result)
	}
	rows := f.importer.calls[0]
	if domain.ISO(rows[0].EntryAt) != "2026-07-14T15:00:00.000Z" || domain.ISO(rows[0].ExitAt) != "2026-07-14T16:00:00.000Z" ||
		rows[0].CloseReason != domain.CloseLunch {
		t.Fatalf("row 2 %+v", rows[0])
	}
	if domain.ISO(rows[1].EntryAt) != "2026-07-14T17:00:00.000Z" || domain.ISO(rows[1].ExitAt) != "2026-07-14T18:00:00.000Z" {
		t.Fatalf("row 3 %+v", rows[1])
	}
}

func TestFileService_XLSXHeaderAndLimits(t *testing.T) {
	t.Run("invalid header", func(t *testing.T) {
		content := workbookBytes(t, newWorkbook(t, [][]any{{"email", "date", "entry", "exit_at", "close_reason"}}))
		_, err := newFixture().service.ImportFile(context.Background(), ana, "h.xlsx", content)
		assertValidation(t, err, "Invalid header. Expected: email,date,entry_at,exit_at,close_reason")
	})
	t.Run("header is case-insensitive and padded", func(t *testing.T) {
		content := workbookBytes(t, newWorkbook(t, [][]any{{" EMAIL", "Date ", "Entry_At", "EXIT_AT", "close_reason"}}))
		if result := mustImport(t, newFixture(), "h.xlsx", content); result.ErrorCount != 0 {
			t.Fatalf("%+v", result)
		}
	})
	t.Run("too many rows", func(t *testing.T) {
		rows := [][]any{xlsxHeader}
		for index := 0; index <= files.MaxDataRows; index++ {
			rows = append(rows, []any{"ana@example.com", "14/07/2026", "08:00", "09:00", "EXIT"})
		}
		file := newWorkbook(t, rows)
		_, err := newFixture().service.ImportFile(context.Background(), ana, "many.xlsx", workbookBytes(t, file))
		assertValidation(t, err, "File exceeds maximum of 5000 data rows")
	})
	t.Run("first sheet is used", func(t *testing.T) {
		file := newWorkbook(t, [][]any{xlsxHeader, {"ana@example.com", "14/07/2026", "08:00", "09:00", "EXIT"}})
		if _, err := file.NewSheet("Other"); err != nil {
			t.Fatal(err)
		}
		if result := mustImport(t, newFixture(), "s.xlsx", workbookBytes(t, file)); result.ImportedCount != 1 {
			t.Fatalf("%+v", result)
		}
	})
	t.Run("1904 date system", func(t *testing.T) {
		file := newWorkbook(t, [][]any{xlsxHeader, {"ana@example.com", 46217.0 - 1462, "08:00", "09:00", "EXIT"}})
		styleCells(t, file, "dd/mm/yyyy", "B2")
		date1904 := true
		if err := file.SetWorkbookProps(&excelize.WorkbookPropsOptions{Date1904: &date1904}); err != nil {
			t.Fatal(err)
		}
		f := newFixture()
		if result := mustImport(t, f, "d.xlsx", workbookBytes(t, file)); result.ImportedCount != 1 ||
			domain.ISO(f.importer.calls[0][0].EntryAt) != "2026-07-14T11:00:00.000Z" {
			t.Fatalf("%+v %+v", result, f.importer.calls)
		}
	})
}

// --- exports -------------------------------------------------------------------------------------

func TestFileService_ExportsHistoryAsExcelAndPDF(t *testing.T) {
	f := newFixture()
	excel, err := f.service.ExportExcel(context.Background(), ana, "2026-07-13", "2026-07-13")
	if err != nil || !bytes.HasPrefix(excel, []byte("PK")) {
		t.Fatalf("excel %v", err)
	}
	pdf, err := f.service.ExportPDF(context.Background(), ana, "2026-07-13", "2026-07-13")
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatalf("pdf %v", err)
	}
	if f.history.calls != 2 || !reflect.DeepEqual(f.history.args[0], []any{"user", "2026-07-13", "2026-07-13", 90, 0}) {
		t.Fatalf("history calls %+v", f.history.args)
	}

	sheet, rows := sheetRows(t, excel)
	want := [][]string{
		{"Historico de horas"},
		{"Usuario", "Ana (ana@example.com)"},
		{"Periodo", "13/07/2026 a 13/07/2026"},
		nil,
		{"Resumo"},
		{"Horas trabalhadas", "8h 00m"},
		{"Saldo do periodo", "0h 00m"},
		{"Banco de horas", "'+0h 30m"},
		nil,
		{"Data", "Primeira entrada", "Ultima saida", "Horas trabalhadas", "Saldo", "Status", "Feriado"},
		{"13/07/2026", "13/07/2026, 08:00", "13/07/2026, 17:00", "8h 00m", "0h 00m", "Completo"},
	}
	if sheet != "Historico" || !reflect.DeepEqual(rows, want) {
		t.Fatalf("sheet %q rows %q", sheet, rows)
	}

	text := pdfText(t, pdf)
	wantText := []string{
		"Historico de horas", "Usuario: Ana (ana@example.com)", "Periodo: 13/07/2026 a 13/07/2026",
		"Resumo", "Horas trabalhadas: 8h 00m", "Saldo do periodo: 0h 00m", "Banco de horas: +0h 30m",
		"Dias do periodo", "13/07/2026 | 13/07/2026, 08:00 | 13/07/2026, 17:00 | 8h 00m | 0h 00m | Completo",
	}
	if !reflect.DeepEqual(text, wantText) {
		t.Fatalf("pdf text %q", text)
	}
}

func TestFileService_NamesTheHolidayInTheExports(t *testing.T) {
	data := historyData()
	data.Days = []domain.HistoryDayResponse{{
		Date: "2026-07-13", WorkLogs: []domain.WorkLogResponse{}, IsComplete: true,
		Holiday: &domain.HolidayDayResponse{
			HolidayID: "holiday-1", Date: "2026-07-13", HolidayDate: "2026-07-13", Name: "Feriado de teste",
			Scope: domain.ScopeNational, Source: domain.SourceNager, DayOff: true, Kind: domain.KindHoliday,
		},
	}}
	service := files.NewService(nil, nil, nil, &fakeHistory{data: data}, timeutil.SaoPaulo)
	excel, err := service.ExportExcel(context.Background(), ana, "2026-07-13", "2026-07-13")
	if err != nil {
		t.Fatal(err)
	}
	_, rows := sheetRows(t, excel)
	if last := rows[len(rows)-1]; !reflect.DeepEqual(last, []string{"13/07/2026", "'-", "'-", "0h 00m", "0h 00m", "Completo", "Feriado: Feriado de teste"}) {
		t.Fatalf("row %q", last)
	}
	pdf, err := service.ExportPDF(context.Background(), ana, "2026-07-13", "2026-07-13")
	if err != nil {
		t.Fatal(err)
	}
	text := pdfText(t, pdf)
	if last := text[len(text)-1]; last != "13/07/2026 | - | - | 0h 00m | 0h 00m | Completo | Feriado: Feriado de teste" {
		t.Fatalf("pdf line %q", last)
	}
}

func TestFileService_LeavesTheHolidayColumnEmptyOnAnOrdinaryDay(t *testing.T) {
	excel, err := newFixture().service.ExportExcel(context.Background(), ana, "2026-07-13", "2026-07-13")
	if err != nil {
		t.Fatal(err)
	}
	_, rows := sheetRows(t, excel)
	if strings.Contains(fmt.Sprint(rows), "Feriado:") {
		t.Fatalf("rows %q", rows)
	}
}

func TestFileService_ExportFormatting(t *testing.T) {
	holiday := func(kind domain.HolidayDayKind, dayOff bool) *domain.HolidayDayResponse {
		return &domain.HolidayDayResponse{Name: "X", Kind: kind, DayOff: dayOff}
	}
	data := historyData()
	data.TotalWorkedMinutes, data.TotalBalanceMinutes, data.HourBankMinutes = 605, -75, 0
	data.Days = []domain.HistoryDayResponse{
		{Date: "2026-07-14", FirstEntryAt: testutil.Ptr("2026-07-15T02:59:00.000Z"), WorkedMinutes: 59, BalanceMinutes: -421, Holiday: holiday(domain.KindBridge, true)},
		{Date: "2026-07-15", WorkedMinutes: 0, BalanceMinutes: 61, IsComplete: true, Holiday: holiday(domain.KindObserved, true)},
		{Date: "2026-07-16", Holiday: holiday(domain.KindHoliday, false)},
	}
	user := ana
	user.Name = "=cmd|' /C calc'!A0"
	service := files.NewService(nil, nil, nil, &fakeHistory{data: data}, timeutil.SaoPaulo)
	excel, err := service.ExportExcel(context.Background(), user, "2026-07-14", "2026-07-16")
	if err != nil {
		t.Fatal(err)
	}
	_, rows := sheetRows(t, excel)
	if rows[1][1] != "'=cmd|' /C calc'!A0 (ana@example.com)" || rows[5][1] != "10h 05m" || rows[6][1] != "'-1h 15m" || rows[7][1] != "0h 00m" {
		t.Fatalf("summary %q", rows[:8])
	}
	want := [][]string{
		{"14/07/2026", "14/07/2026, 23:59", "'-", "0h 59m", "'-7h 01m", "Em andamento", "Emenda: X"},
		{"15/07/2026", "'-", "'-", "0h 00m", "'+1h 01m", "Completo", "Folga transferida: X"},
		{"16/07/2026", "'-", "'-", "0h 00m", "0h 00m", "Em andamento", "Feriado trabalhado normalmente: X"},
	}
	if !reflect.DeepEqual(rows[10:], want) {
		t.Fatalf("days %q", rows[10:])
	}
	for _, column := range []string{"A", "G"} {
		file, _ := excelize.OpenReader(bytes.NewReader(excel))
		if width, _ := file.GetColWidth("Historico", column); width != 24 {
			t.Fatalf("width %s = %v", column, width)
		}
	}

	pdf, err := service.ExportPDF(context.Background(), user, "2026-07-14", "2026-07-16")
	if err != nil {
		t.Fatal(err)
	}
	text := pdfText(t, pdf)
	if text[1] != "Usuario: =cmd|' /C calc'!A0 (ana@example.com)" || text[5] != "Saldo do periodo: -1h 15m" ||
		text[8] != "14/07/2026 | 14/07/2026, 23:59 | - | 0h 59m | -7h 01m | Em andamento | Emenda: X" {
		t.Fatalf("pdf %q", text)
	}
}

func TestFileService_ExportPDFKeepsLatin1Text(t *testing.T) {
	user := ana
	user.Name = "João Ávila"
	pdf, err := newFixture().service.ExportPDF(context.Background(), user, "2026-07-13", "2026-07-13")
	if err != nil {
		t.Fatal(err)
	}
	if text := pdfText(t, pdf); text[1] != "Usuario: João Ávila (ana@example.com)" {
		t.Fatalf("pdf %q", text[1])
	}
}

func TestFileService_ExportPropagatesHistoryErrors(t *testing.T) {
	f := newFixture()
	f.history.err = apperr.Validation("startDate must be less than or equal to endDate.")
	if _, err := f.service.ExportExcel(context.Background(), ana, "2026-07-14", "2026-07-13"); !errors.Is(err, f.history.err) {
		t.Fatalf("excel %v", err)
	}
	if _, err := f.service.ExportPDF(context.Background(), ana, "2026-07-14", "2026-07-13"); !errors.Is(err, f.history.err) {
		t.Fatalf("pdf %v", err)
	}
}

func TestFileService_ExportPDFManyDaysPaginates(t *testing.T) {
	data := historyData()
	day := data.Days[0]
	data.Days = nil
	for index := 0; index < 90; index++ {
		data.Days = append(data.Days, day)
	}
	pdf, err := files.NewService(nil, nil, nil, &fakeHistory{data: data}, timeutil.SaoPaulo).
		ExportPDF(context.Background(), ana, "2026-07-13", "2026-10-10")
	if err != nil {
		t.Fatal(err)
	}
	if text := pdfText(t, pdf); len(text) != 8+90 {
		t.Fatalf("lines %d", len(text))
	}
	if pages := bytes.Count(pdf, []byte("/Type /Page\n")); pages < 2 {
		t.Fatalf("pages %d", pages)
	}
}
