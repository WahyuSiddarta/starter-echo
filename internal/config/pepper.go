package config

import (
	"crypto/subtle"
	"encoding/hex"
	"errors"
)

func loadPasswordPepper(env environment, jwtKey []byte) ([]byte, error) {
	secret := env.orDefault("PASSWORD_PEPPER", "")
	if secret == "" {
		if len(jwtKey) > 0 {
			return nil, errors.New("PASSWORD_PEPPER is required when JWT_SECRET is configured")
		}
		return nil, nil
	}
	pepper, err := hex.DecodeString(secret)
	if err != nil || len(pepper) != 32 {
		return nil, errors.New("PASSWORD_PEPPER must contain 32 random bytes encoded as 64 hexadecimal characters")
	}
	if len(jwtKey) == 0 {
		return nil, errors.New("JWT_SECRET is required when PASSWORD_PEPPER is configured")
	}
	if subtle.ConstantTimeCompare(pepper, jwtKey) == 1 {
		return nil, errors.New("PASSWORD_PEPPER must differ from JWT_SECRET")
	}
	return pepper, nil
}
