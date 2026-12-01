package files_test

import (
	"bytes"
	"compress/zlib"
	"context"
	"io"
	"regexp"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/worklogs"
)

// --- fakes -------------------------------------------------------------------------------------

type fakeUsers struct {
	byEmail map[string]*domain.User
	calls   []string
	// sequence, when set, answers successive lookups in order (like mockResolvedValueOnce).
	sequence []*domain.User
	err      error
}

func (f *fakeUsers) FindUserByEmail(_ context.Context, email string) (*domain.User, error) {
	f.calls = append(f.calls, email)
	if f.err != nil {
		return nil, f.err
	}
	if f.sequence != nil {
		next := f.sequence[0]
		f.sequence = f.sequence[1:]
		return next, nil
	}
	return f.byEmail[email], nil
}

type fakeAccess struct {
	denied map[string]bool
}

func (f *fakeAccess) CanAccess(_ context.Context, _ domain.User, target domain.User) (bool, error) {
	return !f.denied[target.ID], nil
}

type fakeImporter struct {
	calls  [][]worklogs.ImportedWorkLog
	errors map[int]string
}

func (f *fakeImporter) ImportClosedWorkLogs(_ context.Context, rows []worklogs.ImportedWorkLog) (map[int]string, error) {
	f.calls = append(f.calls, rows)
	if f.errors == nil {
		return map[int]string{}, nil
	}
	return f.errors, nil
}

type fakeHistory struct {
	data  domain.HistoryResponse
	err   error
	calls int
	args  [][]any
}

func (f *fakeHistory) Get(_ context.Context, user domain.User, start, end string, limit, offset int) (domain.HistoryResponse, error) {
	f.calls++
	f.args = append(f.args, []any{user.ID, start, end, limit, offset})
	return f.data, f.err
}

// --- XLSX / PDF readers --------------------------------------------------------------------------

// sheetRows parses an XLSX and returns the first sheet name and its rows (formatted values).
func sheetRows(t *testing.T, content []byte) (string, [][]string) {
	t.Helper()
	file, err := excelize.OpenReader(bytes.NewReader(content))
	if err != nil {
		t.Fatalf("open xlsx: %v", err)
	}
	defer file.Close()
	sheet := file.GetSheetList()[0]
	rows, err := file.GetRows(sheet)
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	for index, row := range rows {
		if len(row) == 0 {
			rows[index] = nil
		}
	}
	return sheet, rows
}

var (
	streamPattern = regexp.MustCompile(`(?s)stream\r?\n(.*?)endstream`)
	showPattern   = regexp.MustCompile(`\(((?:\\.|[^\\)])*)\)\s*Tj`)
)

// pdfText inflates every content stream and returns the strings drawn with Tj, one per line.
func pdfText(t *testing.T, content []byte) []string {
	t.Helper()
	lines := []string{}
	for _, match := range streamPattern.FindAllSubmatch(content, -1) {
		reader, err := zlib.NewReader(bytes.NewReader(match[1]))
		if err != nil {
			continue // not a deflated stream (fonts are not compressed by fpdf)
		}
		inflated, err := io.ReadAll(reader)
		if err != nil {
			continue
		}
		for _, shown := range showPattern.FindAllSubmatch(inflated, -1) {
			lines = append(lines, unescapePDF(string(shown[1])))
		}
	}
	return lines
}

func unescapePDF(value string) string {
	replacer := strings.NewReplacer(`\\`, `\`, `\(`, `(`, `\)`, `)`, `\r`, "\r")
	decoded := replacer.Replace(value)
	// Strings are WinAnsi (cp1252); decode the Latin-1 range used in tests back to UTF-8.
	var builder strings.Builder
	for index := 0; index < len(decoded); index++ {
		builder.WriteRune(rune(decoded[index]))
	}
	return builder.String()
}

func csvFile(lines ...string) []byte { return []byte(strings.Join(lines, "\n") + "\n") }

const csvHeader = "email,date,entry_at,exit_at,close_reason"
