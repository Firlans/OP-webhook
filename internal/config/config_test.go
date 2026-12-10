package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFromDotEnvAndOverrides(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	content := `
# comment
PORT=9090
TELEGRAM_BOT_TOKEN="bot-token-from-file"
TELEGRAM_CHAT_ID=-100111,222
TELEGRAM_THREAD_ID=42
OPENPROJECT_BASE_URL=https://op.example.com/
ALLOWED_EVENTS=work_package:created, work_package.updated
FILTER_USER_ID=5, 12
FILTER_USER_NAME=Firlan, firlan@example.com
FILTER_IGNORE_SELF=true
`
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp .env: %v", err)
	}

	// Ensure existing OS env takes precedence over .env
	t.Setenv("PORT", "7070")
	t.Setenv("TELEGRAM_BOT_TOKEN", "")
	os.Unsetenv("TELEGRAM_BOT_TOKEN")
	os.Unsetenv("TELEGRAM_CHAT_ID")
	os.Unsetenv("TELEGRAM_THREAD_ID")
	os.Unsetenv("OPENPROJECT_BASE_URL")
	os.Unsetenv("ALLOWED_EVENTS")
	os.Unsetenv("FILTER_USER_ID")
	os.Unsetenv("FILTER_USER_NAME")
	os.Unsetenv("FILTER_IGNORE_SELF")
	t.Cleanup(func() {
		os.Unsetenv("TELEGRAM_BOT_TOKEN")
		os.Unsetenv("TELEGRAM_CHAT_ID")
		os.Unsetenv("TELEGRAM_THREAD_ID")
		os.Unsetenv("OPENPROJECT_BASE_URL")
		os.Unsetenv("ALLOWED_EVENTS")
		os.Unsetenv("FILTER_USER_ID")
		os.Unsetenv("FILTER_USER_NAME")
		os.Unsetenv("FILTER_IGNORE_SELF")
	})

	cfg, err := Load(envPath)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if cfg.Port != "7070" {
		t.Errorf("Port = %q, want 7070", cfg.Port)
	}
	if cfg.TelegramBotToken != "bot-token-from-file" {
		t.Errorf("TelegramBotToken = %q, want bot-token-from-file", cfg.TelegramBotToken)
	}
	if len(cfg.TelegramChatIDs) != 2 || cfg.TelegramChatIDs[0] != "-100111" || cfg.TelegramChatIDs[1] != "222" {
		t.Errorf("TelegramChatIDs = %v, want [-100111 222]", cfg.TelegramChatIDs)
	}
	if cfg.TelegramThreadID != 42 {
		t.Errorf("TelegramThreadID = %d, want 42", cfg.TelegramThreadID)
	}
	if cfg.OpenProjectBaseURL != "https://op.example.com" {
		t.Errorf("OpenProjectBaseURL = %q, want https://op.example.com", cfg.OpenProjectBaseURL)
	}
	if !cfg.IsEventAllowed("work_package.created") || !cfg.IsEventAllowed("work_package:updated") {
		t.Errorf("expected allowed events to match normalized names")
	}
	if cfg.IsEventAllowed("project:created") {
		t.Errorf("expected project:created to be disallowed")
	}
	if !cfg.HasUserFilter() {
		t.Errorf("expected HasUserFilter() to be true")
	}
	if len(cfg.FilterUserIDs) != 2 || cfg.FilterUserIDs[0] != "5" || cfg.FilterUserIDs[1] != "12" {
		t.Errorf("FilterUserIDs = %v, want [5 12]", cfg.FilterUserIDs)
	}
	if len(cfg.FilterUserNames) != 2 || cfg.FilterUserNames[0] != "Firlan" || cfg.FilterUserNames[1] != "firlan@example.com" {
		t.Errorf("FilterUserNames = %v, want [Firlan firlan@example.com]", cfg.FilterUserNames)
	}
	if !cfg.FilterIgnoreSelf {
		t.Errorf("expected FilterIgnoreSelf to be true")
	}
}

func TestLoadRequiresTokenOnly(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "")
	t.Setenv("TELEGRAM_CHAT_ID", "")
	t.Setenv("TELEGRAM_POLLING", "")
	t.Setenv("STARTUP_NOTIFY", "")
	t.Setenv("FILTER_USER_ID", "")
	t.Setenv("FILTER_USER_NAME", "")
	t.Setenv("FILTER_IGNORE_SELF", "")

	if _, err := Load(""); err == nil {
		t.Fatal("expected error when TELEGRAM_BOT_TOKEN is missing")
	}

	t.Setenv("TELEGRAM_BOT_TOKEN", "abc")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("expected Load to succeed without TELEGRAM_CHAT_ID, got: %v", err)
	}
	if len(cfg.TelegramChatIDs) != 0 {
		t.Errorf("expected empty TelegramChatIDs, got %v", cfg.TelegramChatIDs)
	}
	if !cfg.TelegramPolling {
		t.Errorf("expected TelegramPolling to default to true")
	}
	if !cfg.StartupNotify {
		t.Errorf("expected StartupNotify to default to true")
	}
	if cfg.HasUserFilter() {
		t.Errorf("expected HasUserFilter() to default to false")
	}
	if cfg.FilterIgnoreSelf {
		t.Errorf("expected FilterIgnoreSelf to default to false")
	}

	t.Setenv("STARTUP_NOTIFY", "false")
	cfgDisabled, err := Load("")
	if err != nil {
		t.Fatalf("Load() with STARTUP_NOTIFY=false error = %v", err)
	}
	if cfgDisabled.StartupNotify {
		t.Errorf("expected StartupNotify to be false when STARTUP_NOTIFY=false")
	}
}
