package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/datahub-federation/datahub-federation/internal/federation/domain"
	"github.com/datahub-federation/datahub-federation/internal/federation/usecase"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// mockTenantPolicyClient is a test double for port.TenantPolicyClient.
type mockTenantPolicyClient struct {
	viewConfig *domain.ViewConfig
	viewErr    error
	tenant     *domain.Tenant
	tenantErr  error
}

func (m *mockTenantPolicyClient) GetViewConfig(_ context.Context, _, _ string) (*domain.ViewConfig, error) {
	return m.viewConfig, m.viewErr
}

func (m *mockTenantPolicyClient) GetTenantByAPIKey(_ context.Context, _ string) (*domain.Tenant, error) {
	return m.tenant, m.tenantErr
}

// mockServiceDiscovery is a test double for usecase.ServiceDiscoveryClient.
type mockServiceDiscovery struct {
	serviceInfo *usecase.ServiceInfo
	serviceErr  error
	fullURL     string
	urlErr      error
}

func (m *mockServiceDiscovery) GetServiceForEntity(_ context.Context, _ string) (*usecase.ServiceInfo, error) {
	return m.serviceInfo, m.serviceErr
}

func (m *mockServiceDiscovery) ResolveFullURL(_ context.Context, _ string) (string, error) {
	return m.fullURL, m.urlErr
}

// mockSchemaRegistry is a test double for usecase.SchemaRegistryClient.
type mockSchemaRegistry struct {
	schema *domain.EntitySchema
	err    error
}

func (m *mockSchemaRegistry) GetEntitySchema(_ context.Context, _ string) (*domain.EntitySchema, error) {
	return m.schema, m.err
}

// setupTestContext creates a gin context for testing with optional tenant ID.
func setupTestContext(method, url string, tenantID string) (*gin.Context, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(method, url, nil)
	if tenantID != "" {
		c.Set(tenantIDKey, tenantID)
	}
	return c, rec
}

func TestServer_HandleRequest_NoTenantID(t *testing.T) {
	server := NewServer(nil, nil, nil, nil, nil, nil)

	c, rec := setupTestContext(http.MethodGet, "/v1/data/myview?entity=users", "")

	server.HandleRequest(c)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", rec.Code)
	}
}

func TestServer_HandleRequest_NoViewName(t *testing.T) {
	server := NewServer(nil, nil, nil, nil, nil, nil)

	c, rec := setupTestContext(http.MethodGet, "/v1/data", "tenant-1")
	// No path param and no query param for view

	server.HandleRequest(c)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
}

func TestServer_HandleRequest_ViewNotFound(t *testing.T) {
	tenantPolicy := &mockTenantPolicyClient{viewConfig: nil, viewErr: nil}
	server := NewServer(tenantPolicy, nil, nil, nil, nil, nil)

	c, rec := setupTestContext(http.MethodGet, "/v1/data?view=nonexistent&entity=users", "tenant-1")
	c.Request.URL.RawQuery = "view=nonexistent&entity=users"

	server.HandleRequest(c)

	if rec.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", rec.Code)
	}

	var resp errorResponse
	json.NewDecoder(rec.Body).Decode(&resp)
	if resp.Message != "view not found or not assigned to tenant" {
		t.Errorf("unexpected error message: %q", resp.Message)
	}
}

func TestServer_HandleRequest_NoEntities(t *testing.T) {
	viewConfig := &domain.ViewConfig{
		ID:             "view-1",
		TenantID:       "tenant-1",
		Name:           "myview",
		ResponseFormat: domain.TransformFlatten,
	}
	tenantPolicy := &mockTenantPolicyClient{viewConfig: viewConfig}
	server := NewServer(tenantPolicy, nil, nil, nil, nil, nil)

	c, rec := setupTestContext(http.MethodGet, "/v1/data?view=myview", "tenant-1")
	c.Request.URL.RawQuery = "view=myview"

	server.HandleRequest(c)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
}

func TestServer_HandleRequest_FullPipeline(t *testing.T) {
	viewConfig := &domain.ViewConfig{
		ID:               "view-1",
		TenantID:         "tenant-1",
		Name:             "myview",
		ResponseFormat:   domain.TransformFlatten,
		RestrictedFields: []string{},
	}

	tenantPolicy := &mockTenantPolicyClient{viewConfig: viewConfig}

	schemaRegistry := &mockSchemaRegistry{
		schema: &domain.EntitySchema{
			Name: "users",
			Fields: []domain.FieldSchema{
				{Name: "id", Type: "string", IsID: true},
				{Name: "name", Type: "string"},
			},
		},
	}

	serviceDiscovery := &mockServiceDiscovery{
		serviceInfo: &usecase.ServiceInfo{
			Name:     "user-service",
			Entities: []string{"users"},
		},
		fullURL: "http://user-service/graphql",
	}

	mockClient := &mockAPISourceClient{
		fetchFn: func(ctx context.Context, task domain.FetchTask) domain.FetchResult {
			return domain.FetchResult{
				ServiceName: task.ServiceName,
				Data: map[string]interface{}{
					"users": []interface{}{
						map[string]interface{}{"id": "1", "name": "Alice"},
					},
				},
			}
		},
	}
	workerPool := NewWorkerPool(mockClient, WorkerPoolConfig{PoolSize: 10})

	validator := usecase.NewRequestValidator(schemaRegistry)
	orchestrator := usecase.NewRequestOrchestrator(serviceDiscovery, workerPool)
	transformer := usecase.NewDynamicTransformer(nil, nil)
	filter := usecase.NewFieldFilter()

	server := NewServer(tenantPolicy, orchestrator, validator, transformer, filter, nil)

	c, rec := setupTestContext(http.MethodGet, "/v1/data?view=myview&entity=users", "tenant-1")
	c.Request.URL.RawQuery = "view=myview&entity=users"

	server.HandleRequest(c)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
		t.Logf("body: %s", rec.Body.String())
	}

	var resp bundleHTTPResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if resp.StatusCode != 200 {
		t.Errorf("expected response status_code 200, got %d", resp.StatusCode)
	}
}

func TestServer_HandleHealth(t *testing.T) {
	server := NewServer(nil, nil, nil, nil, nil, nil)

	c, rec := setupTestContext(http.MethodGet, "/health", "")

	server.HandleHealth(c)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}

	var resp map[string]string
	json.NewDecoder(rec.Body).Decode(&resp)
	if resp["status"] != "ok" {
		t.Errorf("expected status 'ok', got %q", resp["status"])
	}
}
