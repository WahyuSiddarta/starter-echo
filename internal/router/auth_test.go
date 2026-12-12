package router_test

import (
	"bytes"
	"database/sql/driver"
	json "encoding/json/v2"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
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
	models, err := model.New(db, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	tokens := helper.NewTokens(bytes.Repeat([]byte{1}, 32))
	handlers := controller.New(controller.Dependencies{Models: models, Tokens: tokens, Pepper: bytes.Repeat([]byte{2}, 32)})
	e := router.New(router.Dependencies{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Handlers: handlers, Tokens: tokens})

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
	sql := regexp.QuoteMeta
	insertUser := sql(`INSERT INTO "users" ("user_id", "email", "password_salt", "password_hash", "password_version", "created_at") VALUES`)
	selectCredentials := sql(`SELECT "users"."user_id", "users"."email", "users"."password_salt", "users"."password_hash", "users"."password_version", "users"."created_at" FROM "users" WHERE "users"."email" = $1 LIMIT $2`)
	selectUser := sql(`SELECT "users"."user_id", "users"."email", "users"."created_at" FROM "users" WHERE "users"."user_id" = $1`)
	selectBlacklist := sql(`SELECT "refresh_token_blacklist"."id", "refresh_token_blacklist"."revoked_before" FROM "refresh_token_blacklist" WHERE "refresh_token_blacklist"."id" IN ($1, $2)`)
	blacklistColumns := []string{"id", "revoked_before"}
	userColumns := []string{"user_id", "email", "created_at"}
	credentialColumns := []string{"user_id", "email", "password_salt", "password_hash", "password_version", "created_at"}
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
		}), int64(1), argumentMatcher(func(value driver.Value) bool {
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
		WithArgs(matchUUIDv7, email, sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnError(&pgconn.PgError{Code: "23505", ConstraintName: "users_email_key"})
	request(http.MethodPost, "/auth/register", credentials, "", http.StatusConflict)

	mock.ExpectQuery(selectCredentials).WithArgs(email, 1).
		WillReturnRows(sqlmock.NewRows(credentialColumns).AddRow(userID, email, salt, hash, int64(1), createdAt))
	wrong := request(http.MethodPost, "/auth/login", `{"email":"user@example.com","password":"wrong"}`, "", http.StatusUnauthorized)
	mock.ExpectQuery(selectCredentials).WithArgs("missing@example.com", 1).
		WillReturnRows(sqlmock.NewRows(credentialColumns))
	unknown := request(http.MethodPost, "/auth/login", `{"email":"missing@example.com","password":"wrong"}`, "", http.StatusUnauthorized)
	if !bytes.Equal(wrong, unknown) {
		t.Fatal("invalid credential responses differ")
	}

	mock.ExpectQuery(selectCredentials).WithArgs(email, 1).
		WillReturnRows(sqlmock.NewRows(credentialColumns).AddRow(userID, email, salt, hash, int64(1), createdAt))
	signedIn := request(http.MethodPost, "/auth/login", credentials, "", http.StatusOK)
	var login struct {
		Data struct {
			AccessToken      string `json:"access_token"`
			TokenType        string `json:"token_type"`
			RefreshToken     string `json:"refresh_token"`
			RefreshExpiresIn int64  `json:"refresh_expires_in"`
		} `json:"data"`
	}
	if err := json.Unmarshal(signedIn, &login); err != nil {
		t.Fatal(err)
	}
	subject, err := tokens.Subject(login.Data.AccessToken)
	if err != nil || subject != account.Data.UserID || login.Data.TokenType != "Bearer" {
		t.Fatal("login did not issue a JWT for the registered UUIDv7")
	}
	refreshClaims, err := tokens.ParseRefresh(login.Data.RefreshToken)
	if err != nil || refreshClaims.UserID != userID || login.Data.RefreshExpiresIn <= 0 {
		t.Fatal("login did not issue a refresh token for the user")
	}

	// Refresh checks the blacklist and returns a new access token only.
	refreshBody := func(token string) string { return `{"refresh_token":"` + token + `"}` }
	mock.ExpectQuery(selectBlacklist).WithArgs(refreshClaims.TokenID, userID).
		WillReturnRows(sqlmock.NewRows(blacklistColumns))
	refreshed := request(http.MethodPost, "/auth/refresh", refreshBody(login.Data.RefreshToken), "", http.StatusOK)
	var renewed struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(refreshed, &renewed); err != nil {
		t.Fatal(err)
	}
	access, _ := renewed.Data["access_token"].(string)
	if subject, err := tokens.Subject(access); err != nil || subject != userID {
		t.Fatalf("refresh did not issue an access token: %s", refreshed)
	}
	if _, ok := renewed.Data["refresh_token"]; ok {
		t.Fatalf("refresh returned a new refresh token: %s", refreshed)
	}

	// A forged token, or an access token, is rejected without reading the blacklist.
	request(http.MethodPost, "/auth/refresh", refreshBody("forged"), "", http.StatusUnauthorized)
	request(http.MethodPost, "/auth/refresh", refreshBody(login.Data.AccessToken), "", http.StatusUnauthorized)

	// A blacklisted token ID is rejected.
	mock.ExpectQuery(selectBlacklist).WithArgs(refreshClaims.TokenID, userID).
		WillReturnRows(sqlmock.NewRows(blacklistColumns).AddRow(refreshClaims.TokenID, time.Now().UTC()))
	request(http.MethodPost, "/auth/refresh", refreshBody(login.Data.RefreshToken), "", http.StatusUnauthorized)

	// A user cutoff after the login rejects it; a cutoff before the login does not.
	mock.ExpectQuery(selectBlacklist).WithArgs(refreshClaims.TokenID, userID).
		WillReturnRows(sqlmock.NewRows(blacklistColumns).AddRow(userID, time.Now().Add(time.Minute).UTC()))
	request(http.MethodPost, "/auth/refresh", refreshBody(login.Data.RefreshToken), "", http.StatusUnauthorized)
	mock.ExpectQuery(selectBlacklist).WithArgs(refreshClaims.TokenID, userID).
		WillReturnRows(sqlmock.NewRows(blacklistColumns).AddRow(userID, time.Now().Add(-time.Hour).UTC()))
	request(http.MethodPost, "/auth/refresh", refreshBody(login.Data.RefreshToken), "", http.StatusOK)

	// Logout blacklists the refresh token's ID; a forged token is rejected.
	insertBlacklist := sql(`INSERT INTO refresh_token_blacklist (id, note) VALUES ($1, 'logout')`)
	mock.ExpectExec(insertBlacklist).WithArgs(refreshClaims.TokenID).WillReturnResult(sqlmock.NewResult(0, 1))
	if body := request(http.MethodPost, "/auth/logout", refreshBody(login.Data.RefreshToken), "", http.StatusOK); !bytes.Contains(body, []byte(`"data":null`)) {
		t.Fatalf("logout body = %s", body)
	}
	request(http.MethodPost, "/auth/logout", refreshBody("forged"), "", http.StatusUnauthorized)

	// Fields a request does not define are ignored; a missing required
	// field fails validation.
	request(http.MethodPost, "/auth/refresh", `{"refresh_token":"forged","extra":{"nested":[1]}}`, "", http.StatusUnauthorized)
	missing := request(http.MethodPost, "/auth/login", `{"email":"user@example.com","extra":true}`, "", http.StatusUnprocessableEntity)
	if !bytes.Contains(missing, []byte(`{"field":"password","code":"REQUIRED"}`)) {
		t.Fatalf("missing password body = %s", missing)
	}

	request(http.MethodGet, "/auth/me", "", "", http.StatusUnauthorized)
	request(http.MethodGet, "/auth/me", "", "Bearer invalid", http.StatusUnauthorized)
	mock.ExpectQuery(selectUser).WithArgs(userID, 1).
		WillReturnRows(sqlmock.NewRows(userColumns).AddRow(userID, email, createdAt))
	me := request(http.MethodGet, "/auth/me", "", "Bearer "+login.Data.AccessToken, http.StatusOK)
	if !bytes.Equal(me, registered) {
		t.Fatal("authenticated profile differs from registered account")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
