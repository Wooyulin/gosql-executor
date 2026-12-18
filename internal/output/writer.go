package output

import (
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sql-executor/config"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/width"
)

const (
	// 批量处理的行数
	batchSize = 1000
	// 最大文件大小 (1GB)
	maxFileSize = 1 << 30
	// 控制台水平表格单元格最大显示宽度（列宽）
	defaultMaxCellWidth = 50
	// 默认控制台最大显示行数
	defaultMaxDisplayRows = 100
)

type WriteOptions struct {
	Filename   string // base name without ext, or explicit path when CustomPath is true
	CustomPath bool   // true when set via \o
	Vertical   bool   // true for \G or \x vertical display
	MaxRows    int    // console display limit; <= 0 means unlimited
	SkipExport bool   // true for metadata commands (\dt, \d, \l) so no CSV/JSON file is created
	ForceSave  bool   // true when user explicitly ran \o <file>
}

type WriteResult struct {
	TotalRows     int
	DisplayedRows int
	FilePath      string // non-empty when written to disk
}

type Writer interface {
	Write(filename string, rows *sql.Rows) error
	WriteWithOptions(opts WriteOptions, rows *sql.Rows) (*WriteResult, error)
	Config() *config.OutputConfig
}

type FileWriter struct {
	config *config.OutputConfig
	out    io.Writer
}

func NewWriter(cfg *config.OutputConfig) Writer {
	return &FileWriter{
		config: cfg,
		out:    os.Stdout,
	}
}

func (w *FileWriter) outputWriter() io.Writer {
	if w.out != nil {
		return w.out
	}
	return os.Stdout
}

func (w *FileWriter) Write(filename string, rows *sql.Rows) error {
	_, err := w.WriteWithOptions(WriteOptions{
		Filename: filename,
		MaxRows:  defaultMaxDisplayRows,
	}, rows)
	return err
}

func (w *FileWriter) WriteWithOptions(opts WriteOptions, rows *sql.Rows) (*WriteResult, error) {
	columns, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get columns: %w", err)
	}

	values := make([]interface{}, len(columns))
	valuePtrs := make([]interface{}, len(columns))
	for i := range values {
		valuePtrs[i] = &values[i]
	}

	var allRows [][]interface{}
	for rows.Next() {
		if err := rows.Scan(valuePtrs...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		rowValues := make([]interface{}, len(values))
		for i, v := range values {
			// Copy []byte so driver buffer reuse never overwrites earlier rows.
			if b, ok := v.([]byte); ok {
				cp := make([]byte, len(b))
				copy(cp, b)
				rowValues[i] = cp
			} else {
				rowValues[i] = v
			}
		}
		allRows = append(allRows, rowValues)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read rows: %w", err)
	}

	result := &WriteResult{
		TotalRows: len(allRows),
	}

	if w.config.ShowInConsole || opts.SkipExport {
		if opts.Vertical {
			result.DisplayedRows = w.displayVertical(columns, allRows, opts.MaxRows)
		} else {
			result.DisplayedRows = w.displayHorizontal(columns, allRows, opts.MaxRows)
		}
	}

	if opts.SkipExport || (!w.config.SaveToFile && !opts.ForceSave) {
		return result, nil
	}

	fullPath, format := w.resolveOutputTarget(opts)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		return result, fmt.Errorf("failed to create output directory: %w", err)
	}

	if format == "json" {
		if err := w.writeJSON(fullPath, columns, allRows); err != nil {
			return result, err
		}
	} else {
		if err := w.writeCSV(fullPath, columns, allRows); err != nil {
			return result, err
		}
	}

	result.FilePath = fullPath
	return result, nil
}

func (w *FileWriter) resolveOutputTarget(opts WriteOptions) (fullPath string, format string) {
	format = strings.ToLower(strings.TrimSpace(w.config.Format))
	if format != "json" {
		format = "csv"
	}

	if !opts.CustomPath {
		ext := "." + format
		return filepath.Join(w.config.Directory, opts.Filename+ext), format
	}

	name := strings.TrimSpace(opts.Filename)
	lowerExt := strings.ToLower(filepath.Ext(name))
	switch lowerExt {
	case ".json":
		format = "json"
	case ".csv":
		format = "csv"
	default:
		name += "." + format
	}

	if filepath.IsAbs(name) || filepath.Dir(name) != "." {
		return name, format
	}
	return filepath.Join(w.config.Directory, name), format
}

