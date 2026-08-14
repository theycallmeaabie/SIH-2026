package main

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_CreateUser_And_GetUserByEmail(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)
	ctx := context.Background()

	created, err := store.CreateUser(ctx, "Driver One", "d1@example.com", "hash", "driver")
	require.NoError(t, err)
	assert.NotZero(t, created.ID)

	found, err := store.GetUserByEmail(ctx, "d1@example.com")
	require.NoError(t, err)
	assert.Equal(t, created.ID, found.ID)
	assert.Equal(t, "driver", found.Role)
}

func TestStore_GetUserByEmail_NotFound(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)

	_, err := store.GetUserByEmail(context.Background(), "nobody@example.com")
	assert.True(t, errors.Is(err, ErrNotFound))
}

func TestStore_GetUserByID(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)
	ctx := context.Background()

	created, err := store.CreateUser(ctx, "Driver One", "d1@example.com", "hash", "driver")
	require.NoError(t, err)

	found, err := store.GetUserByID(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, "d1@example.com", found.Email)
}
