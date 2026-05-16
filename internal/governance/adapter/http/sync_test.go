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

func init() {
	gin.SetMode(gin.TestMode)
}

// --- Mock implementations ---

type mockSchemaRepo struct {
	versions     map[string]*domain.SchemaVersion
	compatModes  map[string]domain.CompatibilityMode
	saveErr      error
	getLatestErr error
	getCompatErr error
}

func newMockSchemaRepo() *mockSchemaRepo {
	return &mockSchemaRepo{
		versions:    make(map[string]*domain.SchemaVersion),
		compatModes: make(map[string]domain.CompatibilityMode),
	}
}

func (m *mockSchemaRepo) GetLatestVersion(_ context.Context, serviceName string) (*domain.SchemaVersion, error) {
	if m.getLatestErr != nil {
		return nil, m.getLatestErr
	}
	return m.versions[serviceName], nil
}

func (m *mockSchemaRepo) GetCompatibilityMode(_ context.Context, serviceName string) (domain.CompatibilityMode, error) {
	if m.getCompatErr != nil {
		return "", m.getCompatErr
	}
	mode, ok := m.compatModes[serviceName]
	if !ok {
		return domain.CompatNone, nil
	}
	return mode, nil
}

func (m *mockSchemaRepo) SaveVersion(_ context.Context, version *domain.SchemaVersion) error {
	if m.saveErr != nil {
		return m.saveErr
	}
	m.versions[version.ServiceName] = version
	return nil
}

func (m *mockSchemaRepo) SetCompatibilityMode(_ context.Context, serviceName string, mode domain.CompatibilityMode) error {
	m.compatModes[serviceName] = mode
	return nil
}

func (m *mockSchemaRepo) GetVersionHistory(_ context.Context, _ string, _ int) ([]domain.SchemaVersion, error) {
	return nil, nil
}

func (m *mockSchemaRepo) ListSchemaVersions(_ context.Context, _ string, _ domain.PaginationParams) ([]domain.SchemaVersionWithCompat, int, error) {
	return nil, 0, nil
}

func (m *mockSchemaRepo) DeleteOldVersions(_ context.Context, _ string, _ int) error {
	return nil
}

type mockServiceRepo struct {
	services  map[string]*domain.ServiceInfo
	upsertErr error
}

func newMockServiceRepo() *mockServiceRepo {
	return &mockServiceRepo{
		services: make(map[string]*domain.ServiceInfo),
	}
}

