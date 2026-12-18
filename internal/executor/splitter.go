package executor

import (
	"strings"
	"unicode"
)

type Dialect string

const (
	DialectMySQL    Dialect = "mysql"
	DialectPostgres Dialect = "pgsql"
	DialectOracle   Dialect = "oracle"
)

type BufferState int

const (
	StateNormal BufferState = iota
	StateSingleQuote
	StateDoubleQuote
	StateBacktick
	StateBlockComment
	StateDollarQuote
)

type Statement struct {
	SQL      string
	Vertical bool
}

// SQLBuffer accumulates multi-line SQL input and splits complete statements
// using a dialect-aware lexical scanner.
type SQLBuffer struct {
	dialect       Dialect
	raw           strings.Builder
	state         BufferState
	commentDepth  int
	dollarTag     string
	hasExecutable bool
}

func NewSQLBuffer(dialect Dialect) *SQLBuffer {
	return &SQLBuffer{
		dialect: Dialect(strings.ToLower(string(dialect))),
	}
}

func (b *SQLBuffer) State() BufferState {
	return b.state
}

func (b *SQLBuffer) IsEmpty() bool {
	return b.raw.Len() == 0 && b.state == StateNormal && !b.hasExecutable
}

func (b *SQLBuffer) Reset() {
	b.raw.Reset()
	b.state = StateNormal
	b.commentDepth = 0
	b.dollarTag = ""
	b.hasExecutable = false
}

func (b *SQLBuffer) Prompt() string {
	if b.IsEmpty() {
		return "SQL> "
	}
	switch b.state {
	case StateSingleQuote:
		return "  '> "
	case StateDoubleQuote:
		return "  \"> "
	case StateBacktick:
		return "  `> "
	case StateBlockComment:
		return "  *> "
	case StateDollarQuote:
		return "  $> "
	default:
		return "  -> "
	}
}