func (w *FileWriter) displayHorizontal(columns []string, rows [][]interface{}, maxRows int) int {
	out := w.outputWriter()
	if len(rows) == 0 {
		fmt.Fprintln(out, "Empty set")
		fmt.Fprintln(out)
		return 0
	}

	displayCount := len(rows)
	if maxRows > 0 && displayCount > maxRows {
		displayCount = maxRows
	}

	colWidths := make([]int, len(columns))
	for j, col := range columns {
		colWidths[j] = displayWidth(col)
	}

	grid := make([][]string, displayCount)
	for i := 0; i < displayCount; i++ {
		grid[i] = make([]string, len(columns))
		for j, v := range rows[i] {
			cell := formatConsoleCell(v, defaultMaxCellWidth)
			grid[i][j] = cell
			if cw := displayWidth(cell); cw > colWidths[j] {
				colWidths[j] = cw
			}
		}
	}

	border := buildHorizontalBorder(colWidths)
	fmt.Fprintln(out, border)
	fmt.Fprintln(out, formatTableRow(columns, colWidths))
	fmt.Fprintln(out, border)
	for _, row := range grid {
		fmt.Fprintln(out, formatTableRow(row, colWidths))
	}
	fmt.Fprintln(out, border)

	if len(rows) > displayCount {
		fmt.Fprintf(out, "... %d more row(s) omitted (use \\limit 0 to show all) ...\n", len(rows)-displayCount)
	}
	fmt.Fprintln(out)
	return displayCount
}

func (w *FileWriter) displayVertical(columns []string, rows [][]interface{}, maxRows int) int {
	out := w.outputWriter()
	if len(rows) == 0 {
		fmt.Fprintln(out, "Empty set")
		fmt.Fprintln(out)
		return 0
	}

	displayCount := len(rows)
	if maxRows > 0 && displayCount > maxRows {
		displayCount = maxRows
	}

	maxLabelWidth := 0
	for _, col := range columns {
		if cw := displayWidth(col); cw > maxLabelWidth {
			maxLabelWidth = cw
		}
	}

	indent := strings.Repeat(" ", maxLabelWidth+2)
	for i := 0; i < displayCount; i++ {
		fmt.Fprintf(out, "*************************** %d. row ***************************\n", i+1)
		for j, col := range columns {
			pad := strings.Repeat(" ", maxLabelWidth-displayWidth(col))
			val := formatExportValue(rows[i][j])
			val = strings.ReplaceAll(val, "\r\n", "\n")
			val = strings.ReplaceAll(val, "\r", "\n")
			lines := strings.Split(val, "\n")
			fmt.Fprintf(out, "%s%s: %s\n", pad, col, lines[0])
			for _, extra := range lines[1:] {
				fmt.Fprintf(out, "%s%s\n", indent, extra)
			}
		}
	}

	if len(rows) > displayCount {
		fmt.Fprintf(out, "... %d more row(s) omitted (use \\limit 0 to show all) ...\n", len(rows)-displayCount)
	}
	fmt.Fprintln(out)
	return displayCount
}

func buildHorizontalBorder(colWidths []int) string {
	var sb strings.Builder
	sb.WriteByte('+')
	for _, cw := range colWidths {
		sb.WriteString(strings.Repeat("-", cw+2))
		sb.WriteByte('+')
	}
	return sb.String()
}

func formatTableRow(cells []string, colWidths []int) string {
	var sb strings.Builder
	sb.WriteByte('|')
	for j, cell := range cells {
		sb.WriteByte(' ')
		sb.WriteString(cell)
		pad := colWidths[j] - displayWidth(cell)
		if pad > 0 {
			sb.WriteString(strings.Repeat(" ", pad))
		}
		sb.WriteString(" |")
	}
	return sb.String()
}

