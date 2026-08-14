package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"
)

// appStore is the full set of store capabilities the HTTP handlers depend
// on. main wires it to *Store; tests wire it to lightweight fakes.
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

const (
	locationReportMinGap = 5 * time.Second
	vehiclePositionStale = 2 * time.Minute
)

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func newMux(store appStore, secret []byte) *http.ServeMux {
	mux := http.NewServeMux()
	authMW := authMiddleware(secret)
	limiter := newPerDriverRateLimiter(locationReportMinGap)
	now := func() time.Time { return time.Now().UTC() }

	mux.Handle("POST /api/v1/auth/login", handleLogin(store, secret, now))
	mux.Handle("GET /api/v1/vehicles", authMW(handleListMyVehicles(store)))
	mux.Handle("POST /api/v1/trips/start", authMW(handleStartTrip(store, store)))
	mux.Handle("POST /api/v1/trips/end", authMW(handleEndTrip(store)))
	mux.Handle("POST /api/v1/locations", authMW(handlePostLocation(store, store, limiter, now)))
	mux.Handle("GET /api/v1/vehicle-positions", handleListVehiclePositions(store, vehiclePositionStale, now))
	mux.Handle("GET /api/v1/routes", handleListRoutes(store))
	mux.Handle("GET /api/v1/routes/{id}/stops", handleListRouteStops(store))

	mux.Handle("POST /api/v1/admin/users", authMW(requireAdmin(handleAdminCreateUser(store))))
	mux.Handle("POST /api/v1/admin/vehicles", authMW(requireAdmin(handleAdminUpsertVehicle(store))))
	mux.Handle("POST /api/v1/admin/assignments", authMW(requireAdmin(handleAdminCreateAssignment(store))))
	mux.Handle("GET /api/v1/admin/users/{id}/vehicles", authMW(requireAdmin(handleListUserVehicles(store))))

	return mux
}

// bootstrapAdmin ensures a first admin account exists so the deployed API is
// usable without direct database access, when ADMIN_EMAIL/ADMIN_PASSWORD are
// set in the environment.
func bootstrapAdmin(ctx context.Context, store *Store) error {
	email := os.Getenv("ADMIN_EMAIL")
	password := os.Getenv("ADMIN_PASSWORD")
	if email == "" || password == "" {
		return nil
	}
	if _, err := store.GetUserByEmail(ctx, email); err == nil {
		return nil
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}

	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	name := getEnv("ADMIN_NAME", "Admin")
	_, err = store.CreateUser(ctx, name, email, hash, "admin")
	if err != nil {
		return err
	}
	slog.Info("bootstrapped admin account", "email", email)
	return nil
}

func main() {
	ctx := context.Background()

	databaseURL := getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/transitpulse?sslmode=disable")
	port := getEnv("PORT", "8080")
	secret := getEnv("JWT_SECRET", "")
	if secret == "" {
		slog.Warn("JWT_SECRET not set; using an insecure development default")
		secret = "transitpulse-dev-secret-change-me"
	}

	store, err := NewStore(ctx, databaseURL)
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer store.Close()

	if err := bootstrapAdmin(ctx, store); err != nil {
		slog.Error("failed to bootstrap admin account", "error", err)
		os.Exit(1)
	}

	mux := newMux(store, []byte(secret))

	slog.Info("transitpulse backend listening", "port", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