// AddLine feeds one line into the buffer and returns any complete statements found.
func (b *SQLBuffer) AddLine(line string) []Statement {
	line = strings.TrimRight(line, "\r")

	if b.raw.Len() > 0 {
		b.raw.WriteByte('\n')
	}

	var stmts []Statement

	for i := 0; i < len(line); {
		switch b.state {
		case StateSingleQuote:
			ch := line[i]
			b.raw.WriteByte(ch)
			if b.dialect == DialectMySQL && ch == '\\' && i+1 < len(line) {
				b.raw.WriteByte(line[i+1])
				i += 2
				continue
			}
			if ch == '\'' {
				if i+1 < len(line) && line[i+1] == '\'' {
					b.raw.WriteByte(line[i+1])
					i += 2
					continue
				}
				b.state = StateNormal
			}
			i++

		case StateDoubleQuote:
			ch := line[i]
			b.raw.WriteByte(ch)
			if ch == '"' {
				if i+1 < len(line) && line[i+1] == '"' {
					b.raw.WriteByte(line[i+1])
					i += 2
					continue
				}
				b.state = StateNormal
			}
			i++

		case StateBacktick:
			ch := line[i]
			b.raw.WriteByte(ch)
			if ch == '`' {
				if i+1 < len(line) && line[i+1] == '`' {
					b.raw.WriteByte(line[i+1])
					i += 2
					continue
				}
				b.state = StateNormal
			}
			i++

		case StateBlockComment:
			if b.dialect == DialectPostgres && i+1 < len(line) && line[i] == '/' && line[i+1] == '*' {
				b.raw.WriteString("/*")
				b.commentDepth++
				i += 2
				continue
			}
			if i+1 < len(line) && line[i] == '*' && line[i+1] == '/' {
				b.raw.WriteString("*/")
				b.commentDepth--
				if b.commentDepth <= 0 {
					b.commentDepth = 0
					b.state = StateNormal
				}
				i += 2
				continue
			}
			b.raw.WriteByte(line[i])
			i++

		case StateDollarQuote:
			if b.dollarTag != "" && strings.HasPrefix(line[i:], b.dollarTag) {
				b.raw.WriteString(b.dollarTag)
				i += len(b.dollarTag)
				b.dollarTag = ""
				b.state = StateNormal
				continue
			}
			b.raw.WriteByte(line[i])
			i++

		case StateNormal:
			// Line comments
			if i+1 < len(line) && line[i] == '-' && line[i+1] == '-' {
				b.raw.WriteString(line[i:])
				i = len(line)
				continue
			}
			if b.dialect == DialectMySQL && line[i] == '#' {
				b.raw.WriteString(line[i:])
				i = len(line)
				continue
			}
			// Block comment start
			if i+1 < len(line) && line[i] == '/' && line[i+1] == '*' {
				b.raw.WriteString("/*")
				b.state = StateBlockComment
				b.commentDepth = 1
				i += 2
				continue
			}
			// Quotes
			if line[i] == '\'' {
				b.raw.WriteByte('\'')
				b.state = StateSingleQuote
				b.hasExecutable = true
				i++
				continue
			}
			if line[i] == '"' {
				b.raw.WriteByte('"')
				b.state = StateDoubleQuote
				b.hasExecutable = true
				i++
				continue
			}
			if b.dialect == DialectMySQL && line[i] == '`' {
				b.raw.WriteByte('`')
				b.state = StateBacktick
				b.hasExecutable = true
				i++
				continue
			}
			// PostgreSQL dollar-quoting: $$ or $tag$
			if b.dialect == DialectPostgres && line[i] == '$' {
				if tag, ok := parseDollarTag(line[i:]); ok {
					b.raw.WriteString(tag)
					b.dollarTag = tag
					b.state = StateDollarQuote
					b.hasExecutable = true
					i += len(tag)
					continue
				}
			}
			// MySQL-style \G vertical terminator
			if i+1 < len(line) && line[i] == '\\' && line[i+1] == 'G' && isTerminatorBoundary(line, i+2) {
				if b.hasExecutable {
					sqlText := strings.TrimSpace(b.raw.String())
					if sqlText != "" {
						stmts = append(stmts, Statement{SQL: sqlText, Vertical: true})
					}
				}
				b.Reset()
				i += 2
				continue
			}
			// Semicolon terminator
			if line[i] == ';' {
				if b.hasExecutable {
					sqlText := strings.TrimSpace(b.raw.String())
					if sqlText != "" {
						stmts = append(stmts, Statement{SQL: sqlText, Vertical: false})
					}
				}
				b.Reset()
				i++
				continue
			}

			b.raw.WriteByte(line[i])
			if !unicode.IsSpace(rune(line[i])) {
				b.hasExecutable = true
			}
			i++
		}
	}

	// Discard pure leading/trailing comments or whitespace when back in normal state
	// with no executable SQL accumulated yet.
	if b.state == StateNormal && !b.hasExecutable {
		b.raw.Reset()
	}

	return stmts
}

// Flush returns any pending executable SQL when EOF is reached (e.g. -e, -f, piped stdin).
func (b *SQLBuffer) Flush() *Statement {
	if !b.hasExecutable {
		b.Reset()
		return nil
	}
	sqlText := strings.TrimSpace(b.raw.String())
	b.Reset()
	if sqlText == "" {
		return nil
	}
	return &Statement{SQL: sqlText, Vertical: false}
}

func parseDollarTag(s string) (string, bool) {
	if len(s) < 2 || s[0] != '$' {
		return "", false
	}
	if s[1] == '$' {
		return "$$", true
	}
	if !isDollarTagStart(s[1]) {
		return "", false
	}
	for j := 2; j < len(s); j++ {
		if s[j] == '$' {
			return s[:j+1], true
		}
		if !isDollarTagChar(s[j]) {
			return "", false
		}
	}
	return "", false
}

func isDollarTagStart(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_'
}

func isDollarTagChar(c byte) bool {
	return isDollarTagStart(c) || (c >= '0' && c <= '9')
}

func isTerminatorBoundary(line string, idx int) bool {
	if idx >= len(line) {
		return true
	}
	ch := line[idx]
	return unicode.IsSpace(rune(ch)) || ch == ';' || ch == '-' || ch == '/'
}

