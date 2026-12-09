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
	"starter-echo/internal/telegram"
)

func runHTTPServer(server *http.Server, jobs *background.Runner, telegramPool *telegram.Pool, logger *zap.Logger) error {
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
	if telegramPool != nil {
		telegramPool.StopAccepting()
	}
	jobs.StopAccepting()
	stopSignals()

	const shutdownTimeout = 10 * time.Second
	logger.Info("Application draining HTTP requests and background jobs", zap.Duration("timeout", shutdownTimeout))
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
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
