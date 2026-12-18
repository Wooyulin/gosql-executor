package executor

import (
	"os"
	"path/filepath"
	"sql-executor/config"
	"sql-executor/internal/output"
	"sql-executor/pkg/logger"
	"strings"
	"testing"
)

func TestBuildDescribeAndMetaQueries(t *testing.T) {
	sql, err := buildDescribeQuery(DialectMySQL, "`mydb`.`users`;")
	if err != nil || sql != "DESCRIBE `mydb`.`users`" {
		t.Fatalf("mysql describe = (%q, %v)", sql, err)
	}

	sql, err = buildDescribeQuery(DialectPostgres, "public.orders")
	if err != nil || !strings.Contains(sql, "table_schema = 'public'") || !strings.Contains(sql, "table_name = 'orders'") {
		t.Fatalf("pgsql describe = (%q, %v)", sql, err)
	}

	sql, err = buildDescribeQuery(DialectOracle, "hr.employees")
	if err != nil || !strings.Contains(sql, "owner = 'HR'") || !strings.Contains(sql, "table_name = 'EMPLOYEES'") {
		t.Fatalf("oracle describe = (%q, %v)", sql, err)
	}

	if _, err := buildDescribeQuery(DialectMySQL, "users; DROP TABLE users"); err == nil {
		t.Fatalf("expected invalid identifier error for SQL injection attempt")
	}

	if q, ok := buildTablesQuery(DialectMySQL); !ok || q != "SHOW TABLES" {
		t.Fatalf("mysql tables = (%q, %v)", q, ok)
	}
	if q, ok := buildDatabasesQuery(DialectOracle); !ok || !strings.Contains(q, "all_users") {
		t.Fatalf("oracle dbs = (%q, %v)", q, ok)
	}
}

func TestHandleMetaCommandsState(t *testing.T) {
	outCfg := &config.OutputConfig{
		Directory:     t.TempDir(),
		Format:        "csv",
		ShowInConsole: true,
		SaveToFile:    true,
	}
	exec := &SQLExecutor{
		writer:       output.NewWriter(outCfg),
		logger:       logger.NewLogger(),
		buf:          NewSQLBuffer(DialectMySQL),
		consoleLimit: 100,
	}

	// Exit / quit
	for _, cmd := range []string{"exit", "QUIT;", `\q`, `\Q;`} {
		handled, shouldExit := exec.handleMetaCommand(cmd)
		if !handled || !shouldExit {
			t.Fatalf("command %q -> (%v, %v), want (true, true)", cmd, handled, shouldExit)
		}
	}

	// Output controls
	exec.handleMetaCommand(`\x`)
	if !exec.verticalMode {
		t.Fatalf("expected verticalMode=true after \\x")
	}
	exec.handleMetaCommand(`\x off`)
	if exec.verticalMode {
		t.Fatalf("expected verticalMode=false after \\x off")
	}

	exec.handleMetaCommand(`\export off`)
	if outCfg.SaveToFile {
		t.Fatalf("expected SaveToFile=false")
	}

	exec.handleMetaCommand(`\format json`)
	if outCfg.Format != "json" {
		t.Fatalf("expected Format=json, got %q", outCfg.Format)
	}

	exec.handleMetaCommand(`\limit 25`)
	if exec.consoleLimit != 25 {
		t.Fatalf("expected consoleLimit=25, got %d", exec.consoleLimit)
	}

	exec.handleMetaCommand(`\o "custom.csv"`)
	if exec.nextOutputFile != "custom.csv" {
		t.Fatalf("expected nextOutputFile=custom.csv, got %q", exec.nextOutputFile)
	}
	exec.handleMetaCommand(`\o clear`)
	if exec.nextOutputFile != "" {
		t.Fatalf("expected nextOutputFile cleared")
	}

	// While in multi-line SQL buffer, only \c should be intercepted
	exec.buf.AddLine("SELECT 1")
	if handled, _ := exec.handleMetaCommand("exit"); handled {
		t.Fatalf("exit inside multi-line buffer should not trigger meta command")
	}
	if handled, _ := exec.handleMetaCommand(`\c`); !handled || !exec.buf.IsEmpty() {
		t.Fatalf("\\c should clear multi-line buffer")
	}
}

func TestHistoryRecordingAndSnapshot(t *testing.T) {
	histPath := filepath.Join(t.TempDir(), ".gosql_history")
	if err := os.WriteFile(histPath, []byte("SELECT 1;\nSELECT 2;\n"), 0600); err != nil {
		t.Fatalf("write history: %v", err)
	}

	exec := &SQLExecutor{
		historyFile: histPath,
	}
	exec.loadHistorySnapshot()
	if len(exec.history) != 2 {
		t.Fatalf("loaded history len = %d, want 2", len(exec.history))
	}

	exec.recordHistory("SELECT 2;") // duplicate of last should be ignored
	if len(exec.history) != 2 {
		t.Fatalf("duplicate history entry was added")
	}

	exec.recordHistory("SELECT 3;")
	if len(exec.history) != 3 || exec.history[2] != "SELECT 3;" {
		t.Fatalf("unexpected history: %+v", exec.history)
	}
}
