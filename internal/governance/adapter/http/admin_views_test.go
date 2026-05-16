package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
)

// mockViewsTenantRepo is a specialized mock for views list tests that supports
// configurable filtering behavior in ListAllViewsPaginated.
type mockViewsTenantRepo struct {
	mockAdminTenantRepo
	allViews []usecase.ViewListItem
}

func newMockViewsTenantRepo() *mockViewsTenantRepo {
	return &mockViewsTenantRepo{
		mockAdminTenantRepo: *newMockAdminTenantRepo(),
	}
}

// ListAllViewsPaginated applies in-memory filtering and pagination to mimic the real repo.
func (m *mockViewsTenantRepo) ListAllViewsPaginated(_ context.Context, filter usecase.ViewListFilter, params domain.PaginationParams) ([]usecase.ViewListItem, int, error) {
	filtered := m.applyFilters(m.allViews, filter)
	total := len(filtered)

	start := params.Offset
	if start > total {
		start = total
	}
	end := start + params.Limit
	if end > total {
		end = total
	}

	return filtered[start:end], total, nil
}

func (m *mockViewsTenantRepo) applyFilters(views []usecase.ViewListItem, filter usecase.ViewListFilter) []usecase.ViewListItem {
	var result []usecase.ViewListItem
	for _, v := range views {
		if !m.matchesFilter(v, filter) {
			continue
		}
		result = append(result, v)
	}
	if result == nil {
		return []usecase.ViewListItem{}
	}
	return result
}

func (m *mockViewsTenantRepo) matchesFilter(item usecase.ViewListItem, filter usecase.ViewListFilter) bool {
	if filter.Tenant != "" {
		tenantLower := strings.ToLower(filter.Tenant)
		nameLower := strings.ToLower(item.TenantName)
		if !strings.Contains(nameLower, tenantLower) && item.TenantID != filter.Tenant {
			return false
		}
	}
	if filter.Status != "" {
		if filter.Status == "valid" && !item.IsValid {
			return false
		}
		if filter.Status == "invalid" && item.IsValid {
			return false
		}
	}
	if filter.Search != "" {
		searchLower := strings.ToLower(filter.Search)
		nameLower := strings.ToLower(item.ViewName)
		if !strings.Contains(nameLower, searchLower) {
			return false
		}
	}
	return true
}

// createViewsTestRouter sets up a gin router with the /admin/views endpoint.
func createViewsTestRouter() (*gin.Engine, *mockViewsTenantRepo) {
	gin.SetMode(gin.TestMode)

	tenantRepo := newMockViewsTenantRepo()
	schemaRepo := newMockSchemaRepo()
	serviceRepo := newMockAdminServiceRepo()
	cache := &mockCachePort{}

	tp := usecase.NewTenantPolicyManager(tenantRepo, schemaRepo, cache)
	sd := usecase.NewServiceDiscoveryManager(serviceRepo)
	sr := usecase.NewSchemaRegistry(schemaRepo)

	adminHandler := NewAdminHandler(tp, sd, sr, nil, serviceRepo, nil)

	router := gin.New()
	admin := router.Group("/admin")
	{
		admin.GET("/views", adminHandler.HandleListAllViews)
	}

	return router, tenantRepo
}

// sampleViews returns a set of test views for use in tests.
func sampleViews() []usecase.ViewListItem {
	return []usecase.ViewListItem{
		{
			ID:                    "view-1",
			TenantID:             "tenant-id-1",
			TenantName:           "acme-corp",
			ViewName:             "customer-orders",
			ResponseFormat:       "template",
			RestrictedFieldsCount: 3,
			IsValid:              true,
			CreatedAt:            "2024-01-15T10:30:00Z",
		},
		{
			ID:                    "view-2",
			TenantID:             "tenant-id-1",
			TenantName:           "acme-corp",
			ViewName:             "product-catalog",
			ResponseFormat:       "flatten",
			RestrictedFieldsCount: 0,
			IsValid:              true,
			CreatedAt:            "2024-01-16T11:00:00Z",
		},
		{
			ID:                    "view-3",
			TenantID:             "tenant-id-2",
			TenantName:           "beta-inc",
			ViewName:             "order-summary",
			ResponseFormat:       "template",
			RestrictedFieldsCount: 2,
			IsValid:              false,
			CreatedAt:            "2024-01-17T09:00:00Z",
		},
		{
			ID:                    "view-4",
			TenantID:             "tenant-id-3",
			TenantName:           "gamma-llc",
			ViewName:             "customer-profile",
			ResponseFormat:       "flatten",
			RestrictedFieldsCount: 1,
			IsValid:              true,
			CreatedAt:            "2024-01-18T14:00:00Z",
		},
		{
			ID:                    "view-5",
			TenantID:             "tenant-id-2",
			TenantName:           "beta-inc",
			ViewName:             "inventory-check",
			ResponseFormat:       "template",
			RestrictedFieldsCount: 0,
			IsValid:              true,
			CreatedAt:            "2024-01-19T08:00:00Z",
		},
	}
}

