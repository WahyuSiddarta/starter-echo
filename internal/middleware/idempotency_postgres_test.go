package middleware_test

import (
	"context"
	"database/sql/driver"
	"encoding/json/v2"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/labstack/echo/v5"
	"go.uber.org/zap"

	"starter-echo/internal/background"
	"starter-echo/internal/controller"
	"starter-echo/internal/middleware"
	"starter-echo/internal/model"
)

// storedArg captures the response the middleware stores.
type storedArg struct{ value *[]byte }

func (a storedArg) Match(v driver.Value) bool {
	b, ok := v.([]byte)
	*a.value = b
	return ok
}

func TestIdempotencyPostgres(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	models, err := model.New(db, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	e := echo.NewWithConfig(echo.Config{
		Logger:           slog.New(slog.NewTextHandler(io.Discard, nil)),
		HTTPErrorHandler: controller.HandleHTTPError,
	})
	jobs := background.New(zap.NewNop())
	runs := 0
	e.POST("/orders", func(c *echo.Context) error {
		runs++
		return c.String(http.StatusCreated, "created")
	}, middleware.NewIdempotencyPostgres(models, jobs).Require())
	send := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader("{}"))
		req.Header.Set(middleware.IdempotencyHeader, "key-1")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}
	const (
		selectResponse = `SELECT key, response FROM idempotency_keys`
		cleanup        = `DELETE FROM idempotency_keys`
		lock           = `INSERT INTO idempotency_keys`
		store          = `UPDATE idempotency_keys\s+SET response`
		unlock         = `UPDATE idempotency_keys SET locked_until`
	)
	empty := func() *sqlmock.Rows { return sqlmock.NewRows([]string{"key", "response"}) }

	// The cleanup job runs in the background, at most once a minute, so its
	// single DELETE may come at any point.
	mock.MatchExpectationsInOrder(false)
	mock.ExpectExec(cleanup).WillReturnResult(sqlmock.NewResult(0, 0))

	// The first request locks the key, runs, stores its response, and unlocks.
	var stored []byte
	mock.ExpectQuery(selectResponse).WillReturnRows(empty())
	mock.ExpectExec(lock).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(selectResponse).WillReturnRows(empty())
	mock.ExpectExec(store).WithArgs(sqlmock.AnyArg(), storedArg{&stored}, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(unlock).WillReturnResult(sqlmock.NewResult(0, 1))
	if rec := send(); rec.Code != http.StatusCreated || runs != 1 {
		t.Fatalf("first = %d, runs %d", rec.Code, runs)
	}
	var record struct {
		Status int    `json:"status"`
		Body   []byte `json:"body"`
	}
	if err := json.Unmarshal(stored, &record); err != nil || record.Status != http.StatusCreated || string(record.Body) != "created" {
		t.Fatalf("stored %s, %v", stored, err)
	}

	// A repeat replays the stored response.
	mock.ExpectQuery(selectResponse).WillReturnRows(empty().AddRow("key", stored))
	if rec := send(); rec.Code != http.StatusCreated || rec.Body.String() != "created" ||
		rec.Header().Get(middleware.IdempotentReplayedHeader) != "true" || runs != 1 {
		t.Fatalf("repeat = %d %q, runs %d", rec.Code, rec.Body, runs)
	}

	// While another request holds the lock, a repeat gets PENDING.
	mock.ExpectQuery(selectResponse).WillReturnRows(empty())
	mock.ExpectExec(lock).WillReturnResult(sqlmock.NewResult(0, 0))
	if rec := send(); rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"status":"PENDING"`) || runs != 1 {
		t.Fatalf("pending = %d %s", rec.Code, rec.Body)
	}
	if err := jobs.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
