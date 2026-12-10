package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	defaultBaseURL = "https://api.telegram.org"
	maxMessageLen  = 4096
)

// Sender delivers formatted messages to a Telegram chat.
type Sender interface {
	SendMessage(ctx context.Context, chatID string, threadID int64, htmlText string) error
}

// Client is an HTTP client for the Telegram Bot API.
type Client struct {
	token      string
	baseURL    string
	httpClient *http.Client
	pollClient *http.Client
}

// NewClient creates a Telegram Bot API client. If baseURL is empty, https://api.telegram.org is used.
func NewClient(token string, baseURL string, httpClient *http.Client) *Client {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultBaseURL
	}
	pollClient := httpClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
		pollClient = &http.Client{Timeout: 60 * time.Second}
	}
	return &Client{
		token:      token,
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: httpClient,
		pollClient: pollClient,
	}
}

type sendMessageRequest struct {
	ChatID                string `json:"chat_id"`
	Text                  string `json:"text"`
	ParseMode             string `json:"parse_mode,omitempty"`
	DisableWebPagePreview bool   `json:"disable_web_page_preview"`
	MessageThreadID       int64  `json:"message_thread_id,omitempty"`
}

type apiResponse struct {
	OK          bool   `json:"ok"`
	Description string `json:"description"`
	ErrorCode   int    `json:"error_code"`
}

// SendMessage sends an HTML-formatted message to the specified Telegram chat.
func (c *Client) SendMessage(ctx context.Context, chatID string, threadID int64, htmlText string) error {
	payload := sendMessageRequest{
		ChatID:                chatID,
		Text:                  truncateRunes(htmlText, maxMessageLen),
		ParseMode:             "HTML",
		DisableWebPagePreview: true,
		MessageThreadID:       threadID,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal telegram request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", c.baseURL, c.token)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create telegram request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("call telegram api: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("read telegram response: %w", err)
	}

	var parsed apiResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		if resp.StatusCode >= 400 {
			return fmt.Errorf("telegram api http %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
		}
		return fmt.Errorf("decode telegram response: %w", err)
	}

	if !parsed.OK || resp.StatusCode >= 400 {
		return fmt.Errorf("telegram api error (%d): %s", parsed.ErrorCode, parsed.Description)
	}

	return nil
}

// Update represents an incoming Telegram Bot API update.
type Update struct {
	UpdateID    int64    `json:"update_id"`
	Message     *Message `json:"message"`
	ChannelPost *Message `json:"channel_post"`
}

// Message represents a Telegram message.
type Message struct {
	MessageID       int64  `json:"message_id"`
	MessageThreadID int64  `json:"message_thread_id"`
	IsTopicMessage  bool   `json:"is_topic_message"`
	Text            string `json:"text"`
	Chat            Chat   `json:"chat"`
}

// Chat represents a Telegram chat (private, group, supergroup, or channel).
type Chat struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

type getUpdatesRequest struct {
	Offset         int64    `json:"offset,omitempty"`
	Timeout        int      `json:"timeout"`
	AllowedUpdates []string `json:"allowed_updates,omitempty"`
}

type getUpdatesResponse struct {
	OK          bool     `json:"ok"`
	Result      []Update `json:"result"`
	Description string   `json:"description"`
	ErrorCode   int      `json:"error_code"`
}

// GetUpdates fetches incoming updates from Telegram using long polling.
func (c *Client) GetUpdates(ctx context.Context, offset int64, timeoutSeconds int) ([]Update, error) {
	payload := getUpdatesRequest{
		Offset:         offset,
		Timeout:        timeoutSeconds,
		AllowedUpdates: []string{"message", "channel_post"},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal getUpdates request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/bot%s/getUpdates", c.baseURL, c.token)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create getUpdates request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.pollClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call telegram getUpdates: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("read telegram getUpdates response: %w", err)
	}

	var parsed getUpdatesResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		if resp.StatusCode >= 400 {
			return nil, fmt.Errorf("telegram getUpdates http %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
		}
		return nil, fmt.Errorf("decode telegram getUpdates response: %w", err)
	}

	if !parsed.OK || resp.StatusCode >= 400 {
		return nil, fmt.Errorf("telegram getUpdates error (%d): %s", parsed.ErrorCode, parsed.Description)
	}

	return parsed.Result, nil
}

func truncateRunes(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-1]) + "…"
}
