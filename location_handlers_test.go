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
)

type stubActiveTripGetter struct {
	trip  TripResponse
	found bool
	err   error
}

func (s *stubActiveTripGetter) GetActiveTripForUser(_ context.Context, _ int64) (TripResponse, bool, error) {
	return s.trip, s.found, s.err
}

type stubLocationRecorder struct {
	err     error
	calls   int
	lastReq LocationReport
}

func (s *stubLocationRecorder) RecordLocation(_ context.Context, r LocationReport, _ string) error {
	s.calls++
	s.lastReq = r
	return s.err
}

func locationRequest(t *testing.T, body LocationReportRequest, sub string) *http.Request {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/locations", bytes.NewReader(b))
	return withDriverClaims(req, sub)
}

func fixedNow(t time.Time) func() time.Time {
	return func() time.Time { return t }
}

func TestHandlePostLocation_Success(t *testing.T) {
	now := time.Now().UTC()
	speed := 8.5
	trips := &stubActiveTripGetter{trip: TripResponse{ID: 7, VehicleID: "bus-1"}, found: true}
	recorder := &stubLocationRecorder{}
	limiter := newPerDriverRateLimiter(5 * time.Second)

	req := locationRequest(t, LocationReportRequest{
		VehicleID: "bus-1", TripID: "trip-0830", Latitude: -1.29, Longitude: 36.82,
		Speed: &speed, Timestamp: now.Unix(),
	}, "42")
	rec := httptest.NewRecorder()

	handlePostLocation(trips, recorder, limiter, fixedNow(now))(rec, req)

	require.Equal(t, http.StatusCreated, rec.Code)
	assert.Equal(t, 1, recorder.calls)
	assert.Equal(t, int64(7), recorder.lastReq.TripID)
}

