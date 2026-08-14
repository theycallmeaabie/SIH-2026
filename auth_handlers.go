package main

import (
	"errors"
	"log/slog"
	"net/http"
	"time"
)

// LoginRequest is the exact JSON body the client must send to authenticate.
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// LoginResponse carries the bearer token issued on successful login.
type LoginResponse struct {
	Token string `json:"token"`
}

// handleLogin authenticates a user by email/password and issues a JWT.
func handleLogin(store UserByEmailGetter, secret []byte, now func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req LoginRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if req.Email == "" || req.Password == "" {
			writeError(w, http.StatusBadRequest, "email and password are required")
			return
		}

		user, err := store.GetUserByEmail(r.Context(), req.Email)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				writeError(w, http.StatusUnauthorized, "invalid email or password")
				return
			}
			slog.Error("login: user lookup failed", "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}

		if !checkPassword(user.PasswordHash, req.Password) {
			writeError(w, http.StatusUnauthorized, "invalid email or password")
			return
		}

		token, err := newToken(secret, user.ID, user.Role, now())
		if err != nil {
			slog.Error("login: token signing failed", "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}

		writeJSON(w, http.StatusOK, LoginResponse{Token: token})
	}
}
