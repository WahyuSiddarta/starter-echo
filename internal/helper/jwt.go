package helper

import (
	"errors"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

const (
	issuer         = "starter-echo"
	audience       = "starter-echo-api"
	accessTokenTTL = 15 * time.Minute
)

var ErrInvalidToken = errors.New("invalid access token")

type AccessToken struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
}

// Tokens issues and verifies access tokens.
type Tokens struct {
	key    []byte
	parser *jwt.Parser
}

func NewTokens(key []byte) *Tokens {
	return &Tokens{
		key: append([]byte(nil), key...),
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
			jwt.WithIssuer(issuer),
			jwt.WithAudience(audience),
			jwt.WithExpirationRequired(),
			jwt.WithIssuedAt(),
			jwt.WithStrictDecoding(),
		),
	}
}

// Issue creates a signed access token for the supplied UUIDv7 user ID.
func (t *Tokens) Issue(userID string) (AccessToken, error) {
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Issuer:    issuer,
		Subject:   userID,
		Audience:  jwt.ClaimStrings{audience},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(accessTokenTTL)),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.key)
	if err != nil {
		return AccessToken{}, err
	}
	return AccessToken{AccessToken: token, TokenType: "Bearer", ExpiresIn: int64(accessTokenTTL / time.Second)}, nil
}

// Subject verifies the token and returns its canonical UUIDv7 subject.
func (t *Tokens) Subject(value string) (string, error) {
	var claims jwt.RegisteredClaims
	token, err := t.parser.ParseWithClaims(value, &claims, func(*jwt.Token) (any, error) {
		return t.key, nil
	})
	if err != nil || !token.Valid {
		return "", ErrInvalidToken
	}

	id, err := uuid.Parse(claims.Subject)
	if err != nil || id[6]>>4 != 7 || id[8]&0xc0 != 0x80 || id.String() != claims.Subject {
		return "", ErrInvalidToken
	}
	return claims.Subject, nil
}
