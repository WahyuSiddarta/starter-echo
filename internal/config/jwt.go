package config

import (
	"encoding/hex"
	"errors"
)

func loadJWTKey(env environment) ([]byte, error) {
	secret := env.orDefault("JWT_SECRET", "")
	if secret == "" {
		return nil, nil
	}
	key, err := hex.DecodeString(secret)
	if err != nil || len(key) != 32 {
		return nil, errors.New("JWT_SECRET must contain 32 random bytes encoded as 64 hexadecimal characters")
	}
	return key, nil
}
