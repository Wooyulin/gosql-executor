package executor

import (
	"strings"
	"testing"
)

func feedLines(buf *SQLBuffer, lines []string) []Statement {
	var all []Statement
	for _, l := range lines {
		all = append(all, buf.AddLine(l)...)
	}
	return all
}

func TestSQLBufferMultiLineWithBlankLinesAndCRLF(t *testing.T) {
	buf := NewSQLBuffer(DialectMySQL)
	lines := []string{
		"SELECT u.id,\r",
		"       u.name\r",
		"\r",
		"FROM users u\r",
		"WHERE u.status = 1;\r",
	}

	stmts := feedLines(buf, lines)
	if len(stmts) != 1 {
		t.Fatalf("got %d statements, want 1: %+v", len(stmts), stmts)
	}
	if stmts[0].Vertical {
		t.Fatalf("expected Vertical=false")
	}
	if !strings.Contains(stmts[0].SQL, "\nFROM users u\n") {
		t.Fatalf("newlines were not preserved: %q", stmts[0].SQL)
	}
	if !buf.IsEmpty() {
		t.Fatalf("buffer should be empty after semicolon")
	}
}

func TestSQLBufferCommentsAndQuotes(t *testing.T) {
	buf := NewSQLBuffer(DialectMySQL)
	lines := []string{
		"SELECT 'a;b' AS s, -- comment with ; and 'quote",
		"       \"col;1\" AS c, /* block ; comment */",
		"       'line1",
		"line2' AS multi,",
		"       'it''s \\'ok\\'' AS esc",
		"FROM t; -- trailing comment",
	}

	stmts := feedLines(buf, lines)
	if len(stmts) != 1 {
		t.Fatalf("got %d statements, want 1: %+v", len(stmts), stmts)
	}
	if !buf.IsEmpty() {
		t.Fatalf("buffer should be empty after trailing comment following semicolon, prompt=%q", buf.Prompt())
	}
	if !strings.Contains(stmts[0].SQL, "'line1\nline2'") {
		t.Fatalf("multi-line string broken: %q", stmts[0].SQL)
	}
}

func TestSQLBufferMultipleStatementsInSinglePaste(t *testing.T) {
	buf := NewSQLBuffer(DialectPostgres)
	stmts := feedLines(buf, []string{
		"SELECT 1; SELECT 2;",
		"INSERT INTO logs(msg) VALUES ('a;b');",
	})

	if len(stmts) != 3 {
		t.Fatalf("got %d statements, want 3: %+v", len(stmts), stmts)
	}
	if stmts[0].SQL != "SELECT 1" || stmts[1].SQL != "SELECT 2" || stmts[2].SQL != "INSERT INTO logs(msg) VALUES ('a;b')" {
		t.Fatalf("unexpected statements: %+v", stmts)
	}
}

func TestSQLBufferPostgresDollarQuotingAndNestedBlockComments(t *testing.T) {
	buf := NewSQLBuffer(DialectPostgres)

	if stmts := buf.AddLine("SELECT $fn$hello; world"); len(stmts) != 0 {
		t.Fatalf("dollar quote closed prematurely")
	}
	if buf.Prompt() != "  $> " {
		t.Fatalf("prompt = %q, want %q", buf.Prompt(), "  $> ")
	}
	stmts := buf.AddLine("still inside$fn$;")
	if len(stmts) != 1 {
		t.Fatalf("got %d statements, want 1", len(stmts))
	}

	// Nested block comment
	if stmts := buf.AddLine("/* outer /* inner */"); len(stmts) != 0 || buf.State() != StateBlockComment {
		t.Fatalf("expected StateBlockComment for nested comment, got %v", buf.State())
	}
	if buf.Prompt() != "  *> " {
		t.Fatalf("prompt = %q, want %q", buf.Prompt(), "  *> ")
	}
	stmts = buf.AddLine("still comment */ SELECT 42;")
	if len(stmts) != 1 || !strings.Contains(stmts[0].SQL, "SELECT 42") {
		t.Fatalf("unexpected result after nested block comment: %+v", stmts)
	}
}

