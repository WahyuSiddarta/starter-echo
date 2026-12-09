package router_test

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"starter-echo/internal/helper"
	"starter-echo/internal/model"
	"starter-echo/internal/router"
)

type memoryUsers struct {
	credentials model.UserCredentials
}

func (s *memoryUsers) CreateUser(_ context.Context, id, email string, salt, hash []byte) (model.User, error) {
	if s.credentials.User.Email == email {
		return model.User{}, model.ErrEmailTaken
	}
	user := model.User{UserID: id, Email: email}
	s.credentials = model.UserCredentials{User: user, Salt: salt, Hash: hash}
	return user, nil
}

func (s *memoryUsers) UserCredentials(_ context.Context, email string) (model.UserCredentials, error) {
	if s.credentials.User.Email != email {
		return model.UserCredentials{}, model.ErrUserNotFound
	}
	return s.credentials, nil
}

func (s *memoryUsers) UserByID(_ context.Context, id string) (model.User, error) {
	if s.credentials.User.UserID != id {
		return model.User{}, model.ErrUserNotFound
	}
	return s.credentials.User, nil
}

func TestRegisterLoginAndAuthenticatedUser(t *testing.T) {
	store := &memoryUsers{}
	tokens := helper.NewTokens(bytes.Repeat([]byte{1}, 32))
	e := router.New(slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	router.RegisterAuth(e, store, tokens)

	request := func(method, path, body, authorization string, want int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", authorization)
		result := httptest.NewRecorder()
		e.ServeHTTP(result, req)
		if result.Code != want {
			t.Fatalf("%s %s: status %d, want %d, body %s", method, path, result.Code, want, result.Body)
		}
		return result.Body.Bytes()
	}

	const credentials = `{"email":" User@Example.com ","password":"valid long passphrase"}`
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
	if len(store.credentials.Salt) != 16 || len(store.credentials.Hash) != 32 ||
		bytes.Contains(store.credentials.Hash, []byte("valid long passphrase")) {
		t.Fatal("unexpected stored password verifier")
	}
	request(http.MethodPost, "/auth/register", credentials, "", http.StatusConflict)
	wrong := request(http.MethodPost, "/auth/login", `{"email":"user@example.com","password":"wrong"}`, "", http.StatusUnauthorized)
	unknown := request(http.MethodPost, "/auth/login", `{"email":"missing@example.com","password":"wrong"}`, "", http.StatusUnauthorized)
	if !bytes.Equal(wrong, unknown) {
		t.Fatal("invalid credential responses differ")
	}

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
	me := request(http.MethodGet, "/auth/me", "", "Bearer "+login.Data.AccessToken, http.StatusOK)
	if !bytes.Equal(me, registered) {
		t.Fatal("authenticated profile differs from registered account")
	}
}
