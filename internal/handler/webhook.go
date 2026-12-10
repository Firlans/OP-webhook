package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"op-webhook/internal/config"
	"op-webhook/internal/formatter"
	"op-webhook/internal/openproject"
	"op-webhook/internal/telegram"
)

const maxWebhookBodyBytes = 5 << 20 // 5 MiB

// WebhookHandler processes OpenProject webhook requests and forwards them to Telegram.
type WebhookHandler struct {
	cfg    config.Config
	sender telegram.Sender
	logger *slog.Logger
}

// NewWebhookHandler creates a new WebhookHandler.
func NewWebhookHandler(cfg config.Config, sender telegram.Sender, logger *slog.Logger) *WebhookHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &WebhookHandler{
		cfg:    cfg,
		sender: sender,
		logger: logger,
	}
}

// Routes returns an http.Handler with all webhook and healthcheck routes registered.
func (h *WebhookHandler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.Healthz)
	mux.HandleFunc("POST /webhook", h.HandleWebhook)
	mux.HandleFunc("POST /webhooks/openproject", h.HandleWebhook)
	mux.HandleFunc("POST /telegram/webhook", h.HandleTelegramWebhook)
	return mux
}

// Healthz reports server liveness.
func (h *WebhookHandler) Healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// HandleWebhook validates, parses, formats, and forwards an OpenProject webhook event to Telegram.
func (h *WebhookHandler) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxWebhookBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request body too large"})
			return
		}
		h.logger.Error("failed to read request body", "error", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "failed to read request body"})
		return
	}

	if h.cfg.OpenProjectWebhookSecret != "" {
		sig := r.Header.Get(openproject.SignatureHeader)
		if err := openproject.VerifySignature(h.cfg.OpenProjectWebhookSecret, body, sig); err != nil {
			h.logger.Warn("rejected webhook with invalid signature", "error", err, "remote_addr", r.RemoteAddr)
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
			return
		}
	}

	var event openproject.WebhookEvent
	if err := json.Unmarshal(body, &event); err != nil {
		h.logger.Warn("invalid webhook JSON payload", "error", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON payload"})
		return
	}

	eventName := event.EventName()
	if !h.cfg.IsEventAllowed(eventName) {
		h.logger.Debug("ignored webhook event", "event", eventName)
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "ignored",
			"event":  eventName,
		})
		return
	}

	if h.cfg.HasUserFilter() {
		if h.cfg.FilterIgnoreSelf && event.IsActor(h.cfg.FilterUserIDs, h.cfg.FilterUserNames) {
			h.logger.Debug("ignored self-triggered webhook event", "event", eventName)
			writeJSON(w, http.StatusOK, map[string]string{
				"status": "ignored",
				"event":  eventName,
			})
			return
		}
		if !event.MatchesUser(h.cfg.FilterUserIDs, h.cfg.FilterUserNames) {
			h.logger.Debug("ignored webhook event not matching user filter", "event", eventName)
			writeJSON(w, http.StatusOK, map[string]string{
				"status": "ignored",
				"event":  eventName,
			})
			return
		}
	}

	if len(h.cfg.TelegramChatIDs) == 0 {
		h.logger.Warn("cannot forward webhook: TELEGRAM_CHAT_ID is not configured", "event", eventName)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "TELEGRAM_CHAT_ID is not configured",
		})
		return
	}

	message := formatter.FormatTelegramHTML(event, h.cfg.OpenProjectBaseURL)

	var sendErrs []error
	for _, chatID := range h.cfg.TelegramChatIDs {
		if err := h.sender.SendMessage(r.Context(), chatID, h.cfg.TelegramThreadID, message); err != nil {
			h.logger.Error("failed to send telegram notification",
				"chat_id", chatID,
				"event", eventName,
				"error", err,
			)
			sendErrs = append(sendErrs, err)
		}
	}

	if len(sendErrs) > 0 {
		writeJSON(w, http.StatusBadGateway, map[string]string{
			"error": "failed to deliver notification to telegram",
		})
		return
	}

	h.logger.Info("forwarded openproject webhook to telegram",
		"event", eventName,
		"chat_count", len(h.cfg.TelegramChatIDs),
	)
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
		"event":  eventName,
	})
}

// HandleTelegramWebhook handles incoming Telegram bot updates (optional webhook mode).
func (h *WebhookHandler) HandleTelegramWebhook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxWebhookBodyBytes)
	var upd telegram.Update
	if err := json.NewDecoder(r.Body).Decode(&upd); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid telegram update payload"})
		return
	}

	if err := telegram.HandleUpdate(r.Context(), h.sender, upd); err != nil {
		h.logger.Error("failed to handle telegram webhook update", "update_id", upd.UpdateID, "error", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "failed to reply to telegram"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
