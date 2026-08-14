package main

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_UpsertRoute_And_ListRoutes(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)
	ctx := context.Background()

	require.NoError(t, store.UpsertRoute(ctx, "osm-1", "Route 24", "osm"))

	routes, err := store.ListRoutes(ctx)
	require.NoError(t, err)
	require.Len(t, routes, 1)
	assert.Equal(t, "osm-1", routes[0].ID)
	assert.Equal(t, "Route 24", routes[0].Name)
}

func TestStore_ListRoutes_Empty(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)

	routes, err := store.ListRoutes(context.Background())
	require.NoError(t, err)
	assert.NotNil(t, routes, "empty list should be [], not nil")
	assert.Empty(t, routes)
}

func TestStore_ReplaceStops_And_ListStopsByRoute(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)
	ctx := context.Background()

	require.NoError(t, store.UpsertRoute(ctx, "osm-1", "Route 24", "osm"))
	require.NoError(t, store.ReplaceStops(ctx, "osm-1", []StopInput{
		{Seq: 0, Name: "Sector 17", Latitude: 30.70, Longitude: 76.70},
		{Seq: 1, Name: "PGI", Latitude: 30.75, Longitude: 76.75},
	}))

	stops, err := store.ListStopsByRoute(ctx, "osm-1")
	require.NoError(t, err)
	require.Len(t, stops, 2)
	assert.Equal(t, "Sector 17", stops[0].Name)
	assert.Equal(t, int32(0), stops[0].Seq)
	assert.Equal(t, "PGI", stops[1].Name)
	assert.Equal(t, int32(1), stops[1].Seq)
}

func TestStore_ReplaceStops_ReplacesOldStops(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)
	ctx := context.Background()

	require.NoError(t, store.UpsertRoute(ctx, "osm-1", "Route 24", "osm"))
	require.NoError(t, store.ReplaceStops(ctx, "osm-1", []StopInput{{Seq: 0, Name: "Old Stop", Latitude: 30.7, Longitude: 76.7}}))
	require.NoError(t, store.ReplaceStops(ctx, "osm-1", []StopInput{{Seq: 0, Name: "New Stop", Latitude: 30.7, Longitude: 76.7}}))

	stops, err := store.ListStopsByRoute(ctx, "osm-1")
	require.NoError(t, err)
	require.Len(t, stops, 1)
	assert.Equal(t, "New Stop", stops[0].Name)
}

func TestStore_ListStopsByRoute_Empty(t *testing.T) {
	store := newTestStore(t)
	cleanupAllTables(t, store)

	stops, err := store.ListStopsByRoute(context.Background(), "nonexistent")
	require.NoError(t, err)
	assert.NotNil(t, stops, "empty list should be [], not nil")
	assert.Empty(t, stops)
}