func (m *mockServiceRepo) UpsertService(_ context.Context, name, path, rootPath string, entities []string) error {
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

func (m *mockServiceRepo) SetBaseURL(_ context.Context, serviceName, baseURL string) error {
	if svc, ok := m.services[serviceName]; ok {
		svc.BaseURL = baseURL
	}
	return nil
}

func (m *mockServiceRepo) GetServiceByName(_ context.Context, name string) (*domain.ServiceInfo, error) {
	return m.services[name], nil
}

func (m *mockServiceRepo) GetServiceForEntity(_ context.Context, _ string) (*domain.ServiceInfo, error) {
	return nil, nil
}

func (m *mockServiceRepo) ListServices(_ context.Context) ([]domain.ServiceInfo, error) {
	return nil, nil
}

type mockTenantRepo struct {
	tenants []domain.Tenant
	views   map[string][]domain.TenantView
}

func newMockTenantRepo() *mockTenantRepo {
	return &mockTenantRepo{
		views: make(map[string][]domain.TenantView),
	}
}

func (m *mockTenantRepo) ListTenants(_ context.Context) ([]domain.Tenant, error) {
	return m.tenants, nil
}

func (m *mockTenantRepo) ListViews(_ context.Context, tenantID string) ([]domain.TenantView, error) {
	return m.views[tenantID], nil
}

func (m *mockTenantRepo) UpdateView(_ context.Context, _ *domain.TenantView) error { return nil }
func (m *mockTenantRepo) CreateTenant(_ context.Context, _ *domain.Tenant) error   { return nil }
func (m *mockTenantRepo) GetTenant(_ context.Context, _ string) (*domain.Tenant, error) {
	return nil, nil
}
func (m *mockTenantRepo) GetTenantByName(_ context.Context, _ string) (*domain.Tenant, error) {
	return nil, nil
}
func (m *mockTenantRepo) UpdateTenant(_ context.Context, _ *domain.Tenant) error { return nil }
func (m *mockTenantRepo) HasAuditLogs(_ context.Context, _ string) (bool, error) { return false, nil }
func (m *mockTenantRepo) DeleteTenant(_ context.Context, _ string) error          { return nil }
func (m *mockTenantRepo) CreateView(_ context.Context, _ *domain.TenantView) error {
	return nil
}
func (m *mockTenantRepo) GetView(_ context.Context, _, _ string) (*domain.TenantView, error) {
	return nil, nil
}
func (m *mockTenantRepo) GetViewByID(_ context.Context, _ string) (*domain.TenantView, error) {
	return nil, nil
}
func (m *mockTenantRepo) DeleteView(_ context.Context, _ string) error { return nil }
func (m *mockTenantRepo) ViewNameExists(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}

func (m *mockTenantRepo) ListAllViewsPaginated(_ context.Context, _ usecase.ViewListFilter, _ domain.PaginationParams) ([]usecase.ViewListItem, int, error) {
	return nil, 0, nil
}

// --- Helper functions ---

func createTestHandler() (*SyncHandler, *mockSchemaRepo, *mockServiceRepo) {
	schemaRepo := newMockSchemaRepo()
	serviceRepo := newMockServiceRepo()
	tenantRepo := newMockTenantRepo()

	sr := usecase.NewSchemaRegistry(schemaRepo)
	sd := usecase.NewServiceDiscoveryManager(serviceRepo)
	vv := usecase.NewViewValidator(tenantRepo)

	handler := NewSyncHandler(sr, sd, vv)
	return handler, schemaRepo, serviceRepo
}

func makeSyncRequest(body interface{}) *http.Request {
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/sync", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	return req
}

func performSync(handler *SyncHandler, body interface{}) *httptest.ResponseRecorder {
	router := gin.New()
	router.POST("/sync", handler.HandleSync)

	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/sync", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	return rr
}

func validSyncPayload() syncRequest {
	return syncRequest{
		RootPath: "/api/v1",
		Services: []syncServicePayload{
			{
				Name: "merchant-service",
				Path: "/merchants",
				Entities: []syncEntityPayload{
					{
						Name: "Merchant",
						Fields: []syncFieldPayload{
							{Name: "merchant_id", Type: "string", IsID: true},
							{Name: "name", Type: "string", IsID: false},
						},
					},
				},
				Relations: []syncRelationPayload{},
			},
		},
	}
}

// --- Tests ---

// syncSuccessData is a helper type for decoding JSend sync success responses in tests.
type syncSuccessData struct {
	SchemaVersionID string                    `json:"schema_version_id"`
	Services        []syncServiceStatusResult `json:"services"`
}

// syncJSendEnvelope is a helper type for decoding JSend responses in sync tests.
type syncJSendEnvelope struct {
	Status  string          `json:"status"`
	Data    json.RawMessage `json:"data"`
	Message string          `json:"message,omitempty"`
	Code    int             `json:"code,omitempty"`
}

func TestHandleSync_Success_NewService(t *testing.T) {
	handler, _, serviceRepo := createTestHandler()

	payload := validSyncPayload()
	rr := performSync(handler, payload)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env syncJSendEnvelope
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if env.Status != "success" {
		t.Fatalf("expected JSend status 'success', got %q", env.Status)
	}

	var resp syncSuccessData
	if err := json.Unmarshal(env.Data, &resp); err != nil {
		t.Fatalf("failed to decode data: %v", err)
	}

	if resp.SchemaVersionID != "merchant-service-v1" {
		t.Errorf("expected schema_version_id 'merchant-service-v1', got %q", resp.SchemaVersionID)
	}

	if len(resp.Services) != 1 {
		t.Fatalf("expected 1 service status, got %d", len(resp.Services))
	}

	svcStatus := resp.Services[0]
	if svcStatus.Name != "merchant-service" {
		t.Errorf("expected service name 'merchant-service', got %q", svcStatus.Name)
	}
	if svcStatus.SchemaVersionID != "merchant-service-v1" {
		t.Errorf("expected service schema_version_id 'merchant-service-v1', got %q", svcStatus.SchemaVersionID)
	}
	if svcStatus.Status != "created" {
		t.Errorf("expected status 'created', got %q", svcStatus.Status)
	}

	if _, ok := serviceRepo.services["merchant-service"]; !ok {
		t.Error("expected service to be upserted in service repo")
	}
}

func TestHandleSync_Success_IdempotentSubmission(t *testing.T) {
	handler, schemaRepo, _ := createTestHandler()

	schemaRepo.versions["merchant-service"] = &domain.SchemaVersion{
		ID:          "merchant-service-v1",
		ServiceName: "merchant-service",
		Version:     1,
		Schema: domain.SchemaMetadata{
			Entities: []domain.EntitySchema{
				{
					Name: "Merchant",
					Fields: []domain.FieldSchema{
						{Name: "merchant_id", Type: "string", IsID: true},
						{Name: "name", Type: "string", IsID: false},
					},
				},
			},
			Relations: []domain.StoredRelation{},
		},
	}

	payload := validSyncPayload()
	rr := performSync(handler, payload)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env syncJSendEnvelope
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	var resp syncSuccessData
	if err := json.Unmarshal(env.Data, &resp); err != nil {
		t.Fatalf("failed to decode data: %v", err)
	}

	if resp.SchemaVersionID != "merchant-service-v1" {
		t.Errorf("expected schema_version_id 'merchant-service-v1', got %q", resp.SchemaVersionID)
	}
}

func TestHandleSync_Success_MultipleServices(t *testing.T) {
	handler, _, _ := createTestHandler()

	payload := syncRequest{
		RootPath: "/api/v1",
		Services: []syncServicePayload{
			{
				Name: "merchant-service",
				Path: "/merchants",
				Entities: []syncEntityPayload{
					{Name: "Merchant", Fields: []syncFieldPayload{{Name: "merchant_id", Type: "string", IsID: true}}},
				},
			},
			{
				Name: "order-service",
				Path: "/orders",
				Entities: []syncEntityPayload{
					{Name: "Order", Fields: []syncFieldPayload{{Name: "order_id", Type: "string", IsID: true}}},
				},
			},
		},
	}

	rr := performSync(handler, payload)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env syncJSendEnvelope
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	var resp syncSuccessData
	if err := json.Unmarshal(env.Data, &resp); err != nil {
		t.Fatalf("failed to decode data: %v", err)
	}

	if len(resp.Services) != 2 {
		t.Fatalf("expected 2 service statuses, got %d", len(resp.Services))
	}

	if resp.SchemaVersionID != "order-service-v1" {
		t.Errorf("expected schema_version_id 'order-service-v1', got %q", resp.SchemaVersionID)
	}
}

func TestHandleSync_ValidationError_NoServices(t *testing.T) {
	handler, _, _ := createTestHandler()

	payload := syncRequest{Services: []syncServicePayload{}}
	rr := performSync(handler, payload)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rr.Code)
	}

	var env syncJSendEnvelope
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}

	if env.Status != "fail" {
		t.Errorf("expected JSend status 'fail', got %q", env.Status)
	}
}

