package helper

import (
	"bytes"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

func TestSubjectRejectsInvalidClaimsAndSignature(t *testing.T) {
	key := bytes.Repeat([]byte{1}, 32)
	tokens := NewTokens(key)
	now := time.Now()
	valid := jwt.RegisteredClaims{
		Issuer: issuer, Audience: jwt.ClaimStrings{audience},
		Subject: uuid.NewV7().String(), ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
	}
	for _, test := range []struct {
		name   string
		key    []byte
		change func(*jwt.RegisteredClaims)
	}{
		{"expired", key, func(c *jwt.RegisteredClaims) { c.ExpiresAt = jwt.NewNumericDate(now.Add(-time.Minute)) }},
		{"no expiration", key, func(c *jwt.RegisteredClaims) { c.ExpiresAt = nil }},
		{"wrong issuer", key, func(c *jwt.RegisteredClaims) { c.Issuer = "different-issuer" }},
		{"wrong audience", key, func(c *jwt.RegisteredClaims) { c.Audience = jwt.ClaimStrings{"different-api"} }},
		{"non-v7 subject", key, func(c *jwt.RegisteredClaims) { c.Subject = uuid.NewV4().String() }},
		{"wrong signing key", bytes.Repeat([]byte{2}, 32), func(*jwt.RegisteredClaims) {}},
	} {
		t.Run(test.name, func(t *testing.T) {
			claims := valid
			test.change(&claims)
			value, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(test.key)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tokens.Subject(value); !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("Subject error = %v, want invalid token", err)
			}
		})
	}
}
