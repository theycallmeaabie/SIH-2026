# TransitPulse Driver — Android Smoke Test

Manual end-to-end verification for the driver tracking flow: login → vehicle
selection → trip setup → permissions → foreground tracking → end trip.

Commands below were run against this repository's actual backend contract.
The Postgres step shows both the `docker compose` path and the native-service
path; this repo's own verification used a local Postgres 17 Windows service
(no Docker available in that environment), so treat the `docker compose`
path as the standard path for machines that have Docker installed.

## Prerequisites

- Go 1.23+
- PostgreSQL 16+, reachable at the URL you'll put in `DATABASE_URL`
- Java 17 (JDK)
- Android SDK: platform 36, build-tools 36.0.0, platform-tools
- An Android emulator or device running API 34+ (for the foreground-service-type and battery-optimization checks); API 26+ is the app's floor
- `curl` and `psql` on your PATH (or the Postgres install's `psql.exe`)

## 1. Start Postgres

Docker path:

```bash
docker compose up -d
```

Native-service path (what this repo verified):

```bash
# Postgres already running as a local service; just create the databases:
psql -U postgres -h localhost -c "CREATE DATABASE transitpulse;"
```

Apply the schema:

```bash
psql -U postgres -h localhost -d transitpulse -f db/schema.sql
```

## 2. Start the backend

```bash
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/transitpulse?sslmode=disable"
export JWT_SECRET="a-long-random-dev-secret"
export ADMIN_EMAIL="admin@example.com"
export ADMIN_PASSWORD="admin-pass-123"
go run .
```

The server logs `bootstrapped admin account` on first run and listens on
`:8080`.

## 3. Seed a driver, a vehicle, and an assignment

Log in as the bootstrapped admin and capture the token:

```bash
ADMIN_TOKEN=$(curl -s -X POST localhost:8080/api/v1/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"admin@example.com","password":"admin-pass-123"}' | jq -r .token)
```

Create the driver:

```bash
curl -s -X POST localhost:8080/api/v1/admin/users \
  -H "Authorization: Bearer $ADMIN_TOKEN" -H 'Content-Type: application/json' \
  -d '{"name":"Driver One","email":"driver@example.com","password":"driver-pass-123","role":"driver"}'
```

Note the returned `id` (driver user id) — call it `DRIVER_ID`.

Create the vehicle:

```bash
curl -s -X POST localhost:8080/api/v1/admin/vehicles \
  -H "Authorization: Bearer $ADMIN_TOKEN" -H 'Content-Type: application/json' \
  -d '{"id":"bus-1","label":"Bus 1","agency_tag":"demo"}'
```

Assign the vehicle to the driver:

```bash
curl -s -X POST localhost:8080/api/v1/admin/assignments \
  -H "Authorization: Bearer $ADMIN_TOKEN" -H 'Content-Type: application/json' \
  -d "{\"user_id\":$DRIVER_ID,\"vehicle_id\":\"bus-1\"}"
```

## 4. Build and install the Android app

```bash
cd android
./gradlew :app:assembleDebug
adb install -r app/build/outputs/apk/debug/app-debug.apk
```

## 5. Configure the emulator

- Launch an API 34+ AVD.
- The backend on your host machine is reachable from the emulator at
  `http://10.0.2.2:8080/` — use this as the server URL in the app.

## 6. Log in and start a trip

1. Open the app. On the login screen, enter:
   - Server URL: `http://10.0.2.2:8080/`
   - Email: `driver@example.com`
   - Password: `driver-pass-123`
2. Tap **Log in**. Since only one vehicle is assigned, the app auto-advances
   past vehicle selection straight to trip setup.
3. Enter a route ID (e.g. `5`) and tap **Start trip**.
4. Work through the permission sequence in order: location (fine + coarse),
   background location, notifications (API 33+), battery optimization,
   device location-services check.
5. Expect: trip starts, the tracking screen appears with a green "Tracking –
   Connected" banner, and a persistent notification appears in the shade.

## 7. Verify live location reporting

In the emulator's extended controls (**...** → **Location**), either set a
single point repeatedly or play a GPS route.

Every ~10 seconds, poll the public position endpoint and confirm the
coordinates move:

```bash
watch -n 5 curl -s "localhost:8080/api/v1/vehicle-positions"
```

Expect one JSON object for `bus-1` whose `latitude`/`longitude`/`timestamp`
advance roughly every 10 seconds, matching the tracking screen's "Locations
sent" counter incrementing.

## 8. Verify network-loss handling

1. In the emulator, enable airplane mode (or disable network in extended
   controls).
2. Expect: the tracking screen banner turns red, "No connection".
3. Re-enable network.
4. Expect: the banner returns to green "Tracking – Connected" within one
   reporting interval.

## 9. Verify backgrounding

1. Press Home (or swipe the app to recents) without force-stopping it.
2. Expect: the tracking notification persists in the shade.
3. Continue polling `GET /api/v1/vehicle-positions` — fixes should keep
   arriving if background location was granted during the permission
   sequence. If background location was declined, tracking will pause after
   the process is evicted; reopening the app resumes it.

## 10. End the trip

1. Return to the app (tracking screen) and tap **End trip**.
2. Confirm in the dialog.
3. Expect: the app returns to the vehicle list, the notification disappears,
   and the service stops.

Verify server-side the trip is closed:

```bash
psql -U postgres -h localhost -d transitpulse -c \
  "SELECT id, status, end_time FROM trips WHERE vehicle_id = 'bus-1' ORDER BY id DESC LIMIT 1;"
```

Expect `status = 'ended'` with a non-null `end_time`. `GET
/api/v1/vehicle-positions` stops returning `bus-1` once its last report falls
outside the endpoint's 2-minute staleness window.

## Rider view (public, no login)

The rider side lets the general public watch real Chandigarh bus routes on a
map with no account needed. It needs real route/stop data seeded once.

### 1. Seed real Chandigarh route data

With the backend running:

```bash
DATABASE_URL="postgres://postgres:postgres@localhost:5432/transitpulse?sslmode=disable" go run ./cmd/seedroutes
```

This fetches every `route=bus` relation for Chandigarh from OpenStreetMap's
Overpass API (real road-following paths and stop sequences) and stores them
in the `routes`/`stops` tables. Expect a log line like `seeding complete
routes_found=110 routes_seeded=110`. Re-running is safe — it replaces each
route's stops rather than duplicating them.

Verify:

```bash
curl -s localhost:8080/api/v1/routes | head -c 300
```

Expect real route names, e.g. `"Bus 1: Mani Majra => New Maloya Colony"`.

### 2. Walk the rider flow

1. Fresh install (or clear app data: `adb shell pm clear com.transitpulse.drivertracker`), open the app.
2. Expect: the app opens directly to a **role-select** screen ("I'm a driver" / "Track a bus") — not the driver login screen, since there's no session yet.
3. Tap **Track a bus** (no login prompt). Expect: a scrollable list of real Chandigarh routes.
4. Tap any route. Expect: a map showing the actual road-following route line, a marker per stop, an OpenStreetMap attribution overlay, and a stop-by-stop list below the map. With no driver currently on that route, expect the "No buses currently tracked on this route" message and no vehicle marker.
5. Separately, log in as a driver (**I'm a driver** from role-select) and start a trip, picking the **same route** from the trip setup screen's route picker (real routes now, not free text — seeding in step 1 replaces the manual-entry fallback with this list).
6. Return to the rider route list, open the same route. Expect: within ~10s, a vehicle marker appears on the map at the driver's current (simulated) position, and the stop-by-stop list highlights whichever stop is nearest that position.
7. End the driver's trip. Expect: the rider's vehicle marker disappears once the last report ages past the 2-minute staleness window — the same behavior as the existing `vehicle-positions` endpoint, unchanged by the rider feature.