func TestHandlePostLocation_InvalidVehicleID_400(t *testing.T) {
	now := time.Now().UTC()
	trips := &stubActiveTripGetter{trip: TripResponse{ID: 7, VehicleID: "bus-1"}, found: true}
	req := locationRequest(t, LocationReportRequest{VehicleID: "bad id", Latitude: 1, Longitude: 1, Timestamp: now.Unix()}, "42")
	rec := httptest.NewRecorder()

	handlePostLocation(trips, &stubLocationRecorder{}, newPerDriverRateLimiter(5*time.Second), fixedNow(now))(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandlePostLocation_NegativeSpeed_400(t *testing.T) {
	now := time.Now().UTC()
	speed := -1.0
	trips := &stubActiveTripGetter{trip: TripResponse{ID: 7, VehicleID: "bus-1"}, found: true}
	req := locationRequest(t, LocationReportRequest{VehicleID: "bus-1", Latitude: 1, Longitude: 1, Speed: &speed, Timestamp: now.Unix()}, "42")
	rec := httptest.NewRecorder()

	handlePostLocation(trips, &stubLocationRecorder{}, newPerDriverRateLimiter(5*time.Second), fixedNow(now))(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandlePostLocation_BearingOutOfRange_400(t *testing.T) {
	now := time.Now().UTC()
	bearing := 361.0
	trips := &stubActiveTripGetter{trip: TripResponse{ID: 7, VehicleID: "bus-1"}, found: true}
	req := locationRequest(t, LocationReportRequest{VehicleID: "bus-1", Latitude: 1, Longitude: 1, Bearing: &bearing, Timestamp: now.Unix()}, "42")
	rec := httptest.NewRecorder()

	handlePostLocation(trips, &stubLocationRecorder{}, newPerDriverRateLimiter(5*time.Second), fixedNow(now))(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandlePostLocation_StaleTimestamp_400WithTimestampMessage(t *testing.T) {
	now := time.Now().UTC()
	trips := &stubActiveTripGetter{trip: TripResponse{ID: 7, VehicleID: "bus-1"}, found: true}
	req := locationRequest(t, LocationReportRequest{
		VehicleID: "bus-1", Latitude: 1, Longitude: 1, Timestamp: now.Add(-10 * time.Minute).Unix(),
	}, "42")
	rec := httptest.NewRecorder()

	handlePostLocation(trips, &stubLocationRecorder{}, newPerDriverRateLimiter(5*time.Second), fixedNow(now))(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "timestamp")
}

func TestHandlePostLocation_FutureTimestamp_400(t *testing.T) {
	now := time.Now().UTC()
	trips := &stubActiveTripGetter{trip: TripResponse{ID: 7, VehicleID: "bus-1"}, found: true}
	req := locationRequest(t, LocationReportRequest{
		VehicleID: "bus-1", Latitude: 1, Longitude: 1, Timestamp: now.Add(10 * time.Minute).Unix(),
	}, "42")
	rec := httptest.NewRecorder()

	handlePostLocation(trips, &stubLocationRecorder{}, newPerDriverRateLimiter(5*time.Second), fixedNow(now))(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandlePostLocation_RateLimited_429(t *testing.T) {
	now := time.Now().UTC()
	trips := &stubActiveTripGetter{trip: TripResponse{ID: 7, VehicleID: "bus-1"}, found: true}
	recorder := &stubLocationRecorder{}
	limiter := newPerDriverRateLimiter(5 * time.Second)

	req1 := locationRequest(t, LocationReportRequest{VehicleID: "bus-1", Latitude: 1, Longitude: 1, Timestamp: now.Unix()}, "42")
	handlePostLocation(trips, recorder, limiter, fixedNow(now))(httptest.NewRecorder(), req1)

	req2 := locationRequest(t, LocationReportRequest{VehicleID: "bus-1", Latitude: 1, Longitude: 1, Timestamp: now.Unix()}, "42")
	rec2 := httptest.NewRecorder()
	handlePostLocation(trips, recorder, limiter, fixedNow(now.Add(time.Second)))(rec2, req2)

	assert.Equal(t, http.StatusTooManyRequests, rec2.Code)
	assert.Equal(t, 1, recorder.calls, "second report must not be persisted")
}

func TestHandlePostLocation_NoActiveTrip_409(t *testing.T) {
	now := time.Now().UTC()
	trips := &stubActiveTripGetter{found: false}
	req := locationRequest(t, LocationReportRequest{VehicleID: "bus-1", Latitude: 1, Longitude: 1, Timestamp: now.Unix()}, "42")
	rec := httptest.NewRecorder()

	handlePostLocation(trips, &stubLocationRecorder{}, newPerDriverRateLimiter(5*time.Second), fixedNow(now))(rec, req)

	assert.Equal(t, http.StatusConflict, rec.Code)
}

func TestHandlePostLocation_VehicleMismatch_409(t *testing.T) {
	now := time.Now().UTC()
	trips := &stubActiveTripGetter{trip: TripResponse{ID: 7, VehicleID: "bus-2"}, found: true}
	req := locationRequest(t, LocationReportRequest{VehicleID: "bus-1", Latitude: 1, Longitude: 1, Timestamp: now.Unix()}, "42")
	rec := httptest.NewRecorder()

	handlePostLocation(trips, &stubLocationRecorder{}, newPerDriverRateLimiter(5*time.Second), fixedNow(now))(rec, req)

	assert.Equal(t, http.StatusConflict, rec.Code)
}

func TestHandlePostLocation_UnauthenticatedNoClaims_401(t *testing.T) {
	now := time.Now().UTC()
	b, _ := json.Marshal(LocationReportRequest{VehicleID: "bus-1", Latitude: 1, Longitude: 1, Timestamp: now.Unix()})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/locations", bytes.NewReader(b))
	rec := httptest.NewRecorder()

	handlePostLocation(&stubActiveTripGetter{}, &stubLocationRecorder{}, newPerDriverRateLimiter(5*time.Second), fixedNow(now))(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}
