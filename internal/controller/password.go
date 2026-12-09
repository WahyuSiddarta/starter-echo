package controller

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"

	"github.com/labstack/echo/v5"
	"golang.org/x/crypto/argon2"
)

const (
	saltLength = 16
	hashLength = 32
)

// hashPassword keys the password with the server-side pepper, then stretches
// the result with Argon2id and the user's salt. Without the pepper, a copy of
// the database alone is not enough to test password guesses offline.
func (h *Controller) hashPassword(ctx context.Context, password string, salt []byte) ([]byte, error) {
	select {
	case h.hashSlots <- struct{}{}:
		defer func() { <-h.hashSlots }()
	default:
		return nil, echo.ErrServiceUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, h.pepper)
	mac.Write([]byte(password))
	return argon2.IDKey(mac.Sum(nil), salt, 2, 19*1024, 1, hashLength), nil
}
