package telegram

import (
	"context"
	"fmt"
	"html"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

const (
	defaultPollTimeoutSeconds = 30
	pollRetryDelay            = 3 * time.Second
)

// UpdatesClient combines message sending with Telegram update polling.
type UpdatesClient interface {
	Sender
	GetUpdates(ctx context.Context, offset int64, timeoutSeconds int) ([]Update, error)
}

// HandleUpdate processes a single Telegram update and responds to supported bot commands.
func HandleUpdate(ctx context.Context, sender Sender, upd Update) error {
	msg := upd.Message
	if msg == nil {
		msg = upd.ChannelPost
	}
	if msg == nil {
		return nil
	}

	if !isCommand(msg.Text, "/myroom") {
		return nil
	}

	chatID := strconv.FormatInt(msg.Chat.ID, 10)
	var threadID int64
	if msg.IsTopicMessage && msg.MessageThreadID > 0 {
		threadID = msg.MessageThreadID
	}

	reply := FormatMyRoomReply(msg.Chat, threadID)
	return sender.SendMessage(ctx, chatID, threadID, reply)
}

// FormatMyRoomReply builds an HTML message containing the chat ID and optional topic thread ID.
func FormatMyRoomReply(chat Chat, threadID int64) string {
	var b strings.Builder

	b.WriteString("💬 <b>Info Room Telegram</b>\n\n")
	if name := chatDisplayName(chat); name != "" {
		fmt.Fprintf(&b, "<b>Nama:</b> %s\n", html.EscapeString(name))
	}
	if chat.Type != "" {
		fmt.Fprintf(&b, "<b>Tipe:</b> <code>%s</code>\n", html.EscapeString(chat.Type))
	}
	fmt.Fprintf(&b, "<b>Chat ID:</b> <code>%d</code>\n", chat.ID)
	if threadID > 0 {
		fmt.Fprintf(&b, "<b>Thread / Topic ID:</b> <code>%d</code>\n", threadID)
	}

	b.WriteString("\n<b>Konfigurasi .env:</b>\n<pre>")
	fmt.Fprintf(&b, "TELEGRAM_CHAT_ID=%d", chat.ID)
	if threadID > 0 {
		fmt.Fprintf(&b, "\nTELEGRAM_THREAD_ID=%d", threadID)
	}
	b.WriteString("</pre>")

	return b.String()
}

// StartPolling runs a Telegram long-polling loop until ctx is canceled.
func StartPolling(ctx context.Context, client UpdatesClient, logger *slog.Logger) {
	if logger == nil {
		logger = slog.Default()
	}

	logger.Info("telegram bot command polling started", "commands", []string{"/myroom"})

	var offset int64
	for {
		if ctx.Err() != nil {
			logger.Info("telegram bot polling stopped")
			return
		}

		updates, err := client.GetUpdates(ctx, offset, defaultPollTimeoutSeconds)
		if err != nil {
			if ctx.Err() != nil {
				logger.Info("telegram bot polling stopped")
				return
			}
			logger.Warn("telegram getUpdates failed, retrying", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(pollRetryDelay):
			}
			continue
		}

		for _, upd := range updates {
			if upd.UpdateID >= offset {
				offset = upd.UpdateID + 1
			}
			if err := HandleUpdate(ctx, client, upd); err != nil {
				logger.Error("failed to handle telegram update",
					"update_id", upd.UpdateID,
					"error", err,
				)
			}
		}
	}
}

func isCommand(text string, cmd string) bool {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) == 0 {
		return false
	}
	token := strings.ToLower(fields[0])
	cmd = strings.ToLower(cmd)
	return token == cmd || strings.HasPrefix(token, cmd+"@")
}

func chatDisplayName(chat Chat) string {
	if strings.TrimSpace(chat.Title) != "" {
		return strings.TrimSpace(chat.Title)
	}
	fullName := strings.TrimSpace(strings.TrimSpace(chat.FirstName) + " " + strings.TrimSpace(chat.LastName))
	if fullName != "" {
		return fullName
	}
	if strings.TrimSpace(chat.Username) != "" {
		return "@" + strings.TrimSpace(chat.Username)
	}
	return ""
}
