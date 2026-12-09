package middleware

import (
	"fmt"
	"log/slog"

	"github.com/labstack/echo/v5"
	echomiddleware "github.com/labstack/echo/v5/middleware"
)

// Recover logs request panics and optionally queues an alert. Echo's error
// handler writes the response after recovery.
func Recover(enqueueAlert func(string) error) echo.MiddlewareFunc {
	recoverPanic := echomiddleware.RecoverWithConfig(echomiddleware.RecoverConfig{
		StackSize:       4 << 10,
		DisableStackAll: true,
	})

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		handler := recoverPanic(next)
		return func(c *echo.Context) error {
			err := handler(c)
			panicErr, recovered := err.(*echomiddleware.PanicStackError)
			if !recovered {
				return err
			}

			request := c.Request()
			ctx := request.Context()
			response, status := echo.ResolveResponseStatus(c.Response(), echo.ErrInternalServerError)
			c.Logger().LogAttrs(ctx, slog.LevelError, "HTTP request panic recovered",
				slog.String("method", request.Method),
				slog.String("path", request.URL.EscapedPath()),
				slog.Int("status", status),
				slog.Bool("response_committed", response != nil && response.Committed),
				slog.String("error", fmt.Sprint(panicErr.Err)),
				slog.String("stack", string(panicErr.Stack)),
			)

			if enqueueAlert != nil {
				if alertErr := enqueueAlert(panicAlert(c, status, panicErr.Stack)); alertErr != nil {
					c.Logger().ErrorContext(ctx, "failed to queue Telegram panic alert", "error", alertErr)
				}
			}
			return err
		}
	}
}

func panicAlert(c *echo.Context, status int, stack []byte) string {
	requestID := c.Response().Header().Get(echo.HeaderXRequestID)
	message := []rune(fmt.Sprintf(
		"HTTP request panic recovered\nRoute: %.16s %.300s\nRequest ID: %.200s\nHTTP status: %d\n\n%s",
		c.Request().Method, c.Path(), requestID, status, stack,
	))

	// Leave room below Telegram's text limit even for non-BMP characters.
	const maxRunes = 2000
	if len(message) > maxRunes {
		return string(message[:maxRunes]) + "\n[truncated]"
	}
	return string(message)
}
