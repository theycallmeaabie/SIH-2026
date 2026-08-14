package main

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_ListActiveVehiclesByUser(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx, "Driver", "driver-lav@example.com", "pw-hash", "driver")
	require.NoError(t, err)

	_, err = store.UpsertVehicle(ctx, "bus-active", "Bus Active", "agency")
	require.NoError(t, err)
	_, err = store.UpsertVehicle(ctx, "bus-inactive", "Bus Inactive", "agency")
	require.NoError(t, err)
	_, err = store.UpsertVehicle(ctx, "bus-unassigned", "Bus Unassigned", "agency")
	require.NoError(t, err)

	_, err = store.CreateAssignment(ctx, user.ID, "bus-active")
	require.NoError(t, err)
	_, err = store.CreateAssignment(ctx, user.ID, "bus-inactive")
	require.NoError(t, err)
	require.NoError(t, store.DeactivateVehicle(ctx, "bus-inactive"))

	vehicles, err := store.ListActiveVehiclesByUser(ctx, user.ID)
	require.NoError(t, err)
	require.Len(t, vehicles, 1, "only active, assigned vehicles")
	assert.Equal(t, "bus-active", vehicles[0].ID)
	assert.Equal(t, "Bus Active", vehicles[0].Label)
	assert.True(t, vehicles[0].Active)
}

func TestStore_ListActiveVehiclesByUser_Empty(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)

	vehicles, err := store.ListActiveVehiclesByUser(context.Background(), 999999)
	require.NoError(t, err)
	assert.NotNil(t, vehicles, "empty list should be [], not nil")
	assert.Empty(t, vehicles)
}

func TestStore_UpsertVehicle_ReactivatesDeactivated(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)
	ctx := context.Background()

	_, err := store.UpsertVehicle(ctx, "bus-1", "Bus One", "agency")
	require.NoError(t, err)
	require.NoError(t, store.DeactivateVehicle(ctx, "bus-1"))

	v, err := store.UpsertVehicle(ctx, "bus-1", "Bus One Renamed", "agency")
	require.NoError(t, err)
	assert.True(t, v.Active)
	assert.Equal(t, "Bus One Renamed", v.Label)
}

func TestStore_IsVehicleAssignedAndActive(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx, "Driver", "driver@example.com", "pw-hash", "driver")
	require.NoError(t, err)
	_, err = store.UpsertVehicle(ctx, "bus-1", "Bus One", "agency")
	require.NoError(t, err)

	ok, err := store.IsVehicleAssignedAndActive(ctx, user.ID, "bus-1")
	require.NoError(t, err)
	assert.False(t, ok, "not assigned yet")

	_, err = store.CreateAssignment(ctx, user.ID, "bus-1")
	require.NoError(t, err)

	ok, err = store.IsVehicleAssignedAndActive(ctx, user.ID, "bus-1")
	require.NoError(t, err)
	assert.True(t, ok)

	require.NoError(t, store.DeactivateVehicle(ctx, "bus-1"))
	ok, err = store.IsVehicleAssignedAndActive(ctx, user.ID, "bus-1")
	require.NoError(t, err)
	assert.False(t, ok, "deactivated vehicles are not assignable")
}
