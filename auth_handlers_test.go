package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/transitpulse/backend/db"
)

type stubUserByEmailGetter struct {
	user db.User
	err  error
}

func (s *stubUserByEmailGetter) GetUserByEmail(_ context.Context, _ string) (db.User, error) {
	return s.user, s.err
}

func TestHandleLogin_Success(t *testing.T) {
	hash, err := hashPassword("s3cret")
	require.NoError(t, err)
	stub := &stubUserByEmailGetter{user: db.User{ID: 7, Role: "driver", PasswordHash: hash}}

	body, _ := json.Marshal(LoginRequest{Email: "d@example.com", Password: "s3cret"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	handleLogin(stub, []byte("secret"), func() time.Time { return time.Now() })(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var resp LoginResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.NotEmpty(t, resp.Token)
}

func TestHandleLogin_WrongPassword_401(t *testing.T) {
	hash, err := hashPassword("s3cret")
	require.NoError(t, err)
	stub := &stubUserByEmailGetter{user: db.User{ID: 7, Role: "driver", PasswordHash: hash}}

	body, _ := json.Marshal(LoginRequest{Email: "d@example.com", Password: "wrong"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	handleLogin(stub, []byte("secret"), time.Now)(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestHandleLogin_UnknownEmail_401(t *testing.T) {
	stub := &stubUserByEmailGetter{err: ErrNotFound}

	body, _ := json.Marshal(LoginRequest{Email: "nobody@example.com", Password: "x"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	handleLogin(stub, []byte("secret"), time.Now)(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestHandleLogin_StoreError_500(t *testing.T) {
	stub := &stubUserByEmailGetter{err: errors.New("boom")}

	body, _ := json.Marshal(LoginRequest{Email: "d@example.com", Password: "x"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	handleLogin(stub, []byte("secret"), time.Now)(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestHandleLogin_MissingFields_400(t *testing.T) {
	body, _ := json.Marshal(LoginRequest{Email: "", Password: ""})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	handleLogin(&stubUserByEmailGetter{}, []byte("secret"), time.Now)(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandleLogin_UnknownField_400(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(
		[]byte(`{"email":"d@example.com","password":"x","extra":"nope"}`)))
	rec := httptest.NewRecorder()

	handleLogin(&stubUserByEmailGetter{}, []byte("secret"), time.Now)(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}
