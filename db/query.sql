-- name: CreateUser :one
INSERT INTO users (name, email, password_hash, role)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = $1;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: UpsertVehicle :one
INSERT INTO vehicles (id, label, agency_tag)
VALUES ($1, $2, $3)
ON CONFLICT (id) DO UPDATE
    SET label = excluded.label, agency_tag = excluded.agency_tag, active = TRUE, updated_at = now()
RETURNING *;

-- name: DeactivateVehicle :exec
UPDATE vehicles SET active = FALSE, updated_at = now() WHERE id = $1;

-- name: GetVehicle :one
SELECT * FROM vehicles WHERE id = $1;

-- name: ListActiveVehiclesByUser :many
-- Driver-facing: active vehicles assigned to a user. LIMIT is a safety bound, not pagination.
SELECT v.id, v.label, v.agency_tag, v.active, v.created_at, v.updated_at
FROM vehicles v
JOIN user_vehicles uv ON uv.vehicle_id = v.id
WHERE uv.user_id = $1 AND v.active = TRUE
ORDER BY v.label, v.id
LIMIT 1000;

-- name: CreateAssignment :one
INSERT INTO user_vehicles (user_id, vehicle_id)
VALUES ($1, $2)
ON CONFLICT (user_id, vehicle_id) DO UPDATE SET created_at = user_vehicles.created_at
RETURNING *;

-- name: IsVehicleAssignedAndActive :one
SELECT EXISTS (
    SELECT 1 FROM user_vehicles uv
    JOIN vehicles v ON v.id = uv.vehicle_id
    WHERE uv.user_id = $1 AND uv.vehicle_id = $2 AND v.active = TRUE
);

-- name: CreateTrip :one
INSERT INTO trips (user_id, vehicle_id, route_id, service_trip_id)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetActiveTripForUser :one
SELECT * FROM trips WHERE user_id = $1 AND status = 'active';

-- name: GetTripByID :one
SELECT * FROM trips WHERE id = $1;

-- name: EndTrip :one
UPDATE trips
SET status = 'ended', end_time = now(), updated_at = now()
WHERE id = $1 AND user_id = $2 AND status = 'active'
RETURNING *;

-- name: InsertLocationPoint :exec
INSERT INTO location_points (trip_id, vehicle_id, latitude, longitude, bearing, speed, accuracy, recorded_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: UpsertVehiclePosition :exec
INSERT INTO vehicle_positions (vehicle_id, trip_id, location_trip_id, latitude, longitude, bearing, speed, accuracy, recorded_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now())
ON CONFLICT (vehicle_id) DO UPDATE
    SET trip_id = excluded.trip_id,
        location_trip_id = excluded.location_trip_id,
        latitude = excluded.latitude,
        longitude = excluded.longitude,
        bearing = excluded.bearing,
        speed = excluded.speed,
        accuracy = excluded.accuracy,
        recorded_at = excluded.recorded_at,
        updated_at = now();

-- name: ListVehiclePositions :many
SELECT * FROM vehicle_positions WHERE recorded_at >= $1 ORDER BY vehicle_id;

-- name: DeleteVehiclePosition :exec
DELETE FROM vehicle_positions WHERE vehicle_id = $1;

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
