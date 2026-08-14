package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/transitpulse/backend/db"
)

// TripResponse is the JSON shape returned to clients for a trip.
type TripResponse struct {
	ID            int64     `json:"id"`
	UserID        int64     `json:"user_id"`
	VehicleID     string    `json:"vehicle_id"`
	RouteID       string    `json:"route_id"`
	ServiceTripID string    `json:"service_trip_id"`
	Status        string    `json:"status"`
	StartTime     time.Time `json:"start_time"`
}

func toTripResponse(t db.Trip) TripResponse {
	return TripResponse{
		ID:            t.ID,
		UserID:        t.UserID,
		VehicleID:     t.VehicleID,
		RouteID:       t.RouteID,
		ServiceTripID: t.ServiceTripID,
		Status:        t.Status,
		StartTime:     pgTime(t.StartTime),
	}
}

// ErrTripAlreadyActive is returned by TripStarter when the driver already has
// an open trip.
var ErrTripAlreadyActive = errors.New("driver already has an active trip")

// TripStarter creates a new active trip for a driver.
type TripStarter interface {
	StartTrip(ctx context.Context, userID int64, vehicleID, routeID, serviceTripID string) (TripResponse, error)
}

// TripEnder closes a driver's active trip.
type TripEnder interface {
	EndTrip(ctx context.Context, tripID, userID int64) (TripResponse, error)
}

// ActiveTripGetter fetches a driver's currently open trip, if any.
type ActiveTripGetter interface {
	GetActiveTripForUser(ctx context.Context, userID int64) (TripResponse, bool, error)
}

// AssignmentCreator assigns a vehicle to a driver (admin-facing).
type AssignmentCreator interface {
	CreateAssignment(ctx context.Context, userID int64, vehicleID string) (db.UserVehicle, error)
}

func (s *Store) StartTrip(ctx context.Context, userID int64, vehicleID, routeID, serviceTripID string) (TripResponse, error) {
	t, err := s.queries.CreateTrip(ctx, db.CreateTripParams{
		UserID: userID, VehicleID: vehicleID, RouteID: routeID, ServiceTripID: serviceTripID,
	})
	if err != nil {
		if isUniqueViolation(err) {
			return TripResponse{}, ErrTripAlreadyActive
		}
		return TripResponse{}, fmt.Errorf("create trip: %w", err)
	}
	return toTripResponse(t), nil
}

func (s *Store) EndTrip(ctx context.Context, tripID, userID int64) (TripResponse, error) {
	t, err := s.queries.EndTrip(ctx, db.EndTripParams{ID: tripID, UserID: userID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TripResponse{}, ErrNotFound
		}
		return TripResponse{}, fmt.Errorf("end trip: %w", err)
	}
	return toTripResponse(t), nil
}

func (s *Store) GetActiveTripForUser(ctx context.Context, userID int64) (TripResponse, bool, error) {
	t, err := s.queries.GetActiveTripForUser(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TripResponse{}, false, nil
		}
		return TripResponse{}, false, fmt.Errorf("get active trip: %w", err)
	}
	return toTripResponse(t), true, nil
}

func (s *Store) CreateAssignment(ctx context.Context, userID int64, vehicleID string) (db.UserVehicle, error) {
	a, err := s.queries.CreateAssignment(ctx, db.CreateAssignmentParams{UserID: userID, VehicleID: vehicleID})
	if err != nil {
		return db.UserVehicle{}, fmt.Errorf("create assignment: %w", err)
	}
	return a, nil
}

var (
	_ TripStarter       = (*Store)(nil)
	_ TripEnder         = (*Store)(nil)
	_ ActiveTripGetter  = (*Store)(nil)
	_ AssignmentCreator = (*Store)(nil)
)
