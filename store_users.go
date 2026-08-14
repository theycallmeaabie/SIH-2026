package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/transitpulse/backend/db"
)

// ErrNotFound is returned by store lookups that find no matching row.
var ErrNotFound = errors.New("not found")

// UserCreator creates a new user account.
type UserCreator interface {
	CreateUser(ctx context.Context, name, email, passwordHash, role string) (db.User, error)
}

// UserByEmailGetter looks up a user by their login email.
type UserByEmailGetter interface {
	GetUserByEmail(ctx context.Context, email string) (db.User, error)
}

// UserByIDGetter looks up a user by primary key.
type UserByIDGetter interface {
	GetUserByID(ctx context.Context, id int64) (db.User, error)
}

func (s *Store) CreateUser(ctx context.Context, name, email, passwordHash, role string) (db.User, error) {
	u, err := s.queries.CreateUser(ctx, db.CreateUserParams{
		Name: name, Email: email, PasswordHash: passwordHash, Role: role,
	})
	if err != nil {
		return db.User{}, fmt.Errorf("create user: %w", err)
	}
	return u, nil
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (db.User, error) {
	u, err := s.queries.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return db.User{}, ErrNotFound
		}
		return db.User{}, fmt.Errorf("get user by email: %w", err)
	}
	return u, nil
}

func (s *Store) GetUserByID(ctx context.Context, id int64) (db.User, error) {
	u, err := s.queries.GetUserByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return db.User{}, ErrNotFound
		}
		return db.User{}, fmt.Errorf("get user by id: %w", err)
	}
	return u, nil
}

var (
	_ UserCreator       = (*Store)(nil)
	_ UserByEmailGetter = (*Store)(nil)
	_ UserByIDGetter    = (*Store)(nil)
)