// CollapseForHistory flattens a multi-line SQL statement into a single executable line
// safe for storing in single-line history files.
func CollapseForHistory(stmt Statement, dialect Dialect) string {
	s := strings.TrimSpace(stmt.SQL)
	if s == "" {
		return ""
	}

	var out strings.Builder
	state := StateNormal
	commentDepth := 0
	dollarTag := ""
	pendingSpace := false

	emitSpace := func() {
		if out.Len() > 0 {
			pendingSpace = true
		}
	}
	flushSpace := func() {
		if pendingSpace && out.Len() > 0 {
			out.WriteByte(' ')
		}
		pendingSpace = false
	}

	for i := 0; i < len(s); {
		switch state {
		case StateSingleQuote:
			ch := s[i]
			if ch == '\r' || ch == '\n' {
				out.WriteByte(' ')
				if ch == '\r' && i+1 < len(s) && s[i+1] == '\n' {
					i += 2
				} else {
					i++
				}
				continue
			}
			out.WriteByte(ch)
			if dialect == DialectMySQL && ch == '\\' && i+1 < len(s) {
				out.WriteByte(s[i+1])
				i += 2
				continue
			}
			if ch == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					out.WriteByte(s[i+1])
					i += 2
					continue
				}
				state = StateNormal
			}
			i++

		case StateDoubleQuote:
			ch := s[i]
			if ch == '\r' || ch == '\n' {
				out.WriteByte(' ')
				i++
				continue
			}
			out.WriteByte(ch)
			if ch == '"' {
				if i+1 < len(s) && s[i+1] == '"' {
					out.WriteByte(s[i+1])
					i += 2
					continue
				}
				state = StateNormal
			}
			i++

		case StateBacktick:
			ch := s[i]
			if ch == '\r' || ch == '\n' {
				out.WriteByte(' ')
				i++
				continue
			}
			out.WriteByte(ch)
			if ch == '`' {
				if i+1 < len(s) && s[i+1] == '`' {
					out.WriteByte(s[i+1])
					i += 2
					continue
				}
				state = StateNormal
			}
			i++

		case StateBlockComment:
			if dialect == DialectPostgres && i+1 < len(s) && s[i] == '/' && s[i+1] == '*' {
				out.WriteString("/*")
				commentDepth++
				i += 2
				continue
			}
			if i+1 < len(s) && s[i] == '*' && s[i+1] == '/' {
				out.WriteString("*/")
				commentDepth--
				if commentDepth <= 0 {
					commentDepth = 0
					state = StateNormal
				}
				i += 2
				continue
			}
			if s[i] == '\r' || s[i] == '\n' {
				out.WriteByte(' ')
				if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
					i += 2
				} else {
					i++
				}
				continue
			}
			out.WriteByte(s[i])
			i++

		case StateDollarQuote:
			if dollarTag != "" && strings.HasPrefix(s[i:], dollarTag) {
				out.WriteString(dollarTag)
				i += len(dollarTag)
				dollarTag = ""
				state = StateNormal
				continue
			}
			if s[i] == '\r' || s[i] == '\n' {
				out.WriteByte(' ')
				if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
					i += 2
				} else {
					i++
				}
				continue
			}
			out.WriteByte(s[i])
			i++

		case StateNormal:
			// Line comments -> inline block comment so subsequent SQL isn't commented out.
			if i+1 < len(s) && s[i] == '-' && s[i+1] == '-' {
				flushSpace()
				end := strings.IndexAny(s[i:], "\r\n")
				var body string
				if end == -1 {
					body = strings.TrimSpace(s[i+2:])
					i = len(s)
				} else {
					body = strings.TrimSpace(s[i+2 : i+end])
					i += end
				}
				body = strings.ReplaceAll(body, "*/", "* /")
				out.WriteString("/* ")
				out.WriteString(body)
				out.WriteString(" */")
				emitSpace()
				continue
			}
			if dialect == DialectMySQL && s[i] == '#' {
				flushSpace()
				end := strings.IndexAny(s[i:], "\r\n")
				var body string
				if end == -1 {
					body = strings.TrimSpace(s[i+1:])
					i = len(s)
				} else {
					body = strings.TrimSpace(s[i+1 : i+end])
					i += end
				}
				body = strings.ReplaceAll(body, "*/", "* /")
				out.WriteString("/* ")
				out.WriteString(body)
				out.WriteString(" */")
				emitSpace()
				continue
			}
			if i+1 < len(s) && s[i] == '/' && s[i+1] == '*' {
				flushSpace()
				out.WriteString("/*")
				state = StateBlockComment
				commentDepth = 1
				i += 2
				continue
			}
			if s[i] == '\'' {
				flushSpace()
				out.WriteByte('\'')
				state = StateSingleQuote
				i++
				continue
			}
			if s[i] == '"' {
				flushSpace()
				out.WriteByte('"')
				state = StateDoubleQuote
				i++
				continue
			}
			if dialect == DialectMySQL && s[i] == '`' {
				flushSpace()
				out.WriteByte('`')
				state = StateBacktick
				i++
				continue
			}
			if dialect == DialectPostgres && s[i] == '$' {
				if tag, ok := parseDollarTag(s[i:]); ok {
					flushSpace()
					out.WriteString(tag)
					dollarTag = tag
					state = StateDollarQuote
					i += len(tag)
					continue
				}
			}
			if unicode.IsSpace(rune(s[i])) {
				emitSpace()
				i++
				continue
			}
			flushSpace()
			out.WriteByte(s[i])
			i++
		}
	}

	res := strings.TrimSpace(out.String())
	if stmt.Vertical {
		return res + `\G`
	}
	return res + ";"
}

