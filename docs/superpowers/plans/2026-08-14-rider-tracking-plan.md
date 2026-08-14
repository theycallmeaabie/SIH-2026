# Rider Tracking (Public User View) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a public, no-login rider experience to the existing TransitPulse Android app — pick a real Chandigarh bus route, see the live vehicle on a map, see a stop-by-stop list highlighting the nearest stop.

**Architecture:** Two new backend tables (`routes`, `stops`) seeded once from OpenStreetMap via a standalone CLI tool; two new public read-only API endpoints; a new rider-facing nav branch in the existing Android app (role-select screen splits into the existing driver flow vs. a new no-auth rider flow); osmdroid for map rendering; nearest-stop computed on-device via haversine distance, no ETA math.

**Tech Stack:** Go/pgx/sqlc (backend, unchanged stack), Overpass API (one-time data source), Kotlin/Compose/Hilt/Retrofit (Android, unchanged stack), osmdroid (new Android dependency).

**Spec:** `docs/superpowers/specs/2026-08-14-rider-tracking-design.md`

## Global Constraints

- Backend: Go, pgx, sqlc, PostgreSQL, standard-library `net/http` routing — same as the rest of the backend. No new Go dependencies beyond what's already in `go.mod`.
- New endpoints `GET /api/v1/routes` and `GET /api/v1/routes/{id}/stops` are public (no auth), matching the existing `GET /api/v1/vehicle-positions` pattern — empty results return `[]`, never `null`.
- No GTFS-realtime, no full GTFS static model, no ETA/time-to-arrival math. Just `routes` + ordered `stops`.
- Pilot city: Chandigarh. Data sourced once from OpenStreetMap's Overpass API by a one-off CLI tool (`cmd/seedroutes`), never called live by the running server.
- Android: `minSdk 26`, `targetSdk 36`, Java 17, Kotlin/Compose/Hilt — unchanged. New dependency: `osmdroid-android`. Map must show an OSM copyright/attribution overlay (ODbL license requirement).
- Every user-visible string goes in `app/src/main/res/values/strings.xml`. RTL-safe (`start`/`end`, never `left`/`right`). Touch targets ≥48dp; primary buttons ≥64dp tall.
- Existing driver flow (login → vehicles → trip setup → tracking) must keep passing its existing tests unchanged in behavior — only additive changes (new constructor params, new optional UI state).

---

### Task 1: Backend — `routes`/`stops` schema + sqlc queries

**Files:**
- Modify: `db/schema.sql` (append)
- Modify: `db/query.sql` (append)
- Regenerate: `db/query.sql.go`, `db/models.go` (via `sqlc generate`)

**Interfaces:**
- Produces: `db.Route{ID, Name, Source, CreatedAt}`, `db.Stop{ID, RouteID, Seq, Name, Latitude, Longitude}` generated structs; `db.Queries` methods `UpsertRoute`, `DeleteStopsForRoute`, `InsertStop`, `ListRoutes`, `ListStopsByRoute`. Task 2 (store layer) consumes these.

- [ ] **Step 1: Append the schema**

Append to `db/schema.sql`:

```sql

CREATE TABLE IF NOT EXISTS routes (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    source     TEXT NOT NULL DEFAULT 'osm',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS stops (
    id         BIGSERIAL PRIMARY KEY,
    route_id   TEXT NOT NULL REFERENCES routes(id) ON DELETE CASCADE,
    seq        INT NOT NULL,
    name       TEXT NOT NULL,
    latitude   DOUBLE PRECISION NOT NULL,
    longitude  DOUBLE PRECISION NOT NULL,
    UNIQUE (route_id, seq)
);
```

- [ ] **Step 2: Apply the schema to both databases**

Run:
```bash
psql -U postgres -h localhost -d transitpulse -f db/schema.sql
psql -U postgres -h localhost -d transitpulse_test -f db/schema.sql
```
Expected: `CREATE TABLE` printed twice per database (new tables only; existing `CREATE TABLE IF NOT EXISTS` statements no-op).

- [ ] **Step 3: Append the sqlc queries**

Append to `db/query.sql`:

```sql

-- name: UpsertRoute :one
INSERT INTO routes (id, name, source)
VALUES ($1, $2, $3)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, source = excluded.source
RETURNING *;

-- name: DeleteStopsForRoute :exec
DELETE FROM stops WHERE route_id = $1;

-- name: InsertStop :exec
INSERT INTO stops (route_id, seq, name, latitude, longitude)
VALUES ($1, $2, $3, $4, $5);

-- name: ListRoutes :many
SELECT * FROM routes ORDER BY name;

-- name: ListStopsByRoute :many
SELECT * FROM stops WHERE route_id = $1 ORDER BY seq;
```

- [ ] **Step 4: Regenerate and build**

Run:
```bash
sqlc generate
go build ./...
```
Expected: `db/query.sql.go` gains `UpsertRoute`, `DeleteStopsForRoute`, `InsertStop`, `ListRoutes`, `ListStopsByRoute`; `db/models.go` gains `Route`/`Stop` structs; build succeeds.

- [ ] **Step 5: Commit**

```bash
git add db/schema.sql db/query.sql db/query.sql.go db/models.go
git commit -m "feat: add routes and stops schema + sqlc queries"
```

---

### Task 2: Backend — store layer for routes/stops

**Files:**
- Create: `store_routes.go`
- Modify: `store_test_helpers_test.go` (add `routes`/`stops` to `cleanupAllTables`)
- Test: `store_routes_test.go`

**Interfaces:**
- Consumes: `db.Queries` methods from Task 1; `Store` struct, `pgTimeToNow`/`pgTime` helpers from `store.go`.
- Produces: `RouteResponse{ID, Name}`, `StopResponse{Seq, Name, Latitude, Longitude}`, `StopInput{Seq, Name, Latitude, Longitude}`; interfaces `RouteLister.ListRoutes(ctx) ([]RouteResponse, error)`, `StopLister.ListStopsByRoute(ctx, routeID string) ([]StopResponse, error)`, `RouteUpserter.UpsertRoute(ctx, id, name, source string) error` and `RouteUpserter.ReplaceStops(ctx, routeID string, stops []StopInput) error`. Task 3 (handlers) consumes `RouteLister`/`StopLister`; Task 4 (wiring) adds them to `appStore`.

- [ ] **Step 1: Add `routes`/`stops` to the test cleanup helper**

In `store_test_helpers_test.go`, change the table list in `cleanupAllTables` from:
```go
for _, table := range []string{"vehicle_positions", "location_points", "trips", "user_vehicles", "vehicles", "users"} {
```
to:
```go
for _, table := range []string{"vehicle_positions", "location_points", "stops", "routes", "trips", "user_vehicles", "vehicles", "users"} {
```

- [ ] **Step 2: Write the failing store tests**

Create `store_routes_test.go`:

```go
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
```

- [ ] **Step 3: Run tests to verify they fail**

Run: `go test -run 'TestStore_UpsertRoute|TestStore_ListRoutes|TestStore_ReplaceStops|TestStore_ListStopsByRoute' ./...`
Expected: FAIL — `store.UpsertRoute undefined` (compile error).

- [ ] **Step 4: Implement the store methods**

Create `store_routes.go`:

```go
package main

import (
	"context"
	"fmt"

	"github.com/transitpulse/backend/db"
)

// RouteResponse is the JSON shape returned to clients for a route.
type RouteResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// StopResponse is the JSON shape returned to clients for a stop.
type StopResponse struct {
	Seq       int32   `json:"seq"`
	Name      string  `json:"name"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// StopInput is one stop to persist as part of ReplaceStops.
type StopInput struct {
	Seq       int32
	Name      string
	Latitude  float64
	Longitude float64
}

// RouteLister lists all known routes.
type RouteLister interface {
	ListRoutes(ctx context.Context) ([]RouteResponse, error)
}

// StopLister lists a route's stops in order.
type StopLister interface {
	ListStopsByRoute(ctx context.Context, routeID string) ([]StopResponse, error)
}

// RouteUpserter creates/updates a route and replaces its stop list.
// Used by the standalone seed tool and by tests; no HTTP handler calls it
// directly in v1 (routes are seeded offline, not managed via the API).
type RouteUpserter interface {
	UpsertRoute(ctx context.Context, id, name, source string) error
	ReplaceStops(ctx context.Context, routeID string, stops []StopInput) error
}

func (s *Store) UpsertRoute(ctx context.Context, id, name, source string) error {
	if _, err := s.queries.UpsertRoute(ctx, db.UpsertRouteParams{ID: id, Name: name, Source: source}); err != nil {
		return fmt.Errorf("upsert route: %w", err)
	}
	return nil
}

func (s *Store) ReplaceStops(ctx context.Context, routeID string, stops []StopInput) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	q := s.queries.WithTx(tx)
	if err := q.DeleteStopsForRoute(ctx, routeID); err != nil {
		return fmt.Errorf("delete old stops: %w", err)
	}
	for _, stop := range stops {
		if err := q.InsertStop(ctx, db.InsertStopParams{
			RouteID: routeID, Seq: stop.Seq, Name: stop.Name, Latitude: stop.Latitude, Longitude: stop.Longitude,
		}); err != nil {
			return fmt.Errorf("insert stop: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit replace stops: %w", err)
	}
	return nil
}

func (s *Store) ListRoutes(ctx context.Context) ([]RouteResponse, error) {
	rows, err := s.queries.ListRoutes(ctx)
	if err != nil {
		return nil, fmt.Errorf("list routes: %w", err)
	}
	routes := make([]RouteResponse, 0, len(rows))
	for _, r := range rows {
		routes = append(routes, RouteResponse{ID: r.ID, Name: r.Name})
	}
	return routes, nil
}

func (s *Store) ListStopsByRoute(ctx context.Context, routeID string) ([]StopResponse, error) {
	rows, err := s.queries.ListStopsByRoute(ctx, routeID)
	if err != nil {
		return nil, fmt.Errorf("list stops by route: %w", err)
	}
	stops := make([]StopResponse, 0, len(rows))
	for _, r := range rows {
		stops = append(stops, StopResponse{Seq: r.Seq, Name: r.Name, Latitude: r.Latitude, Longitude: r.Longitude})
	}
	return stops, nil
}

var (
	_ RouteLister   = (*Store)(nil)
	_ StopLister    = (*Store)(nil)
	_ RouteUpserter = (*Store)(nil)
)
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test -run 'TestStore_UpsertRoute|TestStore_ListRoutes|TestStore_ReplaceStops|TestStore_ListStopsByRoute' ./... -v` then `go vet ./... && go test ./...`
Expected: all PASS, full suite green.

- [ ] **Step 6: Commit**

```bash
git add store_routes.go store_routes_test.go store_test_helpers_test.go
git commit -m "feat: add store layer for routes and stops"
```

---

### Task 3: Backend — `GET /api/v1/routes` and `GET /api/v1/routes/{id}/stops` handlers

**Files:**
- Create: `route_handlers.go`
- Test: `route_handlers_test.go`

**Interfaces:**
- Consumes: `RouteLister`, `StopLister` (Task 2); `writeJSON`, `writeError` (`json.go`).
- Produces: `handleListRoutes(RouteLister) http.HandlerFunc`, `handleListRouteStops(StopLister) http.HandlerFunc`. Task 4 (wiring) consumes both.

- [ ] **Step 1: Write the failing handler tests**

Create `route_handlers_test.go`:

```go
package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubRouteLister struct {
	routes []RouteResponse
	err    error
}

