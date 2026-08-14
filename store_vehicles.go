package main

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/transitpulse/backend/db"
)

// VehicleResponse is the JSON shape returned to clients for a vehicle.
type VehicleResponse struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	AgencyTag string    `json:"agency_tag"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toVehicleResponse(id, label, agencyTag string, active bool, createdAt, updatedAt pgtype.Timestamptz) VehicleResponse {
	return VehicleResponse{
		ID:        id,
		Label:     label,
		AgencyTag: agencyTag,
		Active:    active,
		CreatedAt: pgTime(createdAt),
		UpdatedAt: pgTime(updatedAt),
	}
}

// VehicleUpserter creates or reactivates a vehicle (admin-facing).
type VehicleUpserter interface {
	UpsertVehicle(ctx context.Context, id, label, agencyTag string) (VehicleResponse, error)
}

// VehicleDeactivator marks a vehicle inactive (admin-facing).
type VehicleDeactivator interface {
	DeactivateVehicle(ctx context.Context, id string) error
}

// VehicleChecker verifies a vehicle is assigned to a user and currently active,
// used to gate trip start.
type VehicleChecker interface {
	IsVehicleAssignedAndActive(ctx context.Context, userID int64, vehicleID string) (bool, error)
}

// DriverVehicleLister lists the active vehicles assigned to a driver.
type DriverVehicleLister interface {
	ListActiveVehiclesByUser(ctx context.Context, userID int64) ([]VehicleResponse, error)
}

func (s *Store) UpsertVehicle(ctx context.Context, id, label, agencyTag string) (VehicleResponse, error) {
	v, err := s.queries.UpsertVehicle(ctx, db.UpsertVehicleParams{ID: id, Label: label, AgencyTag: agencyTag})
	if err != nil {
		return VehicleResponse{}, fmt.Errorf("upsert vehicle: %w", err)
	}
	return toVehicleResponse(v.ID, v.Label, v.AgencyTag, v.Active, v.CreatedAt, v.UpdatedAt), nil
}

func (s *Store) DeactivateVehicle(ctx context.Context, id string) error {
	if err := s.queries.DeactivateVehicle(ctx, id); err != nil {
		return fmt.Errorf("deactivate vehicle: %w", err)
	}
	return nil
}

func (s *Store) IsVehicleAssignedAndActive(ctx context.Context, userID int64, vehicleID string) (bool, error) {
	ok, err := s.queries.IsVehicleAssignedAndActive(ctx, db.IsVehicleAssignedAndActiveParams{UserID: userID, VehicleID: vehicleID})
	if err != nil {
		return false, fmt.Errorf("check vehicle assignment: %w", err)
	}
	return ok, nil
}

// ListActiveVehiclesByUser returns the active vehicles assigned to the given user.
func (s *Store) ListActiveVehiclesByUser(ctx context.Context, userID int64) ([]VehicleResponse, error) {
	rows, err := s.queries.ListActiveVehiclesByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list active vehicles by user: %w", err)
	}
	vehicles := make([]VehicleResponse, 0, len(rows))
	for _, row := range rows {
		vehicles = append(vehicles, toVehicleResponse(row.ID, row.Label, row.AgencyTag, row.Active, row.CreatedAt, row.UpdatedAt))
	}
	return vehicles, nil
}

var (
	_ VehicleUpserter     = (*Store)(nil)
	_ VehicleDeactivator  = (*Store)(nil)
	_ VehicleChecker      = (*Store)(nil)
	_ DriverVehicleLister = (*Store)(nil)
)
