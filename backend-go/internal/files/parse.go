package files

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"controle-horas/backend-go/internal/apperr"
)

var (
	brazilianDatePattern = regexp.MustCompile(`^\d{2}/\d{2}/\d{4}$`)
	clockPattern         = regexp.MustCompile(`^\d{2}:\d{2}$`)
	utf8BOM              = []byte{0xEF, 0xBB, 0xBF}
)

// parseCSV mirrors csv-parse with { bom: true, skip_empty_lines: true, trim: true }: optional BOM,
// LF/CRLF/CR line endings, comma delimiter only, blank and whitespace-only lines skipped (they do
// not count for row numbers: rowNumber is record index + 2), every record must have the column
// count of the first one. More than 5001 records fail while reading, before the header check.
//
// Known divergence: csv-parse's trim also accepts blanks after a closing quote (`"a"  ,b`);
// encoding/csv rejects them, so such a file is a 500 here and imports in TS.
func parseCSV(content []byte) ([]rawRow, error) {
	content = bytes.TrimPrefix(content, utf8BOM)
	content = bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))
	content = bytes.ReplaceAll(content, []byte("\r"), []byte("\n"))
	reader := csv.NewReader(bytes.NewReader(content))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true

	records := [][]string{}
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, wrap("parse csv", err)
		}
		if len(record) == 1 && strings.TrimSpace(record[0]) == "" {
			continue
		}
		if len(records) > 0 && len(record) != len(records[0]) {
			line, _ := reader.FieldPos(0)
			return nil, fmt.Errorf("parse csv: Invalid Record Length: expect %d, got %d on line %d", len(records[0]), len(record), line)
		}
		for index := range record {
			record[index] = strings.TrimSpace(record[index])
		}
		records = append(records, record)
		if len(records) > MaxDataRows+1 {
			return nil, apperr.Validation(MessageTooManyRows)
		}
	}
	header := []string{}
	if len(records) > 0 {
		header = records[0]
	}
	if err := validateHeader(header); err != nil {
		return nil, err
	}
	rows := make([]rawRow, 0, len(records))
	for index, record := range records[1:] {
		// The header check guarantees at least five columns in every record.
		rows = append(rows, rawRow{
			rowNumber: index + 2, email: record[0], date: record[1], entryAt: record[2], exitAt: record[3], closeReason: record[4],
		})
	}
	return rows, nil
}

// Unzip limits for an uploaded workbook. exceljs has none; a 2 MB zip bomb could otherwise
// inflate to gigabytes. Exceeding them reads as an unreadable XLSX (400).
const (
	xlsxUnzipSizeLimit    = 128 << 20
	xlsxUnzipXMLSizeLimit = 32 << 20
)

// objectText is what String(value) yields in TS for exceljs object values (formula, error).
const objectText = "[object Object]"

