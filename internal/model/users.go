package model

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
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

func (m *Models) CreateUser(ctx context.Context, id, email string, salt, hash []byte) (User, error) {
	const query = `
		INSERT INTO users (user_id, email, password_salt, password_hash)
		VALUES ($1, $2, $3, $4)
		RETURNING user_id, email, created_at`

	var user User
	err := m.db.GetContext(ctx, &user, query, id, email, salt, hash)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
		return User{}, ErrEmailTaken
	}
	if err != nil {
		return User{}, fmt.Errorf("create user: %w", err)
	}
	return user, nil
}

func (m *Models) UserCredentials(ctx context.Context, email string) (UserCredentials, error) {
	const query = `
		SELECT user_id, email, created_at, password_salt, password_hash
		FROM users
		WHERE email = $1`

	var result UserCredentials
	err := m.db.GetContext(ctx, &result, query, email)
	if errors.Is(err, sql.ErrNoRows) {
		return UserCredentials{}, ErrUserNotFound
	}
	if err != nil {
		return UserCredentials{}, fmt.Errorf("load user credentials: %w", err)
	}
	return result, nil
}

func (m *Models) UserByID(ctx context.Context, id string) (User, error) {
	const query = `
		SELECT user_id, email, created_at
		FROM users
		WHERE user_id = $1`

	var user User
	err := m.db.GetContext(ctx, &user, query, id)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("load user: %w", err)
	}
	return user, nil
}
