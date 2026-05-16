package handler

import (
	"bytes"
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

// --- Admin-specific mock implementations ---

type mockAdminServiceRepo struct {
	services          map[string]*domain.ServiceInfo
	crossRelations    []domain.CrossServiceRelation
	upsertErr         error
	setBaseURLErr     error
	createRelationErr error
}

func newMockAdminServiceRepo() *mockAdminServiceRepo {
	return &mockAdminServiceRepo{
		services: make(map[string]*domain.ServiceInfo),
	}
}

func (m *mockAdminServiceRepo) UpsertService(_ context.Context, name, path, rootPath string, entities []string) error {
	if m.upsertErr != nil {
		return m.upsertErr
	}
	m.services[name] = &domain.ServiceInfo{
		Name:     name,
		Path:     path,
		RootPath: rootPath,
		Entities: entities,
	}
	return nil
}

func (m *mockAdminServiceRepo) SetBaseURL(_ context.Context, serviceName, baseURL string) error {
	if m.setBaseURLErr != nil {
		return m.setBaseURLErr
	}
	if svc, ok := m.services[serviceName]; ok {
		svc.BaseURL = baseURL
		return nil
	}
	return nil
}

func (m *mockAdminServiceRepo) GetServiceByName(_ context.Context, name string) (*domain.ServiceInfo, error) {
	return m.services[name], nil
}

func (m *mockAdminServiceRepo) GetServiceForEntity(_ context.Context, _ string) (*domain.ServiceInfo, error) {
	return nil, nil
}

func (m *mockAdminServiceRepo) ListServices(_ context.Context) ([]domain.ServiceInfo, error) {
	result := make([]domain.ServiceInfo, 0, len(m.services))
	for _, svc := range m.services {
		result = append(result, *svc)
	}
	return result, nil
}

func (m *mockAdminServiceRepo) CreateCrossServiceRelation(_ context.Context, rel *domain.CrossServiceRelation) error {
	if m.createRelationErr != nil {
		return m.createRelationErr
	}
	m.crossRelations = append(m.crossRelations, *rel)
	return nil
}

func (m *mockAdminServiceRepo) ListCrossServiceRelations(_ context.Context) ([]domain.CrossServiceRelation, error) {
	return m.crossRelations, nil
}

func (m *mockAdminServiceRepo) ListCrossServiceRelationsPaginated(_ context.Context, params domain.PaginationParams) ([]domain.CrossServiceRelation, int, error) {
	total := len(m.crossRelations)
	start := params.Offset
	if start > total {
		start = total
	}
	end := start + params.Limit
	if end > total {
		end = total
	}
	return m.crossRelations[start:end], total, nil
}

func (m *mockAdminServiceRepo) GetCrossServiceRelation(_ context.Context, id string) (*domain.CrossServiceRelation, error) {
	for i := range m.crossRelations {
		if m.crossRelations[i].ID == id {
			return &m.crossRelations[i], nil
		}
	}
	return nil, nil
}

func (m *mockAdminServiceRepo) DeleteCrossServiceRelation(_ context.Context, id string) error {
	for i := range m.crossRelations {
		if m.crossRelations[i].ID == id {
			m.crossRelations = append(m.crossRelations[:i], m.crossRelations[i+1:]...)
			return nil
		}
	}
	return nil
}

// mockAdminTenantRepo extends the mock tenant repo for admin tests.
type mockAdminTenantRepo struct {
	tenants    []domain.Tenant
	views      map[string][]domain.TenantView
	viewsByID  map[string]*domain.TenantView
	createErr  error
	nameExists map[string]bool
}

func newMockAdminTenantRepo() *mockAdminTenantRepo {
	return &mockAdminTenantRepo{
		views:      make(map[string][]domain.TenantView),
		viewsByID:  make(map[string]*domain.TenantView),
		nameExists: make(map[string]bool),
	}
}

func (m *mockAdminTenantRepo) CreateTenant(_ context.Context, tenant *domain.Tenant) error {
	if m.createErr != nil {
		return m.createErr
	}
	m.tenants = append(m.tenants, *tenant)
	return nil
}

func (m *mockAdminTenantRepo) GetTenant(_ context.Context, id string) (*domain.Tenant, error) {
	for i := range m.tenants {
		if m.tenants[i].ID == id {
			return &m.tenants[i], nil
		}
	}
	return nil, nil
}

func (m *mockAdminTenantRepo) GetTenantByName(_ context.Context, name string) (*domain.Tenant, error) {
	for i := range m.tenants {
		if m.tenants[i].Name == name {
			return &m.tenants[i], nil
		}
	}
	return nil, nil
}

func (m *mockAdminTenantRepo) UpdateTenant(_ context.Context, tenant *domain.Tenant) error {
	for i := range m.tenants {
		if m.tenants[i].ID == tenant.ID {
			m.tenants[i] = *tenant
			return nil
		}
	}
	return nil
}

func (m *mockAdminTenantRepo) ListTenants(_ context.Context) ([]domain.Tenant, error) {
	return m.tenants, nil
}

func (m *mockAdminTenantRepo) HasAuditLogs(_ context.Context, _ string) (bool, error) {
	return false, nil
}

func (m *mockAdminTenantRepo) DeleteTenant(_ context.Context, tenantID string) error {
	for i := range m.tenants {
		if m.tenants[i].ID == tenantID {
			m.tenants = append(m.tenants[:i], m.tenants[i+1:]...)
			return nil
		}
	}
	return nil
}

func (m *mockAdminTenantRepo) CreateView(_ context.Context, view *domain.TenantView) error {
	m.views[view.TenantID] = append(m.views[view.TenantID], *view)
	m.viewsByID[view.ID] = view
	return nil
}

func (m *mockAdminTenantRepo) GetView(_ context.Context, tenantID, viewName string) (*domain.TenantView, error) {
	for i := range m.views[tenantID] {
		if m.views[tenantID][i].Name == viewName {
			return &m.views[tenantID][i], nil
		}
	}
	return nil, nil
}

func (m *mockAdminTenantRepo) GetViewByID(_ context.Context, viewID string) (*domain.TenantView, error) {
	if v, ok := m.viewsByID[viewID]; ok {
		return v, nil
	}
	return nil, nil
}

func (m *mockAdminTenantRepo) UpdateView(_ context.Context, view *domain.TenantView) error {
	m.viewsByID[view.ID] = view
	return nil
}

func (m *mockAdminTenantRepo) DeleteView(_ context.Context, viewID string) error {
	delete(m.viewsByID, viewID)
	return nil
}

func (m *mockAdminTenantRepo) ListViews(_ context.Context, tenantID string) ([]domain.TenantView, error) {
	return m.views[tenantID], nil
}

func (m *mockAdminTenantRepo) ViewNameExists(_ context.Context, tenantID, viewName string) (bool, error) {
	key := tenantID + ":" + viewName
	return m.nameExists[key], nil
}

func (m *mockAdminTenantRepo) ListAllViewsPaginated(_ context.Context, _ usecase.ViewListFilter, _ domain.PaginationParams) ([]usecase.ViewListItem, int, error) {
	return nil, 0, nil
}

// mockCachePort implements usecase.CachePort for testing.
type mockCachePort struct{}

func (m *mockCachePort) Delete(_ context.Context, _ string) error        { return nil }
func (m *mockCachePort) DeletePattern(_ context.Context, _ string) error { return nil }

// --- Test helpers ---

func createAdminTestRouter() (*gin.Engine, *mockAdminTenantRepo, *mockAdminServiceRepo, *mockSchemaRepo) {
	tenantRepo := newMockAdminTenantRepo()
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
		admin.POST("/tenants", adminHandler.HandleCreateTenant)
		admin.GET("/tenants", adminHandler.HandleListTenants)
		admin.DELETE("/tenants/:id", adminHandler.HandleDeleteTenant)
		admin.POST("/tenants/:tenantID/views", adminHandler.HandleCreateView)
		admin.GET("/tenants/:tenantID/views", adminHandler.HandleListViews)
		admin.GET("/tenants/:tenantID/views/:viewName/docs", adminHandler.HandleGenerateDoc)
		admin.PUT("/views/:viewID", adminHandler.HandleUpdateView)
		admin.DELETE("/views/:viewID", adminHandler.HandleDeleteView)
		admin.PUT("/services/:serviceName/base-url", adminHandler.HandleSetBaseURL)
		admin.PUT("/services/:serviceName/compatibility", adminHandler.HandleSetCompatibility)
		admin.GET("/services", adminHandler.HandleListServices)
		admin.POST("/relations/cross-service", adminHandler.HandleCreateCrossServiceRelation)
		admin.GET("/relations/cross-service", adminHandler.HandleListCrossServiceRelations)
		admin.DELETE("/relations/:id", adminHandler.HandleDeleteCrossServiceRelation)
	}

	return router, tenantRepo, serviceRepo, schemaRepo
}

