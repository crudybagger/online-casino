package main

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
)

type Config struct {
	address      string
	environment  string
	cookieSecure bool
	logLevel     slog.Level
}

func loadConfig() (Config, error) {
	config := Config{
		address:     envOrDefault("BOARD_ADDR", "127.0.0.1:8080"),
		environment: envOrDefault("BOARD_ENV", "development"),
	}
	if config.environment != "development" && config.environment != "test" && config.environment != "production" {
		return Config{}, fmt.Errorf("BOARD_ENV must be development, test, or production")
	}
	config.cookieSecure = config.environment == "production"
	switch strings.ToLower(envOrDefault("BOARD_LOG_LEVEL", "info")) {
	case "debug":
		config.logLevel = slog.LevelDebug
	case "info":
		config.logLevel = slog.LevelInfo
	case "warn", "warning":
		config.logLevel = slog.LevelWarn
	case "error":
		config.logLevel = slog.LevelError
	default:
		return Config{}, fmt.Errorf("BOARD_LOG_LEVEL must be debug, info, warn, or error")
	}
	return config, nil
}

func envOrDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
