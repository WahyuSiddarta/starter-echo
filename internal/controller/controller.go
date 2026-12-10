package controller

import (
	"starter-echo/internal/blacklist"
	"starter-echo/internal/helper"
	"starter-echo/internal/model"
)

// Controller holds the dependencies shared by the application's HTTP handlers.
type Controller struct {
	models    *model.Models
	tokens    *helper.Tokens
	pepper    []byte
	blacklist blacklist.Checker
	hashSlots chan struct{}
}

// New creates the shared controller at startup. pepper is the secret key
// mixed into every password hash, and revoked is the refresh token blacklist;
// auth routes need both.
func New(models *model.Models, tokens *helper.Tokens, pepper []byte, revoked blacklist.Checker) *Controller {
	return &Controller{
		models:    models,
		tokens:    tokens,
		pepper:    pepper,
		blacklist: revoked,
		hashSlots: make(chan struct{}, 4),
	}
}