func (w *FileWriter) writeCSV(filePath string, columns []string, rows [][]interface{}) error {
	file, err := os.Create(filePath)
	if err != nil {
		return fmt.Errorf("failed to create CSV file: %w", err)
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	if err := writer.Write(columns); err != nil {
		return fmt.Errorf("failed to write CSV header: %w", err)
	}

	for i, row := range rows {
		strRow := make([]string, len(row))
		for j, v := range row {
			strRow[j] = formatExportValue(v)
		}

		if err := writer.Write(strRow); err != nil {
			return fmt.Errorf("failed to write CSV row: %w", err)
		}

		if (i+1)%batchSize == 0 {
			writer.Flush()
			if err := writer.Error(); err != nil {
				return fmt.Errorf("failed to flush CSV writer: %w", err)
			}
			if fileInfo, err := file.Stat(); err == nil {
				if fileInfo.Size() > maxFileSize {
					return fmt.Errorf("file size exceeds 1GB limit")
				}
			}
		}
	}

	writer.Flush()
	return writer.Error()
}

func (w *FileWriter) writeJSON(filePath string, columns []string, rows [][]interface{}) error {
	file, err := os.Create(filePath)
	if err != nil {
		return fmt.Errorf("failed to create JSON file: %w", err)
	}
	defer file.Close()

	if _, err := file.WriteString("[\n"); err != nil {
		return fmt.Errorf("failed to write JSON header: %w", err)
	}

	encoder := json.NewEncoder(file)
	encoder.SetIndent("  ", "  ")

	for i, row := range rows {
		rowMap := make(map[string]interface{}, len(columns))
		for j, col := range columns {
			rowMap[col] = formatJSONValue(row[j])
		}

		if i > 0 {
			if _, err := file.WriteString(",\n"); err != nil {
				return fmt.Errorf("failed to write JSON separator: %w", err)
			}
		}

		if err := encoder.Encode(rowMap); err != nil {
			return fmt.Errorf("failed to write JSON row: %w", err)
		}

		if (i+1)%batchSize == 0 {
			if fileInfo, err := file.Stat(); err == nil {
				if fileInfo.Size() > maxFileSize {
					return fmt.Errorf("file size exceeds 1GB limit")
				}
			}
		}
	}

	if _, err := file.WriteString("]"); err != nil {
		return fmt.Errorf("failed to write JSON footer: %w", err)
	}

	return nil
}

// formatExportValue formats values completely without truncation for CSV/vertical output.
func formatExportValue(v interface{}) string {
	if v == nil {
		return "NULL"
	}
	switch v := v.(type) {
	case []byte:
		return string(v)
	case time.Time:
		if v.Nanosecond() == 0 {
			return v.Format("2006-01-02 15:04:05")
		}
		return v.Format(time.RFC3339)
	case string:
		return v
	default:
		return fmt.Sprintf("%v", v)
	}
}

// formatJSONValue converts UTF-8 []byte values into strings so JSON exports don't emit Base64.
func formatJSONValue(v interface{}) interface{} {
	if v == nil {
		return nil
	}
	switch v := v.(type) {
	case []byte:
		if utf8.Valid(v) {
			return string(v)
		}
		return v
	case time.Time:
		return v.Format(time.RFC3339)
	default:
		return v
	}
}

func formatConsoleCell(v interface{}, maxWidth int) string {
	s := formatExportValue(v)
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return truncateByWidth(s, maxWidth)
}

func displayWidth(s string) int {
	w := 0
	for _, r := range s {
		if r == '\t' {
			w += 4
			continue
		}
		if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Cf, r) || r == '\r' || r == '\n' {
			continue
		}
		switch width.LookupRune(r).Kind() {
		case width.EastAsianWide, width.EastAsianFullwidth:
			w += 2
		default:
			w += 1
		}
	}
	return w
}

func runeDisplayWidth(r rune) int {
	if r == '\t' {
		return 4
	}
	if unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Cf, r) || r == '\r' || r == '\n' {
		return 0
	}
	switch width.LookupRune(r).Kind() {
	case width.EastAsianWide, width.EastAsianFullwidth:
		return 2
	default:
		return 1
	}
}

func truncateByWidth(s string, maxWidth int) string {
	if maxWidth <= 0 || displayWidth(s) <= maxWidth {
		return s
	}
	if maxWidth <= 3 {
		var sb strings.Builder
		w := 0
		for _, r := range s {
			rw := runeDisplayWidth(r)
			if w+rw > maxWidth {
				break
			}
			sb.WriteRune(r)
			w += rw
		}
		return sb.String()
	}

	limit := maxWidth - 3
	var sb strings.Builder
	w := 0
	for _, r := range s {
		rw := runeDisplayWidth(r)
		if w+rw > limit {
			break
		}
		sb.WriteRune(r)
		w += rw
	}
	sb.WriteString("...")
	return sb.String()
}

// Config returns the output configuration.
func (w *FileWriter) Config() *config.OutputConfig {
	return w.config
}
