package main

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_RecordLocation_UpdatesCurrentPosition(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)
	ctx := context.Background()
	userID, vehicleID := seedDriverWithVehicle(t, store)
	trip, err := store.StartTrip(ctx, userID, vehicleID, "route-5", "trip-0830")
	require.NoError(t, err)

	speed := 8.5
	fixTime := time.Now().UTC().Truncate(time.Second)
	err = store.RecordLocation(ctx, LocationReport{
		TripID: trip.ID, VehicleID: vehicleID,
		Latitude: -1.2921, Longitude: 36.8219,
		Speed: &speed, RecordedAt: fixTime,
	}, "trip-0830")
	require.NoError(t, err)

	positions, err := store.ListVehiclePositions(ctx, fixTime.Add(-time.Minute))
	require.NoError(t, err)
	require.Len(t, positions, 1)
	assert.Equal(t, vehicleID, positions[0].VehicleID)
	assert.Equal(t, "trip-0830", positions[0].TripID)
	assert.Equal(t, fixTime.Unix(), positions[0].Timestamp)
}

func TestStore_RecordLocation_OverwritesPreviousPosition(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)
	ctx := context.Background()
	userID, vehicleID := seedDriverWithVehicle(t, store)
	trip, err := store.StartTrip(ctx, userID, vehicleID, "route-5", "")
	require.NoError(t, err)

	t1 := time.Now().UTC().Add(-time.Minute).Truncate(time.Second)
	t2 := time.Now().UTC().Truncate(time.Second)
	require.NoError(t, store.RecordLocation(ctx, LocationReport{
		TripID: trip.ID, VehicleID: vehicleID, Latitude: 1, Longitude: 1, RecordedAt: t1,
	}, "route-5"))
	require.NoError(t, store.RecordLocation(ctx, LocationReport{
		TripID: trip.ID, VehicleID: vehicleID, Latitude: 2, Longitude: 2, RecordedAt: t2,
	}, "route-5"))

	positions, err := store.ListVehiclePositions(ctx, t1.Add(-time.Second))
	require.NoError(t, err)
	require.Len(t, positions, 1, "one row per vehicle, latest wins")
	assert.Equal(t, 2.0, positions[0].Latitude)
}

func TestStore_ListVehiclePositions_ExcludesStale(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)
	ctx := context.Background()
	userID, vehicleID := seedDriverWithVehicle(t, store)
	trip, err := store.StartTrip(ctx, userID, vehicleID, "route-5", "")
	require.NoError(t, err)

	old := time.Now().UTC().Add(-1 * time.Hour).Truncate(time.Second)
	require.NoError(t, store.RecordLocation(ctx, LocationReport{
		TripID: trip.ID, VehicleID: vehicleID, Latitude: 1, Longitude: 1, RecordedAt: old,
	}, "route-5"))

	positions, err := store.ListVehiclePositions(ctx, time.Now().UTC().Add(-time.Minute))
	require.NoError(t, err)
	assert.Empty(t, positions)
}
