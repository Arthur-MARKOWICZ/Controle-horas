package files

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/xuri/excelize/v2"

	"controle-horas/backend-go/internal/domain"
)

// XLSXTemplate returns the XLSX import template: sheet "work_logs", the CSV header, two sample rows
// whose date and times are real Excel serials formatted dd/mm/yyyy and hh:mm, columns 32 wide.
func (s *Service) XLSXTemplate() ([]byte, error) {
	file := excelize.NewFile()
	defer file.Close()
	if err := file.SetSheetName(file.GetSheetName(0), templateSheet); err != nil {
		return nil, wrap("xlsx template", err)
	}
	dateFormat, timeFormat := "dd/mm/yyyy", "hh:mm"
	dateStyle, err := file.NewStyle(&excelize.Style{CustomNumFmt: &dateFormat})
	if err != nil {
		return nil, wrap("xlsx template", err)
	}
	timeStyle, err := file.NewStyle(&excelize.Style{CustomNumFmt: &timeFormat})
	if err != nil {
		return nil, wrap("xlsx template", err)
	}
	if err := writeRow(file, templateSheet, 1, stringsToCells(templateRows[0])); err != nil {
		return nil, wrap("xlsx template", err)
	}
	// Same instants exceljs serialized: the civil date at UTC midnight and the times on 1899-12-30.
	sampleDate := time.Date(2026, time.July, 14, 0, 0, 0, 0, time.UTC)
	sampleTimes := [][2]time.Time{
		{clockOnExcelEpoch(8, 30), clockOnExcelEpoch(12, 0)},
		{clockOnExcelEpoch(13, 0), clockOnExcelEpoch(17, 20)},
	}
	for index, sample := range templateRows[1:] {
		row := index + 2
		cells := []any{sample[0], dateToExcel(sampleDate), dateToExcel(sampleTimes[index][0]), dateToExcel(sampleTimes[index][1]), sample[4]}
		if err := writeRow(file, templateSheet, row, cells); err != nil {
			return nil, wrap("xlsx template", err)
		}
		for column, style := range map[int]int{2: dateStyle, 3: timeStyle, 4: timeStyle} {
			cell := cellName(row, column)
			if err := file.SetCellStyle(templateSheet, cell, cell, style); err != nil {
				return nil, wrap("xlsx template", err)
			}
		}
	}
	return finishWorkbook(file, templateSheet, "E", templateColumnWidth)
}

func clockOnExcelEpoch(hour, minute int) time.Time {
	return time.Date(1899, time.December, 30, hour, minute, 0, 0, time.UTC)
}

func stringsToCells(values []string) []any {
	cells := make([]any, len(values))
	for index, value := range values {
		cells[index] = value
	}
	return cells
}