func TestHandleListAllViews_NoFilters_ReturnsAllPaginated(t *testing.T) {
	router, tenantRepo := createViewsTestRouter()
	tenantRepo.allViews = sampleViews()

	req := httptest.NewRequest(http.MethodGet, "/admin/views", nil)
	req.Header.Set("Content-Type", "application/json")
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
		Views      []usecase.ViewListItem    `json:"views"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("failed to decode data: %v", err)
	}

	if len(data.Views) != 5 {
		t.Fatalf("expected 5 views, got %d", len(data.Views))
	}
	if data.Pagination.Total != 5 {
		t.Errorf("expected pagination total 5, got %d", data.Pagination.Total)
	}
	if data.Pagination.HasNext {
		t.Error("expected has_next to be false")
	}
}

func TestHandleListAllViews_NoFilters_WithPaginationParams(t *testing.T) {
	router, tenantRepo := createViewsTestRouter()
	tenantRepo.allViews = sampleViews()

	req := httptest.NewRequest(http.MethodGet, "/admin/views?limit=2&offset=0", nil)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		Views      []usecase.ViewListItem    `json:"views"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	json.Unmarshal(env.Data, &data)

	if len(data.Views) != 2 {
		t.Fatalf("expected 2 views, got %d", len(data.Views))
	}
	if data.Pagination.Total != 5 {
		t.Errorf("expected pagination total 5, got %d", data.Pagination.Total)
	}
	if !data.Pagination.HasNext {
		t.Error("expected has_next to be true")
	}
	if data.Pagination.Limit != 2 {
		t.Errorf("expected limit 2, got %d", data.Pagination.Limit)
	}
}

func TestHandleListAllViews_TenantFilter(t *testing.T) {
	router, tenantRepo := createViewsTestRouter()
	tenantRepo.allViews = sampleViews()

	req := httptest.NewRequest(http.MethodGet, "/admin/views?tenant=acme", nil)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		Views      []usecase.ViewListItem    `json:"views"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	json.Unmarshal(env.Data, &data)

	if len(data.Views) != 2 {
		t.Fatalf("expected 2 views for tenant 'acme', got %d", len(data.Views))
	}
	for _, v := range data.Views {
		if !strings.Contains(strings.ToLower(v.TenantName), "acme") {
			t.Errorf("expected tenant name to contain 'acme', got %q", v.TenantName)
		}
	}
	if data.Pagination.Total != 2 {
		t.Errorf("expected pagination total 2, got %d", data.Pagination.Total)
	}
}

func TestHandleListAllViews_TenantFilter_ByID(t *testing.T) {
	router, tenantRepo := createViewsTestRouter()
	tenantRepo.allViews = sampleViews()

	req := httptest.NewRequest(http.MethodGet, "/admin/views?tenant=tenant-id-2", nil)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		Views      []usecase.ViewListItem    `json:"views"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	json.Unmarshal(env.Data, &data)

	if len(data.Views) != 2 {
		t.Fatalf("expected 2 views for tenant-id-2, got %d", len(data.Views))
	}
	for _, v := range data.Views {
		if v.TenantID != "tenant-id-2" {
			t.Errorf("expected tenant_id 'tenant-id-2', got %q", v.TenantID)
		}
	}
}

func TestHandleListAllViews_StatusFilter_Valid(t *testing.T) {
	router, tenantRepo := createViewsTestRouter()
	tenantRepo.allViews = sampleViews()

	req := httptest.NewRequest(http.MethodGet, "/admin/views?status=valid", nil)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		Views      []usecase.ViewListItem    `json:"views"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	json.Unmarshal(env.Data, &data)

	if len(data.Views) != 4 {
		t.Fatalf("expected 4 valid views, got %d", len(data.Views))
	}
	for _, v := range data.Views {
		if !v.IsValid {
			t.Errorf("expected all views to be valid, got invalid view %q", v.ViewName)
		}
	}
}

func TestHandleListAllViews_StatusFilter_Invalid(t *testing.T) {
	router, tenantRepo := createViewsTestRouter()
	tenantRepo.allViews = sampleViews()

	req := httptest.NewRequest(http.MethodGet, "/admin/views?status=invalid", nil)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		Views      []usecase.ViewListItem    `json:"views"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	json.Unmarshal(env.Data, &data)

	if len(data.Views) != 1 {
		t.Fatalf("expected 1 invalid view, got %d", len(data.Views))
	}
	if data.Views[0].IsValid {
		t.Error("expected view to be invalid")
	}
	if data.Views[0].ViewName != "order-summary" {
		t.Errorf("expected view name 'order-summary', got %q", data.Views[0].ViewName)
	}
}

