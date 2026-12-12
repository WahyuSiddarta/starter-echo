package config

import (
	"errors"
	"time"
)

// Shutdown holds the graceful shutdown timing.
type Shutdown struct {
	// Delay is how long the app keeps serving after a shutdown signal while
	// GET /ready reports 503, so load balancers stop sending new requests
	// before the listener closes.
	Delay time.Duration
	// Timeout bounds the drain of in-flight requests and background jobs
	// that follows the delay.
	Timeout time.Duration
}

func loadShutdown(env environment) (Shutdown, error) {
	delay, err := time.ParseDuration(env.orDefault("SHUTDOWN_DELAY", "0s"))
	if err != nil || delay < 0 || delay > time.Minute {
		return Shutdown{}, errors.New("SHUTDOWN_DELAY must be a duration from 0s to 1m, such as 5s")
	}
	timeout, err := time.ParseDuration(env.orDefault("SHUTDOWN_TIMEOUT", "10s"))
	if err != nil || timeout < time.Second || timeout > 5*time.Minute {
		return Shutdown{}, errors.New("SHUTDOWN_TIMEOUT must be a duration from 1s to 5m, such as 10s")
	}
	return Shutdown{Delay: delay, Timeout: timeout}, nil
}
