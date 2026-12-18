# SQL Executor

English | [中文](README_CN.md)

A lightweight command-line SQL query tool supporting MySQL, Oracle, and PostgreSQL. Query results can be exported to CSV/JSON files.

## Features

- Interactive SQL input with dialect-aware multi-line parsing and paste support (end with `;` or `\G`; preserves line breaks, blank lines, quotes, and comments)
- Full line editing & keyboard shortcuts (`Backspace`, `Delete`, `Home`/`End`, `Ctrl+Left`/`Right`, `Alt+Left`/`Right`, `Ctrl+W`/`U`/`K`/`Y`/`_`, `Ctrl+R`/`S` history search, `Ctrl+C` cancel)
- Persistent command history (`~/.gosql_history`) and `\history` inspection
- Built-in meta-commands (`\h`, `\q`, `\c`, `\clear`, `\status`, `\dt`, `\d <table>`, `\l`, `\x`, `\export`, `\format`, `\limit`, `\o`, `\i`)
- Supports MySQL, Oracle, and PostgreSQL (`SELECT` queries + DML/DDL affected-row reporting)
- Output to console (CJK-aligned table or `\G`/`\x` vertical format) and/or file (CSV/JSON)
- Non-interactive execution via `-e`, `-f`, or piped `stdin`
- Static binary (`CGO_ENABLED=0`), works across Windows, Linux, and macOS

## Quick Start

### 1. Download

Download the archive for your platform from [GitHub Releases](https://github.com/Wooyulin/gosql-executor/releases) and extract it.

### 2. Configuration

There are two ways to configure the database connection:

**Option A: Interactive Setup (Recommended)**

Run the program directly without creating a config file. It will guide you through the database connection setup:

```bash
./sql-executor
```

```
Config file not found. Starting interactive setup:
Database type [mysql/oracle/pgsql]: mysql
Host [127.0.0.1]: 192.168.1.100
Port [3306]:
Username: root
Password: ****
Database name: mydb

Config saved to ./config.yaml
```

**Option B: Manual Configuration**

Copy `config.yaml.example` to `config.yaml` and edit as needed:

```yaml
database:
  type: "mysql"          # mysql, oracle, pgsql
  username: "root"
  password: "password"
  dsn: "{username}:{password}@tcp(localhost:3306)/dbname"

output:
  directory: "./output"
  format: "csv"          # csv, json
  show_in_console: true  # display results in console
  save_to_file: true     # save results to file
```

DSN Examples:

| Database   | DSN Format                                                           |
|------------|----------------------------------------------------------------------|
| MySQL      | `{username}:{password}@tcp(host:3306)/dbname`                        |
| Oracle     | `oracle://{username}:{password}@host:1521/service_name`              |
| PostgreSQL | `postgres://{username}:{password}@host:5432/dbname?sslmode=disable`  |

### 3. Run

```bash
# Use default config file ./config.yaml (enters interactive setup on first run)
./sql-executor

# Specify config file
./sql-executor --config=/path/to/config.yaml

# Execute a single SQL statement and exit
./sql-executor -e "SELECT * FROM users LIMIT 10;"

# Execute a SQL script file and exit
./sql-executor -f ./script.sql
```

### Usage Example

```
SQL> SELECT * FROM users LIMIT 5;
+----+-------+-------------------+
| id | name  | email             |
+----+-------+-------------------+
| 1  | Alice | alice@example.com |
| 2  | Bob   | bob@example.com   |
+----+-------+-------------------+

[INFO] 2 row(s) in set in 12.5ms, saved to: output/query_result_1735374074.csv

SQL> \q
```

Multi-line query & vertical display (`\G`):

```
SQL> SELECT u.name, o.total
  -> FROM users u
  -> JOIN orders o ON u.id = o.user_id
  -> WHERE o.total > 100\G
```

### Meta-commands

| Command | Description |
|---|---|
| `\h`, `\?`, `help` | Show commands and keyboard shortcuts |
| `\q`, `exit`, `quit` | Exit the client |
| `\c` | Clear current multi-line query buffer |
| `\clear` | Clear terminal screen |
| `\status`, `\conninfo` | Show connection and output settings |
| `\dt`, `\tables` | List tables in current database/schema |
| `\d <table>` | Describe columns of a table |
| `\l`, `\dbs` | List databases / schemas |
| `\x [on\|off]` | Toggle or set vertical display mode |
| `\export [on\|off]` | Toggle or set saving results to files |
| `\format [csv\|json]` | Switch export format |
| `\limit [N]` | Set max console rows (`0` = unlimited) |
| `\o [file\|off]` | Set custom output path for next query |
| `\history [N]` | Show recent command history |
| `\i <file>` | Execute SQL statements from a file |

## Build from Source

Requires Go 1.22+.

```bash
# Windows
go build -o sql-executor.exe ./cmd

# Linux / macOS
go build -o sql-executor ./cmd

# Cross-compile for Linux (recommended, CGO_ENABLED=0 ensures broad compatibility)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o sql-executor ./cmd
```

## Project Structure

```
cmd/main.go                 # Entry point & CLI flags (-config, -e, -f)
config/config.go            # Config parsing
config/interactive.go       # Interactive setup
internal/
  database/database.go      # Database interface & context execution
  database/mysql.go         # MySQL implementation
  database/oracle.go        # Oracle implementation
  database/postgres.go      # PostgreSQL implementation
  executor/executor.go      # SQL REPL & script execution
  executor/input.go         # Terminal input normalization & TTY detection
  executor/splitter.go      # Lexical multi-line SQL buffer & splitter
  executor/meta.go          # Built-in meta-commands (\h, \dt, \d, \x, etc.)
  output/writer.go          # Result output (CSV/JSON/horizontal & vertical table)
pkg/logger/logger.go        # Logger
```

## License

[MIT](LICENSE)
