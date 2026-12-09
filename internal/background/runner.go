// Package background runs in-process jobs independently of their callers.
package background

import (
	"context"
	"errors"
	"sync"

	"go.uber.org/zap"
)

// ErrShuttingDown indicates that the runner has stopped accepting jobs.
var ErrShuttingDown = errors.New("background runner is shutting down")

// Runner manages background jobs for the lifetime of the application.
type Runner struct {
	ctx    context.Context
	cancel context.CancelFunc
	logger *zap.Logger

	mu       sync.Mutex
	active   int
	stopping bool
	drained  chan struct{}
}

// New creates a runner that logs job failures through logger.
func New(logger *zap.Logger) *Runner {
	ctx, cancel := context.WithCancel(context.Background())
	return &Runner{
		ctx:     ctx,
		cancel:  cancel,
		logger:  logger,
		drained: make(chan struct{}),
	}
}

// Start runs a job in a goroutine with the runner's context.
func (r *Runner) Start(name string, job func(context.Context) error) error {
	if job == nil {
		return errors.New("background job is nil")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.stopping {
		return ErrShuttingDown
	}
	r.active++
	go r.run(name, job)
	return nil
}

// StopAccepting prevents new jobs from starting while active jobs continue.
func (r *Runner) StopAccepting() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.stopping {
		return
	}
	r.stopping = true
	if r.active == 0 {
		close(r.drained)
	}
}

// Shutdown stops admission and waits for active jobs. If ctx expires, it
// cancels the jobs' context and returns the shutdown context's error.
func (r *Runner) Shutdown(ctx context.Context) error {
	r.StopAccepting()
	defer r.cancel()

	select {
	case <-r.drained:
		return nil
	case <-ctx.Done():
		select {
		case <-r.drained:
			return nil
		default:
			return ctx.Err()
		}
	}
}

func (r *Runner) run(name string, job func(context.Context) error) {
	defer r.finish()

	logger := r.logger.With(zap.String("job", name))
	defer func() {
		if recovered := recover(); recovered != nil {
			logger.Error("background job panicked", zap.Any("panic", recovered), zap.Stack("stack"))
		}
	}()

	if err := job(r.ctx); err != nil {
		logger.Error("background job failed", zap.Error(err))
	}
}

func (r *Runner) finish() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.active--
	if r.stopping && r.active == 0 {
		close(r.drained)
	}
}
