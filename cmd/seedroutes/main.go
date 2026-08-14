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
		if err := persistRoute(ctx, queries, r); err != nil {
			slog.Error("seed route failed", "route", r.ID, "error", err)
			continue
		}
		seeded++
	}
	slog.Info("seeding complete", "routes_found", len(routes), "routes_seeded", seeded)
}

func persistRoute(ctx context.Context, queries *db.Queries, r seedRoute) error {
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
