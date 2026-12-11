package middleware

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
	"uuid"

	"github.com/labstack/echo/v5"

	"starter-echo/internal/background"
	"starter-echo/internal/helper"
	"starter-echo/internal/model"
)

const (
	// IdempotencyHeader names the client's key for one logical request.
	IdempotencyHeader = "Idempotency-Key"
	// IdempotentReplayedHeader marks a response replayed from storage.
	IdempotentReplayedHeader = "Idempotent-Replayed"

	// idempotencyTTL is how long a finished response is replayed.
	idempotencyTTL    = 15 * time.Minute
	maxIdempotencyKey = 255
	idempotencyPrefix = "idempotency:"
	// expiredCleanupInterval spaces out the PostgreSQL store's cleanup jobs.
	// Expired rows left in the meantime are ignored by reads and taken over
	// by locks.
	expiredCleanupInterval = time.Minute
)

// storedResponse is the response replayed for a repeated request.
type storedResponse struct {
	Fingerprint string `json:"fingerprint"`
	Status      int    `json:"status"`
	ContentType string `json:"content_type"`
	Body        []byte `json:"body"`
}

// idempotencyStore keeps locks and responses shared by every instance.
type idempotencyStore interface {
	Get(ctx context.Context, key string) ([]byte, error) // nil, nil when missing
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	// Lock takes the key's lock once, without waiting. It returns
	// model.ErrIdempotencyLockTaken when another request holds it.
	Lock(ctx context.Context, key string) (unlock func(context.Context), err error)
}

// Idempotency makes repeated requests with the same Idempotency-Key run once.
// It keeps locks and responses in Redis when REDIS_URL is set, and in
// PostgreSQL otherwise. A nil *Idempotency, used when neither is configured,
// does nothing.
type Idempotency struct {
	store idempotencyStore
}

// NewIdempotency uses the model's Redis store for locks and responses.
func NewIdempotency(store *model.RedisIdempotencyStore) *Idempotency {
	return &Idempotency{store: store}
}

// NewIdempotencyPostgres stores idempotency data in the idempotency_keys
// table, for when Redis is not configured. Locks are rows with an expiry, so
// every instance sharing the database shares them. Since PostgreSQL has no
// TTL, a read starts a job on jobs that deletes expired rows, at most once per
// expiredCleanupInterval.
func NewIdempotencyPostgres(models *model.Models, jobs *background.Runner) *Idempotency {
	return &Idempotency{store: &postgresIdempotencyStore{models: models, jobs: jobs}}
}

// Require runs a request once per Idempotency-Key. Apply it only to routes
// that need it, after RequireJWT when the route has one, so keys are scoped to
// the user.
//
// The first request with a key runs the handler. While it runs, a repeat gets
// HTTP 202 with status PENDING. Once it finishes, repeats for 15 minutes get
// the same status and body, success or client error, with
// Idempotent-Replayed: true. Server errors (5xx) and closed client
// connections are not stored, so the client can retry them. A key reused with
// a different request body gets HTTP 422.
func (i *Idempotency) Require() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		if i == nil {
			return next
		}
		return func(c *echo.Context) error {
			return i.handle(c, next)
		}
	}
}

func (i *Idempotency) handle(c *echo.Context, next echo.HandlerFunc) error {
	key := c.Request().Header.Get(IdempotencyHeader)
	if key == "" {
		return echo.NewHTTPError(http.StatusBadRequest, IdempotencyHeader+" header is required")
	}
	if len(key) > maxIdempotencyKey || strings.ContainsFunc(key, func(r rune) bool { return r < 0x21 || r > 0x7e }) {
		return echo.NewHTTPError(http.StatusBadRequest, IdempotencyHeader+" must be 1 to 255 visible ASCII characters")
	}
	body, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return err
	}
	c.Request().Body = io.NopCloser(bytes.NewReader(body))

	userID, _ := c.Get(userIDKey).(string)
	scope := hash(userID, c.Request().Method, c.Path(), key)
	responseKey, lockKey := idempotencyPrefix+"response:"+scope, idempotencyPrefix+"lock:"+scope
	fingerprint := hash(c.Request().Method, c.Request().URL.RequestURI(), string(body))

	// Storage work continues if the client disconnects, so a finished response
	// is still stored.
	ctx := context.WithoutCancel(c.Request().Context())

	if replayed, err := i.replay(ctx, c, responseKey, fingerprint); replayed || err != nil {
		return err
	}
	unlock, err := i.store.Lock(ctx, lockKey)
	if errors.Is(err, model.ErrIdempotencyLockTaken) {
		c.Response().Header().Set("Retry-After", "1")
		return c.JSON(http.StatusAccepted, pendingResponse{Status: "PENDING", Data: nil, Message: "The request is still being processed"})
	}
	if err != nil {
		return err
	}
	defer unlock(ctx)
	// The first request may have finished between the read and the lock.
	if replayed, err := i.replay(ctx, c, responseKey, fingerprint); replayed || err != nil {
		return err
	}

	resp, err := echo.UnwrapResponse(c.Response())
	if err != nil {
		return err
	}
	var captured bytes.Buffer
	writer := resp.ResponseWriter
	resp.ResponseWriter = teeWriter{ResponseWriter: writer, copy: &captured}
	defer func() { resp.ResponseWriter = writer }()
	handlerErr := next(c)
	if handlerErr != nil && !resp.Committed {
		// Write the error response now, so it can be stored. The returned
		// error still reaches the request logger; the error handler then
		// leaves the committed response alone.
		c.Echo().HTTPErrorHandler(c, handlerErr)
	}

	if resp.Status < http.StatusInternalServerError && !helper.ClientClosed(c.Request().Context(), handlerErr) {
		stored, err := json.Marshal(storedResponse{
			Fingerprint: fingerprint,
			Status:      resp.Status,
			ContentType: resp.Header().Get(echo.HeaderContentType),
			Body:        captured.Bytes(),
		})
		if err == nil {
			setCtx, cancel := context.WithTimeout(ctx, model.IdempotencyStoreTimeout)
			err = i.store.Set(setCtx, responseKey, stored, idempotencyTTL)
			cancel()
		}
		if err != nil {
			c.Logger().ErrorContext(ctx, "failed to store idempotent response", "error", err)
		}
	}
	return handlerErr
}

