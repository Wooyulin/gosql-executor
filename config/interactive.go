package config

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ergochat/readline"
)

var defaultPorts = map[string]string{
	"mysql":  "3306",
	"oracle": "1521",
	"pgsql":  "5432",
}

var validTypes = map[string]bool{
	"mysql":  true,
	"oracle": true,
	"pgsql":  true,
}

// InteractiveSetup prompts the user for database connection info and returns a Config.
func InteractiveSetup() (*Config, error) {
	rl, err := readline.NewFromConfig(&readline.Config{
		Prompt:                 "",
		HistoryLimit:           -1,
		DisableAutoSaveHistory: true,
		InterruptPrompt:        "^C",
		EOFPrompt:              "exit",
	})
	if err != nil {
		return nil, err
	}
	defer rl.Close()

	fmt.Println("Config file not found. Starting interactive setup:")

	// Database type
	dbType, err := promptChoice(rl, "Database type [mysql/oracle/pgsql]", "", func(v string) bool {
		return validTypes[v]
	})
	if err != nil {
		return nil, err
	}

	// Host
	host, err := promptWithDefault(rl, "Host", "127.0.0.1")
	if err != nil {
		return nil, err
	}

	// Port
	port, err := promptWithDefault(rl, "Port", defaultPorts[dbType])
	if err != nil {
		return nil, err
	}
	if _, err := strconv.Atoi(port); err != nil {
		return nil, fmt.Errorf("port must be a number: %s", port)
	}

	// Username
	username, err := promptRequired(rl, "Username")
	if err != nil {
		return nil, err
	}

	// Password (masked)
	password, err := promptPassword(rl, "Password")
	if err != nil {
		return nil, err
	}

	// Database name / service name
	dbNameLabel := "Database name"
	if dbType == "oracle" {
		dbNameLabel = "Service name"
	}
	dbName, err := promptRequired(rl, dbNameLabel)
	if err != nil {
		return nil, err
	}

	// Assemble DSN
	dsn := buildDSN(dbType, username, password, host, port, dbName)

	cfg := &Config{
		Database: DatabaseConfig{
			Type:     dbType,
			DSN:      dsn,
			Username: username,
			Password: password,
		},
		Output: OutputConfig{
			Directory:     "./output",
			Format:        "csv",
			ShowInConsole: true,
			SaveToFile:    true,
		},
	}

	return cfg, nil
}

func buildDSN(dbType, username, password, host, port, dbName string) string {
	switch dbType {
	case "mysql":
		return fmt.Sprintf("%s:%s@tcp(%s:%s)/%s", username, password, host, port, dbName)
	case "oracle":
		return fmt.Sprintf("oracle://%s:%s@%s:%s/%s", username, password, host, port, dbName)
	case "pgsql":
		return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", username, password, host, port, dbName)
	default:
		return ""
	}
}

func promptWithDefault(rl *readline.Instance, label, defaultVal string) (string, error) {
	rl.SetPrompt(fmt.Sprintf("%s [%s]: ", label, defaultVal))
	val, err := rl.ReadLine()
	if err != nil {
		return "", err
	}
	val = strings.TrimSpace(val)
	if val == "" {
		return defaultVal, nil
	}
	return val, nil
}

func promptRequired(rl *readline.Instance, label string) (string, error) {
	for {
		rl.SetPrompt(label + ": ")
		val, err := rl.ReadLine()
		if err != nil {
			return "", err
		}
		val = strings.TrimSpace(val)
		if val != "" {
			return val, nil
		}
		fmt.Println("This field is required")
	}
}

func promptChoice(rl *readline.Instance, label, defaultVal string, valid func(string) bool) (string, error) {
	for {
		rl.SetPrompt(label + ": ")
		val, err := rl.ReadLine()
		if err != nil {
			return "", err
		}
		val = strings.TrimSpace(strings.ToLower(val))
		if val == "" && defaultVal != "" {
			return defaultVal, nil
		}
		if valid(val) {
			return val, nil
		}
		fmt.Println("Invalid input, please try again")
	}
}

func promptPassword(rl *readline.Instance, label string) (string, error) {
	pwCfg := rl.GeneratePasswordConfig()
	pwCfg.Prompt = label + ": "
	pwCfg.MaskRune = '*'
	val, err := rl.ReadLineWithConfig(pwCfg)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(val), nil
}
