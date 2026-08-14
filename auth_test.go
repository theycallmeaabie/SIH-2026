package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHashPassword_RoundTrips(t *testing.T) {
	hash, err := hashPassword("s3cret")
	require.NoError(t, err)
	assert.True(t, checkPassword(hash, "s3cret"))
	assert.False(t, checkPassword(hash, "wrong"))
}

func TestNewToken_ParseToken_RoundTrips(t *testing.T) {
	secret := []byte("test-secret")
	issuedAt := time.Now()

	token, err := newToken(secret, 42, "driver", issuedAt)
	require.NoError(t, err)

	claims, err := parseToken(secret, token)
	require.NoError(t, err)
	assert.Equal(t, "42", claims["sub"])
	assert.Equal(t, "driver", claims["role"])
}

func TestParseToken_RejectsWrongSecret(t *testing.T) {
	token, err := newToken([]byte("secret-a"), 1, "driver", time.Now())
	require.NoError(t, err)

	_, err = parseToken([]byte("secret-b"), token)
	assert.Error(t, err)
}

func TestParseToken_RejectsExpired(t *testing.T) {
	secret := []byte("test-secret")
	claims := jwt.MapClaims{
		"sub": "1", "role": "driver",
		"exp": time.Now().Add(-time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(secret)
	require.NoError(t, err)

	_, err = parseToken(secret, signed)
	assert.Error(t, err)
}

func TestAuthMiddleware_MissingHeader_401(t *testing.T) {
	mw := authMiddleware([]byte("secret"))
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAuthMiddleware_ValidToken_InjectsClaims(t *testing.T) {
	secret := []byte("secret")
	token, err := newToken(secret, 7, "driver", time.Now())
	require.NoError(t, err)

	var gotSub any
	mw := authMiddleware(secret)
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		claims := r.Context().Value(claimsKey).(jwt.MapClaims)
		gotSub = claims["sub"]
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "7", gotSub)
}

func TestRequireAdmin_RejectsNonAdmin(t *testing.T) {
	handler := requireAdmin(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), claimsKey, jwt.MapClaims{"sub": "1", "role": "driver"}))
	rec := httptest.NewRecorder()
	handler(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestRequireAdmin_AllowsAdmin(t *testing.T) {
	handler := requireAdmin(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), claimsKey, jwt.MapClaims{"sub": "1", "role": "admin"}))
	rec := httptest.NewRecorder()
	handler(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestUserIDFromClaims_BadSubject(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), claimsKey, jwt.MapClaims{"sub": "not-a-number"}))

	_, err, status := userIDFromClaims(req)
	assert.Error(t, err)
	assert.Equal(t, http.StatusUnauthorized, status)
}

func TestUserIDFromClaims_NoClaims(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	_, err, status := userIDFromClaims(req)
	assert.Error(t, err)
	assert.Equal(t, http.StatusUnauthorized, status)
}
