package controller

import (
	"context"

	"github.com/labstack/echo/v5"
	"golang.org/x/crypto/argon2"
)

const (
	saltLength = 16
	hashLength = 32
)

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
	return argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, hashLength), nil
}
