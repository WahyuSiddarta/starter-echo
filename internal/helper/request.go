package helper

import (
	"context"
	"errors"
)

// StatusClientClosedRequest is the status for a request the client abandoned
// before the response, after nginx's 499. The client never receives it; it
// keeps logs and metrics apart from server failures.
const StatusClientClosedRequest = 499

// ClientClosed reports whether err came from the client disconnecting: the
// request's context was canceled and err says so.
func ClientClosed(ctx context.Context, err error) bool {
	return errors.Is(ctx.Err(), context.Canceled) && errors.Is(err, context.Canceled)
}
