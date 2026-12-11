package controller

import (
	"starter-echo/internal/helper"
	"starter-echo/internal/model"
)

// Controller holds the dependencies shared by the application's HTTP handlers.
type Controller struct {
	models    *model.Models
	tokens    *helper.Tokens
	pepper    []byte
	hashSlots chan struct{}
}

// New creates the shared controller at startup. pepper is the secret key
// mixed into every password hash; auth routes need it.
func New(models *model.Models, tokens *helper.Tokens, pepper []byte) *Controller {
	return &Controller{
		models:    models,
		tokens:    tokens,
		pepper:    pepper,
		hashSlots: make(chan struct{}, 4),
	}
}
