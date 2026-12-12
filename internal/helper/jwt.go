package helper

import (
	"errors"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
)

const (
	issuer          = "starter-echo"
	audience        = "starter-echo-api"
	refreshAudience = "starter-echo-refresh"
	accessTokenTTL  = 15 * time.Minute
	// RefreshTokenTTL is how long a login lasts. The refresh token never
	// changes; when it expires, the user logs in again.
	RefreshTokenTTL = 30 * 24 * time.Hour
	// clockSkew is how far instance clocks may disagree. Without it, a token
	// issued by an instance whose clock runs ahead fails the issued-at check
	// on another instance until the clocks catch up.
	clockSkew = 30 * time.Second
)

var ErrInvalidToken = errors.New("invalid access token")

type AccessToken struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
}

// RefreshClaims are the verified claims of a refresh token.
type RefreshClaims struct {
	UserID    string
	TokenID   string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

// Tokens issues and verifies access and refresh tokens. The two use separate
// audiences, so neither is accepted in place of the other.
type Tokens struct {
	key           []byte
	parser        *jwt.Parser
	refreshParser *jwt.Parser
}

func NewTokens(key []byte) *Tokens {
	parser := func(aud string) *jwt.Parser {
		return jwt.NewParser(
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
			jwt.WithIssuer(issuer),
			jwt.WithAudience(aud),
			jwt.WithExpirationRequired(),
			jwt.WithIssuedAt(),
			jwt.WithLeeway(clockSkew),
			jwt.WithStrictDecoding(),
		)
	}
	return &Tokens{
		key:           append([]byte(nil), key...),
		parser:        parser(audience),
		refreshParser: parser(refreshAudience),
	}
}

// Issue creates a signed access token for the supplied UUIDv7 user ID.
func (t *Tokens) Issue(userID string) (AccessToken, error) {
	token, err := t.sign(userID, audience, "", accessTokenTTL)
	if err != nil {
		return AccessToken{}, err
	}
	return AccessToken{AccessToken: token, TokenType: "Bearer", ExpiresIn: int64(accessTokenTTL / time.Second)}, nil
}

// IssueRefresh creates a signed refresh token for the user, with a new
// UUIDv7 token ID in its jti claim. Nothing is stored: revoking it means
// adding that ID, or the user ID, to the refresh token blacklist.
func (t *Tokens) IssueRefresh(userID string) (string, error) {
	return t.sign(userID, refreshAudience, uuid.NewV7().String(), RefreshTokenTTL)
}

func (t *Tokens) sign(userID, aud, id string, ttl time.Duration) (string, error) {
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Issuer:    issuer,
		Subject:   userID,
		Audience:  jwt.ClaimStrings{aud},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		ID:        id,
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.key)
}

// Subject verifies the access token and returns its canonical UUIDv7 subject.
func (t *Tokens) Subject(value string) (string, error) {
	claims, err := t.verify(t.parser, value)
	if err != nil {
		return "", err
	}
	return claims.Subject, nil
}

// ParseRefresh verifies a refresh token and returns its claims. It does not
// check the blacklist.
func (t *Tokens) ParseRefresh(value string) (RefreshClaims, error) {
	claims, err := t.verify(t.refreshParser, value)
	if err != nil || !isUUIDv7(claims.ID) {
		return RefreshClaims{}, ErrInvalidToken
	}
	return RefreshClaims{
		UserID:    claims.Subject,
		TokenID:   claims.ID,
		IssuedAt:  claims.IssuedAt.Time,
		ExpiresAt: claims.ExpiresAt.Time,
	}, nil
}

func (t *Tokens) verify(parser *jwt.Parser, value string) (jwt.RegisteredClaims, error) {
	var claims jwt.RegisteredClaims
	token, err := parser.ParseWithClaims(value, &claims, func(*jwt.Token) (any, error) {
		return t.key, nil
	})
	if err != nil || !token.Valid || !isUUIDv7(claims.Subject) {
		return jwt.RegisteredClaims{}, ErrInvalidToken
	}
	return claims, nil
}

// isUUIDv7 reports whether value is a canonical UUIDv7.
func isUUIDv7(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id[6]>>4 == 7 && id[8]&0xc0 == 0x80 && id.String() == value
}
