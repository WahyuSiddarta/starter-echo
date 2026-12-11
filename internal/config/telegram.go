package config

import (
	"errors"
	"regexp"
	"strconv"
)

var (
	telegramTokenPattern    = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`)
	telegramUsernamePattern = regexp.MustCompile(`^@[A-Za-z0-9_]+$`)
)

// Telegram holds the bot credentials, destination, and worker pool settings.
type Telegram struct {
	BotToken      string
	ChatID        string
	WorkerCount   int
	ChannelBuffer int
}

func loadTelegram(env environment) (Telegram, error) {
	workers, err := strconv.ParseUint(env.orDefault("TELEGRAM_WORKER", "2"), 10, 16)
	if err != nil || workers == 0 {
		return Telegram{}, errors.New("TELEGRAM_WORKER must be an integer from 1 to 65535")
	}
	buffer, err := strconv.ParseUint(env.orDefault("TELEGRAM_CHANNEL_BUFFER", "64"), 10, 16)
	if err != nil {
		return Telegram{}, errors.New("TELEGRAM_CHANNEL_BUFFER must be an integer from 0 to 65535")
	}

	settings := Telegram{
		BotToken:      env.orDefault("TELEGRAM_BOT_TOKEN", ""),
		ChatID:        env.orDefault("TELEGRAM_CHAT_ID", ""),
		WorkerCount:   int(workers),
		ChannelBuffer: int(buffer),
	}
	if settings.BotToken == "" && settings.ChatID == "" {
		return settings, nil
	}
	if !telegramTokenPattern.MatchString(settings.BotToken) {
		return Telegram{}, errors.New("TELEGRAM_BOT_TOKEN must be a bot token when Telegram is configured")
	}
	chatID, err := strconv.ParseInt(settings.ChatID, 10, 64)
	if (err != nil || chatID == 0) && !telegramUsernamePattern.MatchString(settings.ChatID) {
		return Telegram{}, errors.New("TELEGRAM_CHAT_ID must be a nonzero numeric chat ID or @username when Telegram is configured")
	}

	return settings, nil
}
