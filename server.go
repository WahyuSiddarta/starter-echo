package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"

	"starter-echo/internal/background"
	"starter-echo/internal/config"
	"starter-echo/internal/telegram"
)

// runHTTPServer serves until SIGINT or SIGTERM, then shuts down in two steps.
// First it calls drain, so GET /ready reports 503, and keeps serving for
// settings.Delay while load balancers stop routing here. Then it stops
// accepting connections and background jobs, and drains in-flight requests
// and jobs within settings.Timeout.
func runHTTPServer(server *http.Server, jobs *background.Runner, telegramPool *telegram.Pool, drain func(), settings config.Shutdown, logger *zap.Logger) error {
	signalCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	serverErr := make(chan error, 1)
	logger.Info("HTTP server listening", zap.String("addr", server.Addr))
	go func() {
		serverErr <- server.ListenAndServe()
	}()

	var serveErr error
	select {
	case serveErr = <-serverErr:
	case <-signalCtx.Done():
	}
	// A second signal now stops the process immediately.
	stopSignals()
	drain()

	if serveErr == nil && settings.Delay > 0 {
		logger.Info("Application not ready; waiting for load balancers to stop routing here", zap.Duration("delay", settings.Delay))
		time.Sleep(settings.Delay)
	}

	telegramPool.StopAccepting()
	jobs.StopAccepting()

	logger.Info("Application draining HTTP requests and background jobs", zap.Duration("timeout", settings.Timeout))
	shutdownCtx, cancel := context.WithTimeout(context.Background(), settings.Timeout)
	defer cancel()

	jobsErr := make(chan error, 1)
	go func() {
		jobsErr <- jobs.Shutdown(shutdownCtx)
	}()

	httpErr := server.Shutdown(shutdownCtx)
	if httpErr != nil {
		httpErr = fmt.Errorf("graceful HTTP shutdown: %w", errors.Join(httpErr, server.Close()))
	}

	if serveErr == nil {
		serveErr = <-serverErr
	}
	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}
	backgroundErr := <-jobsErr
	if backgroundErr != nil {
		backgroundErr = fmt.Errorf("drain background jobs: %w", backgroundErr)
	}
	if err := errors.Join(serveErr, httpErr, backgroundErr); err != nil {
		return err
	}

	logger.Info("Application shut down")
	return nil
}
