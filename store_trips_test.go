package main

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func seedDriverWithVehicle(t *testing.T, store *Store) (userID int64, vehicleID string) {
	t.Helper()
	ctx := context.Background()
	user, err := store.CreateUser(ctx, "Driver", "driver@example.com", "pw-hash", "driver")
	require.NoError(t, err)
	_, err = store.UpsertVehicle(ctx, "bus-1", "Bus One", "agency")
	require.NoError(t, err)
	_, err = store.CreateAssignment(ctx, user.ID, "bus-1")
	require.NoError(t, err)
	return user.ID, "bus-1"
}

func TestStore_StartTrip_And_GetActiveTripForUser(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)
	ctx := context.Background()
	userID, vehicleID := seedDriverWithVehicle(t, store)

	trip, err := store.StartTrip(ctx, userID, vehicleID, "route-5", "trip-0830")
	require.NoError(t, err)
	assert.Equal(t, vehicleID, trip.VehicleID)
	assert.Equal(t, "route-5", trip.RouteID)
	assert.Equal(t, "trip-0830", trip.ServiceTripID)
	assert.Equal(t, "active", trip.Status)

	active, found, err := store.GetActiveTripForUser(ctx, userID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, trip.ID, active.ID)
}

func TestStore_StartTrip_RejectsSecondConcurrentTrip(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)
	ctx := context.Background()
	userID, vehicleID := seedDriverWithVehicle(t, store)

	_, err := store.StartTrip(ctx, userID, vehicleID, "route-5", "")
	require.NoError(t, err)

	_, err = store.StartTrip(ctx, userID, vehicleID, "route-6", "")
	assert.True(t, errors.Is(err, ErrTripAlreadyActive))
}

func TestStore_EndTrip(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)
	ctx := context.Background()
	userID, vehicleID := seedDriverWithVehicle(t, store)

	trip, err := store.StartTrip(ctx, userID, vehicleID, "route-5", "")
	require.NoError(t, err)

	ended, err := store.EndTrip(ctx, trip.ID, userID)
	require.NoError(t, err)
	assert.Equal(t, "ended", ended.Status)

	_, found, err := store.GetActiveTripForUser(ctx, userID)
	require.NoError(t, err)
	assert.False(t, found)
}

func TestStore_EndTrip_NotFoundForWrongUser(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)
	ctx := context.Background()
	userID, vehicleID := seedDriverWithVehicle(t, store)
	other, err := store.CreateUser(ctx, "Other", "other@example.com", "pw-hash", "driver")
	require.NoError(t, err)

	trip, err := store.StartTrip(ctx, userID, vehicleID, "route-5", "")
	require.NoError(t, err)

	_, err = store.EndTrip(ctx, trip.ID, other.ID)
	assert.True(t, errors.Is(err, ErrNotFound))
}

func TestStore_EndTrip_AllowsStartingANewTripAfterward(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)
	ctx := context.Background()
	userID, vehicleID := seedDriverWithVehicle(t, store)

	trip, err := store.StartTrip(ctx, userID, vehicleID, "route-5", "")
	require.NoError(t, err)
	_, err = store.EndTrip(ctx, trip.ID, userID)
	require.NoError(t, err)

	_, err = store.StartTrip(ctx, userID, vehicleID, "route-6", "")
	require.NoError(t, err)
}
