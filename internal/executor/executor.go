package executor

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sql-executor/internal/database"
	"sql-executor/internal/output"
	"sql-executor/pkg/logger"
	"strings"
	"time"

	"github.com/ergochat/readline"
)

const (
	defaultConsoleLimit = 100
	maxHistoryEntries   = 1000
	maxScriptLineBytes  = 4 * 1024 * 1024
)

type SQLExecutor struct {
	db             database.Database
	writer         output.Writer
	logger         *logger.Logger
	buf            *SQLBuffer
	rl             *readline.Instance
	verticalMode   bool
	consoleLimit   int
	nextOutputFile string
	historyFile    string
	history        []string
}

func NewSQLExecutor(db database.Database, writer output.Writer, logger *logger.Logger) *SQLExecutor {
	return &SQLExecutor{
		db:           db,
		writer:       writer,
		logger:       logger,
		buf:          NewSQLBuffer(Dialect(db.Type())),
		consoleLimit: defaultConsoleLimit,
		historyFile:  defaultHistoryPath(),
	}
}

func (e *SQLExecutor) Run() error {
	if !isInteractiveTerminal() {
		return e.RunReader(os.Stdin)
	}

	e.loadHistorySnapshot()

	rl, err := readline.NewFromConfig(&readline.Config{
		Prompt:                 e.buf.Prompt(),
		HistoryFile:            e.historyFile,
		HistoryLimit:           maxHistoryEntries,
		DisableAutoSaveHistory: true,
		HistorySearchFold:      true,
		Undo:                   true,
		InterruptPrompt:        "^C",
		EOFPrompt:              "exit",
		Stdin:                  newInputNormalizer(os.Stdin),
	})
	if err != nil {
		return fmt.Errorf("failed to initialize terminal editor: %w", err)
	}
	defer rl.Close()
	e.rl = rl
	defer func() { e.rl = nil }()

	fmt.Printf("Connected to %s. Type \\h for help, \\q or Ctrl+D to exit.\n\n", e.db.Type())

	for {
		rl.SetPrompt(e.buf.Prompt())
		line, err := rl.ReadLine()
		if err != nil {
			if errors.Is(err, readline.ErrInterrupt) {
				if !e.buf.IsEmpty() {
					e.buf.Reset()
					fmt.Println("Query buffer cleared.")
					fmt.Println()
				}
				continue
			}
			if err == io.EOF {
				return nil
			}
			e.logger.Error("Failed to read input", err)
			e.buf.Reset()
			continue
		}

		handled, shouldExit := e.handleMetaCommand(line)
		if shouldExit {
			return nil
		}
		if handled {
			continue
		}

		stmts := e.buf.AddLine(line)
		for _, stmt := range stmts {
			e.recordHistory(CollapseForHistory(stmt, Dialect(e.db.Type())))
			_ = e.executeStatement(stmt, false)
		}
	}
}

// RunReader executes SQL statements read from r until EOF.
func (e *SQLExecutor) RunReader(r io.Reader) error {
	buf := NewSQLBuffer(Dialect(e.db.Type()))
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), maxScriptLineBytes)

	var lastErr error
	for scanner.Scan() {
		line := scanner.Text()
		if buf.IsEmpty() {
			trimmed := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), ";")))
			if trimmed == "exit" || trimmed == "quit" || trimmed == `\q` {
				return lastErr
			}
		}

		for _, stmt := range buf.AddLine(line) {
			if err := e.executeStatement(stmt, false); err != nil {
				lastErr = err
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("failed to read SQL input: %w", err)
	}

	if stmt := buf.Flush(); stmt != nil {
		if err := e.executeStatement(*stmt, false); err != nil {
			lastErr = err
		}
	}
	return lastErr
}

// RunFile opens path and executes all SQL statements inside it.
func (e *SQLExecutor) RunFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return e.RunReader(f)
}

func (e *SQLExecutor) executeStatement(stmt Statement, skipExport bool) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	dialect := Dialect(e.db.Type())
	query := processQuery(stmt.SQL, e.db)
	start := time.Now()

	if !IsQueryStatement(stmt.SQL, dialect) {
		res, err := e.db.ExecContext(ctx, query)
		if err != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				e.logger.Info("Query cancelled.")
				fmt.Println()
				return nil
			}
			e.logger.Error("Failed to execute SQL", err)
			fmt.Println()
			return err
		}

		duration := time.Since(start)
		if affected, err := res.RowsAffected(); err == nil {
			e.logger.Info(fmt.Sprintf("Query OK, %d row(s) affected (%v)", affected, duration))
		} else {
			e.logger.Info(fmt.Sprintf("Query OK (%v)", duration))
		}
		fmt.Println()
		return nil
	}

	rows, err := e.db.ExecuteContext(ctx, query)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			e.logger.Info("Query cancelled.")
			fmt.Println()
			return nil
		}
		e.logger.Error("Failed to execute SQL", err)
		fmt.Println()
		return err
	}
	defer rows.Close()

	opts := output.WriteOptions{
		Filename:   fmt.Sprintf("query_result_%d", time.Now().Unix()),
		Vertical:   stmt.Vertical || e.verticalMode,
		MaxRows:    e.consoleLimit,
		SkipExport: skipExport,
	}
	if !skipExport && e.nextOutputFile != "" {
		opts.Filename = e.nextOutputFile
		opts.CustomPath = true
		opts.ForceSave = true
		e.nextOutputFile = ""
	}

	res, err := e.writer.WriteWithOptions(opts, rows)
	if err != nil {
		e.logger.Error("Failed to write results", err)
		fmt.Println()
		return err
	}

	duration := time.Since(start)
	summary := formatQuerySummary(res, duration)
	e.logger.Info(summary)
	fmt.Println()
	return nil
}

func formatQuerySummary(res *output.WriteResult, duration time.Duration) string {
	rowPart := fmt.Sprintf("%d row(s) in set", res.TotalRows)
	if res.DisplayedRows > 0 && res.TotalRows > res.DisplayedRows {
		rowPart = fmt.Sprintf("%d row(s) in set (showing %d)", res.TotalRows, res.DisplayedRows)
	}
	if res.FilePath != "" {
		return fmt.Sprintf("%s in %v, saved to: %s", rowPart, duration, res.FilePath)
	}
	return fmt.Sprintf("%s in %v", rowPart, duration)
}

func (e *SQLExecutor) recordHistory(entry string) {
	if entry == "" {
		return
	}
	if e.rl != nil {
		_ = e.rl.SaveToHistory(entry)
	}
	if len(e.history) > 0 && e.history[len(e.history)-1] == entry {
		return
	}
	e.history = append(e.history, entry)
	if len(e.history) > maxHistoryEntries {
		e.history = e.history[len(e.history)-maxHistoryEntries:]
	}
}

func (e *SQLExecutor) loadHistorySnapshot() {
	if e.historyFile == "" {
		return
	}
	f, err := os.Open(e.historyFile)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 16*1024), maxScriptLineBytes)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		e.history = append(e.history, line)
	}
	if len(e.history) > maxHistoryEntries {
		e.history = e.history[len(e.history)-maxHistoryEntries:]
	}
}

func processQuery(query string, db database.Database) string {
	query = strings.TrimSpace(query)
	query = strings.TrimSuffix(query, ";")

	switch db.(type) {
	case *database.OracleDatabase:
		return query
	default:
		return query + ";"
	}
}
