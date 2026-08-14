package main

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func testDatabaseURL() string {
	if v := os.Getenv("TEST_DATABASE_URL"); v != "" {
		return v
	}
	return "postgres://postgres:postgres@localhost:5432/transitpulse_test?sslmode=disable"
}

// newTestStore connects to the dedicated test database. Run the schema
// migration (db/schema.sql) against it before running store tests.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := NewStore(context.Background(), testDatabaseURL())
	require.NoError(t, err)
	t.Cleanup(store.Close)
	return store
}

// cleanupAllTables truncates every table in FK-safe order, both before and
// after the test, so each test starts from a clean slate.
func cleanupAllTables(t *testing.T, store *Store) {
	t.Helper()
	clean := func() {
		ctx := context.Background()
		for _, table := range []string{"vehicle_positions", "location_points", "stops", "routes", "trips", "user_vehicles", "vehicles", "users"} {
			_, err := store.pool.Exec(ctx, "DELETE FROM "+table)
			require.NoError(t, err)
		}
	}
	t.Cleanup(clean)
	clean()
}
