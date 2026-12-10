package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"op-webhook/internal/config"
	"op-webhook/internal/handler"
	"op-webhook/internal/telegram"
)

func main() {
	cfg, err := config.Load(".env")
	if err != nil {
		slog.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	}))
	slog.SetDefault(logger)

	tgClient := telegram.NewClient(cfg.TelegramBotToken, "", nil)
	webhookHandler := handler.NewWebhookHandler(cfg, tgClient, logger)

	if len(cfg.TelegramChatIDs) == 0 {
		logger.Warn("TELEGRAM_CHAT_ID is empty; send /myroom to your bot in Telegram to get the chat ID")
	}
	if cfg.FilterIgnoreSelf && !cfg.HasUserFilter() {
		logger.Warn("FILTER_IGNORE_SELF is enabled but FILTER_USER_ID and FILTER_USER_NAME are empty; self-filtering has no effect")
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           webhookHandler.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.TelegramPolling {
		go telegram.StartPolling(ctx, tgClient, logger)
	}

	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", srv.Addr)
	if err != nil {
		logger.Error("failed to bind webhook server address", "addr", srv.Addr, "error", err)
		os.Exit(1)
	}

	if cfg.StartupNotify && len(cfg.TelegramChatIDs) > 0 {
		info := telegram.StartupInfo{
			Port:                  cfg.Port,
			OpenProjectBaseURL:    cfg.OpenProjectBaseURL,
			SignatureVerification: cfg.OpenProjectWebhookSecret != "",
			TelegramPolling:       cfg.TelegramPolling,
			StartedAt:             time.Now(),
		}
		go func() {
			notifyCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			telegram.NotifyStartup(notifyCtx, tgClient, cfg.TelegramChatIDs, cfg.TelegramThreadID, info, logger)
		}()
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("openproject-telegram webhook server listening",
			"addr", srv.Addr,
			"signature_verification", cfg.OpenProjectWebhookSecret != "",
			"chat_count", len(cfg.TelegramChatIDs),
			"telegram_polling", cfg.TelegramPolling,
			"user_filter_enabled", cfg.HasUserFilter(),
			"filter_ignore_self", cfg.FilterIgnoreSelf,
		)
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			logger.Error("server exited with error", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		logger.Info("shutting down webhook server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown failed", "error", err)
			os.Exit(1)
		}
		logger.Info("server stopped cleanly")
	}
}