// parseXLSX mirrors the exceljs reader: first worksheet, header in A1:E1, data from row 2, rows
// without any value skipped (rowNumber is the sheet row). Date/time columns follow exceljs: a
// numeric cell whose number format is a date format becomes a JS Date and is rendered DD/MM/YYYY
// (column B) or HH:mm in UTC (columns C, D; ” when it has seconds); formula cells are objects
// (so they never match); anything else is the cell text.
//
// Known divergences: the "first" sheet is the first in tab order (exceljs uses the lowest
// sheetId); a trailing row whose only cells are empty strings is skipped (exceljs reports it as
// "email is required").
func parseXLSX(content []byte) ([]rawRow, error) {
	file, err := excelize.OpenReader(bytes.NewReader(content), excelize.Options{
		UnzipSizeLimit: xlsxUnzipSizeLimit, UnzipXMLSizeLimit: xlsxUnzipXMLSizeLimit,
	})
	if err != nil {
		return nil, apperr.Validation(MessageUnreadableXLSX)
	}
	defer file.Close()
	sheets := file.GetSheetList()
	if len(sheets) == 0 {
		return nil, apperr.Validation(MessageEmptyXLSX)
	}
	props, err := file.GetWorkbookProps()
	if err != nil {
		return nil, apperr.Validation(MessageUnreadableXLSX)
	}
	reader := &sheetReader{file: file, sheet: sheets[0], date1904: props.Date1904 != nil && *props.Date1904, formats: map[int]string{}}
	values, err := file.GetRows(reader.sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, apperr.Validation(MessageUnreadableXLSX)
	}
	header := make([]string, expectedHeaderColumns)
	for column := range header {
		header[column] = reader.text(values, 1, column+1)
	}
	if err := validateHeader(header); err != nil {
		return nil, err
	}
	rows := []rawRow{}
	for number := 2; number <= len(values); number++ {
		if !reader.hasValues(values, number) {
			continue
		}
		rows = append(rows, rawRow{
			rowNumber: number, email: strings.TrimSpace(reader.text(values, number, 1)), date: reader.dateValue(values, number, 2),
			entryAt: reader.timeValue(values, number, 3), exitAt: reader.timeValue(values, number, 4),
			closeReason: strings.TrimSpace(reader.text(values, number, 5)),
		})
	}
	return rows, nil
}

type sheetReader struct {
	file     *excelize.File
	sheet    string
	date1904 bool
	formats  map[int]string
}

func (r *sheetReader) raw(values [][]string, row, column int) string {
	if row-1 < len(values) && column-1 < len(values[row-1]) {
		return values[row-1][column-1]
	}
	return ""
}

func cellName(row, column int) string {
	name, _ := excelize.CoordinatesToCellName(column, row)
	return name
}

// text is exceljs cell.text for the values an import reads (strings, numbers, booleans).
func (r *sheetReader) text(values [][]string, row, column int) string {
	raw := r.raw(values, row, column)
	if raw == "" {
		return ""
	}
	if kind, _ := r.file.GetCellType(r.sheet, cellName(row, column)); kind == excelize.CellTypeBool {
		if raw == "1" {
			return "true"
		}
		return "false"
	}
	return raw
}

// hasValues is exceljs row.hasValues over the columns an import reads plus any non-empty value.
func (r *sheetReader) hasValues(values [][]string, row int) bool {
	if row-1 < len(values) {
		for _, value := range values[row-1] {
			if value != "" {
				return true
			}
		}
	}
	for column := 1; column <= expectedHeaderColumns; column++ {
		cell := cellName(row, column)
		if kind, _ := r.file.GetCellType(r.sheet, cell); kind != excelize.CellTypeUnset {
			return true
		}
		if formula, _ := r.file.GetCellFormula(r.sheet, cell); formula != "" {
			return true
		}
	}
	return false
}

// excelDate returns the JS Date exceljs builds for a date-formatted numeric cell, ok=false when the
// cell is not one. object=true for formula cells.
func (r *sheetReader) excelDate(values [][]string, row, column int) (instant time.Time, ok, object bool, raw string) {
	cell := cellName(row, column)
	if formula, _ := r.file.GetCellFormula(r.sheet, cell); formula != "" {
		return time.Time{}, false, true, ""
	}
	raw = r.raw(values, row, column)
	kind, _ := r.file.GetCellType(r.sheet, cell)
	if raw == "" || (kind != excelize.CellTypeUnset && kind != excelize.CellTypeNumber) {
		return time.Time{}, false, false, r.text(values, row, column)
	}
	serial, err := strconv.ParseFloat(raw, 64)
	if err != nil || !r.isDateCell(cell) {
		return time.Time{}, false, false, raw
	}
	instant, valid := excelToDate(serial, r.date1904)
	if !valid {
		return time.Time{}, false, false, "NaN"
	}
	return instant, true, false, raw
}

