package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubVehicleChecker struct {
	assigned bool
	err      error
}

func (s *stubVehicleChecker) IsVehicleAssignedAndActive(_ context.Context, _ int64, _ string) (bool, error) {
	return s.assigned, s.err
}

type stubTripStarter struct {
	trip TripResponse
	err  error
}

func (s *stubTripStarter) StartTrip(_ context.Context, userID int64, vehicleID, routeID, serviceTripID string) (TripResponse, error) {
	if s.err != nil {
		return TripResponse{}, s.err
	}
	return TripResponse{ID: s.trip.ID, UserID: userID, VehicleID: vehicleID, RouteID: routeID, ServiceTripID: serviceTripID, Status: "active"}, nil
}

type stubTripEnder struct {
	err error
}

func (s *stubTripEnder) EndTrip(_ context.Context, tripID, userID int64) (TripResponse, error) {
	if s.err != nil {
		return TripResponse{}, s.err
	}
	return TripResponse{ID: tripID, UserID: userID, Status: "ended"}, nil
}

func withDriverClaims(req *http.Request, sub string) *http.Request {
	claims := jwt.MapClaims{"sub": sub, "role": "driver"}
	return req.WithContext(context.WithValue(req.Context(), claimsKey, claims))
}

func TestHandleStartTrip_Success(t *testing.T) {
	body, _ := json.Marshal(StartTripRequest{VehicleID: "bus-1", RouteID: "5", ServiceTripID: "trip-0830"})
	req := withDriverClaims(httptest.NewRequest(http.MethodPost, "/api/v1/trips/start", bytes.NewReader(body)), "42")
	rec := httptest.NewRecorder()

	handleStartTrip(&stubVehicleChecker{assigned: true}, &stubTripStarter{})(rec, req)

	require.Equal(t, http.StatusCreated, rec.Code)
	var trip TripResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &trip))
	assert.Equal(t, "bus-1", trip.VehicleID)
	assert.Equal(t, "trip-0830", trip.ServiceTripID)
}

func TestHandleStartTrip_NotAssigned_403(t *testing.T) {
	body, _ := json.Marshal(StartTripRequest{VehicleID: "bus-1", RouteID: "5"})
	req := withDriverClaims(httptest.NewRequest(http.MethodPost, "/api/v1/trips/start", bytes.NewReader(body)), "42")
	rec := httptest.NewRecorder()

	handleStartTrip(&stubVehicleChecker{assigned: false}, &stubTripStarter{})(rec, req)

	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestHandleStartTrip_AlreadyActive_409(t *testing.T) {
	body, _ := json.Marshal(StartTripRequest{VehicleID: "bus-1", RouteID: "5"})
	req := withDriverClaims(httptest.NewRequest(http.MethodPost, "/api/v1/trips/start", bytes.NewReader(body)), "42")
	rec := httptest.NewRecorder()

	handleStartTrip(&stubVehicleChecker{assigned: true}, &stubTripStarter{err: ErrTripAlreadyActive})(rec, req)

	assert.Equal(t, http.StatusConflict, rec.Code)
}

func TestHandleStartTrip_InvalidVehicleID_400(t *testing.T) {
	body, _ := json.Marshal(StartTripRequest{VehicleID: "bad id with spaces", RouteID: "5"})
	req := withDriverClaims(httptest.NewRequest(http.MethodPost, "/api/v1/trips/start", bytes.NewReader(body)), "42")
	rec := httptest.NewRecorder()

	handleStartTrip(&stubVehicleChecker{assigned: true}, &stubTripStarter{})(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandleStartTrip_UnknownJSONField_400(t *testing.T) {
	req := withDriverClaims(httptest.NewRequest(http.MethodPost, "/api/v1/trips/start",
		bytes.NewReader([]byte(`{"vehicle_id":"bus-1","route_id":"5","extra":"x"}`))), "42")
	rec := httptest.NewRecorder()

	handleStartTrip(&stubVehicleChecker{assigned: true}, &stubTripStarter{})(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandleEndTrip_Success(t *testing.T) {
	body, _ := json.Marshal(EndTripRequest{TripID: 7})
	req := withDriverClaims(httptest.NewRequest(http.MethodPost, "/api/v1/trips/end", bytes.NewReader(body)), "42")
	rec := httptest.NewRecorder()

	handleEndTrip(&stubTripEnder{})(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestHandleEndTrip_NotFound_404(t *testing.T) {
	body, _ := json.Marshal(EndTripRequest{TripID: 7})
	req := withDriverClaims(httptest.NewRequest(http.MethodPost, "/api/v1/trips/end", bytes.NewReader(body)), "42")
	rec := httptest.NewRecorder()

	handleEndTrip(&stubTripEnder{err: ErrNotFound})(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestHandleEndTrip_StoreError_500(t *testing.T) {
	body, _ := json.Marshal(EndTripRequest{TripID: 7})
	req := withDriverClaims(httptest.NewRequest(http.MethodPost, "/api/v1/trips/end", bytes.NewReader(body)), "42")
	rec := httptest.NewRecorder()

	handleEndTrip(&stubTripEnder{err: errors.New("boom")})(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}
