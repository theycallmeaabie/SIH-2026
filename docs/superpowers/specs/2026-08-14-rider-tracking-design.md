# Rider Tracking (Public User View) — Design

**Status:** Approved, proceeding to implementation.
**Scope:** Add a public, no-login "rider" experience to the existing TransitPulse Android app, backed by real Chandigarh bus route/stop data sourced from OpenStreetMap.

## Goal

The existing app only serves drivers. Add a second entry path for the general public: pick a real bus route, see the live vehicle position on a map, and see a stop-by-stop list highlighting which stop the vehicle is nearest to. No account needed.

## Non-goals (v1)

- No GTFS-realtime protocol, no full GTFS static model (calendars, agencies, trip-level `stop_times`). Just enough structure: routes, and an ordered list of stops per route.
- No ETA / time-to-arrival estimates. Only "nearest stop by distance," matching the same YAGNI call made on the driver side (duration shipped, distance deferred).
- No live route polyline editing or admin UI for routes/stops — seeded once from OSM, read-only via the API.
- No rider accounts, favorites, or notifications.

## Data model (backend)

Two new tables, additive to the existing schema (`db/schema.sql`):

```sql
CREATE TABLE routes (
    id         TEXT PRIMARY KEY,      -- e.g. "osm-relation-12345" or a short slug
    name       TEXT NOT NULL,         -- e.g. "Route 24: Sector 17 - PGI"
    source     TEXT NOT NULL DEFAULT 'osm',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE stops (
    id         BIGSERIAL PRIMARY KEY,
    route_id   TEXT NOT NULL REFERENCES routes(id) ON DELETE CASCADE,
    seq        INT NOT NULL,          -- 0-based order along the route
    name       TEXT NOT NULL,
    latitude   DOUBLE PRECISION NOT NULL,
    longitude  DOUBLE PRECISION NOT NULL,
    UNIQUE (route_id, seq)
);
```

`trips.route_id` (existing column, free text today) starts being populated from `routes.id` going forward — not a foreign key migration for old rows, just a behavior change for new trips (see Driver-side change below).

## OSM data seeding

One-time Go command (`cmd/seedroutes/main.go`, run manually, not part of the server binary) that:

1. Queries the Overpass API for `relation["route"="bus"]` within Chandigarh's administrative boundary.
2. For each relation, extracts ordered `stop`/`platform` member nodes (falls back to way-node order if explicit stop roles are sparse) and their names/coordinates.
3. Upserts one `routes` row and its ordered `stops` rows per relation.

This is a data-loading utility, not a live dependency — the running backend never calls Overpass. Re-run manually to refresh.

## Backend API additions

Both public (no auth), same pattern as the existing `GET /api/v1/vehicle-positions`:

- `GET /api/v1/routes` → `[{"id","name"}]`
- `GET /api/v1/routes/{id}/stops` → `[{"seq","name","latitude","longitude"}]`, ordered by `seq`

Store layer: `RouteLister` (`ListRoutes`) and `StopLister` (`ListStopsByRoute`) interfaces, added to `appStore`, following the exact pattern already used for `DriverVehicleLister` etc. Handler tests mirror the existing stub-store style.

## Driver-side change

`TripSetupScreen`'s free-text Route ID field becomes a picker (same visual affordance as the existing "recent routes" chips, but sourced from `GET /api/v1/routes` instead of local recent-route history). `TripSetupViewModel` gains a `routes: List<RouteDto>` load-on-init, same pattern as `VehicleViewModel`. The manually-typed service-trip-id field is untouched.

## App navigation change

New start screen, `Routes.ROLE_SELECT`, becomes the actual start destination shown before any auth/tracking-state decision:

- **Driver** button → existing `AppNavViewModel.startDestination` logic (login / vehicles / tracking) runs exactly as today.
- **User** button → `Routes.RIDER_ROUTE_LIST` (no auth check at all).

Existing driver flow (login → vehicles → trip setup → tracking) is otherwise unchanged.

## Rider UI (new)

Two new screens, `ui/rider/`:

- **RiderRouteListScreen**: loads `GET /api/v1/routes`, shows a list, tap navigates to `rider/{routeId}`.
- **RiderTrackingScreen**: loads `GET /api/v1/routes/{id}/stops` once, then polls `GET /api/v1/vehicle-positions` every 10s (matches the driver's report interval) filtered client-side to positions whose `trip_id` matches routes the rider is watching. Renders:
  - osmdroid `MapView` with a stop marker per stop, a polyline connecting them in `seq` order, and a vehicle marker at the latest reported position (or several, if multiple drivers are on the same route).
  - Below the map, the ordered stop list; the stop nearest the vehicle's current position (haversine distance) is highlighted.
- No vehicle currently reporting on that route → empty state ("No buses currently tracked on this route"), not an error.

`RiderViewModel` is the only new ViewModel; it owns the polling loop (a `while(isActive) { fetch(); delay(10_000) }` inside `viewModelScope`, cancelled automatically on screen exit — same lifecycle-safety property `TrackingRepository`/`TripReporter` already have).

## Dependencies

- `osmdroid-android` (new Android dependency, added to the version catalog).
- No new Go dependencies — Overpass is called only from the one-off seed command via `net/http`.

## Testing

- Backend: store tests for `ListRoutes`/`ListStopsByRoute` against the real test DB (same `newTestStore`/`cleanupAllTables` pattern), handler tests with stub stores (same pattern as `driver_vehicle_handlers_test.go`).
- Android: `RiderViewModel` unit test (fake routes/stops/positions, verify nearest-stop selection logic with a few synthetic coordinate cases) using MockWebServer, same style as existing ViewModel tests. Map rendering itself isn't unit-tested (same reasoning as the driver's `LocationTrackingService` — framework glue, verified manually).
- Manual verification: run the seed command against the real Chandigarh OSM data, confirm routes/stops appear via curl, then walk the app UI on the emulator (role select → User → pick a real route → confirm stops render → run a driver trip on that same route id → confirm the rider screen shows the moving vehicle and correct nearest-stop highlight).
