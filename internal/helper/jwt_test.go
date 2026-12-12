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
		{"issued beyond the clock skew", key, func(c *jwt.RegisteredClaims) { c.IssuedAt = jwt.NewNumericDate(now.Add(time.Minute)) }},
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

func TestSubjectToleratesClockSkew(t *testing.T) {
	key := bytes.Repeat([]byte{1}, 32)
	tokens := NewTokens(key)
	now := time.Now()
	subject := uuid.NewV7().String()
	// Another instance's clock runs 5 seconds ahead of this one.
	value, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Issuer: issuer, Audience: jwt.ClaimStrings{audience}, Subject: subject,
		IssuedAt: jwt.NewNumericDate(now.Add(5 * time.Second)), ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
	}).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := tokens.Subject(value); err != nil || got != subject {
		t.Fatalf("Subject = %q, %v; want the token accepted", got, err)
	}
}

func TestRefreshTokens(t *testing.T) {
	tokens := NewTokens(bytes.Repeat([]byte{1}, 32))
	userID := uuid.NewV7().String()

	refresh, err := tokens.IssueRefresh(userID)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := tokens.ParseRefresh(refresh)
	if err != nil || claims.UserID != userID || !isUUIDv7(claims.TokenID) || claims.IssuedAt.IsZero() {
		t.Fatalf("ParseRefresh = %+v, %v", claims, err)
	}

	// Neither token type is accepted as the other.
	if _, err := tokens.Subject(refresh); !errors.Is(err, ErrInvalidToken) {
		t.Fatal("a refresh token was accepted as an access token")
	}
	access, err := tokens.Issue(userID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tokens.ParseRefresh(access.AccessToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatal("an access token was accepted as a refresh token")
	}
}
