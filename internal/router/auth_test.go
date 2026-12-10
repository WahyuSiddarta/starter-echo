package router_test

import (
	"bytes"
	"database/sql/driver"
	json "encoding/json/v2"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgconn"

	"starter-echo/internal/controller"
	"starter-echo/internal/helper"
	"starter-echo/internal/model"
	"starter-echo/internal/router"
)

type argumentMatcher func(driver.Value) bool

func (match argumentMatcher) Match(value driver.Value) bool {
	return match(value)
}

func TestRegisterLoginAndAuthenticatedUser(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	models, err := model.New(db, nil)
	if err != nil {
		t.Fatal(err)
	}
	tokens := helper.NewTokens(bytes.Repeat([]byte{1}, 32))
	handlers := controller.New(models, tokens, bytes.Repeat([]byte{2}, 32))
	e := router.New(slog.New(slog.NewTextHandler(io.Discard, nil)), nil, handlers, tokens)

	request := func(method, path, body, authorization string, want int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", authorization)
		req.Header.Set("X-User-ID", uuid.NewV7().String())
		result := httptest.NewRecorder()
		e.ServeHTTP(result, req)
		if result.Code != want {
			t.Fatalf("%s %s: status %d, want %d, body %s", method, path, result.Code, want, result.Body)
		}
		return result.Body.Bytes()
	}

	const credentials = `{"email":" User@Example.com ","password":"valid long passphrase"}`
	const email = "user@example.com"
	const insertUser = `INSERT INTO users \(user_id, email, password_salt, password_hash, created_at\)`
	const selectCredentials = `SELECT user_id, email, password_salt, password_hash, created_at FROM users WHERE email = \$1`
	const selectUser = `SELECT user_id, email, created_at FROM users WHERE user_id = \$1`
	userColumns := []string{"user_id", "email", "created_at"}
	credentialColumns := []string{"user_id", "email", "password_salt", "password_hash", "created_at"}
	var userID string
	var salt, hash []byte
	var createdAt time.Time
	matchUUIDv7 := argumentMatcher(func(value driver.Value) bool {
		text, ok := value.(string)
		id, err := uuid.Parse(text)
		return ok && err == nil && id[6]>>4 == 7
	})
	mock.ExpectExec(insertUser).
		WithArgs(argumentMatcher(func(value driver.Value) bool {
			userID, _ = value.(string)
			return matchUUIDv7(value)
		}), email, argumentMatcher(func(value driver.Value) bool {
			salt, _ = value.([]byte)
			return len(salt) == 16
		}), argumentMatcher(func(value driver.Value) bool {
			hash, _ = value.([]byte)
			return len(hash) == 32 && !bytes.Contains(hash, []byte("valid long passphrase"))
		}), argumentMatcher(func(value driver.Value) bool {
			createdAt, _ = value.(time.Time)
			return !createdAt.IsZero()
		})).
		WillReturnResult(sqlmock.NewResult(0, 1))
	registered := request(http.MethodPost, "/auth/register", credentials, "", http.StatusCreated)
	var account struct {
		Status string     `json:"status"`
		Data   model.User `json:"data"`
	}
	if err := json.Unmarshal(registered, &account); err != nil {
		t.Fatal(err)
	}
	id, err := uuid.Parse(account.Data.UserID)
	if err != nil || id[6]>>4 != 7 || account.Status != "OK" || account.Data.Email != "user@example.com" {
		t.Fatalf("unexpected account: %s", registered)
	}
	mock.ExpectExec(insertUser).
		WithArgs(matchUUIDv7, email, sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnError(&pgconn.PgError{Code: "23505", ConstraintName: "users_email_key"})
	request(http.MethodPost, "/auth/register", credentials, "", http.StatusConflict)

	mock.ExpectQuery(selectCredentials).WithArgs(email).
		WillReturnRows(sqlmock.NewRows(credentialColumns).AddRow(userID, email, salt, hash, createdAt))
	wrong := request(http.MethodPost, "/auth/login", `{"email":"user@example.com","password":"wrong"}`, "", http.StatusUnauthorized)
	mock.ExpectQuery(selectCredentials).WithArgs("missing@example.com").
		WillReturnRows(sqlmock.NewRows(credentialColumns))
	unknown := request(http.MethodPost, "/auth/login", `{"email":"missing@example.com","password":"wrong"}`, "", http.StatusUnauthorized)
	if !bytes.Equal(wrong, unknown) {
		t.Fatal("invalid credential responses differ")
	}

	mock.ExpectQuery(selectCredentials).WithArgs(email).
		WillReturnRows(sqlmock.NewRows(credentialColumns).AddRow(userID, email, salt, hash, createdAt))
	signedIn := request(http.MethodPost, "/auth/login", credentials, "", http.StatusOK)
	var login struct {
		Data helper.AccessToken `json:"data"`
	}
	if err := json.Unmarshal(signedIn, &login); err != nil {
		t.Fatal(err)
	}
	subject, err := tokens.Subject(login.Data.AccessToken)
	if err != nil || subject != account.Data.UserID || login.Data.TokenType != "Bearer" {
		t.Fatal("login did not issue a JWT for the registered UUIDv7")
	}
	request(http.MethodGet, "/auth/me", "", "", http.StatusUnauthorized)
	request(http.MethodGet, "/auth/me", "", "Bearer invalid", http.StatusUnauthorized)
	mock.ExpectQuery(selectUser).WithArgs(userID).
		WillReturnRows(sqlmock.NewRows(userColumns).AddRow(userID, email, createdAt))
	me := request(http.MethodGet, "/auth/me", "", "Bearer "+login.Data.AccessToken, http.StatusOK)
	if !bytes.Equal(me, registered) {
		t.Fatal("authenticated profile differs from registered account")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
