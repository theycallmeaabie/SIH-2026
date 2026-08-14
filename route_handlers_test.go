package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubRouteLister struct {
	routes []RouteResponse
	err    error
}

func (s *stubRouteLister) ListRoutes(_ context.Context) ([]RouteResponse, error) {
	return s.routes, s.err
}

type stubStopLister struct {
	stops      []StopResponse
	err        error
	gotRouteID string
}

func (s *stubStopLister) ListStopsByRoute(_ context.Context, routeID string) ([]StopResponse, error) {
	s.gotRouteID = routeID
	return s.stops, s.err
}

func TestHandleListRoutes_ReturnsRoutes(t *testing.T) {
	stub := &stubRouteLister{routes: []RouteResponse{{ID: "osm-1", Name: "Route 24"}}}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/routes", nil)
	rec := httptest.NewRecorder()

	handleListRoutes(stub)(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	var got []RouteResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	require.Len(t, got, 1)
	assert.Equal(t, "osm-1", got[0].ID)
}

func TestHandleListRoutes_EmptyIsJSONArray(t *testing.T) {
	stub := &stubRouteLister{routes: nil}
	rec := httptest.NewRecorder()

	handleListRoutes(stub)(rec, httptest.NewRequest(http.MethodGet, "/api/v1/routes", nil))

	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, "[]", rec.Body.String())
}

func TestHandleListRoutes_StoreError(t *testing.T) {
	stub := &stubRouteLister{err: errors.New("boom")}
	rec := httptest.NewRecorder()

	handleListRoutes(stub)(rec, httptest.NewRequest(http.MethodGet, "/api/v1/routes", nil))

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestHandleListRouteStops_ReturnsStopsForPathID(t *testing.T) {
	stub := &stubStopLister{stops: []StopResponse{{Seq: 0, Name: "Sector 17", Latitude: 30.7, Longitude: 76.7}}}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/routes/osm-1/stops", nil)
	req.SetPathValue("id", "osm-1")
	rec := httptest.NewRecorder()

	handleListRouteStops(stub)(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "osm-1", stub.gotRouteID)
	var got []StopResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	require.Len(t, got, 1)
	assert.Equal(t, "Sector 17", got[0].Name)
}

func TestHandleListRouteStops_EmptyIsJSONArray(t *testing.T) {
	stub := &stubStopLister{stops: nil}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/routes/osm-1/stops", nil)
	req.SetPathValue("id", "osm-1")
	rec := httptest.NewRecorder()

	handleListRouteStops(stub)(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, "[]", rec.Body.String())
}

func TestHandleListRouteStops_StoreError(t *testing.T) {
	stub := &stubStopLister{err: errors.New("boom")}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/routes/osm-1/stops", nil)
	req.SetPathValue("id", "osm-1")
	rec := httptest.NewRecorder()

	handleListRouteStops(stub)(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}
