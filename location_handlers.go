package main

import (
	"log/slog"
	"net/http"
	"time"
)

// LocationReportRequest is the exact JSON body of a single GPS fix. TripID
// here is the client-facing location trip identifier (a GTFS-style service
// trip id, or the route id when none is set) — not the internal trip row id
// used by /trips/start and /trips/end.
type LocationReportRequest struct {
	VehicleID string   `json:"vehicle_id"`
	TripID    string   `json:"trip_id"`
	Latitude  float64  `json:"latitude"`
	Longitude float64  `json:"longitude"`
	Bearing   *float64 `json:"bearing"`
	Speed     *float64 `json:"speed"`
	Accuracy  *float64 `json:"accuracy"`
	Timestamp int64    `json:"timestamp"`
}

const maxClockSkew = 5 * time.Minute

// handlePostLocation records one GPS fix for the caller's active trip.
// It enforces the vehicle_id shape, physical sanity of speed/bearing, a
// ±5-minute clock-skew window on the fix timestamp, and a per-driver rate
// limit of one accepted report per minGap.
func handlePostLocation(activeTrips ActiveTripGetter, recorder LocationRecorder, limiter *perDriverRateLimiter, now func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, claimsErr, status := userIDFromClaims(r)
		if claimsErr != nil {
			writeError(w, status, claimsErr.Error())
			return
		}

		var req LocationReportRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if !isValidVehicleID(req.VehicleID) {
			writeError(w, http.StatusBadRequest, "invalid vehicle_id")
			return
		}
		if req.Speed != nil && *req.Speed < 0 {
			writeError(w, http.StatusBadRequest, "speed must not be negative")
			return
		}
		if req.Bearing != nil && (*req.Bearing < 0 || *req.Bearing > 360) {
			writeError(w, http.StatusBadRequest, "bearing must be between 0 and 360")
			return
		}

		nowTime := now()
		fixTime := time.Unix(req.Timestamp, 0).UTC()
		if skew := nowTime.Sub(fixTime); skew > maxClockSkew || skew < -maxClockSkew {
			writeError(w, http.StatusBadRequest, "timestamp must be within 5 minutes of server time")
			return
		}

		if !limiter.Allow(userID, nowTime) {
			writeError(w, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}

		trip, found, err := activeTrips.GetActiveTripForUser(r.Context(), userID)
		if err != nil {
			slog.Error("post location: active trip lookup failed", "user_id", userID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		if !found {
			writeError(w, http.StatusConflict, "driver has no active trip")
			return
		}
		if trip.VehicleID != req.VehicleID {
			writeError(w, http.StatusConflict, "vehicle_id does not match the active trip")
			return
		}

		err = recorder.RecordLocation(r.Context(), LocationReport{
			TripID:     trip.ID,
			VehicleID:  req.VehicleID,
			Latitude:   req.Latitude,
			Longitude:  req.Longitude,
			Bearing:    req.Bearing,
			Speed:      req.Speed,
			Accuracy:   req.Accuracy,
			RecordedAt: fixTime,
		}, req.TripID)
		if err != nil {
			slog.Error("post location: record failed", "user_id", userID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}

		writeJSON(w, http.StatusCreated, map[string]string{"status": "ok"})
	}
}

// handleListVehiclePositions returns current vehicle positions no older than
// staleWindow — a small read endpoint used by the smoke test to confirm
// driver location reports are arriving. Unauthenticated: positions carry no
// sensitive data beyond what riders would see on a public vehicle map.
func handleListVehiclePositions(lister VehiclePositionLister, staleWindow time.Duration, now func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		positions, err := lister.ListVehiclePositions(r.Context(), now().Add(-staleWindow))
		if err != nil {
			slog.Error("list vehicle positions failed", "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		if positions == nil {
			positions = []VehiclePositionResponse{}
		}
		writeJSON(w, http.StatusOK, positions)
	}
}