// replay writes the stored response for responseKey, if there is one.
func (i *Idempotency) replay(ctx context.Context, c *echo.Context, responseKey, fingerprint string) (bool, error) {
	getCtx, cancel := context.WithTimeout(ctx, model.IdempotencyStoreTimeout)
	value, err := i.store.Get(getCtx, responseKey)
	cancel()
	if err != nil || value == nil {
		return false, err
	}
	var stored storedResponse
	if err := json.Unmarshal(value, &stored); err != nil {
		return false, fmt.Errorf("decode idempotent response: %w", err)
	}
	if stored.Fingerprint != fingerprint {
		return true, echo.NewHTTPError(http.StatusUnprocessableEntity, IdempotencyHeader+" was already used for a different request")
	}
	c.Response().Header().Set(IdempotentReplayedHeader, "true")
	return true, c.Blob(stored.Status, stored.ContentType, stored.Body)
}

// pendingResponse matches the shared API response shape.
type pendingResponse struct {
	Status  string `json:"status"`
	Data    any    `json:"data"`
	Message string `json:"message,omitempty"`
}

// teeWriter copies the response body while writing it.
type teeWriter struct {
	http.ResponseWriter
	copy *bytes.Buffer
}

func (w teeWriter) Write(b []byte) (int, error) {
	n, err := w.ResponseWriter.Write(b)
	w.copy.Write(b[:n])
	return n, err
}

func (w teeWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func hash(parts ...string) string {
	h := sha256.New()
	for _, part := range parts {
		// The length prefix keeps ("ab", "c") and ("a", "bc") apart.
		fmt.Fprintf(h, "%d:%s", len(part), part)
	}
	return hex.EncodeToString(h.Sum(nil))
}

type postgresIdempotencyStore struct {
	models *model.Models
	jobs   *background.Runner
	// cleaning is set while a cleanup job runs; lastCleanup is when the
	// last one started, in Unix nanoseconds.
	cleaning    atomic.Bool
	lastCleanup atomic.Int64
}

func (s *postgresIdempotencyStore) Get(ctx context.Context, key string) ([]byte, error) {
	response, err := s.models.IdempotentResponse(ctx, key)
	s.deleteExpired()
	return response, err
}

// deleteExpired starts a background job that deletes expired rows, unless
// one is running or one started within expiredCleanupInterval.
func (s *postgresIdempotencyStore) deleteExpired() {
	now := time.Now().UnixNano()
	if now-s.lastCleanup.Load() < int64(expiredCleanupInterval) || !s.cleaning.CompareAndSwap(false, true) {
		return
	}
	s.lastCleanup.Store(now)
	err := s.jobs.Start("delete expired idempotency keys", func(ctx context.Context) error {
		defer s.cleaning.Store(false)
		return s.models.DeleteExpiredIdempotencyKeys(ctx)
	})
	if err != nil {
		// The runner is shutting down; the next instance or start cleans up.
		s.cleaning.Store(false)
	}
}

func (s *postgresIdempotencyStore) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	return s.models.StoreIdempotentResponse(ctx, key, value, ttl)
}

func (s *postgresIdempotencyStore) Lock(ctx context.Context, key string) (func(context.Context), error) {
	token := uuid.NewV7().String()
	lockCtx, cancel := context.WithTimeout(ctx, model.IdempotencyStoreTimeout)
	defer cancel()
	locked, err := s.models.LockIdempotencyKey(lockCtx, key, token, model.IdempotencyLockTTL)
	if err != nil {
		return nil, err
	}
	if !locked {
		return nil, model.ErrIdempotencyLockTaken
	}
	return func(ctx context.Context) {
		unlockCtx, cancel := context.WithTimeout(ctx, model.IdempotencyStoreTimeout)
		defer cancel()
		// A lock left behind expires after model.IdempotencyLockTTL.
		_ = s.models.UnlockIdempotencyKey(unlockCtx, key, token)
	}, nil
}
