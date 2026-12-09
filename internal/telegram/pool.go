package telegram

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"go.uber.org/zap"

	"starter-echo/internal/background"
	"starter-echo/internal/config"
)

var (
	// ErrNotConfigured indicates that Telegram credentials or a destination are missing.
	ErrNotConfigured = errors.New("Telegram is not configured")
	// ErrQueueFull indicates that the workers and queue cannot accept another message now.
	ErrQueueFull = errors.New("Telegram message queue is full")
	// ErrShuttingDown indicates that the pool has stopped accepting messages.
	ErrShuttingDown = errors.New("Telegram worker pool is shutting down")
)

// Pool queues messages and sends them with a fixed number of workers.
type Pool struct {
	client *client
	logger *zap.Logger
	queue  chan string

	mu     sync.Mutex
	closed bool
}

// NewPool starts workers in the application's background runner.
func NewPool(settings config.Telegram, jobs *background.Runner, logger *zap.Logger) (*Pool, error) {
	if settings.BotToken == "" || settings.ChatID == "" {
		return nil, ErrNotConfigured
	}
	if settings.WorkerCount < 1 || settings.ChannelBuffer < 0 {
		return nil, errors.New("invalid Telegram worker pool settings")
	}

	pool := &Pool{
		client: newClient(settings),
		logger: logger.With(zap.String("component", "telegram")),
		queue:  make(chan string, settings.ChannelBuffer),
	}
	for range settings.WorkerCount {
		if err := jobs.Start("telegram.worker", pool.run); err != nil {
			pool.StopAccepting()
			return nil, fmt.Errorf("start Telegram worker: %w", err)
		}
	}

	return pool, nil
}

// Enqueue accepts a message without waiting for a worker or a queue slot.
func (p *Pool) Enqueue(text string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("Telegram message text is empty")
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return ErrShuttingDown
	}
	select {
	case p.queue <- text:
		return nil
	default:
		return ErrQueueFull
	}
}

// StopAccepting closes admissions and lets workers drain queued messages.
func (p *Pool) StopAccepting() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.closed {
		p.closed = true
		close(p.queue)
	}
}

func (p *Pool) run(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case text, open := <-p.queue:
			if !open || ctx.Err() != nil {
				return nil
			}
			if err := p.client.sendMessage(ctx, text); err != nil && ctx.Err() == nil {
				p.logger.Error("Telegram message failed", zap.Error(err))
			}
		}
	}
}
