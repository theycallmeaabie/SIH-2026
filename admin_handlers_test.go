package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/transitpulse/backend/db"
)

type stubUserCreator struct {
	user db.User
	err  error
}

func (s *stubUserCreator) CreateUser(_ context.Context, name, email, passwordHash, role string) (db.User, error) {
	if s.err != nil {
		return db.User{}, s.err
	}
	return db.User{ID: 9, Name: name, Email: email, PasswordHash: passwordHash, Role: role}, nil
}

type stubVehicleUpserter struct {
	err error
}

func (s *stubVehicleUpserter) UpsertVehicle(_ context.Context, id, label, agencyTag string) (VehicleResponse, error) {
	if s.err != nil {
		return VehicleResponse{}, s.err
	}
	return VehicleResponse{ID: id, Label: label, AgencyTag: agencyTag, Active: true}, nil
}

type stubAssignmentCreator struct {
	err error
}

func (s *stubAssignmentCreator) CreateAssignment(_ context.Context, _ int64, _ string) (db.UserVehicle, error) {
	return db.UserVehicle{}, s.err
}

func TestHandleAdminCreateUser_Success(t *testing.T) {
	body, _ := json.Marshal(AdminCreateUserRequest{Name: "Driver", Email: "d@example.com", Password: "s3cret", Role: "driver"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/users", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	handleAdminCreateUser(&stubUserCreator{})(rec, req)

	require.Equal(t, http.StatusCreated, rec.Code)
	var resp UserResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, "d@example.com", resp.Email)
	assert.NotContains(t, rec.Body.String(), "password")
}

func TestHandleAdminCreateUser_InvalidRole_400(t *testing.T) {
	body, _ := json.Marshal(AdminCreateUserRequest{Name: "X", Email: "x@example.com", Password: "s3cret", Role: "superuser"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/users", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	handleAdminCreateUser(&stubUserCreator{})(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandleAdminUpsertVehicle_Success(t *testing.T) {
	body, _ := json.Marshal(AdminUpsertVehicleRequest{ID: "bus-1", Label: "Bus One", AgencyTag: "agency"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/vehicles", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	handleAdminUpsertVehicle(&stubVehicleUpserter{})(rec, req)

	assert.Equal(t, http.StatusCreated, rec.Code)
}

func TestHandleAdminUpsertVehicle_InvalidID_400(t *testing.T) {
	body, _ := json.Marshal(AdminUpsertVehicleRequest{ID: "bad id", Label: "Bus One"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/vehicles", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	handleAdminUpsertVehicle(&stubVehicleUpserter{})(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandleAdminCreateAssignment_Success(t *testing.T) {
	body, _ := json.Marshal(AdminCreateAssignmentRequest{UserID: 1, VehicleID: "bus-1"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/assignments", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	handleAdminCreateAssignment(&stubAssignmentCreator{})(rec, req)

	assert.Equal(t, http.StatusCreated, rec.Code)
}

func TestHandleAdminCreateAssignment_StoreError_500(t *testing.T) {
	body, _ := json.Marshal(AdminCreateAssignmentRequest{UserID: 1, VehicleID: "bus-1"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/assignments", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	handleAdminCreateAssignment(&stubAssignmentCreator{err: errors.New("boom")})(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestHandleListUserVehicles_Success(t *testing.T) {
	stub := &stubDriverVehicleLister{vehicles: []VehicleResponse{{ID: "bus-1"}}}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/users/5/vehicles", nil)
	req.SetPathValue("id", "5")
	rec := httptest.NewRecorder()

	handleListUserVehicles(stub)(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, int64(5), stub.gotUser)
}

func TestHandleListUserVehicles_BadPathID_400(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/users/abc/vehicles", nil)
	req.SetPathValue("id", "abc")
	rec := httptest.NewRecorder()

	handleListUserVehicles(&stubDriverVehicleLister{})(rec, req)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
}
