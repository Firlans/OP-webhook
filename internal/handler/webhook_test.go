package handler

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"op-webhook/internal/config"
	"op-webhook/internal/openproject"
	"op-webhook/internal/telegram"
)

type capturedTelegramRequest struct {
	ChatID string `json:"chat_id"`
	Text   string `json:"text"`
}

func newTestConfig(secret string) config.Config {
	return config.Config{
		Port:                     "8080",
		LogLevel:                 slog.LevelError,
		TelegramBotToken:         "test-token",
		TelegramChatIDs:          []string{"-100999"},
		OpenProjectWebhookSecret: secret,
		OpenProjectBaseURL:       "https://op.example.com",
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func signBody(secret string, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(body)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

func TestHealthz(t *testing.T) {
	h := NewWebhookHandler(newTestConfig(""), telegram.NewClient("tok", "", nil), discardLogger())
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want 200", rec.Code)
	}
}

func TestWebhookForwardsToTelegram(t *testing.T) {
	var mu sync.Mutex
	var received []capturedTelegramRequest

	tgServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/bottest-token/sendMessage" {
			t.Errorf("unexpected telegram path: %s", r.URL.Path)
		}
		var req capturedTelegramRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode telegram body: %v", err)
		}
		mu.Lock()
		received = append(received, req)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer tgServer.Close()

	secret := "webhook-secret"
	cfg := newTestConfig(secret)
	tgClient := telegram.NewClient(cfg.TelegramBotToken, tgServer.URL, tgServer.Client())
	h := NewWebhookHandler(cfg, tgClient, discardLogger())

	payload := []byte(`{
		"action": "work_package:created",
		"work_package": {
			"_type": "WorkPackage",
			"id": 42,
			"subject": "Integrasi Telegram"
		}
	}`)

	req := httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(openproject.SignatureHeader, signBody(secret, payload))
	rec := httptest.NewRecorder()

	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("POST /webhook status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}

	mu.Lock()
	defer mu.Unlock()
	if len(received) != 1 {
		t.Fatalf("received %d telegram messages, want 1", len(received))
	}
	if received[0].ChatID != "-100999" {
		t.Errorf("chat_id = %q, want -100999", received[0].ChatID)
	}
	if !strings.Contains(received[0].Text, "Integrasi Telegram") {
		t.Errorf("unexpected telegram message text: %s", received[0].Text)
	}
}

func TestWebhookRejectsInvalidSignature(t *testing.T) {
	cfg := newTestConfig("my-secret")
	h := NewWebhookHandler(cfg, telegram.NewClient("tok", "", nil), discardLogger())

	payload := []byte(`{"action":"work_package:created"}`)
	req := httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewReader(payload))
	req.Header.Set(openproject.SignatureHeader, "sha256=deadbeef")
	rec := httptest.NewRecorder()

	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestWebhookIgnoresDisallowedEvent(t *testing.T) {
	called := false
	tgServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer tgServer.Close()

	cfg := newTestConfig("")
	cfg.AllowedEvents = map[string]struct{}{"work_package:created": {}}
	tgClient := telegram.NewClient(cfg.TelegramBotToken, tgServer.URL, tgServer.Client())
	h := NewWebhookHandler(cfg, tgClient, discardLogger())

	req := httptest.NewRequest(http.MethodPost, "/webhooks/openproject", strings.NewReader(`{"action":"project:updated"}`))
	rec := httptest.NewRecorder()

	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if called {
		t.Fatal("expected Telegram API not to be called for ignored event")
	}
}

func TestWebhookReturns502OnTelegramFailure(t *testing.T) {
	tgServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"ok":false,"error_code":400,"description":"chat not found"}`))
	}))
	defer tgServer.Close()

	cfg := newTestConfig("")
	tgClient := telegram.NewClient(cfg.TelegramBotToken, tgServer.URL, tgServer.Client())
	h := NewWebhookHandler(cfg, tgClient, discardLogger())

	req := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(`{"action":"work_package:created"}`))
	rec := httptest.NewRecorder()

	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", rec.Code)
	}
}

func TestWebhookRejectsGET(t *testing.T) {
	h := NewWebhookHandler(newTestConfig(""), telegram.NewClient("tok", "", nil), discardLogger())
	req := httptest.NewRequest(http.MethodGet, "/webhook", nil)
	rec := httptest.NewRecorder()

	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}

func TestTelegramWebhookMyRoom(t *testing.T) {
	var received []capturedTelegramRequest
	tgServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req capturedTelegramRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode telegram body: %v", err)
		}
		received = append(received, req)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer tgServer.Close()

	cfg := newTestConfig("")
	tgClient := telegram.NewClient(cfg.TelegramBotToken, tgServer.URL, tgServer.Client())
	h := NewWebhookHandler(cfg, tgClient, discardLogger())

	updateJSON := `{"update_id":1,"message":{"message_id":9,"text":"/myroom","chat":{"id":-100777,"type":"group","title":"OP Alerts"}}}`
	req := httptest.NewRequest(http.MethodPost, "/telegram/webhook", strings.NewReader(updateJSON))
	rec := httptest.NewRecorder()

	h.Routes().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if len(received) != 1 || received[0].ChatID != "-100777" || !strings.Contains(received[0].Text, "-100777") {
		t.Fatalf("unexpected telegram reply: %+v", received)
	}
}

func TestWebhookUserFilter(t *testing.T) {
	var mu sync.Mutex
	var received []capturedTelegramRequest

	tgServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req capturedTelegramRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode telegram body: %v", err)
		}
		mu.Lock()
		received = append(received, req)
		mu.Unlock()
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer tgServer.Close()

	cfg := newTestConfig("")
	cfg.FilterUserIDs = []string{"5"}
	cfg.FilterUserNames = []string{"Firlan"}
	cfg.FilterIgnoreSelf = true

	tgClient := telegram.NewClient(cfg.TelegramBotToken, tgServer.URL, tgServer.Client())
	h := NewWebhookHandler(cfg, tgClient, discardLogger())

	// 1. Work package assigned to someone else -> ignored
	unrelated := `{"action":"work_package:updated","work_package":{"_type":"WorkPackage","id":1,"subject":"Other Task","_links":{"assignee":{"href":"/api/v3/users/9","title":"Budi"}}}}`
	rec := httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(unrelated)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ignored"`) {
		t.Fatalf("expected unrelated event to be ignored, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Self-triggered edit on own task -> ignored when FILTER_IGNORE_SELF=true
	selfTriggered := `{"action":"work_package:updated","actor":{"_type":"User","id":5,"name":"Firlan"},"work_package":{"_type":"WorkPackage","id":2,"subject":"My Task","_links":{"assignee":{"href":"/api/v3/users/5","title":"Firlan"}}}}`
	rec = httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(selfTriggered)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ignored"`) {
		t.Fatalf("expected self-triggered event to be ignored, got %d: %s", rec.Code, rec.Body.String())
	}

	// 3. Another user updates task assigned to me -> forwarded
	fromOther := `{"action":"work_package:updated","actor":{"_type":"User","id":9,"name":"Budi"},"work_package":{"_type":"WorkPackage","id":3,"subject":"Task Untuk Saya","_links":{"assignee":{"href":"/api/v3/users/5","title":"Firlan"}}}}`
	rec = httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(fromOther)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Fatalf("expected matching event from other actor to be forwarded, got %d: %s", rec.Code, rec.Body.String())
	}

	mu.Lock()
	defer mu.Unlock()
	if len(received) != 1 || !strings.Contains(received[0].Text, "Task Untuk Saya") {
		t.Fatalf("expected 1 forwarded telegram message for Task Untuk Saya, got %+v", received)
	}
}
