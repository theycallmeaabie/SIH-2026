# TransitPulse

TransitPulse is a public transit tracking system with two sides in one
Android app: drivers log in, select a vehicle, start a trip, and report
their live location; riders — no account needed — pick a real bus route and
watch it move on a map with a stop-by-stop list. Backed by a standalone Go
API.

## Backend (Go)

**Stack:** Go, pgx, sqlc, PostgreSQL, standard-library `net/http` routing, JWT auth.

### Setup

```bash
# Postgres, via docker compose...
docker compose up -d
# ...or point DATABASE_URL at any existing Postgres instance.

psql "$DATABASE_URL" -f db/schema.sql
```

### Run

```bash
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/transitpulse?sslmode=disable"
export JWT_SECRET="a-long-random-secret"
export ADMIN_EMAIL="admin@example.com"       # optional: bootstraps a first admin
export ADMIN_PASSWORD="admin-pass-123"       # on startup if unset it's skipped
go run .
```

Listens on `:8080` (override with `PORT`).

### Test

```bash
go vet ./...
go test ./...
```

Store-layer tests hit a real database — point `TEST_DATABASE_URL` at a
scratch database (defaults to
`postgres://postgres:postgres@localhost:5432/transitpulse_test?sslmode=disable`)
and apply `db/schema.sql` to it first.

### API surface

- `POST /api/v1/auth/login`
- `GET /api/v1/vehicles` — driver's own active, assigned vehicles
- `POST /api/v1/trips/start`, `POST /api/v1/trips/end`
- `POST /api/v1/locations`
- `GET /api/v1/vehicle-positions` — public, current-position feed
- `GET /api/v1/routes`, `GET /api/v1/routes/{id}/stops` — public, route/stop data for the rider view
- `POST /api/v1/admin/users`, `POST /api/v1/admin/vehicles`, `POST /api/v1/admin/assignments`, `GET /api/v1/admin/users/{id}/vehicles` — admin-role only

### Seeding real route data

`routes`/`stops` start empty. Seed real Chandigarh bus routes from
OpenStreetMap (one-off, safe to re-run):

```bash
DATABASE_URL="postgres://postgres:postgres@localhost:5432/transitpulse?sslmode=disable" go run ./cmd/seedroutes
```

### sqlc

Query definitions live in `db/query.sql`; regenerate `db/query.sql.go` /
`db/models.go` after editing them:

```bash
sqlc generate
```

## Android app

**Location:** [`android/`](android/)
**Stack:** Kotlin, Jetpack Compose (Material 3), Hilt, Retrofit/OkHttp/kotlinx.serialization, Play Services FusedLocationProvider, osmdroid, Jetpack DataStore.
**SDK:** `minSdk 26`, `targetSdk 36`, Java 17.

A single app, split by a role-select screen at launch: **I'm a driver**
(login required) leads to the existing tracking flow; **Track a bus** (no
login) leads to the public rider map + stop-by-stop view.

### Build

```bash
cd android
./gradlew :app:assembleDebug
```

### Test

```bash
cd android
./gradlew :app:testDebugUnitTest
./gradlew :app:connectedDebugAndroidTest   # requires a running emulator/device
```

### Manual end-to-end verification

See [docs/android-smoke-test.md](docs/android-smoke-test.md) for the full
login → trip → live-location → end-trip walkthrough against a local backend.