func (s *stubRouteLister) ListRoutes(_ context.Context) ([]RouteResponse, error) {
	return s.routes, s.err
}

type stubStopLister struct {
	stops      []StopResponse
	err        error
	gotRouteID string
}

func (s *stubStopLister) ListStopsByRoute(_ context.Context, routeID string) ([]StopResponse, error) {
	s.gotRouteID = routeID
	return s.stops, s.err
}

func TestHandleListRoutes_ReturnsRoutes(t *testing.T) {
	stub := &stubRouteLister{routes: []RouteResponse{{ID: "osm-1", Name: "Route 24"}}}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/routes", nil)
	rec := httptest.NewRecorder()

	handleListRoutes(stub)(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var got []RouteResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	require.Len(t, got, 1)
	assert.Equal(t, "osm-1", got[0].ID)
}

func TestHandleListRoutes_EmptyIsJSONArray(t *testing.T) {
	stub := &stubRouteLister{routes: nil}
	rec := httptest.NewRecorder()

	handleListRoutes(stub)(rec, httptest.NewRequest(http.MethodGet, "/api/v1/routes", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, "[]", rec.Body.String())
}

func TestHandleListRoutes_StoreError(t *testing.T) {
	stub := &stubRouteLister{err: errors.New("boom")}
	rec := httptest.NewRecorder()

	handleListRoutes(stub)(rec, httptest.NewRequest(http.MethodGet, "/api/v1/routes", nil))

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestHandleListRouteStops_ReturnsStopsForPathID(t *testing.T) {
	stub := &stubStopLister{stops: []StopResponse{{Seq: 0, Name: "Sector 17", Latitude: 30.7, Longitude: 76.7}}}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/routes/osm-1/stops", nil)
	req.SetPathValue("id", "osm-1")
	rec := httptest.NewRecorder()

	handleListRouteStops(stub)(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "osm-1", stub.gotRouteID)
	var got []StopResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	require.Len(t, got, 1)
	assert.Equal(t, "Sector 17", got[0].Name)
}

func TestHandleListRouteStops_EmptyIsJSONArray(t *testing.T) {
	stub := &stubStopLister{stops: nil}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/routes/osm-1/stops", nil)
	req.SetPathValue("id", "osm-1")
	rec := httptest.NewRecorder()

	handleListRouteStops(stub)(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, "[]", rec.Body.String())
}

func TestHandleListRouteStops_StoreError(t *testing.T) {
	stub := &stubStopLister{err: errors.New("boom")}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/routes/osm-1/stops", nil)
	req.SetPathValue("id", "osm-1")
	rec := httptest.NewRecorder()

	handleListRouteStops(stub)(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test -run 'TestHandleListRoutes|TestHandleListRouteStops' ./...`
Expected: FAIL — `handleListRoutes undefined`.

- [ ] **Step 3: Implement the handlers**

Create `route_handlers.go`:

```go
package main

import (
	"log/slog"
	"net/http"
)

// handleListRoutes returns all known routes. Public: no authentication.
func handleListRoutes(store RouteLister) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		routes, err := store.ListRoutes(r.Context())
		if err != nil {
			slog.Error("failed to list routes", "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		if routes == nil {
			routes = []RouteResponse{}
		}
		writeJSON(w, http.StatusOK, routes)
	}
}

// handleListRouteStops returns a route's stops in order. Public: no authentication.
func handleListRouteStops(store StopLister) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		routeID := r.PathValue("id")
		stops, err := store.ListStopsByRoute(r.Context(), routeID)
		if err != nil {
			slog.Error("failed to list stops", "route_id", routeID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		if stops == nil {
			stops = []StopResponse{}
		}
		writeJSON(w, http.StatusOK, stops)
	}
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test -run 'TestHandleListRoutes|TestHandleListRouteStops' ./... -v`
Expected: all PASS.

- [ ] **Step 5: Commit**

```bash
git add route_handlers.go route_handlers_test.go
git commit -m "feat: add routes and route-stops handlers"
```

---

### Task 4: Backend — wire routes into `main.go`, `noopStore`, and run the full backend gate

**Files:**
- Modify: `main.go` (appStore interface + routes)
- Modify: `route_wiring_test.go` (noopStore methods + wiring assertions)

**Interfaces:**
- Consumes: `RouteLister`, `StopLister` (Task 2/3).
- Produces: live routes `GET /api/v1/routes` and `GET /api/v1/routes/{id}/stops` on the running server. Task 6's manual seeding step and all Android tasks consume these.

- [ ] **Step 1: Add to the `appStore` interface**

In `main.go`, add `RouteLister` and `StopLister` to the `appStore` interface list (after `VehiclePositionLister`):

```go
type appStore interface {
	UserCreator
	UserByEmailGetter
	UserByIDGetter
	VehicleUpserter
	VehicleDeactivator
	VehicleChecker
	DriverVehicleLister
	TripStarter
	TripEnder
	ActiveTripGetter
	AssignmentCreator
	LocationRecorder
	VehiclePositionLister
	RouteLister
	StopLister
}
```

- [ ] **Step 2: Register the routes**

In `main.go`'s `newMux`, add after the `vehicle-positions` route:

```go
	mux.Handle("GET /api/v1/routes", handleListRoutes(store))
	mux.Handle("GET /api/v1/routes/{id}/stops", handleListRouteStops(store))
```

- [ ] **Step 3: Add `noopStore` methods and wiring tests**

In `route_wiring_test.go`, add to `noopStore`:

```go
func (n *noopStore) ListRoutes(_ context.Context) ([]RouteResponse, error) {
	return make([]RouteResponse, 0), nil
}

func (n *noopStore) ListStopsByRoute(_ context.Context, _ string) ([]StopResponse, error) {
	return make([]StopResponse, 0), nil
}
```

Add wiring tests to the same file:

```go
func TestRouteWiring_RoutesIsPublic(t *testing.T) {
	mux := newMux(&noopStore{}, []byte("wiring-secret"))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/routes", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRouteWiring_RouteStopsIsPublic(t *testing.T) {
	mux := newMux(&noopStore{}, []byte("wiring-secret"))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/routes/route-1/stops", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}
```

- [ ] **Step 4: Run the full backend gate**

Run: `go vet ./... && go test ./... -count=1`
Expected: all green (the compile step alone catches any `appStore` implementer gaps).

- [ ] **Step 5: Commit**

```bash
git add main.go route_wiring_test.go
git commit -m "feat: wire routes/stops endpoints into the server"
```

---

### Task 5: OSM seed tool — Overpass parsing logic (TDD, no network)

**Files:**
- Create: `cmd/seedroutes/routes.go`
- Test: `cmd/seedroutes/routes_test.go`

**Interfaces:**
- Produces: `overpassResponse{Elements []overpassElement}`, `overpassElement{Type, ID, Lat, Lon, Tags, Members}`, `overpassMember{Type, Ref, Role}`, `seedStop{Seq, Name, Lat, Lon}`, `seedRoute{ID, Name, Stops}`, `buildRoutesFromOverpass(overpassResponse) []seedRoute`. Task 6 (`main.go` in this same command) consumes `buildRoutesFromOverpass` and the `seedRoute`/`seedStop` types.

This task has no network dependency — `buildRoutesFromOverpass` is a pure function over a struct, fully unit-testable with synthetic fixtures.

- [ ] **Step 1: Write the failing tests**

Create `cmd/seedroutes/routes_test.go`:

```go
package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildRoutesFromOverpass_ExtractsOrderedStops(t *testing.T) {
	resp := overpassResponse{Elements: []overpassElement{
		{Type: "node", ID: 1, Lat: 30.70, Lon: 76.70, Tags: map[string]string{"name": "Sector 17"}},
		{Type: "node", ID: 2, Lat: 30.75, Lon: 76.75, Tags: map[string]string{"name": "PGI"}},
		{
			Type: "relation", ID: 100, Tags: map[string]string{"route": "bus", "name": "Route 24"},
			Members: []overpassMember{
				{Type: "node", Ref: 1, Role: "stop"},
				{Type: "way", Ref: 500, Role: ""},
				{Type: "node", Ref: 2, Role: "platform"},
			},
		},
	}}

	routes := buildRoutesFromOverpass(resp)

	require.Len(t, routes, 1)
	assert.Equal(t, "osm-100", routes[0].ID)
	assert.Equal(t, "Route 24", routes[0].Name)
	require.Len(t, routes[0].Stops, 2)
	assert.Equal(t, "Sector 17", routes[0].Stops[0].Name)
	assert.Equal(t, 0, routes[0].Stops[0].Seq)
	assert.Equal(t, "PGI", routes[0].Stops[1].Name)
	assert.Equal(t, 1, routes[0].Stops[1].Seq)
}

func TestBuildRoutesFromOverpass_SkipsRoutesWithFewerThanTwoStops(t *testing.T) {
	resp := overpassResponse{Elements: []overpassElement{
		{Type: "node", ID: 1, Lat: 30.70, Lon: 76.70, Tags: map[string]string{"name": "Sector 17"}},
		{
			Type: "relation", ID: 101, Tags: map[string]string{"route": "bus", "name": "Short Route"},
			Members: []overpassMember{{Type: "node", Ref: 1, Role: "stop"}},
		},
	}}

	assert.Empty(t, buildRoutesFromOverpass(resp))
}

func TestBuildRoutesFromOverpass_IgnoresNonBusRelations(t *testing.T) {
	resp := overpassResponse{Elements: []overpassElement{
		{Type: "relation", ID: 102, Tags: map[string]string{"route": "train"}},
	}}

	assert.Empty(t, buildRoutesFromOverpass(resp))
}

func TestBuildRoutesFromOverpass_FallsBackToGeneratedNames(t *testing.T) {
	resp := overpassResponse{Elements: []overpassElement{
		{Type: "node", ID: 1, Lat: 30.70, Lon: 76.70, Tags: map[string]string{}},
		{Type: "node", ID: 2, Lat: 30.75, Lon: 76.75, Tags: map[string]string{}},
		{
			Type: "relation", ID: 103, Tags: map[string]string{"route": "bus"},
			Members: []overpassMember{
				{Type: "node", Ref: 1, Role: "stop"},
				{Type: "node", Ref: 2, Role: "stop"},
			},
		},
	}}

	routes := buildRoutesFromOverpass(resp)

	require.Len(t, routes, 1)
	assert.Equal(t, "Route 103", routes[0].Name)
	assert.Equal(t, "Stop 1", routes[0].Stops[0].Name)
	assert.Equal(t, "Stop 2", routes[0].Stops[1].Name)
}

func TestBuildRoutesFromOverpass_DeduplicatesRepeatedStopMembers(t *testing.T) {
	resp := overpassResponse{Elements: []overpassElement{
		{Type: "node", ID: 1, Lat: 30.70, Lon: 76.70, Tags: map[string]string{"name": "A"}},
		{Type: "node", ID: 2, Lat: 30.75, Lon: 76.75, Tags: map[string]string{"name": "B"}},
		{
			Type: "relation", ID: 104, Tags: map[string]string{"route": "bus", "name": "R"},
			Members: []overpassMember{
				{Type: "node", Ref: 1, Role: "stop_entry_only"},
				{Type: "node", Ref: 1, Role: "stop_exit_only"},
				{Type: "node", Ref: 2, Role: "stop"},
			},
		},
	}}

	routes := buildRoutesFromOverpass(resp)

	require.Len(t, routes, 1)
	require.Len(t, routes[0].Stops, 2, "the repeated node-1 member must not produce a duplicate stop")
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./cmd/seedroutes/... -v`
Expected: FAIL — package doesn't compile (`overpassResponse` undefined).

- [ ] **Step 3: Implement the parsing logic**

Create `cmd/seedroutes/routes.go`:

```go
package main

import "fmt"

type overpassResponse struct {
	Elements []overpassElement `json:"elements"`
}

type overpassElement struct {
	Type    string            `json:"type"`
	ID      int64             `json:"id"`
	Lat     float64           `json:"lat"`
	Lon     float64           `json:"lon"`
	Tags    map[string]string `json:"tags"`
	Members []overpassMember  `json:"members"`
}

type overpassMember struct {
	Type string `json:"type"`
	Ref  int64  `json:"ref"`
	Role string `json:"role"`
}

type seedStop struct {
	Seq  int
	Name string
	Lat  float64
	Lon  float64
}

type seedRoute struct {
	ID    string
	Name  string
	Stops []seedStop
}

func isStopRole(role string) bool {
	switch role {
	case "stop", "stop_entry_only", "stop_exit_only", "platform", "platform_entry_only", "platform_exit_only":
		return true
	default:
		return false
	}
}

// buildRoutesFromOverpass extracts bus routes and their ordered stops from a
// raw Overpass response. Only relations tagged route=bus are considered;
// routes with fewer than two resolvable stops are skipped as too sparse to
// be useful to a rider.
func buildRoutesFromOverpass(resp overpassResponse) []seedRoute {
	nodes := make(map[int64]overpassElement)
	var relations []overpassElement
	for _, el := range resp.Elements {
		switch el.Type {
		case "node":
			nodes[el.ID] = el
		case "relation":
			if el.Tags["route"] == "bus" {
				relations = append(relations, el)
			}
		}
	}

	var routes []seedRoute
	for _, rel := range relations {
		var stops []seedStop
		seen := make(map[int64]bool)
		for _, m := range rel.Members {
			if m.Type != "node" || !isStopRole(m.Role) || seen[m.Ref] {
				continue
			}
			node, ok := nodes[m.Ref]
			if !ok {
				continue
			}
			seen[m.Ref] = true
			name := node.Tags["name"]
			if name == "" {
				name = fmt.Sprintf("Stop %d", len(stops)+1)
			}
			stops = append(stops, seedStop{Seq: len(stops), Name: name, Lat: node.Lat, Lon: node.Lon})
		}
		if len(stops) < 2 {
			continue
		}
		name := rel.Tags["name"]
		if name == "" {
			name = fmt.Sprintf("Route %d", rel.ID)
		}
		routes = append(routes, seedRoute{ID: fmt.Sprintf("osm-%d", rel.ID), Name: name, Stops: stops})
	}
	return routes
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./cmd/seedroutes/... -v`
Expected: all 5 PASS.

- [ ] **Step 5: Commit**

```bash
git add cmd/seedroutes/routes.go cmd/seedroutes/routes_test.go
git commit -m "feat: add Overpass bus-route parsing logic"
```

---

### Task 6: OSM seed tool — HTTP fetch, DB writes, and running it against real Chandigarh data

**Files:**
- Create: `cmd/seedroutes/overpass.go`
- Create: `cmd/seedroutes/main.go`

**Interfaces:**
- Consumes: `buildRoutesFromOverpass`, `seedRoute`, `seedStop`, `overpassResponse` (Task 5); `db.New`, `db.Queries`, `db.UpsertRouteParams`, `db.InsertStopParams` (generated in Task 1).
- Produces: a one-off CLI (`go run ./cmd/seedroutes`) that populates `routes`/`stops` in the target database. Task 12+ (Android rider screens) and the final manual walkthrough consume the data it writes.

- [ ] **Step 1: Implement the Overpass HTTP client**

Create `cmd/seedroutes/overpass.go`:

```go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const overpassURL = "https://overpass-api.de/api/interpreter"

// fetchOverpassBusRoutes fetches every route=bus relation within city's
// administrative boundary, along with the tags of every node they
// reference (so stop names/coordinates are available without a second
// round trip).
func fetchOverpassBusRoutes(ctx context.Context, city string) (overpassResponse, error) {
	query := fmt.Sprintf(`[out:json][timeout:60];
area["name"="%s"]["boundary"="administrative"]->.a;
relation["route"="bus"](area.a);
out body;
>;
out body qt;`, city)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, overpassURL, strings.NewReader("data="+url.QueryEscape(query)))
	if err != nil {
		return overpassResponse{}, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return overpassResponse{}, fmt.Errorf("overpass request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return overpassResponse{}, fmt.Errorf("overpass returned %d: %s", resp.StatusCode, string(body))
	}

	var out overpassResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return overpassResponse{}, fmt.Errorf("decode overpass response: %w", err)
	}
	return out, nil
}
```

- [ ] **Step 2: Implement the CLI entry point**

Create `cmd/seedroutes/main.go`:

```go
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/transitpulse/backend/db"
)

func main() {
	ctx := context.Background()

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://postgres:postgres@localhost:5432/transitpulse?sslmode=disable"
	}
	city := os.Getenv("SEED_CITY")
	if city == "" {
		city = "Chandigarh"
	}

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		slog.Error("connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	queries := db.New(pool)

	slog.Info("fetching bus routes from OpenStreetMap", "city", city)
	resp, err := fetchOverpassBusRoutes(ctx, city)
	if err != nil {
		slog.Error("fetch overpass data", "error", err)
		os.Exit(1)
	}

	routes := buildRoutesFromOverpass(resp)
	if len(routes) == 0 {
		slog.Warn("no qualifying bus routes found", "city", city)
		return
	}

	seeded := 0
	for _, r := range routes {
		if err := seedRoute(ctx, queries, r); err != nil {
			slog.Error("seed route failed", "route", r.ID, "error", err)
			continue
		}
		seeded++
	}
	slog.Info("seeding complete", "routes_found", len(routes), "routes_seeded", seeded)
}

func seedRoute(ctx context.Context, queries *db.Queries, r seedRoute) error {
	if _, err := queries.UpsertRoute(ctx, db.UpsertRouteParams{ID: r.ID, Name: r.Name, Source: "osm"}); err != nil {
		return fmt.Errorf("upsert route: %w", err)
	}
	if err := queries.DeleteStopsForRoute(ctx, r.ID); err != nil {
		return fmt.Errorf("delete old stops: %w", err)
	}
	for _, s := range r.Stops {
		if err := queries.InsertStop(ctx, db.InsertStopParams{
			RouteID: r.ID, Seq: int32(s.Seq), Name: s.Name, Latitude: s.Lat, Longitude: s.Lon,
		}); err != nil {
			return fmt.Errorf("insert stop for route %s: %w", r.ID, err)
		}
	}
	return nil
}
```

- [ ] **Step 3: Build and run it against the real database**

Run:
```bash
go build ./...
go vet ./...
DATABASE_URL="postgres://postgres:postgres@localhost:5432/transitpulse?sslmode=disable" go run ./cmd/seedroutes
```
Expected: log line `seeding complete routes_found=N routes_seeded=N` with N > 0 (Chandigarh had 110 bus route relations in OSM as of this plan's writing — expect somewhere in that neighborhood after the <2-stop filter).

- [ ] **Step 4: Verify via the API**

Run: `curl -s localhost:8080/api/v1/routes | head -c 500` (with the server running per the README's run instructions)
Expected: a JSON array of `{"id":"osm-...","name":"..."}` objects with real Chandigarh route names.

- [ ] **Step 5: Commit**

```bash
git add cmd/seedroutes/overpass.go cmd/seedroutes/main.go
git commit -m "feat: add OSM route-seeding CLI tool"
```

---

### Task 7: Android — API models + `TrackerApi` additions for routes/stops/vehicle-positions

**Files:**
- Modify: `android/app/src/main/kotlin/com/transitpulse/drivertracker/data/api/ApiModels.kt`
- Modify: `android/app/src/main/kotlin/com/transitpulse/drivertracker/data/api/TrackerApi.kt`
- Test: `android/app/src/test/kotlin/com/transitpulse/drivertracker/data/api/TrackerApiTest.kt`

**Interfaces:**
- Consumes: existing `ApiFactory`, `TrackerApi` interface (unchanged base).
- Produces: `RouteDto(id: String, name: String)`, `StopDto(seq: Int, name: String, latitude: Double, longitude: Double)`, `VehiclePositionDto(vehicleId, tripId, latitude, longitude, bearing?, speed?, accuracy?, timestamp)`; `TrackerApi.routes()`, `TrackerApi.routeStops(routeId)`, `TrackerApi.vehiclePositions()`. Task 8 (`RouteRepository`) consumes all three.

- [ ] **Step 1: Write the failing MockWebServer tests**

Append to `TrackerApiTest.kt` (inside the `TrackerApiTest` class, alongside the existing `@Test` methods):

```kotlin
    @Test
    fun `routes parses id and name`() = runTest {
        server.enqueue(MockResponse().setBody("""[{"id":"osm-1","name":"Route 24"}]"""))
        val routes = api.routes()
        assertEquals(listOf(RouteDto("osm-1", "Route 24")), routes)
    }

    @Test
    fun `routeStops requests the path with route id and parses stops`() = runTest {
        server.enqueue(MockResponse().setBody("""[{"seq":0,"name":"Sector 17","latitude":30.7,"longitude":76.7}]"""))
        val stops = api.routeStops("osm-1")
        assertEquals("/api/v1/routes/osm-1/stops", server.takeRequest().path)
        assertEquals(listOf(StopDto(0, "Sector 17", 30.7, 76.7)), stops)
    }

    @Test
    fun `vehiclePositions parses fleet position list`() = runTest {
        server.enqueue(
            MockResponse().setBody(
                """[{"vehicle_id":"bus-1","trip_id":"osm-1","latitude":30.7,"longitude":76.7,"speed":8.5,"timestamp":1752566400}]""",
            ),
        )
        val positions = api.vehiclePositions()
        assertEquals(1, positions.size)
        assertEquals("bus-1", positions[0].vehicleId)
        assertEquals("osm-1", positions[0].tripId)
        assertEquals(8.5, positions[0].speed)
    }
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd android && ./gradlew :app:testDebugUnitTest --tests '*TrackerApiTest*'`
Expected: compile FAILURE (`RouteDto`, `StopDto`, `VehiclePositionDto` unresolved).

- [ ] **Step 3: Add the DTOs**

Append to `ApiModels.kt`:

```kotlin

@Serializable
data class RouteDto(val id: String, val name: String)

@Serializable
data class StopDto(val seq: Int, val name: String, val latitude: Double, val longitude: Double)

@Serializable
data class VehiclePositionDto(
    @SerialName("vehicle_id") val vehicleId: String,
    @SerialName("trip_id") val tripId: String,
    val latitude: Double,
    val longitude: Double,
    val bearing: Double? = null,
    val speed: Double? = null,
    val accuracy: Double? = null,
    val timestamp: Long,
)
```

- [ ] **Step 4: Add the API methods**

In `TrackerApi.kt`, add the import `retrofit2.http.Path` and these three methods to the interface:

```kotlin
    @GET("api/v1/routes")
    suspend fun routes(): List<RouteDto>

    @GET("api/v1/routes/{id}/stops")
    suspend fun routeStops(@Path("id") routeId: String): List<StopDto>

    @GET("api/v1/vehicle-positions")
    suspend fun vehiclePositions(): List<VehiclePositionDto>
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `./gradlew :app:testDebugUnitTest --tests '*TrackerApiTest*'`
Expected: all PASS (9 tests total: 6 existing + 3 new).

- [ ] **Step 6: Commit**

```bash
git add android/app/src/main/kotlin/com/transitpulse/drivertracker/data/api android/app/src/test
git commit -m "feat: add routes/stops/vehicle-positions API client"
```

---

### Task 8: Android — `RouteRepository`

**Files:**
- Create: `android/app/src/main/kotlin/com/transitpulse/drivertracker/data/RouteRepository.kt`
- Test: `android/app/src/test/kotlin/com/transitpulse/drivertracker/data/RouteRepositoryTest.kt`

**Interfaces:**
- Consumes: `TrackerApi.routes/routeStops/vehiclePositions` (Task 7), `mapHttpError` (`data/ApiError.kt`, existing).
- Produces: `RouteRepository(api: TrackerApi)` with `suspend fun routes(): Result<List<RouteDto>>`, `suspend fun stops(routeId: String): Result<List<StopDto>>`, `suspend fun vehiclePositions(): Result<List<VehiclePositionDto>>`. Tasks 10, 11, 14 all consume this.

- [ ] **Step 1: Write the failing tests**

Create `RouteRepositoryTest.kt`:

```kotlin
package com.transitpulse.drivertracker.data

import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import com.transitpulse.drivertracker.data.api.ApiFactory

class RouteRepositoryTest {
    @Test
    fun `routes returns parsed list on success`() = runTest {
        val server = MockWebServer().apply { start() }
        server.enqueue(MockResponse().setBody("""[{"id":"osm-1","name":"Route 24"}]"""))
        val repo = RouteRepository(ApiFactory { null }.create(server.url("/").toString()))

        val result = repo.routes()

        assertTrue(result.isSuccess)
        assertEquals("osm-1", result.getOrNull()?.first()?.id)
        server.shutdown()
    }

    @Test
    fun `stops returns parsed list on success`() = runTest {
        val server = MockWebServer().apply { start() }
        server.enqueue(MockResponse().setBody("""[{"seq":0,"name":"Sector 17","latitude":30.7,"longitude":76.7}]"""))
        val repo = RouteRepository(ApiFactory { null }.create(server.url("/").toString()))

        val result = repo.stops("osm-1")

        assertTrue(result.isSuccess)
        assertEquals("Sector 17", result.getOrNull()?.first()?.name)
        server.shutdown()
    }

    @Test
    fun `vehiclePositions maps network failure to ApiError`() = runTest {
        val server = MockWebServer().apply { start() }
        server.shutdown()
        val repo = RouteRepository(ApiFactory { null }.create(server.url("/").toString()))

        val result = repo.vehiclePositions()

        assertTrue(result.exceptionOrNull() is ApiError.Other)
    }
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `./gradlew :app:testDebugUnitTest --tests '*RouteRepositoryTest*'`
Expected: compile FAILURE (`RouteRepository` unresolved).

- [ ] **Step 3: Implement the repository**

Create `RouteRepository.kt`:

```kotlin
package com.transitpulse.drivertracker.data

import com.transitpulse.drivertracker.data.api.RouteDto
import com.transitpulse.drivertracker.data.api.StopDto
import com.transitpulse.drivertracker.data.api.TrackerApi
import com.transitpulse.drivertracker.data.api.VehiclePositionDto
import javax.inject.Inject

class RouteRepository @Inject constructor(private val api: TrackerApi) {
    suspend fun routes(): Result<List<RouteDto>> = try {
        Result.success(api.routes())
    } catch (e: Exception) {
        Result.failure(mapHttpError(e))
    }

    suspend fun stops(routeId: String): Result<List<StopDto>> = try {
        Result.success(api.routeStops(routeId))
    } catch (e: Exception) {
        Result.failure(mapHttpError(e))
    }

    suspend fun vehiclePositions(): Result<List<VehiclePositionDto>> = try {
        Result.success(api.vehiclePositions())
    } catch (e: Exception) {
        Result.failure(mapHttpError(e))
    }
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `./gradlew :app:testDebugUnitTest --tests '*RouteRepositoryTest*'`
Expected: all 3 PASS.

- [ ] **Step 5: Commit**

```bash
git add android/app/src/main/kotlin/com/transitpulse/drivertracker/data/RouteRepository.kt android/app/src/test/kotlin/com/transitpulse/drivertracker/data/RouteRepositoryTest.kt
git commit -m "feat: add RouteRepository"
```

---

### Task 9: Android — osmdroid dependency + map configuration

**Files:**
- Modify: `android/gradle/libs.versions.toml`
- Modify: `android/app/build.gradle.kts`
- Modify: `android/app/src/main/kotlin/com/transitpulse/drivertracker/TrackerApp.kt`

**Interfaces:**
- Produces: `libs.osmdroid.android` version-catalog alias available to the app module; osmdroid's `Configuration` initialized at process start (tile cache path + required user-agent) so `MapView` works correctly the first time it's created. Task 12 (`RiderTrackingScreen`) consumes the `MapView` class this dependency provides.

- [ ] **Step 1: Add the version catalog entry**

In `android/gradle/libs.versions.toml`, add to `[versions]`:
```toml
osmdroid = "6.1.20"
```
and to `[libraries]`:
```toml
osmdroid-android = { group = "org.osmdroid", name = "osmdroid-android", version.ref = "osmdroid" }
```

- [ ] **Step 2: Add the dependency**

In `android/app/build.gradle.kts`, add to the `dependencies` block (near `play.services.location`):
```kotlin
    implementation(libs.osmdroid.android)
```

- [ ] **Step 3: Initialize osmdroid at app startup**

Replace the contents of `TrackerApp.kt`:

```kotlin
package com.transitpulse.drivertracker

import android.app.Application
import dagger.hilt.android.HiltAndroidApp
import org.osmdroid.config.Configuration

@HiltAndroidApp
class TrackerApp : Application() {
    override fun onCreate() {
        super.onCreate()
        Configuration.getInstance().apply {
            userAgentValue = packageName
            osmdroidTileCache = cacheDir
        }
    }
}
```

(`osmdroidTileCache = cacheDir` keeps tile caching inside the app's own internal storage, avoiding any need for a storage permission on older API levels — not required on `minSdk 26` here, but keeps the setup permission-free either way. `userAgentValue` is required by OSM's tile server usage policy; requests without a distinct user agent can be blocked.)

- [ ] **Step 4: Verify it builds**

Run: `./gradlew :app:assembleDebug`
Expected: BUILD SUCCESSFUL. (osmdroid pulls in its own transitive dependencies; if resolution fails, apply the Global Constraints dependency-bump rule from the original driver-app plan — nearest stable version, don't downgrade AGP/Kotlin.)

- [ ] **Step 5: Commit**

```bash
git add android/gradle/libs.versions.toml android/app/build.gradle.kts android/app/src/main/kotlin/com/transitpulse/drivertracker/TrackerApp.kt
git commit -m "feat: add osmdroid and initialize map configuration"
```

---

### Task 10: Android — `RiderViewModel` (nearest-stop tracking logic)

**Files:**
- Create: `android/app/src/main/kotlin/com/transitpulse/drivertracker/ui/rider/RiderViewModel.kt`
- Test: `android/app/src/test/kotlin/com/transitpulse/drivertracker/ui/rider/RiderViewModelTest.kt`

**Interfaces:**
- Consumes: `RouteRepository` (Task 8), `StopDto`/`VehiclePositionDto` (Task 7).
- Produces: `RiderUiState(routeId, stops, vehiclePositions, nearestStopSeq, loading, error)`, `RiderViewModel.start(routeId: String)`, top-level `nearestStopSeq(stops, positions): Int?` and `haversineMeters(lat1, lon1, lat2, lon2): Double`. Task 12 (`RiderTrackingScreen`) consumes `RiderUiState`/`RiderViewModel`.

- [ ] **Step 1: Write the failing tests**

Create `RiderViewModelTest.kt`:

```kotlin
package com.transitpulse.drivertracker.ui.rider

import app.cash.turbine.test
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import com.transitpulse.drivertracker.data.RouteRepository
import com.transitpulse.drivertracker.data.api.ApiFactory

@OptIn(ExperimentalCoroutinesApi::class)
class RiderViewModelTest {
    private val dispatcher = StandardTestDispatcher()

    @Before
    fun setUp() = Dispatchers.setMain(dispatcher)

    @After
    fun tearDown() = Dispatchers.resetMain()

    @Test
    fun `start loads stops and highlights the nearest stop to the vehicle`() = runTest(dispatcher) {
        val server = MockWebServer().apply { start() }
        server.enqueue(
            MockResponse().setBody(
                """[{"seq":0,"name":"Sector 17","latitude":30.70,"longitude":76.70},
                    {"seq":1,"name":"PGI","latitude":30.75,"longitude":76.75}]""",
            ),
        )
        server.enqueue(
            MockResponse().setBody(
                """[{"vehicle_id":"bus-1","trip_id":"osm-1","latitude":30.701,"longitude":76.701,"timestamp":1000}]""",
            ),
        )
        val repo = RouteRepository(ApiFactory { null }.create(server.url("/").toString()))
        val vm = RiderViewModel(repo)

        vm.uiState.test {
            awaitItem() // initial state
            vm.start("osm-1")
            var state = awaitItem()
            while (state.loading || state.nearestStopSeq == null) state = awaitItem()
            assertEquals(0, state.nearestStopSeq)
            assertEquals(1, state.vehiclePositions.size)
            cancelAndIgnoreRemainingEvents()
        }
        server.shutdown()
    }

    @Test
    fun `start filters positions to the requested route`() = runTest(dispatcher) {
        val server = MockWebServer().apply { start() }
        server.enqueue(MockResponse().setBody("""[{"seq":0,"name":"Sector 17","latitude":30.70,"longitude":76.70}]"""))
        server.enqueue(
            MockResponse().setBody(
                """[{"vehicle_id":"bus-1","trip_id":"osm-1","latitude":30.70,"longitude":76.70,"timestamp":1000},
                    {"vehicle_id":"bus-2","trip_id":"osm-2","latitude":30.71,"longitude":76.71,"timestamp":1000}]""",
            ),
        )
        val repo = RouteRepository(ApiFactory { null }.create(server.url("/").toString()))
        val vm = RiderViewModel(repo)

        vm.uiState.test {
            awaitItem()
            vm.start("osm-1")
            var state = awaitItem()
            while (state.loading || state.vehiclePositions.isEmpty()) state = awaitItem()
            assertEquals(1, state.vehiclePositions.size)
            assertEquals("bus-1", state.vehiclePositions[0].vehicleId)
            cancelAndIgnoreRemainingEvents()
        }
        server.shutdown()
    }

    @Test
    fun `stops load failure sets the error flag`() = runTest(dispatcher) {
        val server = MockWebServer().apply { start() }
        server.shutdown()
        val repo = RouteRepository(ApiFactory { null }.create(server.url("/").toString()))
        val vm = RiderViewModel(repo)

        vm.uiState.test {
            awaitItem()
            vm.start("osm-1")
            var state = awaitItem()
            while (state.loading) state = awaitItem()
            assertTrue(state.error)
            cancelAndIgnoreRemainingEvents()
        }
    }

    @Test
    fun `haversineMeters returns near-zero for the same point and grows with distance`() {
        val same = haversineMeters(30.70, 76.70, 30.70, 76.70)
        val far = haversineMeters(30.70, 76.70, 30.75, 76.75)
        assertEquals(0.0, same, 0.01)
        assertTrue(far > same)
    }
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `./gradlew :app:testDebugUnitTest --tests '*RiderViewModelTest*'`
Expected: compile FAILURE (`RiderViewModel` unresolved).

- [ ] **Step 3: Implement `RiderViewModel`**

Create `RiderViewModel.kt`:

```kotlin
package com.transitpulse.drivertracker.ui.rider

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.transitpulse.drivertracker.data.RouteRepository
import com.transitpulse.drivertracker.data.api.StopDto
import com.transitpulse.drivertracker.data.api.VehiclePositionDto
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import javax.inject.Inject
import kotlin.math.atan2
import kotlin.math.cos
import kotlin.math.pow
import kotlin.math.sin
import kotlin.math.sqrt

data class RiderUiState(
    val routeId: String = "",
    val stops: List<StopDto> = emptyList(),
    val vehiclePositions: List<VehiclePositionDto> = emptyList(),
    val nearestStopSeq: Int? = null,
    val loading: Boolean = true,
    val error: Boolean = false,
)

private const val POLL_INTERVAL_MS = 10_000L

@HiltViewModel
class RiderViewModel @Inject constructor(
    private val repository: RouteRepository,
) : ViewModel() {
    private val _uiState = MutableStateFlow(RiderUiState())
    val uiState: StateFlow<RiderUiState> = _uiState.asStateFlow()
    private var pollJob: Job? = null

    /** Starts (or restarts, if the route changed) loading stops and polling
     * live positions for [routeId]. Safe to call repeatedly with the same
     * value (e.g. from a recomposition-triggered LaunchedEffect). */
    fun start(routeId: String) {
        if (_uiState.value.routeId == routeId) return
        pollJob?.cancel()
        _uiState.value = RiderUiState(routeId = routeId, loading = true)

        viewModelScope.launch {
            repository.stops(routeId).fold(
                onSuccess = { stops -> _uiState.update { it.copy(stops = stops, loading = false) } },
                onFailure = { _uiState.update { it.copy(loading = false, error = true) } },
            )
            refreshPositions(routeId)
        }
        pollJob = viewModelScope.launch {
            while (isActive) {
                delay(POLL_INTERVAL_MS)
                refreshPositions(routeId)
            }
        }
    }

    private suspend fun refreshPositions(routeId: String) {
        repository.vehiclePositions().onSuccess { positions ->
            val onRoute = positions.filter { it.tripId == routeId }
            _uiState.update { state ->
                state.copy(vehiclePositions = onRoute, nearestStopSeq = nearestStopSeq(state.stops, onRoute))
            }
        }
    }
}

internal fun nearestStopSeq(stops: List<StopDto>, positions: List<VehiclePositionDto>): Int? {
    val vehicle = positions.firstOrNull() ?: return null
    return stops.minByOrNull { haversineMeters(it.latitude, it.longitude, vehicle.latitude, vehicle.longitude) }?.seq
}

internal fun haversineMeters(lat1: Double, lon1: Double, lat2: Double, lon2: Double): Double {
    val earthRadiusMeters = 6_371_000.0
    val dLat = Math.toRadians(lat2 - lat1)
    val dLon = Math.toRadians(lon2 - lon1)
    val a = sin(dLat / 2).pow(2) + cos(Math.toRadians(lat1)) * cos(Math.toRadians(lat2)) * sin(dLon / 2).pow(2)
    val c = 2 * atan2(sqrt(a), sqrt(1 - a))
    return earthRadiusMeters * c
}
```

Note: the first `viewModelScope.launch` block resolves fully (stops load + one position fetch) with no `delay()` in its path at all — the 10-second cadence lives only in the separate `pollJob`. This is why the test can assert final state right after `start()` without needing to fast-forward virtual time past a `delay()` call.

- [ ] **Step 4: Run tests to verify they pass**

Run: `./gradlew :app:testDebugUnitTest --tests '*RiderViewModelTest*'`
Expected: all 4 PASS.

- [ ] **Step 5: Commit**

```bash
git add android/app/src/main/kotlin/com/transitpulse/drivertracker/ui/rider/RiderViewModel.kt android/app/src/test/kotlin/com/transitpulse/drivertracker/ui/rider/RiderViewModelTest.kt
git commit -m "feat: add RiderViewModel with nearest-stop tracking"
```

---

### Task 11: Android — `RiderRouteListViewModel`

**Files:**
- Create: `android/app/src/main/kotlin/com/transitpulse/drivertracker/ui/rider/RiderRouteListViewModel.kt`
- Test: `android/app/src/test/kotlin/com/transitpulse/drivertracker/ui/rider/RiderRouteListViewModelTest.kt`

**Interfaces:**
- Consumes: `RouteRepository` (Task 8).
- Produces: `RiderRoutesUiState` (sealed: `Loading`, `Loaded(routes)`, `Error(retry)`), `RiderRouteListViewModel` with `retry()`. Task 12 (`RiderRouteListScreen`) consumes this.

- [ ] **Step 1: Write the failing tests**

Create `RiderRouteListViewModelTest.kt`:

```kotlin
package com.transitpulse.drivertracker.ui.rider

import app.cash.turbine.test
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import com.transitpulse.drivertracker.data.RouteRepository
import com.transitpulse.drivertracker.data.api.ApiFactory

class RiderRouteListViewModelTest {
    @Test
    fun `loads routes on init`() = runTest {
        val server = MockWebServer().apply { start() }
        server.enqueue(MockResponse().setBody("""[{"id":"osm-1","name":"Route 24"}]"""))
        val vm = RiderRouteListViewModel(RouteRepository(ApiFactory { null }.create(server.url("/").toString())))

        vm.uiState.test {
            var state = awaitItem()
            while (state is RiderRoutesUiState.Loading) state = awaitItem()
            val loaded = state as RiderRoutesUiState.Loaded
            assertEquals(1, loaded.routes.size)
            assertEquals("osm-1", loaded.routes[0].id)
            cancelAndIgnoreRemainingEvents()
        }
        server.shutdown()
    }

    @Test
    fun `maps failure to error state`() = runTest {
        val server = MockWebServer().apply { start() }
        server.shutdown()
        val vm = RiderRouteListViewModel(RouteRepository(ApiFactory { null }.create(server.url("/").toString())))

        vm.uiState.test {
            var state = awaitItem()
            while (state is RiderRoutesUiState.Loading) state = awaitItem()
            assertTrue(state is RiderRoutesUiState.Error)
            cancelAndIgnoreRemainingEvents()
        }
    }
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `./gradlew :app:testDebugUnitTest --tests '*RiderRouteListViewModelTest*'`
Expected: compile FAILURE.

- [ ] **Step 3: Implement `RiderRouteListViewModel`**

Create `RiderRouteListViewModel.kt`:

```kotlin
package com.transitpulse.drivertracker.ui.rider

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.transitpulse.drivertracker.data.RouteRepository
import com.transitpulse.drivertracker.data.api.RouteDto
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import javax.inject.Inject

sealed interface RiderRoutesUiState {
    data object Loading : RiderRoutesUiState
    data class Loaded(val routes: List<RouteDto>) : RiderRoutesUiState
    data class Error(val retry: Boolean = true) : RiderRoutesUiState
}

@HiltViewModel
class RiderRouteListViewModel @Inject constructor(
    private val repository: RouteRepository,
) : ViewModel() {
    private val _uiState = MutableStateFlow<RiderRoutesUiState>(RiderRoutesUiState.Loading)
    val uiState: StateFlow<RiderRoutesUiState> = _uiState.asStateFlow()

    init { load() }

    fun retry() = load()

    private fun load() {
        _uiState.value = RiderRoutesUiState.Loading
        viewModelScope.launch {
            repository.routes().fold(
                onSuccess = { routes -> _uiState.value = RiderRoutesUiState.Loaded(routes) },
                onFailure = { _uiState.value = RiderRoutesUiState.Error() },
            )
        }
    }
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `./gradlew :app:testDebugUnitTest --tests '*RiderRouteListViewModelTest*'`
Expected: both PASS.

- [ ] **Step 5: Commit**

```bash
git add android/app/src/main/kotlin/com/transitpulse/drivertracker/ui/rider/RiderRouteListViewModel.kt android/app/src/test/kotlin/com/transitpulse/drivertracker/ui/rider/RiderRouteListViewModelTest.kt
git commit -m "feat: add RiderRouteListViewModel"
```

---

### Task 12: Android — rider screens (route list + map/stop tracking)

**Files:**
- Create: `android/app/src/main/kotlin/com/transitpulse/drivertracker/ui/rider/RiderRouteListScreen.kt`
- Create: `android/app/src/main/kotlin/com/transitpulse/drivertracker/ui/rider/RiderTrackingScreen.kt`

**Interfaces:**
- Consumes: `RiderRoutesUiState`/`RiderRouteListViewModel` (Task 11), `RiderUiState`/`RiderViewModel` (Task 10), `RouteDto`/`StopDto` (Task 7).
- Produces: `RiderRouteListScreen(onRouteSelected: (String) -> Unit)`, `RiderRouteListScreenContent(state, onRouteSelected, onRetry)`, `RiderTrackingScreen(routeId: String)`, `RiderTrackingScreenContent(state)`. Task 13 (`AppNav`) consumes `RiderRouteListScreen`/`RiderTrackingScreen`.

- [ ] **Step 1: Create `RiderRouteListScreen.kt`**

```kotlin
package com.transitpulse.drivertracker.ui.rider

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import com.transitpulse.drivertracker.R
import com.transitpulse.drivertracker.data.api.RouteDto

@Composable
fun RiderRouteListScreen(
    onRouteSelected: (String) -> Unit,
    viewModel: RiderRouteListViewModel = hiltViewModel(),
) {
    val state by viewModel.uiState.collectAsState()
    RiderRouteListScreenContent(state = state, onRouteSelected = onRouteSelected, onRetry = viewModel::retry)
}

@Composable
fun RiderRouteListScreenContent(
    state: RiderRoutesUiState,
    onRouteSelected: (String) -> Unit,
    onRetry: () -> Unit,
) {
    Scaffold { innerPadding ->
        Box(modifier = Modifier.fillMaxSize().padding(innerPadding).padding(16.dp)) {
            when (state) {
                is RiderRoutesUiState.Loading -> {
                    Column(
                        modifier = Modifier.fillMaxSize(),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.Center,
                    ) {
                        CircularProgressIndicator()
                        Text(stringResource(R.string.rider_routes_loading), modifier = Modifier.padding(top = 16.dp))
                    }
                }

                is RiderRoutesUiState.Loaded -> {
                    if (state.routes.isEmpty()) {
                        Column(
                            modifier = Modifier.fillMaxSize(),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.Center,
                        ) {
                            Text(stringResource(R.string.rider_routes_empty_title), style = MaterialTheme.typography.titleLarge)
                        }
                    } else {
                        Column(modifier = Modifier.fillMaxSize()) {
                            Text(stringResource(R.string.rider_routes_title), style = MaterialTheme.typography.headlineMedium)
                            LazyColumn(modifier = Modifier.padding(top = 16.dp)) {
                                items(state.routes, key = { it.id }) { route ->
                                    RouteRow(route = route, onClick = { onRouteSelected(route.id) })
                                }
                            }
                        }
                    }
                }

                is RiderRoutesUiState.Error -> {
                    Column(
                        modifier = Modifier.fillMaxSize(),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.Center,
                    ) {
                        Text(stringResource(R.string.rider_routes_error_message))
                        Button(
                            onClick = onRetry,
                            modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(top = 16.dp),
                        ) {
                            Text(stringResource(R.string.action_retry))
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun RouteRow(route: RouteDto, onClick: () -> Unit) {
    Card(
        onClick = onClick,
        modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(vertical = 4.dp),
    ) {
        Column(modifier = Modifier.padding(16.dp)) {
            Text(route.name, style = MaterialTheme.typography.titleMedium)
        }
    }
}
```

- [ ] **Step 2: Create `RiderTrackingScreen.kt`**

```kotlin
package com.transitpulse.drivertracker.ui.rider

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.hilt.navigation.compose.hiltViewModel
import com.transitpulse.drivertracker.R
import com.transitpulse.drivertracker.data.api.StopDto
import org.osmdroid.tileprovider.tilesource.TileSourceFactory
import org.osmdroid.util.GeoPoint
import org.osmdroid.views.MapView
import org.osmdroid.views.overlay.CopyrightOverlay
import org.osmdroid.views.overlay.Marker
import org.osmdroid.views.overlay.Polyline

@Composable
fun RiderTrackingScreen(routeId: String, viewModel: RiderViewModel = hiltViewModel()) {
    val state by viewModel.uiState.collectAsState()
    LaunchedEffect(routeId) { viewModel.start(routeId) }
    RiderTrackingScreenContent(state = state)
}

@Composable
fun RiderTrackingScreenContent(state: RiderUiState) {
    Scaffold { innerPadding ->
        Column(modifier = Modifier.fillMaxSize().padding(innerPadding)) {
            when {
                state.loading -> {
                    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        CircularProgressIndicator()
                    }
                }
                state.error -> {
                    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
                        Text(stringResource(R.string.rider_tracking_error_message))
                    }
                }
                else -> {
                    RiderMap(state = state, modifier = Modifier.fillMaxWidth().weight(1f))
                    if (state.vehiclePositions.isEmpty()) {
                        Text(
                            stringResource(R.string.rider_tracking_no_vehicles_message),
                            modifier = Modifier.padding(16.dp),
                        )
                    }
                    LazyColumn(modifier = Modifier.weight(1f)) {
                        items(state.stops, key = { it.seq }) { stop ->
                            StopRow(stop = stop, isNearest = stop.seq == state.nearestStopSeq)
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun RiderMap(state: RiderUiState, modifier: Modifier = Modifier) {
    val context = LocalContext.current
    AndroidView(
        modifier = modifier,
        factory = {
            MapView(context).apply {
                setTileSource(TileSourceFactory.MAPNIK)
                setMultiTouchControls(true)
                controller.setZoom(14.0)
            }
        },
        update = { mapView ->
            mapView.overlays.clear()
            mapView.overlays.add(CopyrightOverlay(context))
            if (state.stops.isNotEmpty()) {
                val points = state.stops.map { GeoPoint(it.latitude, it.longitude) }
                mapView.overlays.add(Polyline().apply { setPoints(points) })
                state.stops.forEach { stop ->
                    mapView.overlays.add(
                        Marker(mapView).apply {
                            position = GeoPoint(stop.latitude, stop.longitude)
                            title = stop.name
                        },
                    )
                }
                mapView.controller.setCenter(points[points.size / 2])
            }
            state.vehiclePositions.forEach { vehiclePosition ->
                mapView.overlays.add(
                    Marker(mapView).apply {
                        position = GeoPoint(vehiclePosition.latitude, vehiclePosition.longitude)
                        title = vehiclePosition.vehicleId
                    },
                )
            }
            mapView.invalidate()
        },
    )
}

@Composable
private fun StopRow(stop: StopDto, isNearest: Boolean) {
    Column(modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp)) {
        Text(
            text = stop.name,
            style = if (isNearest) MaterialTheme.typography.titleMedium else MaterialTheme.typography.bodyLarge,
            color = if (isNearest) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurface,
        )
    }
}
```

- [ ] **Step 3: Verify it compiles**

Run: `./gradlew :app:compileDebugKotlin`
Expected: BUILD SUCCESSFUL. (These screens aren't reachable from navigation yet — Task 13 wires them in — so this step only confirms the files themselves are valid Kotlin against the APIs from Tasks 7/8/9/10/11.)

- [ ] **Step 4: Commit**

```bash
git add android/app/src/main/kotlin/com/transitpulse/drivertracker/ui/rider/RiderRouteListScreen.kt android/app/src/main/kotlin/com/transitpulse/drivertracker/ui/rider/RiderTrackingScreen.kt
git commit -m "feat: add rider route list and map tracking screens"
```

---

### Task 13: Android — role-select screen + `AppNav` restructuring

**Files:**
- Create: `android/app/src/main/kotlin/com/transitpulse/drivertracker/ui/roleselect/RoleSelectScreen.kt`
- Modify: `android/app/src/main/kotlin/com/transitpulse/drivertracker/ui/AppNav.kt` (full replacement)

**Interfaces:**
- Consumes: `RiderRouteListScreen`, `RiderTrackingScreen` (Task 12); existing `LoginScreen`, `VehicleScreen`, `TripSetupScreen`, `TrackingScreen`.
- Produces: `Routes.ROLE_SELECT`, `Routes.RIDER_ROUTES`, `Routes.RIDER_TRACKING`, `Routes.riderTracking(routeId)`; `StartDestination.RoleSelect` as the new default when there's no session/active trip. This is the last Android task other tasks depend on — Task 14 only touches the driver's trip-setup screen, not navigation itself.

- [ ] **Step 1: Create `RoleSelectScreen.kt`**

```kotlin
package com.transitpulse.drivertracker.ui.roleselect

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.transitpulse.drivertracker.R

@Composable
fun RoleSelectScreen(onDriverSelected: () -> Unit, onUserSelected: () -> Unit) {
    Scaffold { innerPadding ->
        Column(
            modifier = Modifier.fillMaxSize().padding(innerPadding).padding(24.dp),
            verticalArrangement = Arrangement.Center,
        ) {
            Text(stringResource(R.string.role_select_title), style = MaterialTheme.typography.headlineMedium)
            Button(
                onClick = onDriverSelected,
                modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(top = 32.dp),
            ) {
                Text(stringResource(R.string.role_select_driver_button))
            }
            OutlinedButton(
                onClick = onUserSelected,
                modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(top = 16.dp),
            ) {
                Text(stringResource(R.string.role_select_user_button))
            }
        }
    }
}
```

- [ ] **Step 2: Replace `AppNav.kt`**

Replace the entire file contents:

```kotlin
package com.transitpulse.drivertracker.ui

import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.navigation.NavType
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import androidx.navigation.navArgument
import com.transitpulse.drivertracker.data.SessionStore
import com.transitpulse.drivertracker.data.TripStateStore
import com.transitpulse.drivertracker.ui.login.LoginScreen
import com.transitpulse.drivertracker.ui.rider.RiderRouteListScreen
import com.transitpulse.drivertracker.ui.rider.RiderTrackingScreen
import com.transitpulse.drivertracker.ui.roleselect.RoleSelectScreen
import com.transitpulse.drivertracker.ui.tracking.TrackingScreen
import com.transitpulse.drivertracker.ui.trip.TripSetupScreen
import com.transitpulse.drivertracker.ui.vehicles.VehicleScreen
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch
import javax.inject.Inject

object Routes {
    const val ROLE_SELECT = "role_select"
    const val LOGIN = "login"
    const val VEHICLES = "vehicles"
    const val TRIP_SETUP = "trip/{vehicleId}"
    const val TRACKING = "tracking"
    const val RIDER_ROUTES = "rider/routes"
    const val RIDER_TRACKING = "rider/{routeId}/track"

    fun tripSetup(vehicleId: String) = "trip/$vehicleId"
    fun riderTracking(routeId: String) = "rider/$routeId/track"
}

sealed interface StartDestination {
    data object RoleSelect : StartDestination
    data object Login : StartDestination
    data object Vehicles : StartDestination
    data object Tracking : StartDestination
}

@HiltViewModel
class AppNavViewModel @Inject constructor(
    sessionStore: SessionStore,
    private val tripStateStore: TripStateStore,
    private val clock: () -> Long,
) : ViewModel() {
    val startDestination: StateFlow<StartDestination?> =
        combine(sessionStore.session, tripStateStore.activeTrip) { session, activeTrip ->
            when {
                activeTrip != null -> StartDestination.Tracking
                session.hasFreshToken(clock()) -> StartDestination.Vehicles
                else -> StartDestination.RoleSelect
            }
        }.stateIn(viewModelScope, SharingStarted.Eagerly, null)

    // Re-authenticating from the tracking screen's "session expired" action
    // must return to tracking, not drop the driver back at vehicle
    // selection — the active trip is untouched by AUTH_EXPIRED.
    suspend fun hasActiveTrip(): Boolean = tripStateStore.activeTrip.first() != null
}

@Composable
fun AppNav(navViewModel: AppNavViewModel = hiltViewModel()) {
    val startDestination by navViewModel.startDestination.collectAsState()
    val resolved = startDestination ?: return

    val navController = rememberNavController()
    val startRoute = when (resolved) {
        StartDestination.RoleSelect -> Routes.ROLE_SELECT
        StartDestination.Login -> Routes.LOGIN
        StartDestination.Vehicles -> Routes.VEHICLES
        StartDestination.Tracking -> Routes.TRACKING
    }

    NavHost(navController = navController, startDestination = startRoute) {
        composable(Routes.ROLE_SELECT) {
            RoleSelectScreen(
                onDriverSelected = { navController.navigate(Routes.LOGIN) },
                onUserSelected = { navController.navigate(Routes.RIDER_ROUTES) },
            )
        }
        composable(Routes.LOGIN) {
            val scope = rememberCoroutineScope()
            LoginScreen(
                onLoggedIn = {
                    scope.launch {
                        val destination = if (navViewModel.hasActiveTrip()) Routes.TRACKING else Routes.VEHICLES
                        navController.navigate(destination) {
                            popUpTo(Routes.LOGIN) { inclusive = true }
                        }
                    }
                },
            )
        }
        composable(Routes.VEHICLES) {
            VehicleScreen(
                onVehicleSelected = { vehicleId ->
                    navController.navigate(Routes.tripSetup(vehicleId))
                },
            )
        }
        composable(
            Routes.TRIP_SETUP,
            arguments = listOf(navArgument("vehicleId") { type = NavType.StringType }),
        ) { backStackEntry ->
            val vehicleId = backStackEntry.arguments?.getString("vehicleId").orEmpty()
            TripSetupScreen(
                vehicleId = vehicleId,
                onTripStarted = {
                    navController.navigate(Routes.TRACKING) {
                        popUpTo(Routes.VEHICLES) { inclusive = true }
                    }
                },
            )
        }
        composable(Routes.TRACKING) {
            TrackingScreen(
                onTripEnded = {
                    navController.navigate(Routes.VEHICLES) {
                        popUpTo(Routes.TRACKING) { inclusive = true }
                    }
                },
                onSessionExpired = {
                    navController.navigate(Routes.LOGIN) {
                        popUpTo(Routes.TRACKING) { inclusive = true }
                    }
                },
            )
        }
        composable(Routes.RIDER_ROUTES) {
            RiderRouteListScreen(
                onRouteSelected = { routeId -> navController.navigate(Routes.riderTracking(routeId)) },
            )
        }
        composable(
            Routes.RIDER_TRACKING,
            arguments = listOf(navArgument("routeId") { type = NavType.StringType }),
        ) { backStackEntry ->
            val routeId = backStackEntry.arguments?.getString("routeId").orEmpty()
            RiderTrackingScreen(routeId = routeId)
        }
    }
}
```

The only functional change versus the existing file: the `else` branch of `startDestination`'s `when` now yields `StartDestination.RoleSelect` instead of `StartDestination.Login`, and `RoleSelect`/`RIDER_ROUTES`/`RIDER_TRACKING` are new. Everything else (driver flow, `hasActiveTrip()` re-auth handling) is unchanged.

- [ ] **Step 3: Verify it builds**

Run: `./gradlew :app:assembleDebug`
Expected: BUILD SUCCESSFUL.

- [ ] **Step 4: Commit**

```bash
git add android/app/src/main/kotlin/com/transitpulse/drivertracker/ui/roleselect android/app/src/main/kotlin/com/transitpulse/drivertracker/ui/AppNav.kt
git commit -m "feat: add role-select entry screen and rider nav routes"
```

---

### Task 14: Android — driver trip setup becomes a real-route picker

**Files:**
- Modify: `android/app/src/main/kotlin/com/transitpulse/drivertracker/ui/trip/TripSetupViewModel.kt` (full replacement)
- Modify: `android/app/src/main/kotlin/com/transitpulse/drivertracker/ui/trip/TripSetupScreen.kt` (full replacement)
- Modify: `android/app/src/test/kotlin/com/transitpulse/drivertracker/ui/ViewModelsTest.kt` (full replacement)

**Interfaces:**
- Consumes: `RouteRepository` (Task 8), `RouteDto` (Task 7).
- Produces: `TripSetupUiState.availableRoutes: List<RouteDto>` (new field; `routeId`/`serviceTripId`/`recentRoutes`/`loading`/`error` unchanged). No change to `TripSetupViewModel`'s public method signatures (`onRouteIdChange`, `onServiceTripIdChange`, `onStartTrip`) — only its constructor gains a `RouteRepository` parameter.

This task changes tested behavior: `TripSetupViewModel`'s `init` now also fires a `routeRepository.routes()` call. Every existing test that constructs a `TripSetupViewModel` against a `MockWebServer` must enqueue one extra response for that call, *before* whatever response the test's own scenario needs — MockWebServer serves enqueued responses strictly in the order requests arrive.

- [ ] **Step 1: Update `TripSetupUiState` and `TripSetupViewModel`**

Replace the entire contents of `TripSetupViewModel.kt`:

```kotlin
package com.transitpulse.drivertracker.ui.trip

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.transitpulse.drivertracker.data.ApiError
import com.transitpulse.drivertracker.data.RouteRepository
import com.transitpulse.drivertracker.data.TripRepository
import com.transitpulse.drivertracker.data.TripStateStore
import com.transitpulse.drivertracker.data.api.RouteDto
import com.transitpulse.drivertracker.service.ServiceController
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.launchIn
import kotlinx.coroutines.flow.onEach
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

enum class TripError { NOT_ASSIGNED, TRIP_ACTIVE, NETWORK, OTHER }

data class TripSetupUiState(
    val routeId: String = "",
    val serviceTripId: String = "",
    val recentRoutes: List<String> = emptyList(),
    val availableRoutes: List<RouteDto> = emptyList(),
    val loading: Boolean = false,
    val error: TripError? = null,
)

@HiltViewModel
class TripSetupViewModel @Inject constructor(
    private val tripRepository: TripRepository,
    private val tripStateStore: TripStateStore,
    private val serviceController: ServiceController,
    private val routeRepository: RouteRepository,
) : ViewModel() {
    private val _uiState = MutableStateFlow(TripSetupUiState())
    val uiState: StateFlow<TripSetupUiState> = _uiState.asStateFlow()

    init {
        tripStateStore.recentRoutes
            .onEach { routes -> _uiState.update { it.copy(recentRoutes = routes) } }
            .launchIn(viewModelScope)
        viewModelScope.launch {
            routeRepository.routes().onSuccess { routes ->
                _uiState.update { it.copy(availableRoutes = routes) }
            }
        }
    }

    fun onRouteIdChange(value: String) = _uiState.update { it.copy(routeId = value, error = null) }
    fun onServiceTripIdChange(value: String) = _uiState.update { it.copy(serviceTripId = value, error = null) }

    fun onStartTrip(vehicleId: String, onStarted: () -> Unit) {
        val state = _uiState.value
        if (state.routeId.isBlank()) {
            _uiState.update { it.copy(error = TripError.OTHER) }
            return
        }

        _uiState.update { it.copy(loading = true, error = null) }
        viewModelScope.launch {
            val result = tripRepository.start(vehicleId, state.routeId, state.serviceTripId)
            result.fold(
                onSuccess = {
                    _uiState.update { it.copy(loading = false) }
                    serviceController.startTracking()
                    onStarted()
                },
                onFailure = { error ->
                    val mapped = when (error) {
                        is ApiError.NotAssigned -> TripError.NOT_ASSIGNED
                        is ApiError.TripAlreadyActive -> TripError.TRIP_ACTIVE
                        is ApiError.Other -> if (error.msg == "network") TripError.NETWORK else TripError.OTHER
                        else -> TripError.OTHER
                    }
                    _uiState.update { it.copy(loading = false, error = mapped) }
                },
            )
        }
    }
}
```

- [ ] **Step 2: Replace `TripSetupScreen.kt`**

Replace the entire contents:

```kotlin
package com.transitpulse.drivertracker.ui.trip

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.hilt.navigation.compose.hiltViewModel
import com.transitpulse.drivertracker.R
import com.transitpulse.drivertracker.data.api.RouteDto
import com.transitpulse.drivertracker.ui.permissions.rememberPermissionFlow

data class TripSetupCallbacks(
    val onRouteIdChange: (String) -> Unit,
    val onServiceTripIdChange: (String) -> Unit,
    val onRecentRouteSelected: (String) -> Unit,
    val onStartTrip: () -> Unit,
)

@Composable
fun TripSetupScreen(
    vehicleId: String,
    onTripStarted: () -> Unit,
    viewModel: TripSetupViewModel = hiltViewModel(),
) {
    val state by viewModel.uiState.collectAsState()
    val permissionFlow = rememberPermissionFlow(onReady = { viewModel.onStartTrip(vehicleId, onTripStarted) })
    TripSetupScreenContent(
        state = state,
        callbacks = TripSetupCallbacks(
            onRouteIdChange = viewModel::onRouteIdChange,
            onServiceTripIdChange = viewModel::onServiceTripIdChange,
            onRecentRouteSelected = viewModel::onRouteIdChange,
            onStartTrip = permissionFlow::start,
        ),
    )
}

@Composable
fun TripSetupScreenContent(state: TripSetupUiState, callbacks: TripSetupCallbacks) {
    Scaffold { innerPadding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(innerPadding)
                .padding(24.dp)
                .verticalScroll(rememberScrollState()),
        ) {
            Text(stringResource(R.string.trip_setup_title), style = MaterialTheme.typography.headlineMedium)

            Text(
                stringResource(R.string.trip_setup_route_id_label),
                style = MaterialTheme.typography.labelLarge,
                modifier = Modifier.padding(top = 16.dp),
            )
            if (state.availableRoutes.isNotEmpty()) {
                LazyColumn(modifier = Modifier.heightIn(max = 240.dp).padding(top = 8.dp)) {
                    items(state.availableRoutes, key = { it.id }) { route ->
                        RouteOptionRow(
                            route = route,
                            selected = route.id == state.routeId,
                            onClick = { callbacks.onRouteIdChange(route.id) },
                        )
                    }
                }
            } else {
                OutlinedTextField(
                    value = state.routeId,
                    onValueChange = callbacks.onRouteIdChange,
                    label = { Text(stringResource(R.string.trip_setup_route_id_manual_label)) },
                    modifier = Modifier.fillMaxWidth().padding(top = 8.dp),
                )
            }

            OutlinedTextField(
                value = state.serviceTripId,
                onValueChange = callbacks.onServiceTripIdChange,
                label = { Text(stringResource(R.string.trip_setup_service_trip_id_label)) },
                modifier = Modifier.fillMaxWidth().padding(top = 16.dp),
            )

            if (state.recentRoutes.isNotEmpty()) {
                Text(
                    stringResource(R.string.trip_setup_recent_routes_label),
                    style = MaterialTheme.typography.labelLarge,
                    modifier = Modifier.padding(top = 16.dp),
                )
                LazyRow(modifier = Modifier.padding(top = 8.dp)) {
                    items(state.recentRoutes, key = { it }) { route ->
                        AssistChip(
                            onClick = { callbacks.onRecentRouteSelected(route) },
                            label = { Text(route) },
                            modifier = Modifier.padding(end = 8.dp),
                        )
                    }
                }
            }

            state.error?.let { error ->
                val message = when (error) {
                    TripError.NOT_ASSIGNED -> stringResource(R.string.trip_error_not_assigned)
                    TripError.TRIP_ACTIVE -> stringResource(R.string.trip_error_active)
                    TripError.NETWORK -> stringResource(R.string.trip_error_network)
                    TripError.OTHER -> stringResource(R.string.trip_error_other)
                }
                Text(
                    text = message,
                    color = MaterialTheme.colorScheme.error,
                    modifier = Modifier.padding(top = 12.dp),
                )
            }

            Button(
                onClick = callbacks.onStartTrip,
                enabled = !state.loading,
                modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(top = 24.dp),
            ) {
                Text(stringResource(R.string.trip_setup_start_button))
            }
        }
    }
}

@Composable
private fun RouteOptionRow(route: RouteDto, selected: Boolean, onClick: () -> Unit) {
    Card(
        onClick = onClick,
        modifier = Modifier.fillMaxWidth().heightIn(min = 64.dp).padding(vertical = 4.dp),
        colors = CardDefaults.cardColors(
            containerColor = if (selected) {
                MaterialTheme.colorScheme.primaryContainer
            } else {
                MaterialTheme.colorScheme.surface
            },
        ),
    ) {
        Column(modifier = Modifier.padding(16.dp)) {
            Text(route.name, style = MaterialTheme.typography.titleMedium)
        }
    }
}
```

When `availableRoutes` is empty (seed tool hasn't run against this backend, or the network call hasn't resolved yet), the screen falls back to the original free-text field — the driver is never blocked from starting a trip.

- [ ] **Step 3: Update `ViewModelsTest.kt` for the new constructor + init-time network call**

Replace the entire contents of `ViewModelsTest.kt`:

```kotlin
package com.transitpulse.drivertracker.ui

import app.cash.turbine.test
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import com.transitpulse.drivertracker.data.AuthRepository
import com.transitpulse.drivertracker.data.FakeSessionStore
import com.transitpulse.drivertracker.data.FakeTripStateStore
import com.transitpulse.drivertracker.data.RouteRepository
import com.transitpulse.drivertracker.data.TripRepository
import com.transitpulse.drivertracker.data.api.ApiFactory
import com.transitpulse.drivertracker.service.ServiceController
import com.transitpulse.drivertracker.ui.login.LoginError
import com.transitpulse.drivertracker.ui.login.LoginViewModel
import com.transitpulse.drivertracker.ui.trip.TripError
import com.transitpulse.drivertracker.ui.trip.TripSetupViewModel

private class FakeServiceController : ServiceController {
    var startCalls = 0
    var stopCalls = 0
    override fun startTracking() { startCalls++ }
    override fun stopTracking() { stopCalls++ }
}

@OptIn(ExperimentalCoroutinesApi::class)
class ViewModelsTest {
    private val dispatcher = StandardTestDispatcher()

    @Before
    fun setUp() = Dispatchers.setMain(dispatcher)

    @After
    fun tearDown() = Dispatchers.resetMain()

    @Test
    fun `login rejects blank fields without calling network`() = runTest(dispatcher) {
        val vm = LoginViewModel(AuthRepository(FakeSessionStore(), ApiFactory { null }, clock = { 0L }))
        vm.onServerUrlChange(""); vm.onEmailChange(""); vm.onPasswordChange("")
        var succeeded = false
        vm.onLogin { succeeded = true }
        dispatcher.scheduler.advanceUntilIdle()
        assertTrue(!succeeded)
        assertEquals(LoginError.OTHER, vm.uiState.value.error)
    }

    @Test
    fun `login success invokes callback`() = runTest(dispatcher) {
        val server = MockWebServer().apply { start() }
        server.enqueue(MockResponse().setBody("""{"token":"jwt"}"""))
        val vm = LoginViewModel(AuthRepository(FakeSessionStore(), ApiFactory { null }, clock = { 0L }))
        vm.onServerUrlChange(server.url("/").toString())
        vm.onEmailChange("d@example.com")
        vm.onPasswordChange("pw")
        var succeeded = false
        // The MockWebServer response resumes the login coroutine from a real
        // OkHttp thread, not from `dispatcher` — advanceUntilIdle() only
        // drains work already queued on the test scheduler and returns
        // immediately, so it can race ahead of that resumption. Observing
        // uiState via Turbine instead genuinely suspends/waits for it.
        vm.uiState.test {
            awaitItem() // initial state
            vm.onLogin { succeeded = true }
            var state = awaitItem()
            while (state.loading) state = awaitItem()
            cancelAndIgnoreRemainingEvents()
        }
        assertTrue(succeeded)
        server.shutdown()
    }

    @Test
    fun `trip setup maps 403 to NOT_ASSIGNED error`() = runTest(dispatcher) {
        val server = MockWebServer().apply { start() }
        server.enqueue(MockResponse().setBody("[]")) // routes() called from init
        server.enqueue(MockResponse().setResponseCode(403).setBody("""{"error":"not assigned"}"""))
        val store = FakeTripStateStore()
        val repo = TripRepository(ApiFactory { "jwt" }.create(server.url("/").toString()), store, clock = { 0L })
        val routeRepo = RouteRepository(ApiFactory { "jwt" }.create(server.url("/").toString()))
        val vm = TripSetupViewModel(repo, store, FakeServiceController(), routeRepo)
        vm.onRouteIdChange("5")
        vm.uiState.test {
            awaitItem() // initial state
            vm.onStartTrip("bus-1") { }
            var state = awaitItem()
            while (state.loading) state = awaitItem()
            cancelAndIgnoreRemainingEvents()
        }
        assertEquals(TripError.NOT_ASSIGNED, vm.uiState.value.error)
        server.shutdown()
    }

    @Test
    fun `trip setup exposes recent routes`() = runTest(dispatcher) {
        val store = FakeTripStateStore()
        store.addRecentRoute("12"); store.addRecentRoute("5")
        val server = MockWebServer().apply { start() }
        server.enqueue(MockResponse().setBody("[]")) // routes() called from init
        val repo = TripRepository(ApiFactory { "jwt" }.create(server.url("/").toString()), store, clock = { 0L })
        val routeRepo = RouteRepository(ApiFactory { "jwt" }.create(server.url("/").toString()))
        val vm = TripSetupViewModel(repo, store, FakeServiceController(), routeRepo)
        vm.uiState.test {
            var state = awaitItem()
            while (state.recentRoutes.isEmpty()) state = awaitItem()
            assertEquals(listOf("5", "12"), state.recentRoutes)
            cancelAndIgnoreRemainingEvents()
        }
        server.shutdown()
    }

    @Test
    fun `trip setup loads available routes`() = runTest(dispatcher) {
        val server = MockWebServer().apply { start() }
        server.enqueue(MockResponse().setBody("""[{"id":"osm-1","name":"Route 24"}]"""))
        val store = FakeTripStateStore()
        val repo = TripRepository(ApiFactory { "jwt" }.create(server.url("/").toString()), store, clock = { 0L })
        val routeRepo = RouteRepository(ApiFactory { "jwt" }.create(server.url("/").toString()))
        val vm = TripSetupViewModel(repo, store, FakeServiceController(), routeRepo)
        vm.uiState.test {
            var state = awaitItem()
            while (state.availableRoutes.isEmpty()) state = awaitItem()
            assertEquals("osm-1", state.availableRoutes[0].id)
            cancelAndIgnoreRemainingEvents()
        }
        server.shutdown()
    }
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd android && ./gradlew :app:testDebugUnitTest --tests '*ViewModelsTest*'`
Expected: all 5 PASS.

- [ ] **Step 5: Verify the full build still succeeds**

Run: `./gradlew :app:assembleDebug`
Expected: BUILD SUCCESSFUL.

- [ ] **Step 6: Commit**

```bash
git add android/app/src/main/kotlin/com/transitpulse/drivertracker/ui/trip android/app/src/test/kotlin/com/transitpulse/drivertracker/ui/ViewModelsTest.kt
git commit -m "feat: driver trip setup picks from real seeded routes"
```

---

### Task 15: Strings + polish audit

**Files:**
- Modify: `android/app/src/main/res/values/strings.xml`

**Interfaces:**
- Consumes: nothing new.
- Produces: every `stringResource(R.string.*)` reference added in Tasks 12–14 resolves to a real string. This is the last task before the final gate — no other task depends on it, but the build won't compile without it (unresolved `R.string.*` references are compile errors, not runtime crashes, in Compose).

- [ ] **Step 1: Add the new strings**

Append to `strings.xml`, just before the closing `</resources>` tag:

```xml

    <!-- Role select -->
    <string name="role_select_title">TransitPulse</string>
    <string name="role_select_driver_button">I\'m a driver</string>
    <string name="role_select_user_button">Track a bus</string>

    <!-- Rider: route list -->
    <string name="rider_routes_title">Choose a route</string>
    <string name="rider_routes_loading">Loading routes…</string>
    <string name="rider_routes_empty_title">No routes available yet</string>
    <string name="rider_routes_error_message">Couldn\'t load routes.</string>

    <!-- Rider: tracking -->
    <string name="rider_tracking_error_message">Couldn\'t load this route.</string>
    <string name="rider_tracking_no_vehicles_message">No buses currently tracked on this route.</string>

    <!-- Trip setup: manual route fallback (shown only when no routes are seeded yet) -->
    <string name="trip_setup_route_id_manual_label">Route ID</string>
```

- [ ] **Step 2: Run the hardcoded-string and RTL audits**

Run:
```bash
grep -rn 'Text(\s*"' app/src/main/kotlin --include='*.kt'
grep -rn 'Alignment.Left\|Alignment.Right\|paddingStart\s*=\s*0\|left\s*=\|right\s*=' app/src/main/kotlin
```
Expected: no matches (both commands print nothing). If either finds a hit introduced by Tasks 12–14, fix it in place — move the literal to `strings.xml`, or replace `left`/`right` with `start`/`end`.

- [ ] **Step 3: Verify it builds**

Run: `./gradlew :app:assembleDebug`
Expected: BUILD SUCCESSFUL.

- [ ] **Step 4: Commit**

```bash
git add android/app/src/main/res/values/strings.xml
git commit -m "feat: add rider/role-select strings"
```

---

### Task 16: Final gate — full build/test, seed real data, manual walkthrough

**Files:** none (verification only).

**Interfaces:** none — this task only runs what every prior task already built.

- [ ] **Step 1: Full backend gate**

From the project root:
```bash
go vet ./...
go test ./... -count=1
```
Expected: all green (backend gate from Tasks 1–6, unchanged existing tests, and the `cmd/seedroutes` package tests from Task 5).

- [ ] **Step 2: Full Android gate**

```bash
cd android
./gradlew :app:testDebugUnitTest
./gradlew :app:assembleDebug
```
Expected: BUILD SUCCESSFUL on both — the full existing driver-app test suite plus every test added in Tasks 7, 8, 10, 11, 14.

- [ ] **Step 3: Seed real Chandigarh data against the running backend**

With the backend running (`go run .` from the project root, same env vars as the existing README instructions):
```bash
DATABASE_URL="postgres://postgres:postgres@localhost:5432/transitpulse?sslmode=disable" go run ./cmd/seedroutes
curl -s localhost:8080/api/v1/routes | head -c 300
```
Expected: a non-empty JSON array of real route names.

- [ ] **Step 4: Manual walkthrough on the emulator**

Install the freshly built APK (`android/app/build/outputs/apk/debug/app-debug.apk`) on a running emulator/device and, with the seeded backend reachable at its configured URL:

1. Fresh install, no prior session → app opens directly to the role-select screen (not the login screen).
2. Tap **Track a bus** → route list loads with real Chandigarh route names → tap one → map renders with a polyline and stop markers, stop list appears below, OSM attribution visible on the map.
3. Separately, log in as a driver, start a trip picking one of the same seeded routes from the new picker (not free text), and confirm the tracking screen still behaves exactly as before (green "Tracking – Connected" banner, fixes-sent counter).
4. While that trip is active, return to the rider route list, open the same route the driver picked → the vehicle marker appears on the map and the nearest-stop highlight updates as the emulator's simulated GPS position changes (Extended Controls → Location, per the existing smoke-test doc).
5. End the driver's trip → rider's vehicle marker disappears once the position ages past the existing 2-minute staleness window (same behavior as the existing `vehicle-positions` endpoint, unchanged by this feature).

Expected: all five steps behave as described. Do not claim this step complete without actually running it — if no emulator/device is available, say so explicitly rather than assuming success from the build/test gates alone.

- [ ] **Step 5: Update `docs/android-smoke-test.md` and `README.md`**

Add a short "Rider view" section to `docs/android-smoke-test.md` covering steps 3–5 above (role select → route list → map, with the same driver-seeding curl commands the existing doc already has, plus the `go run ./cmd/seedroutes` step). Add a one-line mention of the rider view and the seed tool to `README.md`'s Android section.

- [ ] **Step 6: Commit**

```bash
git add docs/android-smoke-test.md README.md
git commit -m "docs: document the rider view and route-seeding tool"
```

---

## Self-Review

**Spec coverage:** data model (Task 1); OSM seeding (Tasks 5–6); public routes/stops endpoints (Tasks 2–4); driver route picker (Task 14); role-select entry + rider nav (Task 13); rider map + stop-by-stop with nearest-stop highlight, no ETA math (Tasks 10–12); osmdroid + OSM attribution (Task 9, `CopyrightOverlay` in Task 12); testing strategy — backend store/handler tests, Android `RiderViewModel`/`RouteRepository`/`TrackerApi` tests, manual walkthrough (all tasks + Task 16). No spec section without a task.

**Placeholder scan:** no TBD/TODO; every step has complete, runnable code — including the seed tool's Overpass parsing (unit-testable without network) and the exact `ViewModelsTest.kt` rewrite needed to keep existing driver tests green under the new constructor.

**Type consistency:** `RouteResponse{ID,Name}` / Android `RouteDto{id,name}` — matching JSON shape, no `@SerialName` needed (single-word fields). `StopResponse{Seq,Name,Latitude,Longitude}` / `StopDto{seq,name,latitude,longitude}` — same. `VehiclePositionResponse` (existing, unchanged) / new `VehiclePositionDto` — field names cross-checked against the existing `store_locations.go` struct. `RiderUiState`, `RiderRoutesUiState`, `TripSetupUiState.availableRoutes` field names used consistently between their defining task and every task that reads them (12, 13, 14).

