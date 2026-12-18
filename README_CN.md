# SQL Executor

[English](README.md) | 中文

一个轻量级的命令行 SQL 查询工具，支持 MySQL、Oracle、PostgreSQL，查询结果可导出为 CSV/JSON 文件。

## 功能

- 交互式 SQL 输入，支持方言感知的多行 SQL 换行与剪贴板粘贴（以 `;` 或 `\G` 结束，自动处理空行、引号与注释）
- 完善的行编辑与主流快捷键（`Backspace`、`Delete`、`Home`/`End`、`Ctrl+←/→`、`Alt+←/→`、`Ctrl+W/U/K/Y/_`、`Ctrl+R/S` 搜索历史、`Ctrl+C` 取消）
- 跨会话历史持久化（`~/.gosql_history`）与 `\history` 查看
- 内置常用元命令（`\h`、`\q`、`\c`、`\clear`、`\status`、`\dt`、`\d <table>`、`\l`、`\x`、`\export`、`\format`、`\limit`、`\o`、`\i`）
- 支持 MySQL、Oracle、PostgreSQL 三种数据库（支持查询结果与 DML/DDL 影响行数统计）
- 查询结果支持控制台对齐表格（含 `\G`/`\x` 竖排展示）及完整导出为 CSV/JSON 文件
- 支持 `-e`、`-f` 及管道非交互执行
- 纯静态编译（`CGO_ENABLED=0`），兼容 Windows、Linux 与 macOS

## 快速开始

### 1. 下载

从 [GitHub Releases](https://github.com/Wooyulin/gosql-executor/releases) 下载对应平台的压缩包并解压。

### 2. 配置

有两种方式配置数据库连接：

**方式一：交互式配置（推荐）**

直接运行程序，无需手动创建配置文件，工具会引导你输入数据库连接信息并自动保存：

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

**方式二：手动配置**

将 `config.yaml.example` 复制为 `config.yaml`，按需修改：

```yaml
database:
  type: "mysql"          # mysql, oracle, pgsql
  username: "root"
  password: "password"
  dsn: "{username}:{password}@tcp(localhost:3306)/dbname"

output:
  directory: "./output"
  format: "csv"          # csv, json
  show_in_console: true  # 控制台显示结果
  save_to_file: true     # 结果保存到文件
```

DSN 示例：

| 数据库     | DSN 格式                                                             |
|-----------|----------------------------------------------------------------------|
| MySQL     | `{username}:{password}@tcp(host:3306)/dbname`                        |
| Oracle    | `oracle://{username}:{password}@host:1521/service_name`              |
| PostgreSQL| `postgres://{username}:{password}@host:5432/dbname?sslmode=disable`  |

### 3. 运行

```bash
# 使用默认配置文件 ./config.yaml（首次运行会进入交互式配置）
./sql-executor

# 指定配置文件
./sql-executor --config=/path/to/config.yaml

# 执行单条 SQL 后退出
./sql-executor -e "SELECT * FROM users LIMIT 10;"

# 执行 SQL 脚本文件后退出
./sql-executor -f ./script.sql
```

### 使用示例

```
SQL> SELECT * FROM users LIMIT 5;
+----+-------+-------------------+
| id | name  | email             |
+----+-------+-------------------+
| 1  | 张三  | zhangsan@ex.com   |
| 2  | 李四  | lisi@ex.com       |
+----+-------+-------------------+

[INFO] 2 row(s) in set in 12.5ms, saved to: output/query_result_1735374074.csv

SQL> \q
```

输入多行查询与竖排展示（`\G`）：

```
SQL> SELECT u.name, o.total
  -> FROM users u
  -> JOIN orders o ON u.id = o.user_id
  -> WHERE o.total > 100\G
```

### 常用元命令

| 命令 | 说明 |
|---|---|
| `\h`, `\?`, `help` | 查看元命令与快捷键说明 |
| `\q`, `exit`, `quit` | 退出客户端 |
| `\c` | 清空当前未执行的多行 SQL 缓冲区 |
| `\clear` | 清屏 |
| `\status`, `\conninfo` | 查看当前连接与输出配置 |
| `\dt`, `\tables` | 列出当前库/Schema 的表 |
| `\d <table>` | 查看表字段结构 |
| `\l`, `\dbs` | 列出数据库 / Schema |
| `\x [on\|off]` | 开关竖排展示模式 |
| `\export [on\|off]` | 临时开关结果导出文件 |
| `\format [csv\|json]` | 切换导出格式 |
| `\limit [N]` | 设置控制台最大显示行数（`0` 为不限制） |
| `\o [file\|off]` | 指定下次查询结果的导出路径 |
| `\history [N]` | 查看最近历史命令 |
| `\i <file>` | 执行本地 SQL 脚本文件 |

## 从源码编译

需要 Go 1.22+。

```bash
# Windows
go build -o sql-executor.exe ./cmd

# Linux / macOS
go build -o sql-executor ./cmd

# 交叉编译 Linux（推荐，CGO_ENABLED=0 保证各发行版通用）
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o sql-executor ./cmd
```

## 项目结构

```
cmd/main.go                 # 入口与命令行参数 (-config, -e, -f)
config/config.go            # 配置解析
config/interactive.go       # 交互式配置向导
internal/
  database/database.go      # 数据库接口与 Context 执行支持
  database/mysql.go         # MySQL 实现
  database/oracle.go        # Oracle 实现
  database/postgres.go      # PostgreSQL 实现
  executor/executor.go      # SQL REPL 与脚本执行器
  executor/input.go         # 终端输入标准化与 TTY 检测
  executor/splitter.go      # 词法级多行 SQL 缓冲与分句器
  executor/meta.go          # 内置元命令 (\h, \dt, \d, \x 等)
  output/writer.go          # 结果输出（CSV/JSON/控制台横表与竖表）
pkg/logger/logger.go        # 日志
```

## License

[MIT](LICENSE)
