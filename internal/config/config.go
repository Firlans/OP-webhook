package config

import (
	"bufio"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
)

// Config holds the runtime configuration for the OpenProject-to-Telegram webhook server.
type Config struct {
	Port                     string
	LogLevel                 slog.Level
	TelegramBotToken         string
	TelegramChatIDs          []string
	TelegramThreadID         int64
	TelegramPolling          bool
	StartupNotify            bool
	OpenProjectWebhookSecret string
	OpenProjectBaseURL       string
	AllowedEvents            map[string]struct{}
	FilterUserIDs            []string
	FilterUserNames          []string
	FilterIgnoreSelf         bool
}

// Load reads configuration from an optional .env file and environment variables.
// Existing process environment variables take precedence over .env entries.
func Load(envFile string) (Config, error) {
	if envFile != "" {
		if err := loadDotEnv(envFile); err != nil {
			return Config{}, fmt.Errorf("load %s: %w", envFile, err)
		}
	}

	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}
	if _, err := strconv.Atoi(port); err != nil {
		return Config{}, fmt.Errorf("invalid PORT %q: %w", port, err)
	}

	token := strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN"))
	if token == "" {
		return Config{}, errors.New("TELEGRAM_BOT_TOKEN is required")
	}

	chatIDs := parseCSV(os.Getenv("TELEGRAM_CHAT_ID"))

	var threadID int64
	if rawThreadID := strings.TrimSpace(os.Getenv("TELEGRAM_THREAD_ID")); rawThreadID != "" {
		parsed, err := strconv.ParseInt(rawThreadID, 10, 64)
		if err != nil {
			return Config{}, fmt.Errorf("invalid TELEGRAM_THREAD_ID %q: %w", rawThreadID, err)
		}
		threadID = parsed
	}

	allowedEvents := make(map[string]struct{})
	for _, ev := range parseCSV(os.Getenv("ALLOWED_EVENTS")) {
		allowedEvents[NormalizeEventName(ev)] = struct{}{}
	}

	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("OPENPROJECT_BASE_URL")), "/")

	polling, err := parseBoolDefault(os.Getenv("TELEGRAM_POLLING"), true)
	if err != nil {
		return Config{}, fmt.Errorf("invalid TELEGRAM_POLLING: %w", err)
	}

	startupNotify, err := parseBoolDefault(os.Getenv("STARTUP_NOTIFY"), true)
	if err != nil {
		return Config{}, fmt.Errorf("invalid STARTUP_NOTIFY: %w", err)
	}

	filterIgnoreSelf, err := parseBoolDefault(os.Getenv("FILTER_IGNORE_SELF"), false)
	if err != nil {
		return Config{}, fmt.Errorf("invalid FILTER_IGNORE_SELF: %w", err)
	}

	return Config{
		Port:                     port,
		LogLevel:                 parseLogLevel(os.Getenv("LOG_LEVEL")),
		TelegramBotToken:         token,
		TelegramChatIDs:          chatIDs,
		TelegramThreadID:         threadID,
		TelegramPolling:          polling,
		StartupNotify:            startupNotify,
		OpenProjectWebhookSecret: strings.TrimSpace(os.Getenv("OPENPROJECT_WEBHOOK_SECRET")),
		OpenProjectBaseURL:       baseURL,
		AllowedEvents:            allowedEvents,
		FilterUserIDs:            parseCSV(os.Getenv("FILTER_USER_ID")),
		FilterUserNames:          parseCSV(os.Getenv("FILTER_USER_NAME")),
		FilterIgnoreSelf:         filterIgnoreSelf,
	}, nil
}

// HasUserFilter reports whether a user involvement filter is configured.
func (c Config) HasUserFilter() bool {
	return len(c.FilterUserIDs) > 0 || len(c.FilterUserNames) > 0
}

// IsEventAllowed reports whether the given OpenProject event name should be forwarded.
func (c Config) IsEventAllowed(event string) bool {
	if len(c.AllowedEvents) == 0 {
		return true
	}
	_, ok := c.AllowedEvents[NormalizeEventName(event)]
	return ok
}

// NormalizeEventName normalizes event separators ('.' -> ':') and casing.
func NormalizeEventName(event string) string {
	normalized := strings.ToLower(strings.TrimSpace(event))
	return strings.ReplaceAll(normalized, ".", ":")
}

func parseCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func parseLogLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func parseBoolDefault(raw string, defaultVal bool) (bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return defaultVal, nil
	}
	return strconv.ParseBool(trimmed)
}

func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		val = trimQuotes(strings.TrimSpace(val))
		if _, exists := os.LookupEnv(key); !exists {
			if err := os.Setenv(key, val); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}

func trimQuotes(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}
