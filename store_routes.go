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

// RouteUpserter creates/updates a route and replaces its stop list. Used by
// the standalone seed tool and by tests; no HTTP handler calls it directly
// in v1 (routes are seeded offline, not managed via the API).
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
