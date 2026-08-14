package main

import (
	"errors"
	"log/slog"
	"net/http"
)

// StartTripRequest is the exact JSON body to start a trip.
type StartTripRequest struct {
	VehicleID     string `json:"vehicle_id"`
	RouteID       string `json:"route_id"`
	ServiceTripID string `json:"service_trip_id"`
}

// EndTripRequest is the exact JSON body to end a trip.
type EndTripRequest struct {
	TripID int64 `json:"trip_id"`
}

// handleStartTrip opens a new active trip for the calling driver on a
// vehicle assigned to them. It rejects a second concurrent trip and vehicles
// the driver isn't assigned to.
func handleStartTrip(checker VehicleChecker, starter TripStarter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, claimsErr, status := userIDFromClaims(r)
		if claimsErr != nil {
			writeError(w, status, claimsErr.Error())
			return
		}

		var req StartTripRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if !isValidVehicleID(req.VehicleID) {
			writeError(w, http.StatusBadRequest, "invalid vehicle_id")
			return
		}
		if req.RouteID == "" {
			writeError(w, http.StatusBadRequest, "route_id is required")
			return
		}

		assigned, err := checker.IsVehicleAssignedAndActive(r.Context(), userID, req.VehicleID)
		if err != nil {
			slog.Error("start trip: assignment check failed", "user_id", userID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		if !assigned {
			writeError(w, http.StatusForbidden, "driver is not assigned to this vehicle")
			return
		}

		trip, err := starter.StartTrip(r.Context(), userID, req.VehicleID, req.RouteID, req.ServiceTripID)
		if err != nil {
			if errors.Is(err, ErrTripAlreadyActive) {
				writeError(w, http.StatusConflict, "driver already has an active trip")
				return
			}
			slog.Error("start trip: create failed", "user_id", userID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}

		writeJSON(w, http.StatusCreated, trip)
	}
}

// handleEndTrip closes the calling driver's trip. The trip must be active
// and owned by the caller.
func handleEndTrip(ender TripEnder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, claimsErr, status := userIDFromClaims(r)
		if claimsErr != nil {
			writeError(w, status, claimsErr.Error())
			return
		}

		var req EndTripRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		_, err := ender.EndTrip(r.Context(), req.TripID, userID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				writeError(w, http.StatusNotFound, "trip not found or already ended")
				return
			}
			slog.Error("end trip: failed", "user_id", userID, "trip_id", req.TripID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}

		writeJSON(w, http.StatusOK, map[string]string{"status": "trip ended"})
	}
}
