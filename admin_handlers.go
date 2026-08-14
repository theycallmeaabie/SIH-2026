package main

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
)

// UserResponse is the JSON shape returned for a user account; it never
// includes the password hash.
type UserResponse struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

// AdminCreateUserRequest is the exact JSON body to seed a user account.
type AdminCreateUserRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

// handleAdminCreateUser creates a driver or admin account. Admin-only.
func handleAdminCreateUser(creator UserCreator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req AdminCreateUserRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if req.Name == "" || req.Email == "" || req.Password == "" {
			writeError(w, http.StatusBadRequest, "name, email, and password are required")
			return
		}
		if req.Role != "admin" && req.Role != "driver" {
			writeError(w, http.StatusBadRequest, "role must be \"admin\" or \"driver\"")
			return
		}

		hash, err := hashPassword(req.Password)
		if err != nil {
			slog.Error("admin create user: hash failed", "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}

		user, err := creator.CreateUser(r.Context(), req.Name, req.Email, hash, req.Role)
		if err != nil {
			slog.Error("admin create user: store failed", "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}

		writeJSON(w, http.StatusCreated, UserResponse{ID: user.ID, Name: user.Name, Email: user.Email, Role: user.Role})
	}
}

// AdminUpsertVehicleRequest is the exact JSON body to create or reactivate a vehicle.
type AdminUpsertVehicleRequest struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	AgencyTag string `json:"agency_tag"`
}

// handleAdminUpsertVehicle creates or reactivates a vehicle. Admin-only.
func handleAdminUpsertVehicle(upserter VehicleUpserter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req AdminUpsertVehicleRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if !isValidVehicleID(req.ID) {
			writeError(w, http.StatusBadRequest, "invalid vehicle id")
			return
		}
		if req.Label == "" {
			writeError(w, http.StatusBadRequest, "label is required")
			return
		}

		vehicle, err := upserter.UpsertVehicle(r.Context(), req.ID, req.Label, req.AgencyTag)
		if err != nil {
			slog.Error("admin upsert vehicle: store failed", "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}

		writeJSON(w, http.StatusCreated, vehicle)
	}
}

// AdminCreateAssignmentRequest is the exact JSON body to assign a vehicle to a driver.
type AdminCreateAssignmentRequest struct {
	UserID    int64  `json:"user_id"`
	VehicleID string `json:"vehicle_id"`
}

// handleAdminCreateAssignment assigns a vehicle to a driver. Admin-only.
func handleAdminCreateAssignment(assigner AssignmentCreator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req AdminCreateAssignmentRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if req.UserID <= 0 || !isValidVehicleID(req.VehicleID) {
			writeError(w, http.StatusBadRequest, "user_id and vehicle_id are required")
			return
		}

		if _, err := assigner.CreateAssignment(r.Context(), req.UserID, req.VehicleID); err != nil {
			slog.Error("admin create assignment: store failed", "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}

		writeJSON(w, http.StatusCreated, map[string]string{"status": "assigned"})
	}
}

var errBadUserIDPath = errors.New("invalid user id in path")

// handleListUserVehicles returns an arbitrary user's active assigned
// vehicles, addressed by path parameter. Unlike handleListMyVehicles (which
// derives the subject from the JWT), this trusts the path and is gated by
// requireAdmin at the routing layer.
func handleListUserVehicles(store DriverVehicleLister) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, errBadUserIDPath.Error())
			return
		}

		vehicles, err := store.ListActiveVehiclesByUser(r.Context(), userID)
		if err != nil {
			slog.Error("admin list user vehicles failed", "user_id", userID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		if vehicles == nil {
			vehicles = []VehicleResponse{}
		}

		writeJSON(w, http.StatusOK, vehicles)
	}
}