func (r *sheetReader) dateValue(values [][]string, row, column int) string {
	instant, ok, object, raw := r.excelDate(values, row, column)
	switch {
	case object:
		return objectText
	case !ok:
		return raw
	}
	return fmt.Sprintf("%02d/%02d/%04d", instant.Day(), int(instant.Month()), instant.Year())
}

func (r *sheetReader) timeValue(values [][]string, row, column int) string {
	instant, ok, object, raw := r.excelDate(values, row, column)
	switch {
	case object:
		return objectText
	case !ok:
		return raw
	case instant.Second() != 0 || instant.Nanosecond() != 0:
		return ""
	}
	return fmt.Sprintf("%02d:%02d", instant.Hour(), instant.Minute())
}

func (r *sheetReader) isDateCell(cell string) bool {
	styleID, err := r.file.GetCellStyle(r.sheet, cell)
	if err != nil {
		return false
	}
	format, cached := r.formats[styleID]
	if !cached {
		if style, err := r.file.GetStyle(styleID); err == nil && style != nil {
			if style.CustomNumFmt != nil {
				format = *style.CustomNumFmt
			} else {
				format = builtInNumberFormats[style.NumFmt]
			}
		}
		r.formats[styleID] = format
	}
	return isDateFormat(format)
}

var (
	bracketSection = regexp.MustCompile(`\[[^\]]*]`)
	quotedSection  = regexp.MustCompile(`"[^"]*"`)
	dateTokens     = regexp.MustCompile(`[ymdhMsb]+`)
)

// isDateFormat is exceljs utils.isDateFmt.
func isDateFormat(format string) bool {
	if format == "" {
		return false
	}
	format = bracketSection.ReplaceAllString(format, "")
	format = quotedSection.ReplaceAllString(format, "")
	return dateTokens.MatchString(format)
}

// builtInNumberFormats is exceljs' defaultnumformats (ids without an entry have no format).
var builtInNumberFormats = map[int]string{
	0: "General", 1: "0", 2: "0.00", 3: "#,##0", 4: "#,##0.00", 9: "0%", 10: "0.00%", 11: "0.00E+00",
	12: "# ?/?", 13: "# ??/??", 14: "mm-dd-yy", 15: "d-mmm-yy", 16: "d-mmm", 17: "mmm-yy",
	18: "h:mm AM/PM", 19: "h:mm:ss AM/PM", 20: "h:mm", 21: "h:mm:ss", 22: `m/d/yy "h":mm`,
	37: "#,##0 ;(#,##0)", 38: "#,##0 ;[Red](#,##0)", 39: "#,##0.00 ;(#,##0.00)", 40: "#,##0.00 ;[Red](#,##0.00)",
	45: "mm:ss", 46: "[h]:mm:ss", 47: "mmss.0", 48: "##0.0E+0", 49: "@",
}

const (
	excelEpochOffsetDays  = 25569 // 1970-01-01 as a 1900-system serial
	excel1904OffsetDays   = 1462
	millisecondsPerDay    = 24 * 3600 * 1000
	maxJSDateMilliseconds = 8.64e15
)

// excelToDate is exceljs utils.excelToDate: Math.round((v - 25569 + offset) * 24 * 3600 * 1000) ms
// since the epoch, in UTC. valid=false when JS would produce an Invalid Date.
func excelToDate(serial float64, date1904 bool) (time.Time, bool) {
	offset := 0.0
	if date1904 {
		offset = excel1904OffsetDays
	}
	milliseconds := math.Floor((serial-excelEpochOffsetDays+offset)*24*3600*1000 + 0.5)
	if math.IsNaN(milliseconds) || math.Abs(milliseconds) > maxJSDateMilliseconds {
		return time.Time{}, false
	}
	return time.UnixMilli(int64(milliseconds)).UTC(), true
}

// dateToExcel is exceljs utils.dateToExcel for the 1900 system.
func dateToExcel(instant time.Time) float64 {
	return excelEpochOffsetDays + float64(instant.UnixMilli())/millisecondsPerDay
}
