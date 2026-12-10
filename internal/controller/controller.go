package controller

import (
	"github.com/redis/go-redis/v9"

	"starter-echo/internal/helper"
	"starter-echo/internal/model"
)

// Controller holds the dependencies shared by the application's HTTP handlers.
type Controller struct {
	models *model.Models
	tokens *helper.Tokens
	pepper []byte
	// blacklistRedis is nil unless REDIS_URL is set; refresh then reads the
	// blacklist from PostgreSQL.
	blacklistRedis *redis.Client
	hashSlots      chan struct{}
}

// New creates the shared controller at startup. pepper is the secret key
// mixed into every password hash; auth routes need it. blacklistRedis is a
// client on BlacklistRedisDB when REDIS_URL is set, and nil otherwise.
func New(models *model.Models, tokens *helper.Tokens, pepper []byte, blacklistRedis *redis.Client) *Controller {
	return &Controller{
		models:         models,
		tokens:         tokens,
		pepper:         pepper,
		blacklistRedis: blacklistRedis,
		hashSlots:      make(chan struct{}, 4),
	}
}
