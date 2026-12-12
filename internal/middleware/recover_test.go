package middleware_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"starter-echo/internal/controller"
	"starter-echo/internal/router"
)

func TestRecoverAlertsAndKeepsServing(t *testing.T) {
	var alerts []string
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	handler := router.New(router.Dependencies{
		Logger:   logger,
		Handlers: controller.New(controller.Dependencies{}),
		PanicAlert: func(text string) error {
			alerts = append(alerts, text)
			return nil
		},
	})
	handler.GET("/panic/:id", func(*echo.Context) error {
		panic(echo.NewHTTPError(http.StatusBadRequest, "private panic detail"))
	})
	handler.GET("/ordinary-error", func(*echo.Context) error {
		return echo.ErrBadRequest
	})

	request := httptest.NewRequest(http.MethodGet, "/panic/42?query=private-query-value", nil)
	request.Header.Set(echo.HeaderXRequestID, "test-request")
	reply := httptest.NewRecorder()
	handler.ServeHTTP(reply, request)

	const panicResponse = `{"status":"ERR","data":{"code":"PANIC_RECOVERED"},"message":"Internal Server Error"}`
	if reply.Code != http.StatusInternalServerError || strings.TrimSpace(reply.Body.String()) != panicResponse {
		t.Fatalf("panic response = %d %q", reply.Code, reply.Body.String())
	}
	if len(alerts) != 1 {
		t.Fatalf("panic alerts = %d, want 1", len(alerts))
	}
	for _, value := range []string{"GET /panic/:id", "test-request", "HTTP status: 500", "goroutine"} {
		if !strings.Contains(alerts[0], value) {
			t.Errorf("panic alert missing %q", value)
		}
	}
	if strings.Contains(alerts[0], "private panic detail") || strings.Contains(alerts[0], "private-query-value") {
		t.Error("panic alert contains private request or error details")
	}

	var logEntry struct {
		Level     string `json:"level"`
		Route     string `json:"route"`
		Path      string `json:"path"`
		Method    string `json:"method"`
		RequestID string `json:"request_id"`
		Status    int    `json:"status"`
		Error     string `json:"error"`
		Stack     string `json:"stack"`
	}
	if err := json.NewDecoder(&logs).Decode(&logEntry); err != nil {
		t.Fatalf("decode panic log: %v", err)
	}
	if logEntry.Level != "ERROR" || logEntry.Route != "/panic/:id" || logEntry.Path != "/panic/42" || logEntry.Method != http.MethodGet ||
		logEntry.RequestID != "test-request" || logEntry.Status != http.StatusInternalServerError ||
		!strings.Contains(logEntry.Error, "private panic detail") || !strings.Contains(logEntry.Stack, "goroutine") {
		t.Errorf("unexpected panic log: %+v", logEntry)
	}

	reply = httptest.NewRecorder()
	handler.ServeHTTP(reply, httptest.NewRequest(http.MethodGet, "/ordinary-error", nil))
	if reply.Code != http.StatusBadRequest || len(alerts) != 1 {
		t.Fatalf("ordinary error response = %d, alerts = %d", reply.Code, len(alerts))
	}
	if err := json.NewDecoder(&logs).Decode(&logEntry); err != nil {
		t.Fatalf("decode client error log: %v", err)
	}
	if logEntry.Level != "INFO" || logEntry.Status != http.StatusBadRequest {
		t.Errorf("client error log level = %q, status = %d", logEntry.Level, logEntry.Status)
	}

	reply = httptest.NewRecorder()
	handler.ServeHTTP(reply, httptest.NewRequest(http.MethodGet, "/health", nil))
	if reply.Code != http.StatusOK {
		t.Fatalf("health response after recovered panic = %d", reply.Code)
	}
}
