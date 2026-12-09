// Package telegram sends messages through the Telegram Bot API.
package telegram

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"

	"starter-echo/internal/config"
)

type client struct {
	http     *resty.Client
	botToken string
	chatID   any
}

func newClient(settings config.Telegram) *client {
	// Telegram accepts a numeric chat ID or a username string.
	chatID := any(settings.ChatID)
	if id, err := strconv.ParseInt(settings.ChatID, 10, 64); err == nil {
		chatID = id
	}

	httpClient := resty.New().
		SetBaseURL("https://api.telegram.org").
		SetTimeout(5 * time.Second).
		SetRedirectPolicy(resty.NoRedirectPolicy())

	return &client{http: httpClient, botToken: settings.BotToken, chatID: chatID}
}

func (c *client) sendMessage(ctx context.Context, text string) error {
	var result struct {
		OK bool `json:"ok"`
	}
	response, err := c.http.R().
		SetContext(ctx).
		SetHeader("Content-Type", "application/json").
		SetBody(map[string]any{"chat_id": c.chatID, "text": text}).
		SetResult(&result).
		Post("/bot" + c.botToken + "/sendMessage")
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("Telegram sendMessage: %w", ctx.Err())
		}
		// HTTP client errors can include the request URL and bot token.
		return fmt.Errorf("Telegram sendMessage: %s", strings.ReplaceAll(err.Error(), c.botToken, "[redacted]"))
	}
	if !response.IsSuccess() {
		return fmt.Errorf("Telegram sendMessage failed with HTTP %d", response.StatusCode())
	}
	if !result.OK {
		return errors.New("Telegram did not confirm the message")
	}

	return nil
}
