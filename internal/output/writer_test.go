package output

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"sql-executor/config"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDisplayWidthAndTruncate(t *testing.T) {
	if got := displayWidth("hello"); got != 5 {
		t.Fatalf("displayWidth(hello) = %d, want 5", got)
	}
	if got := displayWidth("中文测试"); got != 8 {
		t.Fatalf("displayWidth(中文测试) = %d, want 8", got)
	}
	if got := displayWidth("ab中文"); got != 6 {
		t.Fatalf("displayWidth(ab中文) = %d, want 6", got)
	}

	longCN := strings.Repeat("中", 30) // 90 bytes, width 60
	truncated := truncateByWidth(longCN, 50)
	if !utf8.ValidString(truncated) {
		t.Fatalf("truncated string is invalid UTF-8: %q", truncated)
	}
	if displayWidth(truncated) > 50 {
		t.Fatalf("truncated width = %d, want <= 50", displayWidth(truncated))
	}
	if !strings.HasSuffix(truncated, "...") {
		t.Fatalf("truncated string should end with ..., got %q", truncated)
	}
}

func TestFormatExportAndJSONValues(t *testing.T) {
	longStr := strings.Repeat("数据测试_", 20) // > 100 bytes
	if got := formatExportValue(longStr); got != longStr {
		t.Fatalf("formatExportValue truncated string: got len %d, want %d", len(got), len(longStr))
	}
	if got := formatExportValue([]byte(longStr)); got != longStr {
		t.Fatalf("formatExportValue truncated []byte")
	}
	if got := formatExportValue(nil); got != "NULL" {
		t.Fatalf("formatExportValue(nil) = %q, want NULL", got)
	}

	jv := formatJSONValue([]byte("hello 世界"))
	s, ok := jv.(string)
	if !ok || s != "hello 世界" {
		t.Fatalf("formatJSONValue([]byte) = %#v (%T), want string %q", jv, jv, "hello 世界")
	}
	if formatJSONValue(nil) != nil {
		t.Fatalf("formatJSONValue(nil) should be nil")
	}
}

func TestDisplayHorizontalAndVertical(t *testing.T) {
	var buf bytes.Buffer
	w := &FileWriter{
		config: &config.OutputConfig{ShowInConsole: true},
		out:    &buf,
	}

	cols := []string{"id", "name", "note"}
	rows := [][]interface{}{
		{1, []byte("张三"), "line1\nline2"},
		{2, "Alice", strings.Repeat("x", 60)},
		{3, "Bob", "ok"},
	}

	shown := w.displayHorizontal(cols, rows, 2)
	if shown != 2 {
		t.Fatalf("displayHorizontal shown = %d, want 2", shown)
	}
	out := buf.String()
	if !strings.Contains(out, "张三") || !strings.Contains(out, "line1 line2") {
		t.Fatalf("horizontal output missing expected content:\n%s", out)
	}
	if !strings.Contains(out, "1 more row(s) omitted") {
		t.Fatalf("horizontal output missing omission notice:\n%s", out)
	}
	// Verify every table line has consistent display width
	var tableLineWidths []int
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.HasPrefix(line, "+") || strings.HasPrefix(line, "|") {
			tableLineWidths = append(tableLineWidths, displayWidth(line))
		}
	}
	for i := 1; i < len(tableLineWidths); i++ {
		if tableLineWidths[i] != tableLineWidths[0] {
			t.Fatalf("table line %d width %d != line 0 width %d\n%s", i, tableLineWidths[i], tableLineWidths[0], out)
		}
	}

	// Vertical mode should show full >50 char values without truncation
	buf.Reset()
	longVal := strings.Repeat("v", 70)
	shown = w.displayVertical([]string{"id", "payload"}, [][]interface{}{{1, longVal}}, 0)
	if shown != 1 {
		t.Fatalf("displayVertical shown = %d, want 1", shown)
	}
	vOut := buf.String()
	if !strings.Contains(vOut, "*************************** 1. row ***************************") {
		t.Fatalf("vertical output missing header:\n%s", vOut)
	}
	if !strings.Contains(vOut, longVal) {
		t.Fatalf("vertical output truncated long value:\n%s", vOut)
	}
}

func TestWriteCSVAndJSONNoTruncation(t *testing.T) {
	dir := t.TempDir()
	w := NewWriter(&config.OutputConfig{
		Directory: dir,
		Format:    "csv",
	}).(*FileWriter)

	cols := []string{"id", "text"}
	longChinese := strings.Repeat("测试内容", 25) // 100 runes, 300 bytes
	rows := [][]interface{}{
		{1, []byte(longChinese)},
	}

	csvPath := filepath.Join(dir, "out.csv")
	if err := w.writeCSV(csvPath, cols, rows); err != nil {
		t.Fatalf("writeCSV failed: %v", err)
	}
	f, err := os.Open(csvPath)
	if err != nil {
		t.Fatalf("open csv: %v", err)
	}
	defer f.Close()
	records, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	if len(records) != 2 || records[1][1] != longChinese {
		t.Fatalf("CSV content mismatch: %+v", records)
	}

	jsonPath := filepath.Join(dir, "out.json")
	if err := w.writeJSON(jsonPath, cols, rows); err != nil {
		t.Fatalf("writeJSON failed: %v", err)
	}
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatalf("read json: %v", err)
	}
	var decoded []map[string]interface{}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, string(data))
	}
	if len(decoded) != 1 || decoded[0]["text"] != longChinese {
		t.Fatalf("JSON decoded mismatch: %+v", decoded)
	}
}

func TestResolveOutputTarget(t *testing.T) {
	w := &FileWriter{
		config: &config.OutputConfig{
			Directory: "./output",
			Format:    "csv",
		},
	}

	p, f := w.resolveOutputTarget(WriteOptions{Filename: "query_result_1"})
	if p != filepath.Join("./output", "query_result_1.csv") || f != "csv" {
		t.Fatalf("default resolve = (%q, %q)", p, f)
	}

	p, f = w.resolveOutputTarget(WriteOptions{Filename: "report.json", CustomPath: true})
	if p != filepath.Join("./output", "report.json") || f != "json" {
		t.Fatalf("custom filename resolve = (%q, %q)", p, f)
	}

	p, f = w.resolveOutputTarget(WriteOptions{Filename: "sub/report", CustomPath: true})
	if p != "sub/report.csv" || f != "csv" {
		t.Fatalf("custom relative path resolve = (%q, %q)", p, f)
	}
}