func makeAdminRequest(method, path string, body interface{}) *http.Request {
	var req *http.Request
	if body != nil {
		jsonBody, _ := json.Marshal(body)
		req = httptest.NewRequest(method, path, bytes.NewReader(jsonBody))
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	req.Header.Set("Content-Type", "application/json")
	return req
}

// --- Tests ---

// jsendEnvelope is a helper type for decoding JSend responses in tests.
type jsendEnvelope struct {
	Status  string          `json:"status"`
	Data    json.RawMessage `json:"data"`
	Message string          `json:"message,omitempty"`
	Code    int             `json:"code,omitempty"`
}

func TestAdminHandler_CreateTenant_Success(t *testing.T) {
	router, _, _, _ := createAdminTestRouter()

	body := createTenantRequest{Name: "acme", APIKey: "key-123"}
	req := makeAdminRequest(http.MethodPost, "/admin/tenants", body)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if env.Status != "success" {
		t.Fatalf("expected status 'success', got %q", env.Status)
	}

	var data struct {
		Tenant tenantResponse `json:"tenant"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("failed to decode data: %v", err)
	}

	if data.Tenant.Name != "acme" {
		t.Errorf("expected tenant name 'acme', got %q", data.Tenant.Name)
	}
	if data.Tenant.ID == "" {
		t.Error("expected non-empty tenant ID")
	}
	if !data.Tenant.IsActive {
		t.Error("expected tenant to be active")
	}
}

func TestAdminHandler_CreateTenant_MissingFields(t *testing.T) {
	router, _, _, _ := createAdminTestRouter()

	body := createTenantRequest{Name: "", APIKey: ""}
	req := makeAdminRequest(http.MethodPost, "/admin/tenants", body)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestAdminHandler_CreateTenant_Duplicate(t *testing.T) {
	router, _, _, _ := createAdminTestRouter()

	body := createTenantRequest{Name: "acme", APIKey: "key-123"}

	// First create
	req := makeAdminRequest(http.MethodPost, "/admin/tenants", body)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected first create to succeed with 201, got %d", rr.Code)
	}

	// Second create (duplicate)
	req = makeAdminRequest(http.MethodPost, "/admin/tenants", body)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusConflict {
		t.Fatalf("expected status 409 for duplicate, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestAdminHandler_ListTenants(t *testing.T) {
	router, _, _, _ := createAdminTestRouter()

	// Create two tenants
	body1 := createTenantRequest{Name: "tenant-a", APIKey: "key-a"}
	req := makeAdminRequest(http.MethodPost, "/admin/tenants", body1)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	body2 := createTenantRequest{Name: "tenant-b", APIKey: "key-b"}
	req = makeAdminRequest(http.MethodPost, "/admin/tenants", body2)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	// List tenants
	req = makeAdminRequest(http.MethodGet, "/admin/tenants", nil)
	rr = httptest.NewRecorder()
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
		Tenants    []tenantResponse       `json:"tenants"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("failed to decode data: %v", err)
	}

	if len(data.Tenants) != 2 {
		t.Fatalf("expected 2 tenants, got %d", len(data.Tenants))
	}
	if data.Pagination.Total != 2 {
		t.Errorf("expected pagination total 2, got %d", data.Pagination.Total)
	}
	if data.Pagination.HasNext {
		t.Error("expected has_next to be false")
	}
}

func TestAdminHandler_ListTenants_WithPagination(t *testing.T) {
	router, _, _, _ := createAdminTestRouter()

	// Create 3 tenants
	for _, name := range []string{"tenant-a", "tenant-b", "tenant-c"} {
		body := createTenantRequest{Name: name, APIKey: "key-" + name}
		req := makeAdminRequest(http.MethodPost, "/admin/tenants", body)
		rr := httptest.NewRecorder()
		router.ServeHTTP(rr, req)
	}

	// List with limit=2, offset=0
	req := makeAdminRequest(http.MethodGet, "/admin/tenants?limit=2&offset=0", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		Tenants    []tenantResponse       `json:"tenants"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	json.Unmarshal(env.Data, &data)

	if len(data.Tenants) != 2 {
		t.Fatalf("expected 2 tenants, got %d", len(data.Tenants))
	}
	if data.Pagination.Total != 3 {
		t.Errorf("expected pagination total 3, got %d", data.Pagination.Total)
	}
	if !data.Pagination.HasNext {
		t.Error("expected has_next to be true")
	}
}

func TestAdminHandler_ListTenants_InvalidPagination(t *testing.T) {
	router, _, _, _ := createAdminTestRouter()

	req := makeAdminRequest(http.MethodGet, "/admin/tenants?limit=abc", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestAdminHandler_DeleteTenant(t *testing.T) {
	router, _, _, _ := createAdminTestRouter()

	// Create a tenant
	body := createTenantRequest{Name: "to-delete", APIKey: "key-del"}
	req := makeAdminRequest(http.MethodPost, "/admin/tenants", body)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)
	var data struct {
		Tenant tenantResponse `json:"tenant"`
	}
	json.Unmarshal(env.Data, &data)

	// Delete the tenant
	req = makeAdminRequest(http.MethodDelete, "/admin/tenants/"+data.Tenant.ID, nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var delEnv jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&delEnv)
	if delEnv.Status != "success" {
		t.Fatalf("expected status 'success', got %q", delEnv.Status)
	}

	// Verify tenant is gone from list
	req = makeAdminRequest(http.MethodGet, "/admin/tenants", nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	var listEnv jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&listEnv)
	var listData struct {
		Tenants []tenantResponse `json:"tenants"`
	}
	json.Unmarshal(listEnv.Data, &listData)

	if len(listData.Tenants) != 0 {
		t.Errorf("expected 0 tenants after delete, got %d", len(listData.Tenants))
	}
}

func TestAdminHandler_CreateView_Success(t *testing.T) {
	router, _, _, _ := createAdminTestRouter()

	// Create a tenant first
	tenantBody := createTenantRequest{Name: "acme", APIKey: "key-123"}
	req := makeAdminRequest(http.MethodPost, "/admin/tenants", tenantBody)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	var tenantEnv jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&tenantEnv)
	var tenantData struct {
		Tenant tenantResponse `json:"tenant"`
	}
	json.Unmarshal(tenantEnv.Data, &tenantData)

	// Create a view
	viewBody := createViewRequest{
		Name:             "default-view",
		ResponseFormat:   "flatten",
		RestrictedFields: []string{},
	}
	req = makeAdminRequest(http.MethodPost, "/admin/tenants/"+tenantData.Tenant.ID+"/views", viewBody)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if env.Status != "success" {
		t.Fatalf("expected status 'success', got %q", env.Status)
	}

	var data struct {
		View viewResponse `json:"view"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("failed to decode data: %v", err)
	}

	if data.View.Name != "default-view" {
		t.Errorf("expected view name 'default-view', got %q", data.View.Name)
	}
	if data.View.TenantID != tenantData.Tenant.ID {
		t.Errorf("expected tenant ID %q, got %q", tenantData.Tenant.ID, data.View.TenantID)
	}
	if data.View.ResponseFormat != "flatten" {
		t.Errorf("expected response format 'flatten', got %q", data.View.ResponseFormat)
	}
}

func TestAdminHandler_CreateView_MissingName(t *testing.T) {
	router, _, _, _ := createAdminTestRouter()

	viewBody := createViewRequest{
		Name:           "",
		ResponseFormat: "flatten",
	}
	req := makeAdminRequest(http.MethodPost, "/admin/tenants/tenant-1/views", viewBody)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestAdminHandler_ListViews(t *testing.T) {
	router, _, _, _ := createAdminTestRouter()

	// Create a tenant
	tenantBody := createTenantRequest{Name: "acme", APIKey: "key-123"}
	req := makeAdminRequest(http.MethodPost, "/admin/tenants", tenantBody)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	var tenantEnv jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&tenantEnv)
	var tenantData struct {
		Tenant tenantResponse `json:"tenant"`
	}
	json.Unmarshal(tenantEnv.Data, &tenantData)

	// Create two views
	for _, name := range []string{"view-a", "view-b"} {
		viewBody := createViewRequest{Name: name, ResponseFormat: "flatten"}
		req = makeAdminRequest(http.MethodPost, "/admin/tenants/"+tenantData.Tenant.ID+"/views", viewBody)
		rr = httptest.NewRecorder()
		router.ServeHTTP(rr, req)
	}

	// List views
	req = makeAdminRequest(http.MethodGet, "/admin/tenants/"+tenantData.Tenant.ID+"/views", nil)
	rr = httptest.NewRecorder()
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
		Views      []viewResponse            `json:"views"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("failed to decode data: %v", err)
	}

	if len(data.Views) != 2 {
		t.Fatalf("expected 2 views, got %d", len(data.Views))
	}
	if data.Pagination.Total != 2 {
		t.Errorf("expected pagination total 2, got %d", data.Pagination.Total)
	}
}

func TestAdminHandler_SetBaseURL_Success(t *testing.T) {
	router, _, serviceRepo, _ := createAdminTestRouter()

	// Pre-populate a service
	serviceRepo.services["merchant-service"] = &domain.ServiceInfo{
		Name: "merchant-service",
		Path: "/merchants",
	}

	body := setBaseURLRequest{BaseURL: "https://api.example.com"}
	req := makeAdminRequest(http.MethodPut, "/admin/services/merchant-service/base-url", body)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	if serviceRepo.services["merchant-service"].BaseURL != "https://api.example.com" {
		t.Errorf("expected base URL to be set, got %q", serviceRepo.services["merchant-service"].BaseURL)
	}
}

func TestAdminHandler_SetBaseURL_MissingURL(t *testing.T) {
	router, _, _, _ := createAdminTestRouter()

	body := setBaseURLRequest{BaseURL: ""}
	req := makeAdminRequest(http.MethodPut, "/admin/services/merchant-service/base-url", body)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestAdminHandler_SetCompatibility_Success(t *testing.T) {
	router, _, _, schemaRepo := createAdminTestRouter()

	body := setCompatibilityRequest{Mode: "BACKWARD"}
	req := makeAdminRequest(http.MethodPut, "/admin/services/merchant-service/compatibility", body)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	if schemaRepo.compatModes["merchant-service"] != domain.CompatBackward {
		t.Errorf("expected compatibility mode BACKWARD, got %q", schemaRepo.compatModes["merchant-service"])
	}
}

func TestAdminHandler_SetCompatibility_InvalidMode(t *testing.T) {
	router, _, _, _ := createAdminTestRouter()

	body := setCompatibilityRequest{Mode: "INVALID"}
	req := makeAdminRequest(http.MethodPut, "/admin/services/merchant-service/compatibility", body)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestAdminHandler_CreateCrossServiceRelation_Success(t *testing.T) {
	router, _, serviceRepo, _ := createAdminTestRouter()

	body := createCrossServiceRelationRequest{
		SourceServiceID: "svc-1",
		SourceEntity:    "Order",
		SourceField:     "merchant_id",
		TargetServiceID: "svc-2",
		TargetEntity:    "Merchant",
		TargetField:     "merchant_id",
	}
	req := makeAdminRequest(http.MethodPost, "/admin/relations/cross-service", body)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d: %s", rr.Code, rr.Body.String())
	}

	if len(serviceRepo.crossRelations) != 1 {
		t.Fatalf("expected 1 cross-service relation, got %d", len(serviceRepo.crossRelations))
	}

	rel := serviceRepo.crossRelations[0]
	if rel.SourceServiceID != "svc-1" || rel.TargetServiceID != "svc-2" {
		t.Errorf("unexpected relation: %+v", rel)
	}
}

func TestAdminHandler_CreateCrossServiceRelation_MissingFields(t *testing.T) {
	router, _, _, _ := createAdminTestRouter()

	body := createCrossServiceRelationRequest{
		SourceServiceID: "svc-1",
		SourceEntity:    "",
		SourceField:     "merchant_id",
		TargetServiceID: "svc-2",
		TargetEntity:    "Merchant",
		TargetField:     "merchant_id",
	}
	req := makeAdminRequest(http.MethodPost, "/admin/relations/cross-service", body)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestAdminHandler_ListCrossServiceRelations_Success(t *testing.T) {
	router, _, serviceRepo, _ := createAdminTestRouter()

	// Create some relations
	for _, rel := range []domain.CrossServiceRelation{
		{ID: "rel-1", SourceServiceID: "svc-1", SourceEntity: "Order", SourceField: "customer_id", TargetServiceID: "svc-2", TargetEntity: "Customer", TargetField: "customer_id"},
		{ID: "rel-2", SourceServiceID: "svc-2", SourceEntity: "Customer", SourceField: "merchant_id", TargetServiceID: "svc-3", TargetEntity: "Merchant", TargetField: "merchant_id"},
		{ID: "rel-3", SourceServiceID: "svc-1", SourceEntity: "Order", SourceField: "product_id", TargetServiceID: "svc-3", TargetEntity: "Product", TargetField: "product_id"},
	} {
		serviceRepo.crossRelations = append(serviceRepo.crossRelations, rel)
	}

	req := makeAdminRequest(http.MethodGet, "/admin/relations/cross-service", nil)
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
		Relations []struct {
			ID              string `json:"id"`
			SourceServiceID string `json:"source_service_id"`
			SourceEntity    string `json:"source_entity"`
			SourceField     string `json:"source_field"`
			TargetServiceID string `json:"target_service_id"`
			TargetEntity    string `json:"target_entity"`
			TargetField     string `json:"target_field"`
			CreatedAt       string `json:"created_at"`
		} `json:"relations"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("failed to decode data: %v", err)
	}

	if len(data.Relations) != 3 {
		t.Fatalf("expected 3 relations, got %d", len(data.Relations))
	}
	if data.Pagination.Total != 3 {
		t.Errorf("expected pagination total 3, got %d", data.Pagination.Total)
	}
	if data.Pagination.HasNext {
		t.Error("expected has_next to be false")
	}

	// Verify field names are snake_case
	if data.Relations[0].ID != "rel-1" {
		t.Errorf("expected first relation ID 'rel-1', got %q", data.Relations[0].ID)
	}
	if data.Relations[0].SourceServiceID != "svc-1" {
		t.Errorf("expected source_service_id 'svc-1', got %q", data.Relations[0].SourceServiceID)
	}
	if data.Relations[0].SourceEntity != "Order" {
		t.Errorf("expected source_entity 'Order', got %q", data.Relations[0].SourceEntity)
	}
	if data.Relations[0].SourceField != "customer_id" {
		t.Errorf("expected source_field 'customer_id', got %q", data.Relations[0].SourceField)
	}
	if data.Relations[0].TargetServiceID != "svc-2" {
		t.Errorf("expected target_service_id 'svc-2', got %q", data.Relations[0].TargetServiceID)
	}
	if data.Relations[0].TargetEntity != "Customer" {
		t.Errorf("expected target_entity 'Customer', got %q", data.Relations[0].TargetEntity)
	}
	if data.Relations[0].TargetField != "customer_id" {
		t.Errorf("expected target_field 'customer_id', got %q", data.Relations[0].TargetField)
	}
}

