package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/imdevinc/fifa-bot/pkg/models"
	"github.com/stretchr/testify/assert"
)

type mockDB struct {
	pingErr error
}

func (m *mockDB) AddMatch(_ context.Context, _ models.Match) error {
	return nil
}

func (m *mockDB) GetMatch(_ context.Context, _ string) (models.Match, error) {
	return models.Match{}, nil
}

func (m *mockDB) GetMatchEvents(_ context.Context, _ string) (models.Match, error) {
	return models.Match{}, nil
}

func (m *mockDB) DeleteMatch(_ context.Context, _ string) error {
	return nil
}

func (m *mockDB) UpdateMatch(_ context.Context, _ models.Match) error {
	return nil
}

func (m *mockDB) GetAllMatches(_ context.Context) ([]models.Match, error) {
	return []models.Match{}, nil
}

func (m *mockDB) Ping(_ context.Context) error {
	return m.pingErr
}

func TestHealthHandler_Returns200WhenRedisIsReachable(t *testing.T) {
	db := &mockDB{pingErr: nil}
	handler := HealthHandler(db)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	var resp healthResponse
	err := json.NewDecoder(rec.Body).Decode(&resp)
	assert.NoError(t, err)
	assert.Equal(t, "ok", resp.Status)
	assert.Empty(t, resp.Error)
}

func TestHealthHandler_Returns503WhenRedisIsUnreachable(t *testing.T) {
	db := &mockDB{pingErr: errors.New("redis connection refused")}
	handler := HealthHandler(db)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)

	var resp healthResponse
	err := json.NewDecoder(rec.Body).Decode(&resp)
	assert.NoError(t, err)
	assert.Equal(t, "error", resp.Status)
	assert.Contains(t, resp.Error, "redis connection refused")
}

func TestHealthHandler_Returns405ForNonGetRequests(t *testing.T) {
	db := &mockDB{pingErr: nil}
	handler := HealthHandler(db)

	methods := []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch}
	for _, method := range methods {
		req := httptest.NewRequest(method, "/healthz", nil)
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusMethodNotAllowed, rec.Code, "method %s should be rejected", method)
	}
}

func TestHealthHandler_ContentTypeIsJSON(t *testing.T) {
	db := &mockDB{pingErr: nil}
	handler := HealthHandler(db)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))

	// Also check that error responses have JSON content type
	db2 := &mockDB{pingErr: errors.New("some error")}
	handler2 := HealthHandler(db2)

	req2 := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec2 := httptest.NewRecorder()

	handler2.ServeHTTP(rec2, req2)

	assert.Equal(t, "application/json", rec2.Header().Get("Content-Type"))
}
