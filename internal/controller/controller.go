package controller

import (
	"starter-echo/internal/helper"
	"starter-echo/internal/model"
)

// Controller holds the dependencies shared by the application's HTTP handlers.
type Controller struct {
	models    *model.Models
	tokens    *helper.Tokens
	hashSlots chan struct{}
}

// New creates the shared controller at startup.
func New(models *model.Models, tokens *helper.Tokens) *Controller {
	return &Controller{
		models:    models,
		tokens:    tokens,
		hashSlots: make(chan struct{}, 4),
	}
}