func TestHandleListAllViews_SearchFilter(t *testing.T) {
	router, tenantRepo := createViewsTestRouter()
	tenantRepo.allViews = sampleViews()

	req := httptest.NewRequest(http.MethodGet, "/admin/views?search=customer", nil)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		Views      []usecase.ViewListItem    `json:"views"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	json.Unmarshal(env.Data, &data)

	if len(data.Views) != 2 {
		t.Fatalf("expected 2 views matching 'customer', got %d", len(data.Views))
	}
	for _, v := range data.Views {
		if !strings.Contains(strings.ToLower(v.ViewName), "customer") {
			t.Errorf("expected view name to contain 'customer', got %q", v.ViewName)
		}
	}
}

func TestHandleListAllViews_SearchFilter_CaseInsensitive(t *testing.T) {
	router, tenantRepo := createViewsTestRouter()
	tenantRepo.allViews = sampleViews()

	req := httptest.NewRequest(http.MethodGet, "/admin/views?search=CUSTOMER", nil)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		Views []usecase.ViewListItem `json:"views"`
	}
	json.Unmarshal(env.Data, &data)

	if len(data.Views) != 2 {
		t.Fatalf("expected 2 views matching 'CUSTOMER' (case-insensitive), got %d", len(data.Views))
	}
}

func TestHandleListAllViews_MultipleFilters_ANDLogic(t *testing.T) {
	router, tenantRepo := createViewsTestRouter()
	tenantRepo.allViews = sampleViews()

	// Filter: tenant=acme AND status=valid → should return 2 views (both acme views are valid)
	req := httptest.NewRequest(http.MethodGet, "/admin/views?tenant=acme&status=valid", nil)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		Views      []usecase.ViewListItem    `json:"views"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	json.Unmarshal(env.Data, &data)

	if len(data.Views) != 2 {
		t.Fatalf("expected 2 views for tenant=acme AND status=valid, got %d", len(data.Views))
	}
	for _, v := range data.Views {
		if !strings.Contains(strings.ToLower(v.TenantName), "acme") {
			t.Errorf("expected tenant name to contain 'acme', got %q", v.TenantName)
		}
		if !v.IsValid {
			t.Errorf("expected view to be valid, got invalid view %q", v.ViewName)
		}
	}
}

func TestHandleListAllViews_MultipleFilters_TenantAndSearch(t *testing.T) {
	router, tenantRepo := createViewsTestRouter()
	tenantRepo.allViews = sampleViews()

	// Filter: tenant=beta AND search=order → should return 1 view (order-summary from beta-inc)
	req := httptest.NewRequest(http.MethodGet, "/admin/views?tenant=beta&search=order", nil)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		Views []usecase.ViewListItem `json:"views"`
	}
	json.Unmarshal(env.Data, &data)

	if len(data.Views) != 1 {
		t.Fatalf("expected 1 view for tenant=beta AND search=order, got %d", len(data.Views))
	}
	if data.Views[0].ViewName != "order-summary" {
		t.Errorf("expected view name 'order-summary', got %q", data.Views[0].ViewName)
	}
}

func TestHandleListAllViews_MultipleFilters_AllThree(t *testing.T) {
	router, tenantRepo := createViewsTestRouter()
	tenantRepo.allViews = sampleViews()

	// Filter: tenant=beta AND status=valid AND search=inventory → should return 1 view
	req := httptest.NewRequest(http.MethodGet, "/admin/views?tenant=beta&status=valid&search=inventory", nil)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		Views []usecase.ViewListItem `json:"views"`
	}
	json.Unmarshal(env.Data, &data)

	if len(data.Views) != 1 {
		t.Fatalf("expected 1 view for tenant=beta AND status=valid AND search=inventory, got %d", len(data.Views))
	}
	if data.Views[0].ViewName != "inventory-check" {
		t.Errorf("expected view name 'inventory-check', got %q", data.Views[0].ViewName)
	}
}

func TestHandleListAllViews_EmptyResults(t *testing.T) {
	router, tenantRepo := createViewsTestRouter()
	tenantRepo.allViews = sampleViews()

	// Filter that matches nothing
	req := httptest.NewRequest(http.MethodGet, "/admin/views?tenant=nonexistent", nil)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		Views      json.RawMessage           `json:"views"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	json.Unmarshal(env.Data, &data)

	// Verify views is an empty array (not null)
	if string(data.Views) != "[]" {
		t.Errorf("expected empty array '[]', got %s", string(data.Views))
	}
	if data.Pagination.Total != 0 {
		t.Errorf("expected pagination total 0, got %d", data.Pagination.Total)
	}
	if data.Pagination.HasNext {
		t.Error("expected has_next to be false")
	}
}

func TestHandleListAllViews_EmptyResults_NoViews(t *testing.T) {
	router, tenantRepo := createViewsTestRouter()
	tenantRepo.allViews = nil // No views at all

	req := httptest.NewRequest(http.MethodGet, "/admin/views", nil)
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		Views      json.RawMessage           `json:"views"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	json.Unmarshal(env.Data, &data)

	// Verify views is an empty array (not null)
	if string(data.Views) != "[]" {
		t.Errorf("expected empty array '[]', got %s", string(data.Views))
	}
	if data.Pagination.Total != 0 {
		t.Errorf("expected pagination total 0, got %d", data.Pagination.Total)
	}
}

func TestHandleListAllViews_InvalidPagination(t *testing.T) {
	router, _ := createViewsTestRouter()

	req := httptest.NewRequest(http.MethodGet, "/admin/views?limit=-1", nil)
	req.Header.Set("Content-Type", "application/json")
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
