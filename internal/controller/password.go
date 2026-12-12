package controller

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net/http"
	"runtime"
	"time"

	"github.com/labstack/echo/v5"
	"golang.org/x/crypto/argon2"
)

const (
	saltLength = 16
	hashLength = 32
)

// passwordScheme is one way of hashing passwords, stored with each user as
// password_version.
type passwordScheme struct {
	time      uint32 // Argon2id passes
	memoryKiB uint32
	threads   uint8
}

// passwordSchemes lists every scheme a stored hash may use. To strengthen
// hashing, add a version and point currentPasswordVersion at it: users move to
// it as they log in. Never change or remove a version that stored hashes still
// use. To rotate the pepper, give the scheme a pepper of its own and add a
// version that uses the new one.
var passwordSchemes = map[int16]passwordScheme{
	1: {time: 2, memoryKiB: 19 * 1024, threads: 1},
}

// currentPasswordVersion is the scheme for new and upgraded passwords.
const currentPasswordVersion int16 = 1

// hashWait is how long a login or registration waits for a hashing slot
// before it gets HTTP 503. A variable so tests can shorten it.
var hashWait = 10 * time.Second

// hashSlotCount bounds concurrent Argon2id hashes to one per usable CPU, which
// respects container CPU limits. Each hash takes the scheme's memory (19 MiB
// for version 1), so the slots also bound hashing memory.
func hashSlotCount() int {
	return runtime.GOMAXPROCS(0)
}

// hashPassword keys the password with the server-side pepper, then stretches
// the result with Argon2id, the user's salt, and the settings of version.
// Without the pepper, a copy of the database alone is not enough to test
// password guesses offline.
func (h *Controller) hashPassword(ctx context.Context, password string, salt []byte, version int16) ([]byte, error) {
	scheme, ok := passwordSchemes[version]
	if !ok {
		return nil, fmt.Errorf("unknown password version %d", version)
	}
	if err := h.acquireHashSlot(ctx); err != nil {
		return nil, err
	}
	defer func() { <-h.hashSlots }()
	mac := hmac.New(sha256.New, h.pepper)
	mac.Write([]byte(password))
	return argon2.IDKey(mac.Sum(nil), salt, scheme.time, scheme.memoryKiB, scheme.threads, hashLength), nil
}

// acquireHashSlot waits up to hashWait for a free hashing slot. A short burst
// of logins queues briefly instead of failing; sustained overload gets 503.
func (h *Controller) acquireHashSlot(ctx context.Context) error {
	select {
	case h.hashSlots <- struct{}{}:
		return nil
	default:
	}
	timer := time.NewTimer(hashWait)
	defer timer.Stop()
	select {
	case h.hashSlots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return echo.NewHTTPError(http.StatusServiceUnavailable, "Server is busy, retry shortly")
	}
}

// newPasswordHash hashes a password with a fresh salt and the current scheme.
func (h *Controller) newPasswordHash(ctx context.Context, password string) (salt, hash []byte, version int16, err error) {
	salt = make([]byte, saltLength)
	rand.Read(salt)
	hash, err = h.hashPassword(ctx, password, salt, currentPasswordVersion)
	return salt, hash, currentPasswordVersion, err
}
