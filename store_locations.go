package main

import (
	"context"
	"fmt"
	"time"

	"github.com/transitpulse/backend/db"
)

// LocationReport is a single GPS fix ready to persist.
type LocationReport struct {
	TripID     int64
	VehicleID  string
	Latitude   float64
	Longitude  float64
	Bearing    *float64
	Speed      *float64
	Accuracy   *float64
	RecordedAt time.Time
}

// LocationRecorder appends a location fix to trip history and refreshes the
// vehicle's current-position cache.
type LocationRecorder interface {
	RecordLocation(ctx context.Context, r LocationReport, locationTripID string) error
}

// VehiclePositionResponse is the JSON shape for a vehicle's current position.
type VehiclePositionResponse struct {
	VehicleID string   `json:"vehicle_id"`
	TripID    string   `json:"trip_id"`
	Latitude  float64  `json:"latitude"`
	Longitude float64  `json:"longitude"`
	Bearing   *float64 `json:"bearing,omitempty"`
	Speed     *float64 `json:"speed,omitempty"`
	Accuracy  *float64 `json:"accuracy,omitempty"`
	Timestamp int64    `json:"timestamp"`
}

// VehiclePositionLister lists vehicles with a position at or after `since`.
type VehiclePositionLister interface {
	ListVehiclePositions(ctx context.Context, since time.Time) ([]VehiclePositionResponse, error)
}

func (s *Store) RecordLocation(ctx context.Context, r LocationReport, locationTripID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	q := s.queries.WithTx(tx)
	recordedAt := pgTimeToNow(r.RecordedAt)

	if err := q.InsertLocationPoint(ctx, db.InsertLocationPointParams{
		TripID: r.TripID, VehicleID: r.VehicleID,
		Latitude: r.Latitude, Longitude: r.Longitude,
		Bearing: r.Bearing, Speed: r.Speed, Accuracy: r.Accuracy,
		RecordedAt: recordedAt,
	}); err != nil {
		return fmt.Errorf("insert location point: %w", err)
	}

	if err := q.UpsertVehiclePosition(ctx, db.UpsertVehiclePositionParams{
		VehicleID: r.VehicleID, TripID: r.TripID, LocationTripID: locationTripID,
		Latitude: r.Latitude, Longitude: r.Longitude,
		Bearing: r.Bearing, Speed: r.Speed, Accuracy: r.Accuracy,
		RecordedAt: recordedAt,
	}); err != nil {
		return fmt.Errorf("upsert vehicle position: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit location report: %w", err)
	}
	return nil
}

func (s *Store) ListVehiclePositions(ctx context.Context, since time.Time) ([]VehiclePositionResponse, error) {
	rows, err := s.queries.ListVehiclePositions(ctx, pgTimeToNow(since))
	if err != nil {
		return nil, fmt.Errorf("list vehicle positions: %w", err)
	}
	out := make([]VehiclePositionResponse, 0, len(rows))
	for _, row := range rows {
		out = append(out, VehiclePositionResponse{
			VehicleID: row.VehicleID,
			TripID:    row.LocationTripID,
			Latitude:  row.Latitude,
			Longitude: row.Longitude,
			Bearing:   row.Bearing,
			Speed:     row.Speed,
			Accuracy:  row.Accuracy,
			Timestamp: pgTime(row.RecordedAt).Unix(),
		})
	}
	return out, nil
}

var (
	_ LocationRecorder      = (*Store)(nil)
	_ VehiclePositionLister = (*Store)(nil)
)
