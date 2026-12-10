package telegram

import (
	"context"
	"fmt"
	"html"
	"log/slog"
	"strings"
	"time"
)

// StartupInfo contains server runtime details included in the startup signal message.
type StartupInfo struct {
	Port                  string
	OpenProjectBaseURL    string
	SignatureVerification bool
	TelegramPolling       bool
	StartedAt             time.Time
}

// FormatStartupMessage builds the HTML notification sent to Telegram when the server starts.
func FormatStartupMessage(info StartupInfo) string {
	var b strings.Builder

	b.WriteString("🟢 <b>OP Webhook Server Aktif</b>\n\n")
	b.WriteString("Server webhook OpenProject → Telegram berhasil dijalankan.\n")

	if port := strings.TrimSpace(info.Port); port != "" {
		fmt.Fprintf(&b, "<b>Port:</b> <code>%s</code>\n", html.EscapeString(port))
	}
	fmt.Fprintf(&b, "<b>Verifikasi Signature:</b> %s\n", boolLabel(info.SignatureVerification))
	fmt.Fprintf(&b, "<b>Polling Bot:</b> %s\n", boolLabel(info.TelegramPolling))

	if baseURL := strings.TrimRight(strings.TrimSpace(info.OpenProjectBaseURL), "/"); baseURL != "" {
		fmt.Fprintf(&b, "<b>OpenProject:</b> %s\n", html.EscapeString(baseURL))
	}

	startedAt := info.StartedAt
	if startedAt.IsZero() {
		startedAt = time.Now()
	}
	fmt.Fprintf(&b, "<b>Waktu Mulai:</b> <code>%s</code>", html.EscapeString(startedAt.Format("2006-01-02 15:04:05 MST")))

	return b.String()
}

// NotifyStartup sends a startup signal message to all configured Telegram chat IDs.
func NotifyStartup(ctx context.Context, sender Sender, chatIDs []string, threadID int64, info StartupInfo, logger *slog.Logger) {
	if sender == nil || len(chatIDs) == 0 {
		return
	}
	if logger == nil {
		logger = slog.Default()
	}

	message := FormatStartupMessage(info)
	for _, chatID := range chatIDs {
		if ctx.Err() != nil {
			return
		}
		if err := sender.SendMessage(ctx, chatID, threadID, message); err != nil {
			logger.Warn("failed to send startup signal to telegram",
				"chat_id", chatID,
				"error", err,
			)
			continue
		}
		logger.Info("sent startup signal to telegram", "chat_id", chatID)
	}
}

func boolLabel(v bool) string {
	if v {
		return "Aktif"
	}
	return "Nonaktif"
}