func writeRow(file *excelize.File, sheet string, row int, cells []any) error {
	for index, value := range cells {
		cell := cellName(row, index+1)
		var err error
		switch typed := value.(type) {
		case string:
			err = file.SetCellStr(sheet, cell, typed)
		case float64:
			err = file.SetCellFloat(sheet, cell, typed, -1, 64)
		default:
			err = file.SetCellValue(sheet, cell, typed)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func finishWorkbook(file *excelize.File, sheet, lastColumn string, width float64) ([]byte, error) {
	if err := file.SetColWidth(sheet, "A", lastColumn, width); err != nil {
		return nil, wrap("xlsx column width", err)
	}
	buffer, err := file.WriteToBuffer()
	if err != nil {
		return nil, wrap("xlsx write", err)
	}
	return buffer.Bytes(), nil
}

// ExportExcel returns the history of [start, end] (at most the first 90 days, like the TS call
// history.get(user, start, end, 90, 0)) as an XLSX with sheet "Historico". History errors
// (invalid period, ...) are returned untouched.
func (s *Service) ExportExcel(ctx context.Context, user domain.User, start, end string) ([]byte, error) {
	data, err := s.history.Get(ctx, user, start, end, historyExportLimit, historyExportOffset)
	if err != nil {
		return nil, err
	}
	rows := [][]string{
		{"Historico de horas"},
		{"Usuario", fmt.Sprintf("%s (%s)", user.Name, user.Email)},
		{"Periodo", fmt.Sprintf("%s a %s", localDate(start), localDate(end))},
		{},
		{"Resumo"},
		{"Horas trabalhadas", duration(data.TotalWorkedMinutes, false)},
		{"Saldo do periodo", duration(data.TotalBalanceMinutes, true)},
		{"Banco de horas", duration(data.HourBankMinutes, true)},
		{},
		{"Data", "Primeira entrada", "Ultima saida", "Horas trabalhadas", "Saldo", "Status", "Feriado"},
	}
	for _, day := range data.Days {
		row, err := s.dayColumns(day)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}

	file := excelize.NewFile()
	defer file.Close()
	if err := file.SetSheetName(file.GetSheetName(0), exportSheet); err != nil {
		return nil, wrap("xlsx export", err)
	}
	for index, row := range rows {
		escaped := make([]string, len(row))
		for column, value := range row {
			escaped[column] = excelText(value)
		}
		if err := writeRow(file, exportSheet, index+1, stringsToCells(escaped)); err != nil {
			return nil, wrap("xlsx export", err)
		}
	}
	return finishWorkbook(file, exportSheet, "G", exportColumnWidth)
}

// dayColumns: date, first entry, last exit, worked, balance, status and holiday note.
func (s *Service) dayColumns(day domain.HistoryDayResponse) ([]string, error) {
	firstEntry, err := s.localInstant(day.FirstEntryAt)
	if err != nil {
		return nil, err
	}
	lastExit, err := s.localInstant(day.LastExitAt)
	if err != nil {
		return nil, err
	}
	status := "Em andamento"
	if day.IsComplete {
		status = "Completo"
	}
	return []string{
		localDate(day.Date), firstEntry, lastExit, duration(day.WorkedMinutes, false),
		duration(day.BalanceMinutes, true), status, holidayNote(day.Holiday),
	}, nil
}

// PDF layout of pdfkit's defaults: A4, 36 pt margins, Helvetica, line height 1.156 x font size
// (Helvetica ascender - descender + line gap), moveDown() = one line of the current size.
const (
	pdfMargin     = 36
	pdfLineFactor = 1.156
	pdfTitleSize  = 16
	pdfTextSize   = 10
	pdfHeaderSize = 12
	pdfDaySize    = 8
)

// ExportPDF returns the same history as ExportExcel as a PDF document, one text line per day.
// Text is WinAnsi (cp1252) like pdfkit's standard fonts; other runes print as '.'.
func (s *Service) ExportPDF(ctx context.Context, user domain.User, start, end string) ([]byte, error) {
	data, err := s.history.Get(ctx, user, start, end, historyExportLimit, historyExportOffset)
	if err != nil {
		return nil, err
	}
	lines := make([]string, 0, len(data.Days))
	for _, day := range data.Days {
		columns, err := s.dayColumns(day)
		if err != nil {
			return nil, err
		}
		if columns[6] == "" {
			columns = columns[:6]
		}
		lines = append(lines, strings.Join(columns, " | "))
	}

	document := fpdf.New("P", "pt", "A4", "")
	document.SetMargins(pdfMargin, pdfMargin, pdfMargin)
	document.SetAutoPageBreak(true, pdfMargin)
	document.SetCellMargin(0)
	document.AddPage()
	translate := document.UnicodeTranslatorFromDescriptor("")
	size := 0.0
	text := func(fontSize float64, value string) {
		if fontSize != size {
			size = fontSize
			document.SetFont("Helvetica", "", size)
		}
		document.MultiCell(0, size*pdfLineFactor, translate(value), "", "L", false)
	}
	moveDown := func() { document.Ln(size * pdfLineFactor) }

	text(pdfTitleSize, "Historico de horas")
	text(pdfTextSize, fmt.Sprintf("Usuario: %s (%s)", user.Name, user.Email))
	text(pdfTextSize, fmt.Sprintf("Periodo: %s a %s", localDate(start), localDate(end)))
	moveDown()
	text(pdfHeaderSize, "Resumo")
	text(pdfTextSize, "Horas trabalhadas: "+duration(data.TotalWorkedMinutes, false))
	text(pdfTextSize, "Saldo do periodo: "+duration(data.TotalBalanceMinutes, true))
	text(pdfTextSize, "Banco de horas: "+duration(data.HourBankMinutes, true))
	moveDown()
	text(pdfHeaderSize, "Dias do periodo")
	for _, line := range lines {
		text(pdfDaySize, line)
	}
	var buffer bytes.Buffer
	if err := document.Output(&buffer); err != nil {
		return nil, wrap("pdf export", err)
	}
	return buffer.Bytes(), nil
}

// duration formats minutes as "8h 05m"; signed adds "+" or "-" (nothing for zero).
func duration(totalMinutes int, signed bool) string {
	sign := ""
	if signed && totalMinutes > 0 {
		sign = "+"
	} else if signed && totalMinutes < 0 {
		sign = "-"
	}
	absolute := totalMinutes
	if absolute < 0 {
		absolute = -absolute
	}
	return fmt.Sprintf("%s%dh %02dm", sign, absolute/60, absolute%60)
}

var formulaPrefix = regexp.MustCompile(`^[=+\-@\t\r]`)

// excelText neutralizes spreadsheet formulas with a leading apostrophe. As in TS it also hits the
// signed durations ("'+0h 30m", "'-1h 00m") and the "-" placeholder ("'-"): the apostrophe is part
// of the stored text.
func excelText(value string) string {
	if formulaPrefix.MatchString(value) {
		return "'" + value
	}
	return value
}

// localDate turns "YYYY-MM-DD" into "DD/MM/YYYY".
func localDate(value string) string {
	parts := strings.Split(value, "-")
	for len(parts) < 3 {
		parts = append(parts, "undefined")
	}
	return parts[2] + "/" + parts[1] + "/" + parts[0]
}

// localInstant is Intl.DateTimeFormat('pt-BR', {day, month, year, hour, minute}) in the service
// location ("13/07/2026, 08:00"), or "-" when there is no instant.
func (s *Service) localInstant(value *string) (string, error) {
	if value == nil || *value == "" {
		return "-", nil
	}
	instant, err := time.Parse(time.RFC3339Nano, *value)
	if err != nil {
		return "", wrap("format instant", err)
	}
	return instant.In(s.location).Format("02/01/2006, 15:04"), nil
}

// holidayNote explains why a day carries no workload (ASCII labels, like the rest of the export).
func holidayNote(holiday *domain.HolidayDayResponse) string {
	if holiday == nil {
		return ""
	}
	label := "Feriado trabalhado normalmente"
	switch {
	case holiday.Kind == domain.KindVacation:
		return "Ferias"
	case holiday.Kind == domain.KindBridge:
		label = "Emenda"
	case holiday.Kind == domain.KindObserved:
		label = "Folga transferida"
	case holiday.DayOff:
		label = "Feriado"
	}
	return label + ": " + holiday.Name
}