func TestHandleSync_ValidationError_MissingServiceName(t *testing.T) {
	handler, _, _ := createTestHandler()

	payload := syncRequest{
		Services: []syncServicePayload{
			{
				Name: "",
				Path: "/merchants",
				Entities: []syncEntityPayload{
					{Name: "Merchant", Fields: []syncFieldPayload{{Name: "id", Type: "string", IsID: true}}},
				},
			},
		},
	}

	rr := performSync(handler, payload)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}

	var env syncJSendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	if env.Status != "fail" {
		t.Errorf("expected JSend status 'fail', got %q", env.Status)
	}

	var data map[string]interface{}
	json.Unmarshal(env.Data, &data)

	metadata, ok := data["metadata"].(string)
	if !ok {
		t.Fatalf("expected 'metadata' key in fail data, got %v", data)
	}
	if metadata == "" {
		t.Error("expected non-empty metadata error message")
	}
}

func TestHandleSync_ValidationError_MissingPath(t *testing.T) {
	handler, _, _ := createTestHandler()

	payload := syncRequest{
		Services: []syncServicePayload{
			{
				Name: "svc",
				Path: "",
				Entities: []syncEntityPayload{
					{Name: "Entity", Fields: []syncFieldPayload{{Name: "id", Type: "string", IsID: true}}},
				},
			},
		},
	}

	rr := performSync(handler, payload)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleSync_ValidationError_NoEntities(t *testing.T) {
	handler, _, _ := createTestHandler()

	payload := syncRequest{
		Services: []syncServicePayload{
			{Name: "svc", Path: "/path", Entities: []syncEntityPayload{}},
		},
	}

	rr := performSync(handler, payload)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleSync_ValidationError_EmptyEntityName(t *testing.T) {
	handler, _, _ := createTestHandler()

	payload := syncRequest{
		Services: []syncServicePayload{
			{
				Name: "svc",
				Path: "/path",
				Entities: []syncEntityPayload{
					{Name: "", Fields: []syncFieldPayload{{Name: "id", Type: "string", IsID: true}}},
				},
			},
		},
	}

	rr := performSync(handler, payload)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleSync_ValidationError_EmptyFieldName(t *testing.T) {
	handler, _, _ := createTestHandler()

	payload := syncRequest{
		Services: []syncServicePayload{
			{
				Name: "svc",
				Path: "/path",
				Entities: []syncEntityPayload{
					{Name: "Entity", Fields: []syncFieldPayload{{Name: "", Type: "string", IsID: true}}},
				},
			},
		},
	}

	rr := performSync(handler, payload)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleSync_ValidationError_EmptyFieldType(t *testing.T) {
	handler, _, _ := createTestHandler()

	payload := syncRequest{
		Services: []syncServicePayload{
			{
				Name: "svc",
				Path: "/path",
				Entities: []syncEntityPayload{
					{Name: "Entity", Fields: []syncFieldPayload{{Name: "id", Type: "", IsID: true}}},
				},
			},
		},
	}

	rr := performSync(handler, payload)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleSync_ValidationError_IncompleteRelation(t *testing.T) {
	handler, _, _ := createTestHandler()

	payload := syncRequest{
		Services: []syncServicePayload{
			{
				Name: "svc",
				Path: "/path",
				Entities: []syncEntityPayload{
					{Name: "Entity", Fields: []syncFieldPayload{{Name: "id", Type: "string", IsID: true}}},
				},
				Relations: []syncRelationPayload{
					{SourceEntity: "Entity", SourceField: "", TargetEntity: "Other", TargetField: "id"},
				},
			},
		},
	}

	rr := performSync(handler, payload)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleSync_CompatibilityError(t *testing.T) {
	handler, schemaRepo, _ := createTestHandler()

	schemaRepo.compatModes["merchant-service"] = domain.CompatBackward
	schemaRepo.versions["merchant-service"] = &domain.SchemaVersion{
		ID:          "merchant-service-v1",
		ServiceName: "merchant-service",
		Version:     1,
		Schema: domain.SchemaMetadata{
			Entities: []domain.EntitySchema{
				{
					Name: "Merchant",
					Fields: []domain.FieldSchema{
						{Name: "merchant_id", Type: "string", IsID: true},
						{Name: "name", Type: "string", IsID: false},
						{Name: "email", Type: "string", IsID: false},
					},
				},
			},
			Relations: []domain.StoredRelation{},
		},
	}

	// Submit a schema that removes the "email" field (backward incompatible).
	payload := syncRequest{
		RootPath: "/api/v1",
		Services: []syncServicePayload{
			{
				Name: "merchant-service",
				Path: "/merchants",
				Entities: []syncEntityPayload{
					{
						Name: "Merchant",
						Fields: []syncFieldPayload{
							{Name: "merchant_id", Type: "string", IsID: true},
							{Name: "name", Type: "string", IsID: false},
						},
					},
				},
			},
		},
	}

	rr := performSync(handler, payload)

	if rr.Code != http.StatusConflict {
		t.Fatalf("expected status 409, got %d: %s", rr.Code, rr.Body.String())
	}

	var env syncJSendEnvelope
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("failed to decode error response: %v", err)
	}

	if env.Status != "fail" {
		t.Errorf("expected JSend status 'fail', got %q", env.Status)
	}

	var data map[string]interface{}
	json.Unmarshal(env.Data, &data)

	if _, ok := data["compatibility"]; !ok {
		t.Error("expected 'compatibility' key in fail data")
	}
	if _, ok := data["violations"]; !ok {
		t.Error("expected 'violations' key in fail data")
	}
}

func TestHandleSync_InvalidJSON(t *testing.T) {
	handler, _, _ := createTestHandler()

	router := gin.New()
	router.POST("/sync", handler.HandleSync)

	req := httptest.NewRequest(http.MethodPost, "/sync", bytes.NewReader([]byte("not json")))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rr.Code)
	}
}

func TestHandleSync_ServiceUpsertError(t *testing.T) {
	schemaRepo := newMockSchemaRepo()
	serviceRepo := newMockServiceRepo()
	serviceRepo.upsertErr = fmt.Errorf("database connection failed")
	tenantRepo := newMockTenantRepo()

	sr := usecase.NewSchemaRegistry(schemaRepo)
	sd := usecase.NewServiceDiscoveryManager(serviceRepo)
	vv := usecase.NewViewValidator(tenantRepo)

	handler := NewSyncHandler(sr, sd, vv)

	payload := validSyncPayload()
	rr := performSync(handler, payload)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestHandleSync_SchemaUpdated(t *testing.T) {
	handler, schemaRepo, _ := createTestHandler()

	schemaRepo.versions["merchant-service"] = &domain.SchemaVersion{
		ID:          "merchant-service-v1",
		ServiceName: "merchant-service",
		Version:     1,
		Schema: domain.SchemaMetadata{
			Entities: []domain.EntitySchema{
				{
					Name: "Merchant",
					Fields: []domain.FieldSchema{
						{Name: "merchant_id", Type: "string", IsID: true},
					},
				},
			},
			Relations: []domain.StoredRelation{},
		},
	}

	payload := syncRequest{
		RootPath: "/api/v1",
		Services: []syncServicePayload{
			{
				Name: "merchant-service",
				Path: "/merchants",
				Entities: []syncEntityPayload{
					{
						Name: "Merchant",
						Fields: []syncFieldPayload{
							{Name: "merchant_id", Type: "string", IsID: true},
							{Name: "name", Type: "string", IsID: false},
						},
					},
				},
			},
		},
	}

	rr := performSync(handler, payload)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env syncJSendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var resp syncSuccessData
	json.Unmarshal(env.Data, &resp)

	if resp.SchemaVersionID != "merchant-service-v2" {
		t.Errorf("expected schema_version_id 'merchant-service-v2', got %q", resp.SchemaVersionID)
	}

	if resp.Services[0].Status != "updated" {
		t.Errorf("expected status 'updated', got %q", resp.Services[0].Status)
	}
}

func TestHandleSync_WithRelations(t *testing.T) {
	handler, _, _ := createTestHandler()

	payload := syncRequest{
		RootPath: "/api/v1",
		Services: []syncServicePayload{
			{
				Name: "order-service",
				Path: "/orders",
				Entities: []syncEntityPayload{
					{
						Name: "Order",
						Fields: []syncFieldPayload{
							{Name: "order_id", Type: "string", IsID: true},
							{Name: "merchant_id", Type: "string", IsID: false},
						},
					},
					{
						Name: "Merchant",
						Fields: []syncFieldPayload{
							{Name: "merchant_id", Type: "string", IsID: true},
						},
					},
				},
				Relations: []syncRelationPayload{
					{
						SourceEntity: "Order",
						SourceField:  "merchant_id",
						TargetEntity: "Merchant",
						TargetField:  "merchant_id",
					},
				},
			},
		},
	}

	rr := performSync(handler, payload)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env syncJSendEnvelope
	json.NewDecoder(rr.Body).Decode(&env)

	var resp syncSuccessData
	json.Unmarshal(env.Data, &resp)

	if resp.SchemaVersionID != "order-service-v1" {
		t.Errorf("expected schema_version_id 'order-service-v1', got %q", resp.SchemaVersionID)
	}
}

func TestHandleSync_NilViewValidator(t *testing.T) {
	schemaRepo := newMockSchemaRepo()
	serviceRepo := newMockServiceRepo()

	sr := usecase.NewSchemaRegistry(schemaRepo)
	sd := usecase.NewServiceDiscoveryManager(serviceRepo)

	handler := NewSyncHandler(sr, sd, nil)

	payload := validSyncPayload()
	rr := performSync(handler, payload)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestValidateSyncRequest_MultipleErrors(t *testing.T) {
	req := &syncRequest{
		Services: []syncServicePayload{
			{
				Name: "",
				Path: "",
				Entities: []syncEntityPayload{
					{Name: "", Fields: []syncFieldPayload{}},
				},
			},
		},
	}

	errs := validateSyncRequest(req)
	if len(errs) < 3 {
		t.Errorf("expected at least 3 validation errors, got %d: %v", len(errs), errs)
	}
}

func TestBuildSchemaMetadata(t *testing.T) {
	svc := syncServicePayload{
		Name: "test-service",
		Path: "/test",
		Entities: []syncEntityPayload{
			{
				Name: "TestEntity",
				Fields: []syncFieldPayload{
					{Name: "id", Type: "string", IsID: true},
					{Name: "value", Type: "int", IsID: false},
				},
			},
		},
		Relations: []syncRelationPayload{
			{
				SourceEntity: "TestEntity",
				SourceField:  "id",
				TargetEntity: "Other",
				TargetField:  "test_id",
			},
		},
	}

	schema := buildSchemaMetadata(svc)

	if len(schema.Entities) != 1 {
		t.Fatalf("expected 1 entity, got %d", len(schema.Entities))
	}
	if schema.Entities[0].Name != "TestEntity" {
		t.Errorf("expected entity name 'TestEntity', got %q", schema.Entities[0].Name)
	}
	if len(schema.Entities[0].Fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(schema.Entities[0].Fields))
	}
	if schema.Entities[0].Fields[0].IsID != true {
		t.Error("expected first field to be ID")
	}

	if len(schema.Relations) != 1 {
		t.Fatalf("expected 1 relation, got %d", len(schema.Relations))
	}
	if schema.Relations[0].SourceEntity != "TestEntity" {
		t.Errorf("expected source entity 'TestEntity', got %q", schema.Relations[0].SourceEntity)
	}
}
