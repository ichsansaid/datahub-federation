package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
)

// mockAuditRepo implements usecase.AuditRepository for testing.
type mockAuditRepo struct {
	logs       []usecase.AuditLogEntry
	total      int
	err        error
	lastFilter usecase.AuditFilter
	lastParams domain.PaginationParams
}

func (m *mockAuditRepo) ListAuditLogs(_ context.Context, filter usecase.AuditFilter, params domain.PaginationParams) ([]usecase.AuditLogEntry, int, error) {
	m.lastFilter = filter
	m.lastParams = params
	if m.err != nil {
		return nil, 0, m.err
	}
	return m.logs, m.total, nil
}

func createAuditTestRouter(auditRepo usecase.AuditRepository) *gin.Engine {
	gin.SetMode(gin.TestMode)

	tenantRepo := newMockAdminTenantRepo()
	schemaRepo := newMockSchemaRepo()
	serviceRepo := newMockAdminServiceRepo()
	cache := &mockCachePort{}

	tp := usecase.NewTenantPolicyManager(tenantRepo, schemaRepo, cache)
	sd := usecase.NewServiceDiscoveryManager(serviceRepo)
	sr := usecase.NewSchemaRegistry(schemaRepo)

	adminHandler := NewAdminHandler(tp, sd, sr, nil, serviceRepo, auditRepo)

	router := gin.New()
	router.GET("/admin/audit", adminHandler.HandleListAuditLogs)
	return router
}

