package model

import (
	"errors"
	"time"
)

var (
	ErrUserNotFound = errors.New("user not found")
	ErrEmailTaken   = errors.New("email is already registered")
)

// User is the public account representation.
type User struct {
	UserID    string    `json:"user_id" db:"user_id"`
	Email     string    `json:"email" db:"email"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

// UserCredentials contains the account and its stored password verifier.
type UserCredentials struct {
	User
	Salt []byte `json:"-" db:"password_salt"`
	Hash []byte `json:"-" db:"password_hash"`
}