// IsQueryStatement reports whether a SQL statement returns rows (QueryContext)
// vs only a result count (ExecContext).
func IsQueryStatement(sqlText string, dialect Dialect) bool {
	tokens := extractTopLevelKeywords(sqlText, dialect)
	if len(tokens) == 0 {
		return true
	}

	switch tokens[0] {
	case "SELECT", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "WITH", "VALUES", "TABLE", "PRAGMA", "HELP":
		return true
	case "INSERT", "UPDATE", "DELETE":
		for _, tok := range tokens[1:] {
			if tok == "RETURNING" {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func extractTopLevelKeywords(s string, dialect Dialect) []string {
	var keywords []string
	state := StateNormal
	commentDepth := 0
	dollarTag := ""

	for i := 0; i < len(s); {
		switch state {
		case StateSingleQuote:
			if dialect == DialectMySQL && s[i] == '\\' && i+1 < len(s) {
				i += 2
				continue
			}
			if s[i] == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					i += 2
					continue
				}
				state = StateNormal
			}
			i++
		case StateDoubleQuote:
			if s[i] == '"' {
				if i+1 < len(s) && s[i+1] == '"' {
					i += 2
					continue
				}
				state = StateNormal
			}
			i++
		case StateBacktick:
			if s[i] == '`' {
				if i+1 < len(s) && s[i+1] == '`' {
					i += 2
					continue
				}
				state = StateNormal
			}
			i++
		case StateBlockComment:
			if dialect == DialectPostgres && i+1 < len(s) && s[i] == '/' && s[i+1] == '*' {
				commentDepth++
				i += 2
				continue
			}
			if i+1 < len(s) && s[i] == '*' && s[i+1] == '/' {
				commentDepth--
				if commentDepth <= 0 {
					commentDepth = 0
					state = StateNormal
				}
				i += 2
				continue
			}
			i++
		case StateDollarQuote:
			if dollarTag != "" && strings.HasPrefix(s[i:], dollarTag) {
				i += len(dollarTag)
				dollarTag = ""
				state = StateNormal
				continue
			}
			i++
		case StateNormal:
			if i+1 < len(s) && s[i] == '-' && s[i+1] == '-' {
				end := strings.IndexByte(s[i:], '\n')
				if end == -1 {
					return keywords
				}
				i += end + 1
				continue
			}
			if dialect == DialectMySQL && s[i] == '#' {
				end := strings.IndexByte(s[i:], '\n')
				if end == -1 {
					return keywords
				}
				i += end + 1
				continue
			}
			if i+1 < len(s) && s[i] == '/' && s[i+1] == '*' {
				state = StateBlockComment
				commentDepth = 1
				i += 2
				continue
			}
			if s[i] == '\'' {
				state = StateSingleQuote
				i++
				continue
			}
			if s[i] == '"' {
				state = StateDoubleQuote
				i++
				continue
			}
			if dialect == DialectMySQL && s[i] == '`' {
				state = StateBacktick
				i++
				continue
			}
			if dialect == DialectPostgres && s[i] == '$' {
				if tag, ok := parseDollarTag(s[i:]); ok {
					dollarTag = tag
					state = StateDollarQuote
					i += len(tag)
					continue
				}
			}
			if isWordChar(s[i]) {
				j := i + 1
				for j < len(s) && isWordChar(s[j]) {
					j++
				}
				keywords = append(keywords, strings.ToUpper(s[i:j]))
				i = j
				continue
			}
			i++
		}
	}

	return keywords
}

func isWordChar(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_'
}
