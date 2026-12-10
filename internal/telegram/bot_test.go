package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type recordedSend struct {
	ChatID   string
	ThreadID int64
	Text     string
}

type fakeSender struct {
	mu    sync.Mutex
	sends []recordedSend
}

func (f *fakeSender) SendMessage(_ context.Context, chatID string, threadID int64, htmlText string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sends = append(f.sends, recordedSend{
		ChatID:   chatID,
		ThreadID: threadID,
		Text:     htmlText,
	})
	return nil
}

func TestHandleUpdateMyRoom(t *testing.T) {
	tests := []struct {
		name         string
		upd          Update
		wantSent     bool
		wantChatID   string
		wantThreadID int64
		wantTextPart string
	}{
		{
			name: "private chat /myroom",
			upd: Update{
				UpdateID: 1,
				Message: &Message{
					MessageID: 10,
					Text:      "/myroom",
					Chat: Chat{
						ID:        987654321,
						Type:      "private",
						FirstName: "Budi",
						LastName:  "Santoso",
					},
				},
			},
			wantSent:     true,
			wantChatID:   "987654321",
			wantThreadID: 0,
			wantTextPart: "TELEGRAM_CHAT_ID=987654321",
		},
		{
			name: "group mention /myroom@mybot inside forum topic",
			upd: Update{
				UpdateID: 2,
				Message: &Message{
					MessageID:       11,
					MessageThreadID: 77,
					IsTopicMessage:  true,
					Text:            "/myroom@OpenProjectBot",
					Chat: Chat{
						ID:    -1001234567890,
						Type:  "supergroup",
						Title: "Tim Dev & QA",
					},
				},
			},
			wantSent:     true,
			wantChatID:   "-1001234567890",
			wantThreadID: 77,
			wantTextPart: "TELEGRAM_THREAD_ID=77",
		},
		{
			name: "channel post /myroom",
			upd: Update{
				UpdateID: 3,
				ChannelPost: &Message{
					MessageID: 12,
					Text:      "  /MYROOM  ",
					Chat: Chat{
						ID:    -100555666,
						Type:  "channel",
						Title: "Info Project",
					},
				},
			},
			wantSent:     true,
			wantChatID:   "-100555666",
			wantThreadID: 0,
			wantTextPart: "Info Project",
		},
		{
			name: "non-command ignored",
			upd: Update{
				UpdateID: 4,
				Message: &Message{
					MessageID: 13,
					Text:      "halo semua",
					Chat:      Chat{ID: 123, Type: "private"},
				},
			},
			wantSent: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sender := &fakeSender{}
			if err := HandleUpdate(context.Background(), sender, tc.upd); err != nil {
				t.Fatalf("HandleUpdate() error = %v", err)
			}

			if !tc.wantSent {
				if len(sender.sends) != 0 {
					t.Fatalf("expected no message sent, got %d", len(sender.sends))
				}
				return
			}

			if len(sender.sends) != 1 {
				t.Fatalf("sent %d messages, want 1", len(sender.sends))
			}
			got := sender.sends[0]
			if got.ChatID != tc.wantChatID {
				t.Errorf("ChatID = %q, want %q", got.ChatID, tc.wantChatID)
			}
			if got.ThreadID != tc.wantThreadID {
				t.Errorf("ThreadID = %d, want %d", got.ThreadID, tc.wantThreadID)
			}
			if !strings.Contains(got.Text, tc.wantTextPart) {
				t.Errorf("reply %q missing %q", got.Text, tc.wantTextPart)
			}
		})
	}
}

func TestGetUpdatesAndPolling(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/botpoll-token/getUpdates":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"ok": true,
				"result": [{
					"update_id": 101,
					"message": {
						"message_id": 5,
						"text": "/myroom",
						"chat": {"id": -10042, "type": "group", "title": "Room Test"}
					}
				}]
			}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	client := NewClient("poll-token", srv.URL, srv.Client())
	updates, err := client.GetUpdates(context.Background(), 0, 1)
	if err != nil {
		t.Fatalf("GetUpdates() error = %v", err)
	}
	if len(updates) != 1 || updates[0].UpdateID != 101 {
		raw, _ := json.Marshal(updates)
		t.Fatalf("unexpected updates: %s", raw)
	}
}

type failingFirstSender struct {
	mu      sync.Mutex
	sends   []recordedSend
	failFor string
}

func (f *failingFirstSender) SendMessage(_ context.Context, chatID string, threadID int64, htmlText string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if chatID == f.failFor {
		return errors.New("chat not found")
	}
	f.sends = append(f.sends, recordedSend{
		ChatID:   chatID,
		ThreadID: threadID,
		Text:     htmlText,
	})
	return nil
}

func TestFormatStartupMessage(t *testing.T) {
	msg := FormatStartupMessage(StartupInfo{
		Port:                  "8080",
		OpenProjectBaseURL:    "https://iproj.my.id:5443/",
		SignatureVerification: true,
		TelegramPolling:       true,
		StartedAt:             time.Date(2026, 12, 10, 20, 56, 54, 0, time.UTC),
	})

	for _, want := range []string{
		"OP Webhook Server Aktif",
		"<code>8080</code>",
		"<b>Verifikasi Signature:</b> Aktif",
		"<b>Polling Bot:</b> Aktif",
		"https://iproj.my.id:5443",
		"2026-12-10 20:56:54 UTC",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("startup message missing %q; got:\n%s", want, msg)
		}
	}
}

func TestNotifyStartupSendsToAllChatIDs(t *testing.T) {
	sender := &failingFirstSender{failFor: "-100bad"}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	NotifyStartup(
		context.Background(),
		sender,
		[]string{"-100bad", "6896466149", "-100999"},
		55,
		StartupInfo{Port: "8080", StartedAt: time.Now()},
		logger,
	)

	if len(sender.sends) != 2 {
		t.Fatalf("sent %d startup messages, want 2", len(sender.sends))
	}
	if sender.sends[0].ChatID != "6896466149" || sender.sends[0].ThreadID != 55 {
		t.Errorf("unexpected first send: %+v", sender.sends[0])
	}
	if sender.sends[1].ChatID != "-100999" || sender.sends[1].ThreadID != 55 {
		t.Errorf("unexpected second send: %+v", sender.sends[1])
	}
}