func TestAdminHandler_ListCrossServiceRelations_WithPagination(t *testing.T) {
	router, _, serviceRepo, _ := createAdminTestRouter()

	// Create 5 relations
	for i := 0; i < 5; i++ {
		serviceRepo.crossRelations = append(serviceRepo.crossRelations, domain.CrossServiceRelation{
			ID:              fmt.Sprintf("rel-%d", i+1),
			SourceServiceID: "svc-1",
			SourceEntity:    "Order",
			SourceField:     "field",
			TargetServiceID: "svc-2",
			TargetEntity:    "Customer",
			TargetField:     "field",
		})
	}

	// Request with limit=2, offset=0
	req := makeAdminRequest(http.MethodGet, "/admin/relations/cross-service?limit=2&offset=0", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		Relations  []json.RawMessage         `json:"relations"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	json.Unmarshal(env.Data, &data)

	if len(data.Relations) != 2 {
		t.Fatalf("expected 2 relations, got %d", len(data.Relations))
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
	if data.Pagination.Offset != 0 {
		t.Errorf("expected offset 0, got %d", data.Pagination.Offset)
	}
}

func TestAdminHandler_ListCrossServiceRelations_EmptyList(t *testing.T) {
	router, _, _, _ := createAdminTestRouter()

	req := makeAdminRequest(http.MethodGet, "/admin/relations/cross-service", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		Relations  []json.RawMessage         `json:"relations"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	json.Unmarshal(env.Data, &data)

	if len(data.Relations) != 0 {
		t.Fatalf("expected 0 relations, got %d", len(data.Relations))
	}
	if data.Pagination.Total != 0 {
		t.Errorf("expected pagination total 0, got %d", data.Pagination.Total)
	}
}

func TestAdminHandler_ListCrossServiceRelations_InvalidPagination(t *testing.T) {
	router, _, _, _ := createAdminTestRouter()

	req := makeAdminRequest(http.MethodGet, "/admin/relations/cross-service?limit=-1", nil)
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

func TestAdminHandler_DeleteCrossServiceRelation_Success(t *testing.T) {
	router, _, serviceRepo, _ := createAdminTestRouter()

	// Pre-populate a relation
	serviceRepo.crossRelations = append(serviceRepo.crossRelations, domain.CrossServiceRelation{
		ID:              "rel-to-delete",
		SourceServiceID: "svc-1",
		SourceEntity:    "Order",
		SourceField:     "customer_id",
		TargetServiceID: "svc-2",
		TargetEntity:    "Customer",
		TargetField:     "customer_id",
	})

	req := makeAdminRequest(http.MethodDelete, "/admin/relations/rel-to-delete", nil)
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

	// data should be null
	if string(env.Data) != "null" {
		t.Errorf("expected data to be null, got %s", string(env.Data))
	}

	// Verify relation is removed
	if len(serviceRepo.crossRelations) != 0 {
		t.Errorf("expected 0 relations after delete, got %d", len(serviceRepo.crossRelations))
	}
}

func TestAdminHandler_DeleteCrossServiceRelation_NotFound(t *testing.T) {
	router, _, _, _ := createAdminTestRouter()

	req := makeAdminRequest(http.MethodDelete, "/admin/relations/non-existent-id", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if env.Status != "fail" {
		t.Fatalf("expected status 'fail', got %q", env.Status)
	}

	var data map[string]string
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("failed to decode data: %v", err)
	}

	expected := "relation 'non-existent-id' not found"
	if data["relation"] != expected {
		t.Errorf("expected error message %q, got %q", expected, data["relation"])
	}
}

func TestAdminHandler_DeleteCrossServiceRelation_VerifyRemovedFromList(t *testing.T) {
	router, _, serviceRepo, _ := createAdminTestRouter()

	// Pre-populate two relations
	serviceRepo.crossRelations = append(serviceRepo.crossRelations,
		domain.CrossServiceRelation{
			ID:              "rel-1",
			SourceServiceID: "svc-1",
			SourceEntity:    "Order",
			SourceField:     "customer_id",
			TargetServiceID: "svc-2",
			TargetEntity:    "Customer",
			TargetField:     "customer_id",
		},
		domain.CrossServiceRelation{
			ID:              "rel-2",
			SourceServiceID: "svc-2",
			SourceEntity:    "Customer",
			SourceField:     "merchant_id",
			TargetServiceID: "svc-3",
			TargetEntity:    "Merchant",
			TargetField:     "merchant_id",
		},
	)

	// Delete rel-1
	req := makeAdminRequest(http.MethodDelete, "/admin/relations/rel-1", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	// List relations and verify rel-1 is gone
	req = makeAdminRequest(http.MethodGet, "/admin/relations/cross-service", nil)
	rr = httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var data struct {
		Relations []struct {
			ID string `json:"id"`
		} `json:"relations"`
		Pagination domain.PaginationMetadata `json:"pagination"`
	}
	json.Unmarshal(env.Data, &data)

	if len(data.Relations) != 1 {
		t.Fatalf("expected 1 relation after delete, got %d", len(data.Relations))
	}
	if data.Relations[0].ID != "rel-2" {
		t.Errorf("expected remaining relation to be 'rel-2', got %q", data.Relations[0].ID)
	}
	if data.Pagination.Total != 1 {
		t.Errorf("expected pagination total 1, got %d", data.Pagination.Total)
	}
}