func TestHandleListAuditLogs_Success_NoFilters(t *testing.T) {
	repo := &mockAuditRepo{
		logs: []usecase.AuditLogEntry{
			{ID: "log-1", TenantID: "t1", ViewName: "orders", Status: 200, DurationMs: 45, CreatedAt: "2024-01-15T10:30:00Z"},
			{ID: "log-2", TenantID: "t2", ViewName: "products", Status: 404, DurationMs: 12, CreatedAt: "2024-01-15T11:00:00Z"},
		},
		total: 2,
	}
	router := createAuditTestRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/admin/audit", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if env.Status != "success" {
		t.Fatalf("expected status 'success', got %q", env.Status)
	}

	var data struct {
		AuditLogs  []usecase.AuditLogEntry `json:"audit_logs"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("failed to decode data: %v", err)
	}

	if len(data.AuditLogs) != 2 {
		t.Fatalf("expected 2 audit logs, got %d", len(data.AuditLogs))
	}
	if data.Pagination.Total != 2 {
		t.Errorf("expected pagination total 2, got %d", data.Pagination.Total)
	}
	if data.Pagination.Limit != 20 {
		t.Errorf("expected default limit 20, got %d", data.Pagination.Limit)
	}
	if data.Pagination.Offset != 0 {
		t.Errorf("expected default offset 0, got %d", data.Pagination.Offset)
	}
}

func TestHandleListAuditLogs_WithTenantFilter(t *testing.T) {
	repo := &mockAuditRepo{
		logs:  []usecase.AuditLogEntry{{ID: "log-1", TenantID: "tenant-abc"}},
		total: 1,
	}
	router := createAuditTestRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/admin/audit?tenant=tenant-abc", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	if repo.lastFilter.TenantID != "tenant-abc" {
		t.Errorf("expected tenant filter 'tenant-abc', got %q", repo.lastFilter.TenantID)
	}
}

func TestHandleListAuditLogs_WithViewFilter(t *testing.T) {
	repo := &mockAuditRepo{
		logs:  []usecase.AuditLogEntry{{ID: "log-1", ViewName: "orders"}},
		total: 1,
	}
	router := createAuditTestRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/admin/audit?view=orders", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	if repo.lastFilter.ViewName != "orders" {
		t.Errorf("expected view filter 'orders', got %q", repo.lastFilter.ViewName)
	}
}

func TestHandleListAuditLogs_WithDateRange(t *testing.T) {
	repo := &mockAuditRepo{
		logs:  []usecase.AuditLogEntry{},
		total: 0,
	}
	router := createAuditTestRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/admin/audit?start_date=2024-01-01T00:00:00Z&end_date=2024-01-31T23:59:59Z", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	if repo.lastFilter.StartDate != "2024-01-01T00:00:00Z" {
		t.Errorf("expected start_date '2024-01-01T00:00:00Z', got %q", repo.lastFilter.StartDate)
	}
	if repo.lastFilter.EndDate != "2024-01-31T23:59:59Z" {
		t.Errorf("expected end_date '2024-01-31T23:59:59Z', got %q", repo.lastFilter.EndDate)
	}
}

func TestHandleListAuditLogs_WithStatusFilter(t *testing.T) {
	repo := &mockAuditRepo{
		logs:  []usecase.AuditLogEntry{},
		total: 0,
	}
	router := createAuditTestRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/admin/audit?status=200", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	if repo.lastFilter.Status != "200" {
		t.Errorf("expected status filter '200', got %q", repo.lastFilter.Status)
	}
}

func TestHandleListAuditLogs_WithStatusCategory(t *testing.T) {
	repo := &mockAuditRepo{
		logs:  []usecase.AuditLogEntry{},
		total: 0,
	}
	router := createAuditTestRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/admin/audit?status=4xx", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	if repo.lastFilter.Status != "4xx" {
		t.Errorf("expected status filter '4xx', got %q", repo.lastFilter.Status)
	}
}

func TestHandleListAuditLogs_MultipleFilters(t *testing.T) {
	repo := &mockAuditRepo{
		logs:  []usecase.AuditLogEntry{},
		total: 0,
	}
	router := createAuditTestRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/admin/audit?tenant=t1&view=orders&status=2xx&start_date=2024-01-01T00:00:00Z&end_date=2024-01-31T23:59:59Z", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	if repo.lastFilter.TenantID != "t1" {
		t.Errorf("expected tenant filter 't1', got %q", repo.lastFilter.TenantID)
	}
	if repo.lastFilter.ViewName != "orders" {
		t.Errorf("expected view filter 'orders', got %q", repo.lastFilter.ViewName)
	}
	if repo.lastFilter.Status != "2xx" {
		t.Errorf("expected status filter '2xx', got %q", repo.lastFilter.Status)
	}
	if repo.lastFilter.StartDate != "2024-01-01T00:00:00Z" {
		t.Errorf("expected start_date filter, got %q", repo.lastFilter.StartDate)
	}
	if repo.lastFilter.EndDate != "2024-01-31T23:59:59Z" {
		t.Errorf("expected end_date filter, got %q", repo.lastFilter.EndDate)
	}
}

func TestHandleListAuditLogs_InvalidStartDate(t *testing.T) {
	repo := &mockAuditRepo{}
	router := createAuditTestRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/admin/audit?start_date=not-a-date", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)
	if env.Status != "fail" {
		t.Fatalf("expected status 'fail', got %q", env.Status)
	}

	var data map[string]string
	json.Unmarshal(env.Data, &data)
	if _, ok := data["start_date"]; !ok {
		t.Error("expected 'start_date' field in error data")
	}
}

func TestHandleListAuditLogs_InvalidEndDate(t *testing.T) {
	repo := &mockAuditRepo{}
	router := createAuditTestRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/admin/audit?end_date=2024-13-45", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)
	if env.Status != "fail" {
		t.Fatalf("expected status 'fail', got %q", env.Status)
	}

	var data map[string]string
	json.Unmarshal(env.Data, &data)
	if _, ok := data["end_date"]; !ok {
		t.Error("expected 'end_date' field in error data")
	}
}

func TestHandleListAuditLogs_InvalidPagination(t *testing.T) {
	repo := &mockAuditRepo{}
	router := createAuditTestRouter(repo)

	tests := []struct {
		name  string
		query string
	}{
		{"invalid limit", "?limit=abc"},
		{"negative limit", "?limit=-1"},
		{"negative offset", "?offset=-1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/admin/audit"+tt.query, nil)
			rr := httptest.NewRecorder()
			router.ServeHTTP(rr, req)

			if rr.Code != http.StatusBadRequest {
				t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
			}
		})
	}
}

func TestHandleListAuditLogs_Pagination(t *testing.T) {
	repo := &mockAuditRepo{
		logs:  []usecase.AuditLogEntry{{ID: "log-1"}},
		total: 50,
	}
	router := createAuditTestRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/admin/audit?limit=10&offset=20", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	if repo.lastParams.Limit != 10 {
		t.Errorf("expected limit 10, got %d", repo.lastParams.Limit)
	}
	if repo.lastParams.Offset != 20 {
		t.Errorf("expected offset 20, got %d", repo.lastParams.Offset)
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	json.Unmarshal(env.Data, &data)

	if data.Pagination.Total != 50 {
		t.Errorf("expected total 50, got %d", data.Pagination.Total)
	}
	if data.Pagination.Limit != 10 {
		t.Errorf("expected limit 10, got %d", data.Pagination.Limit)
	}
	if data.Pagination.Offset != 20 {
		t.Errorf("expected offset 20, got %d", data.Pagination.Offset)
	}
	if !data.Pagination.HasNext {
		t.Error("expected has_next to be true (20+10 < 50)")
	}
}

func TestHandleListAuditLogs_LimitCappedAt100(t *testing.T) {
	repo := &mockAuditRepo{
		logs:  []usecase.AuditLogEntry{},
		total: 0,
	}
	router := createAuditTestRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/admin/audit?limit=200", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	if repo.lastParams.Limit != 100 {
		t.Errorf("expected limit capped at 100, got %d", repo.lastParams.Limit)
	}
}

func TestHandleListAuditLogs_EmptyResult(t *testing.T) {
	repo := &mockAuditRepo{
		logs:  nil,
		total: 0,
	}
	router := createAuditTestRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/admin/audit", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		AuditLogs []usecase.AuditLogEntry `json:"audit_logs"`
	}
	json.Unmarshal(env.Data, &data)

	// Should return empty array, not null
	if data.AuditLogs == nil {
		t.Error("expected empty array, got nil")
	}
	if len(data.AuditLogs) != 0 {
		t.Errorf("expected 0 audit logs, got %d", len(data.AuditLogs))
	}
}

func TestHandleListAuditLogs_RepoError(t *testing.T) {
	repo := &mockAuditRepo{
		err: fmt.Errorf("database connection failed"),
	}
	router := createAuditTestRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/admin/audit", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)
	if env.Status != "error" {
		t.Fatalf("expected status 'error', got %q", env.Status)
	}
}

func TestHandleListAuditLogs_RepoInvalidFilterError(t *testing.T) {
	repo := &mockAuditRepo{
		err: fmt.Errorf("invalid status: xyz"),
	}
	router := createAuditTestRouter(repo)

	req := httptest.NewRequest(http.MethodGet, "/admin/audit?status=xyz", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)
	if env.Status != "fail" {
		t.Fatalf("expected status 'fail', got %q", env.Status)
	}
}
