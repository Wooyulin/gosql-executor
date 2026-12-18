package executor

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

var validIdentifierPattern = regexp.MustCompile(`^[A-Za-z0-9_$.]+$`)

func (e *SQLExecutor) handleMetaCommand(line string) (handled bool, shouldExit bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return false, false
	}

	// While inside a multi-line statement, only allow \c on its own line to clear the buffer.
	if !e.buf.IsEmpty() {
		if strings.EqualFold(trimmed, `\c`) {
			e.buf.Reset()
			fmt.Println("Query buffer cleared.")
			fmt.Println()
			return true, false
		}
		return false, false
	}

	bare := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(trimmed, ";")))
	switch bare {
	case "exit", "quit":
		return true, true
	case "help":
		e.printHelp()
		return true, false
	}

	if !strings.HasPrefix(trimmed, `\`) {
		return false, false
	}

	// Strip optional trailing semicolon on backslash meta-commands (e.g., \dt; or \q;).
	trimmed = strings.TrimSpace(strings.TrimSuffix(trimmed, ";"))
	cmd, arg := splitMetaCommand(trimmed)

	switch strings.ToLower(cmd) {
	case `\q`, `\quit`, `\exit`:
		return true, true
	case `\h`, `\?`:
		e.printHelp()
	case `\c`:
		e.buf.Reset()
		fmt.Println("Query buffer cleared.")
		fmt.Println()
	case `\clear`:
		if e.rl != nil {
			e.rl.ClearScreen()
		} else {
			fmt.Print("\x1b[H\x1b[2J")
		}
	case `\status`, `\conninfo`:
		e.printStatus()
	case `\dt`, `\tables`:
		e.execMetaTables()
	case `\d`, `\desc`:
		e.execMetaDescribe(arg)
	case `\l`, `\dbs`:
		e.execMetaDatabases()
	case `\x`:
		e.cmdVertical(arg)
	case `\export`:
		e.cmdExport(arg)
	case `\format`:
		e.cmdFormat(arg)
	case `\limit`:
		e.cmdLimit(arg)
	case `\o`:
		e.cmdOutputFile(arg)
	case `\history`:
		e.cmdHistory(arg)
	case `\i`, `\.`:
		e.cmdIncludeFile(arg)
	default:
		fmt.Printf("Unknown command: %s. Type \\h for help.\n\n", cmd)
	}

	return true, false
}

func splitMetaCommand(s string) (cmd string, arg string) {
	idx := strings.IndexAny(s, " \t")
	if idx == -1 {
		return s, ""
	}
	return s[:idx], strings.TrimSpace(s[idx+1:])
}

func (e *SQLExecutor) printHelp() {
	fmt.Print(`Meta-commands:
  \h, \?, help           Show this help message
  \q, exit, quit         Exit the client
  \c                     Clear the current multi-line query buffer
  \clear                 Clear the terminal screen
  \status, \conninfo     Show current connection and output settings

Schema & Metadata:
  \dt, \tables           List tables in the current database/schema
  \d <table>             Describe columns of a table (supports schema.table)
  \l, \dbs               List databases / schemas

Output & Formatting:
  \x [on|off]            Toggle or set vertical (expanded) display mode
  ... \G                 Execute a single statement in vertical display mode
  \export [on|off]       Toggle or set saving query results to files
  \format [csv|json]     Set file export format
  \limit [N]             Set max rows displayed in console (0 = unlimited)
  \o [file|off]          Set custom output file for the next query
  \history [N]           Show recent command history (default 20)
  \i <file>, \. <file>   Execute SQL statements from a file

Shortcuts:
  Backspace / Ctrl+H     Delete character before cursor
  Delete / Ctrl+D        Delete character at cursor (Ctrl+D on empty line exits)
  Left / Right           Move cursor by character
  Ctrl+Left / Alt+Left   Move backward one word (also Alt+B)
  Ctrl+Right / Alt+Right Move forward one word (also Alt+F)
  Home / End / Ctrl+A/E  Jump to beginning / end of line
  Up / Down / Ctrl+P/N   Navigate command history
  Ctrl+R / Ctrl+S        Incremental reverse / forward history search
  Ctrl+W / Alt+Backspace Delete word before cursor
  Ctrl+U / Ctrl+K        Delete to start / end of line (Ctrl+Y to yank)
  Ctrl+_                 Undo last edit
  Ctrl+L                 Clear screen
  Ctrl+C                 Cancel current input buffer or running query

`)
}

func (e *SQLExecutor) printStatus() {
	outCfg := e.writer.Config()
	histPath := e.historyFile
	if histPath == "" {
		histPath = "(disabled)"
	}
	nextOut := e.nextOutputFile
	if nextOut == "" {
		nextOut = "(auto)"
	}

	fmt.Printf("Database Type : %s\n", e.db.Type())
	fmt.Printf("Username      : %s\n", e.db.GetConfig().Username)
	fmt.Printf("DSN           : %s\n", e.db.SanitizedDSN())
	fmt.Printf("Console Output: %v (limit: %d, vertical: %v)\n", outCfg.ShowInConsole, e.consoleLimit, e.verticalMode)
	fmt.Printf("File Export   : %v (format: %s, dir: %s, next \\o: %s)\n", outCfg.SaveToFile, outCfg.Format, outCfg.Directory, nextOut)
	fmt.Printf("History File  : %s\n\n", histPath)
}

func (e *SQLExecutor) cmdVertical(arg string) {
	switch strings.ToLower(arg) {
	case "":
		e.verticalMode = !e.verticalMode
	case "on", "true", "1":
		e.verticalMode = true
	case "off", "false", "0":
		e.verticalMode = false
	default:
		fmt.Println("Usage: \\x [on|off]")
		fmt.Println()
		return
	}
	if e.verticalMode {
		fmt.Println("Expanded display is on.")
	} else {
		fmt.Println("Expanded display is off.")
	}
	fmt.Println()
}

func (e *SQLExecutor) cmdExport(arg string) {
	cfg := e.writer.Config()
	switch strings.ToLower(arg) {
	case "":
		fmt.Printf("File export is %s.\n\n", onOff(cfg.SaveToFile))
		return
	case "on", "true", "1":
		cfg.SaveToFile = true
	case "off", "false", "0":
		cfg.SaveToFile = false
	default:
		fmt.Println("Usage: \\export [on|off]")
		fmt.Println()
		return
	}
	fmt.Printf("File export is %s.\n\n", onOff(cfg.SaveToFile))
}

func (e *SQLExecutor) cmdFormat(arg string) {
	cfg := e.writer.Config()
	switch strings.ToLower(arg) {
	case "":
		fmt.Printf("Export format is %s.\n\n", cfg.Format)
		return
	case "csv", "json":
		cfg.Format = strings.ToLower(arg)
	default:
		fmt.Println("Usage: \\format [csv|json]")
		fmt.Println()
		return
	}
	fmt.Printf("Export format set to %s.\n\n", cfg.Format)
}

func (e *SQLExecutor) cmdLimit(arg string) {
	if arg == "" {
		if e.consoleLimit <= 0 {
			fmt.Println("Console display limit: unlimited (0).")
		} else {
			fmt.Printf("Console display limit: %d row(s).\n", e.consoleLimit)
		}
		fmt.Println()
		return
	}
	n, err := strconv.Atoi(arg)
	if err != nil || n < 0 {
		fmt.Println("Usage: \\limit <N> (N >= 0, 0 for unlimited)")
		fmt.Println()
		return
	}
	e.consoleLimit = n
	if n == 0 {
		fmt.Println("Console display limit set to unlimited.")
	} else {
		fmt.Printf("Console display limit set to %d row(s).\n", n)
	}
	fmt.Println()
}

func (e *SQLExecutor) cmdOutputFile(arg string) {
	switch strings.ToLower(arg) {
	case "":
		if e.nextOutputFile == "" {
			fmt.Println("Next custom output file: (none)")
		} else {
			fmt.Printf("Next custom output file: %s\n", e.nextOutputFile)
		}
	case "off", "clear":
		e.nextOutputFile = ""
		fmt.Println("Custom output file cleared.")
	default:
		e.nextOutputFile = trimQuotes(arg)
		fmt.Printf("Next query output will be saved to: %s\n", e.nextOutputFile)
	}
	fmt.Println()
}

func (e *SQLExecutor) cmdHistory(arg string) {
	if len(e.history) == 0 {
		fmt.Println("History is empty.")
		fmt.Println()
		return
	}
	limit := 20
	if arg != "" {
		n, err := strconv.Atoi(arg)
		if err != nil || n <= 0 {
			fmt.Println("Usage: \\history [N] (N > 0)")
			fmt.Println()
			return
		}
		limit = n
	}
	start := 0
	if len(e.history) > limit {
		start = len(e.history) - limit
	}
	for i := start; i < len(e.history); i++ {
		fmt.Printf("%4d  %s\n", i+1, e.history[i])
	}
	fmt.Println()
}

func (e *SQLExecutor) cmdIncludeFile(arg string) {
	if arg == "" {
		fmt.Println("Usage: \\i <file_path>")
		fmt.Println()
		return
	}
	path := trimQuotes(arg)
	if err := e.RunFile(path); err != nil {
		if os.IsNotExist(err) {
			fmt.Printf("File not found: %s\n\n", path)
			return
		}
		e.logger.Error("Failed to execute SQL file", err)
	}
}

func (e *SQLExecutor) execMetaTables() {
	sqlText, ok := buildTablesQuery(Dialect(e.db.Type()))
	if !ok {
		fmt.Printf("\\dt is not supported for database type %q.\n\n", e.db.Type())
		return
	}
	_ = e.executeStatement(Statement{SQL: sqlText}, true)
}

func (e *SQLExecutor) execMetaDatabases() {
	sqlText, ok := buildDatabasesQuery(Dialect(e.db.Type()))
	if !ok {
		fmt.Printf("\\l is not supported for database type %q.\n\n", e.db.Type())
		return
	}
	_ = e.executeStatement(Statement{SQL: sqlText}, true)
}

func (e *SQLExecutor) execMetaDescribe(arg string) {
	if arg == "" {
		fmt.Println("Usage: \\d <table>")
		fmt.Println()
		return
	}
	sqlText, err := buildDescribeQuery(Dialect(e.db.Type()), arg)
	if err != nil {
		fmt.Printf("Invalid table name %q: %v\n\n", arg, err)
		return
	}
	_ = e.executeStatement(Statement{SQL: sqlText}, true)
}

func buildTablesQuery(dialect Dialect) (string, bool) {
	switch dialect {
	case DialectMySQL:
		return "SHOW TABLES", true
	case DialectPostgres:
		return `SELECT table_schema, table_name, table_type
FROM information_schema.tables
WHERE table_schema NOT IN ('pg_catalog', 'information_schema')
ORDER BY table_schema, table_name`, true
	case DialectOracle:
		return "SELECT table_name FROM user_tables ORDER BY table_name", true
	default:
		return "", false
	}
}

func buildDatabasesQuery(dialect Dialect) (string, bool) {
	switch dialect {
	case DialectMySQL:
		return "SHOW DATABASES", true
	case DialectPostgres:
		return "SELECT datname AS database_name FROM pg_database WHERE datistemplate = false ORDER BY datname", true
	case DialectOracle:
		return "SELECT username AS schema_name FROM all_users ORDER BY username", true
	default:
		return "", false
	}
}

func buildDescribeQuery(dialect Dialect, rawTable string) (string, error) {
	ident := cleanIdentifier(rawTable)
	if ident == "" || !validIdentifierPattern.MatchString(ident) {
		return "", fmt.Errorf("identifier must match [A-Za-z0-9_$.]")
	}

	parts := strings.Split(ident, ".")
	if len(parts) > 2 {
		return "", fmt.Errorf("expected table or schema.table")
	}

	switch dialect {
	case DialectMySQL:
		if len(parts) == 2 {
			return fmt.Sprintf("DESCRIBE `%s`.`%s`", parts[0], parts[1]), nil
		}
		return fmt.Sprintf("DESCRIBE `%s`", parts[0]), nil
	case DialectPostgres:
		if len(parts) == 2 {
			return fmt.Sprintf(`SELECT column_name, data_type, is_nullable, column_default
FROM information_schema.columns
WHERE table_schema = '%s' AND table_name = '%s'
ORDER BY ordinal_position`, parts[0], parts[1]), nil
		}
		return fmt.Sprintf(`SELECT column_name, data_type, is_nullable, column_default
FROM information_schema.columns
WHERE table_schema = current_schema() AND table_name = '%s'
ORDER BY ordinal_position`, parts[0]), nil
	case DialectOracle:
		if len(parts) == 2 {
			return fmt.Sprintf(`SELECT column_name, data_type, data_length, nullable, data_default
FROM all_tab_columns
WHERE owner = '%s' AND table_name = '%s'
ORDER BY column_id`, strings.ToUpper(parts[0]), strings.ToUpper(parts[1])), nil
		}
		return fmt.Sprintf(`SELECT column_name, data_type, data_length, nullable, data_default
FROM user_tab_columns
WHERE table_name = '%s'
ORDER BY column_id`, strings.ToUpper(parts[0])), nil
	default:
		return "", fmt.Errorf("unsupported database type %q", dialect)
	}
}

func cleanIdentifier(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, ";")
	s = strings.TrimSpace(s)
	parts := strings.Split(s, ".")
	for i, p := range parts {
		p = strings.TrimSpace(p)
		p = strings.Trim(p, "`\"")
		parts[i] = p
	}
	return strings.Join(parts, ".")
}

func trimQuotes(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func onOff(v bool) string {
	if v {
		return "on"
	}
	return "off"
}
