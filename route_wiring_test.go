package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/transitpulse/backend/db"
)

// noopStore is a full appStore fake used only to verify route wiring end to
// end through the real mux and middleware stack.
type noopStore struct{}

func (n *noopStore) CreateUser(_ context.Context, name, email, passwordHash, role string) (db.User, error) {
	return db.User{ID: 1, Name: name, Email: email, PasswordHash: passwordHash, Role: role}, nil
}

func (n *noopStore) GetUserByEmail(_ context.Context, email string) (db.User, error) {
	hash, _ := hashPassword("test-password")
	return db.User{ID: 42, Name: "Test", Email: email, PasswordHash: hash, Role: "driver"}, nil
}

func (n *noopStore) GetUserByID(_ context.Context, id int64) (db.User, error) {
	return db.User{ID: id, Role: "driver"}, nil
}

func (n *noopStore) UpsertVehicle(_ context.Context, id, label, agencyTag string) (VehicleResponse, error) {
	return VehicleResponse{ID: id, Label: label, AgencyTag: agencyTag, Active: true}, nil
}

func (n *noopStore) DeactivateVehicle(_ context.Context, _ string) error { return nil }

func (n *noopStore) IsVehicleAssignedAndActive(_ context.Context, _ int64, _ string) (bool, error) {
	return true, nil
}

func (n *noopStore) ListActiveVehiclesByUser(_ context.Context, _ int64) ([]VehicleResponse, error) {
	return make([]VehicleResponse, 0), nil
}

func (n *noopStore) StartTrip(_ context.Context, userID int64, vehicleID, routeID, serviceTripID string) (TripResponse, error) {
	return TripResponse{ID: 1, UserID: userID, VehicleID: vehicleID, RouteID: routeID, ServiceTripID: serviceTripID, Status: "active"}, nil
}

func (n *noopStore) EndTrip(_ context.Context, tripID, userID int64) (TripResponse, error) {
	return TripResponse{ID: tripID, UserID: userID, Status: "ended"}, nil
}

func (n *noopStore) GetActiveTripForUser(_ context.Context, _ int64) (TripResponse, bool, error) {
	return TripResponse{}, false, nil
}

func (n *noopStore) CreateAssignment(_ context.Context, _ int64, _ string) (db.UserVehicle, error) {
	return db.UserVehicle{}, nil
}

func (n *noopStore) RecordLocation(_ context.Context, _ LocationReport, _ string) error { return nil }

func (n *noopStore) ListVehiclePositions(_ context.Context, _ time.Time) ([]VehiclePositionResponse, error) {
	return make([]VehiclePositionResponse, 0), nil
}

func (n *noopStore) ListRoutes(_ context.Context) ([]RouteResponse, error) {
	return make([]RouteResponse, 0), nil
}

func (n *noopStore) ListStopsByRoute(_ context.Context, _ string) ([]StopResponse, error) {
	return make([]StopResponse, 0), nil
}

var _ appStore = (*noopStore)(nil)

func testToken(t *testing.T, secret []byte, userID int64, role string) string {
	t.Helper()
	token, err := newToken(secret, userID, role, time.Now())
	require.NoError(t, err)
	return token
}

func TestRouteWiring_Login(t *testing.T) {
	mux := newMux(&noopStore{}, []byte("wiring-secret"))

	body, _ := json.Marshal(LoginRequest{Email: "d@example.com", Password: "test-password"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
}

func TestRouteWiring_VehiclesRequiresAuth(t *testing.T) {
	mux := newMux(&noopStore{}, []byte("wiring-secret"))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/vehicles", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestRouteWiring_VehiclesWithValidToken(t *testing.T) {
	secret := []byte("wiring-secret")
	mux := newMux(&noopStore{}, secret)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/vehicles", nil)
	req.Header.Set("Authorization", "Bearer "+testToken(t, secret, 42, "driver"))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRouteWiring_TripStartAndEnd(t *testing.T) {
	secret := []byte("wiring-secret")
	mux := newMux(&noopStore{}, secret)
	token := testToken(t, secret, 42, "driver")

	startBody, _ := json.Marshal(StartTripRequest{VehicleID: "bus-1", RouteID: "5"})
	startReq := httptest.NewRequest(http.MethodPost, "/api/v1/trips/start", bytes.NewReader(startBody))
	startReq.Header.Set("Authorization", "Bearer "+token)
	startRec := httptest.NewRecorder()
	mux.ServeHTTP(startRec, startReq)
	require.Equal(t, http.StatusCreated, startRec.Code)

	endBody, _ := json.Marshal(EndTripRequest{TripID: 1})
	endReq := httptest.NewRequest(http.MethodPost, "/api/v1/trips/end", bytes.NewReader(endBody))
	endReq.Header.Set("Authorization", "Bearer "+token)
	endRec := httptest.NewRecorder()
	mux.ServeHTTP(endRec, endReq)
	assert.Equal(t, http.StatusOK, endRec.Code)
}

func TestRouteWiring_AdminRoutesRejectNonAdmin(t *testing.T) {
	secret := []byte("wiring-secret")
	mux := newMux(&noopStore{}, secret)
	token := testToken(t, secret, 42, "driver")

	body, _ := json.Marshal(AdminUpsertVehicleRequest{ID: "bus-1", Label: "Bus One"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/vehicles", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestRouteWiring_AdminRoutesAllowAdmin(t *testing.T) {
	secret := []byte("wiring-secret")
	mux := newMux(&noopStore{}, secret)
	token := testToken(t, secret, 1, "admin")

	body, _ := json.Marshal(AdminUpsertVehicleRequest{ID: "bus-1", Label: "Bus One"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/vehicles", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusCreated, rec.Code)
}

func TestRouteWiring_VehiclePositionsIsPublic(t *testing.T) {
	mux := newMux(&noopStore{}, []byte("wiring-secret"))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/vehicle-positions", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRouteWiring_RoutesIsPublic(t *testing.T) {
	mux := newMux(&noopStore{}, []byte("wiring-secret"))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/routes", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRouteWiring_RouteStopsIsPublic(t *testing.T) {
	mux := newMux(&noopStore{}, []byte("wiring-secret"))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/routes/route-1/stops", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}