func TestSQLBufferVerticalTerminatorAndPrompts(t *testing.T) {
	buf := NewSQLBuffer(DialectMySQL)
	if buf.Prompt() != "SQL> " {
		t.Fatalf("initial prompt = %q", buf.Prompt())
	}
	if stmts := buf.AddLine("SELECT 'open"); len(stmts) != 0 || buf.Prompt() != "  '> " {
		t.Fatalf("single quote prompt = %q", buf.Prompt())
	}
	if stmts := buf.AddLine("closed'"); len(stmts) != 0 || buf.Prompt() != "  -> " {
		t.Fatalf("continuation prompt = %q", buf.Prompt())
	}
	stmts := buf.AddLine(`\G`)
	if len(stmts) != 1 || !stmts[0].Vertical {
		t.Fatalf("expected 1 vertical statement, got %+v", stmts)
	}

	// Double quote and backtick prompts
	buf.AddLine(`SELECT "unclosed`)
	if buf.Prompt() != "  \"> " {
		t.Fatalf("double quote prompt = %q", buf.Prompt())
	}
	buf.Reset()
	buf.AddLine("SELECT `unclosed")
	if buf.Prompt() != "  `> " {
		t.Fatalf("backtick prompt = %q", buf.Prompt())
	}
}

func TestSQLBufferFlush(t *testing.T) {
	buf := NewSQLBuffer(DialectOracle)
	if stmts := buf.AddLine("SELECT 1 FROM dual"); len(stmts) != 0 {
		t.Fatalf("expected 0 statements before flush")
	}
	flushed := buf.Flush()
	if flushed == nil || flushed.SQL != "SELECT 1 FROM dual" {
		t.Fatalf("flushed = %+v", flushed)
	}
	if !buf.IsEmpty() {
		t.Fatalf("buffer should be empty after Flush")
	}
}

func TestCollapseForHistory(t *testing.T) {
	stmt := Statement{
		SQL: "SELECT id, -- user id\n       name\nFROM users\nWHERE flag = 'a  b';",
	}
	// Strip trailing ; from SQL as AddLine does
	stmt.SQL = strings.TrimSuffix(stmt.SQL, ";")
	collapsed := CollapseForHistory(stmt, DialectMySQL)

	if strings.ContainsAny(collapsed, "\r\n") {
		t.Fatalf("collapsed history contains newline: %q", collapsed)
	}
	if !strings.Contains(collapsed, "/* user id */") {
		t.Fatalf("line comment not converted safely: %q", collapsed)
	}
	if !strings.Contains(collapsed, "'a  b'") {
		t.Fatalf("spaces inside string literal were altered: %q", collapsed)
	}
	if !strings.HasSuffix(collapsed, ";") {
		t.Fatalf("expected trailing semicolon: %q", collapsed)
	}

	vStmt := Statement{SQL: "SHOW STATUS", Vertical: true}
	if got := CollapseForHistory(vStmt, DialectMySQL); got != `SHOW STATUS\G` {
		t.Fatalf("vertical history = %q, want %q", got, `SHOW STATUS\G`)
	}
}

func TestIsQueryStatement(t *testing.T) {
	cases := []struct {
		sql     string
		dialect Dialect
		want    bool
	}{
		{"SELECT 1", DialectMySQL, true},
		{"-- lead comment\nWITH cte AS (SELECT 1) SELECT * FROM cte", DialectPostgres, true},
		{"/* c */ SHOW TABLES", DialectMySQL, true},
		{"DESC users", DialectMySQL, true},
		{"INSERT INTO t VALUES (1)", DialectMySQL, false},
		{"INSERT INTO t VALUES (1) RETURNING id", DialectPostgres, true},
		{"UPDATE t SET a = 1", DialectOracle, false},
		{"DELETE FROM t WHERE id = 1 RETURNING *", DialectPostgres, true},
		{"CREATE TABLE t (id INT)", DialectMySQL, false},
	}

	for _, tc := range cases {
		if got := IsQueryStatement(tc.sql, tc.dialect); got != tc.want {
			t.Errorf("IsQueryStatement(%q) = %v, want %v", tc.sql, got, tc.want)
		}
	}
}
