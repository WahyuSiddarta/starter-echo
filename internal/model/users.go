package model

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/skudra-go/ant"
)

var (
	ErrUserNotFound = errors.New("user not found")
	ErrEmailTaken   = errors.New("email is already registered")
)

// User is an account row. The password verifier never leaves the server: it is
// omitted from JSON and from ant's logs.
type User struct {
	UserID       string `json:"user_id"`
	Email        string `json:"email"`
	PasswordSalt []byte `json:"-"`
	PasswordHash []byte `json:"-"`
	// PasswordVersion says which hashing scheme made PasswordHash.
	PasswordVersion int16     `json:"-"`
	CreatedAt       time.Time `json:"created_at"`
}

// Users names the User columns for ant queries.
var Users = ant.Fields[User]()

// Configure maps User to the users table.
func (User) Configure(b *ant.ModelBuilder[User]) {
	b.Key(&Users.UserID).NotGenerated()
	b.Column(&Users.PasswordSalt).Sensitive()
	b.Column(&Users.PasswordHash).Sensitive()
}

// CreateUser inserts a new account. ant sets CreatedAt.
func (m *Models) CreateUser(ctx context.Context, id, email string, salt, hash []byte, version int16) (User, error) {
	user := User{UserID: id, Email: email, PasswordSalt: salt, PasswordHash: hash, PasswordVersion: version}
	err := m.db.Users.Insert(ctx, &user)
	// user_id is a fresh UUIDv7, so the only unique key that can collide is email.
	if ant.IsUniqueViolation(err) {
		return User{}, ErrEmailTaken
	}
	if err != nil {
		return User{}, fmt.Errorf("create user: %w", err)
	}
	return user, nil
}

// UserCredentials loads an account with its password verifier, by email.
func (m *Models) UserCredentials(ctx context.Context, email string) (User, error) {
	user, err := m.db.Users.Where(ant.Eq(&Users.Email, email)).First(ctx)
	if errors.Is(err, ant.ErrNotFound) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("load user credentials: %w", err)
	}
	return *user, nil
}

// UserByID loads an account without its password verifier.
func (m *Models) UserByID(ctx context.Context, id string) (User, error) {
	user, err := m.db.Users.
		Omit(&Users.PasswordSalt).
		Omit(&Users.PasswordHash).
		Omit(&Users.PasswordVersion).
		Find(ctx, id)
	if errors.Is(err, ant.ErrNotFound) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("load user: %w", err)
	}
	return *user, nil
}

// UpdatePassword replaces a user's password verifier, if it still uses
// oldVersion, so two concurrent upgrades cannot overwrite each other.
func (m *Models) UpdatePassword(ctx context.Context, id string, oldVersion int16, salt, hash []byte, version int16) error {
	_, err := m.db.Users.
		Where(ant.Eq(&Users.UserID, id), ant.Eq(&Users.PasswordVersion, oldVersion)).
		Update(ctx,
			ant.Set(&Users.PasswordSalt, salt),
			ant.Set(&Users.PasswordHash, hash),
			ant.Set(&Users.PasswordVersion, version),
		)
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	return nil
}
