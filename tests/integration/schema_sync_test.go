package integration

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	handler "github.com/datahub-federation/datahub-federation/internal/governance/adapter/http"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
	"github.com/datahub-federation/datahub-federation/pkg/datahub"
)

// Schema Sync Integration Tests
//
// These tests verify the end-to-end schema sync round-trip:
// pkg/datahub → Sync() → Governance Registry /sync → schema stored correctly
//
// Validates: Requirements 1.1, 1.2, 1.3, 1.4, 1.5, 11.7

// --- In-memory mock repositories ---

// memSchemaRepo is an in-memory schema repository for integration tests.
type memSchemaRepo struct {
	versions    map[string]*domain.SchemaVersion
	compatModes map[string]domain.CompatibilityMode
}

func newMemSchemaRepo() *memSchemaRepo {
	return &memSchemaRepo{
		versions:    make(map[string]*domain.SchemaVersion),
		compatModes: make(map[string]domain.CompatibilityMode),
	}
}

func (m *memSchemaRepo) GetLatestVersion(_ context.Context, serviceName string) (*domain.SchemaVersion, error) {
	return m.versions[serviceName], nil
}

func (m *memSchemaRepo) GetCompatibilityMode(_ context.Context, serviceName string) (domain.CompatibilityMode, error) {
	mode, ok := m.compatModes[serviceName]
	if !ok {
		return domain.CompatNone, nil
	}
	return mode, nil
}

func (m *memSchemaRepo) SaveVersion(_ context.Context, version *domain.SchemaVersion) error {
	m.versions[version.ServiceName] = version
	return nil
}

func (m *memSchemaRepo) SetCompatibilityMode(_ context.Context, serviceName string, mode domain.CompatibilityMode) error {
	m.compatModes[serviceName] = mode
	return nil
}

func (m *memSchemaRepo) GetVersionHistory(_ context.Context, _ string, _ int) ([]domain.SchemaVersion, error) {
	return nil, nil
}

func (m *memSchemaRepo) ListSchemaVersions(_ context.Context, _ string, _ domain.PaginationParams) ([]domain.SchemaVersionWithCompat, int, error) {
	return nil, 0, nil
}

func (m *memSchemaRepo) DeleteOldVersions(_ context.Context, _ string, _ int) error {
	return nil
}

// memServiceRepo is an in-memory service repository for integration tests.
type memServiceRepo struct {
	services map[string]*domain.ServiceInfo
}

func newMemServiceRepo() *memServiceRepo {
	return &memServiceRepo{
		services: make(map[string]*domain.ServiceInfo),
	}
}

func (m *memServiceRepo) UpsertService(_ context.Context, name, path, rootPath string, entities []string) error {
	m.services[name] = &domain.ServiceInfo{
		Name:     name,
		Path:     path,
		RootPath: rootPath,
		Entities: entities,
	}
	return nil
}

func (m *memServiceRepo) SetBaseURL(_ context.Context, serviceName, baseURL string) error {
	if svc, ok := m.services[serviceName]; ok {
		svc.BaseURL = baseURL
	}
	return nil
}

func (m *memServiceRepo) GetServiceByName(_ context.Context, name string) (*domain.ServiceInfo, error) {
	return m.services[name], nil
}

func (m *memServiceRepo) GetServiceForEntity(_ context.Context, entityName string) (*domain.ServiceInfo, error) {
	for _, svc := range m.services {
		for _, e := range svc.Entities {
			if e == entityName {
				return svc, nil
			}
		}
	}
	return nil, nil
}

func (m *memServiceRepo) ListServices(_ context.Context) ([]domain.ServiceInfo, error) {
	var result []domain.ServiceInfo
	for _, svc := range m.services {
		result = append(result, *svc)
	}
	return result, nil
}

// memTenantRepo is a minimal in-memory tenant repository for integration tests.
type memTenantRepo struct{}

func (m *memTenantRepo) ListTenants(_ context.Context) ([]domain.Tenant, error) {
	return nil, nil
}
func (m *memTenantRepo) ListViews(_ context.Context, _ string) ([]domain.TenantView, error) {
	return nil, nil
}
func (m *memTenantRepo) UpdateView(_ context.Context, _ *domain.TenantView) error {
	return nil
}
func (m *memTenantRepo) CreateTenant(_ context.Context, _ *domain.Tenant) error { return nil }
func (m *memTenantRepo) GetTenant(_ context.Context, _ string) (*domain.Tenant, error) {
	return nil, nil
}
func (m *memTenantRepo) GetTenantByName(_ context.Context, _ string) (*domain.Tenant, error) {
	return nil, nil
}
func (m *memTenantRepo) UpdateTenant(_ context.Context, _ *domain.Tenant) error { return nil }
func (m *memTenantRepo) HasAuditLogs(_ context.Context, _ string) (bool, error) { return false, nil }
func (m *memTenantRepo) DeleteTenant(_ context.Context, _ string) error          { return nil }
func (m *memTenantRepo) CreateView(_ context.Context, _ *domain.TenantView) error {
	return nil
}
func (m *memTenantRepo) GetView(_ context.Context, _, _ string) (*domain.TenantView, error) {
	return nil, nil
}
func (m *memTenantRepo) GetViewByID(_ context.Context, _ string) (*domain.TenantView, error) {
	return nil, nil
}
func (m *memTenantRepo) DeleteView(_ context.Context, _ string) error { return nil }
func (m *memTenantRepo) ViewNameExists(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}

// --- Test infrastructure ---

// testEnv holds the test environment for integration tests.
type testEnv struct {
	server     *httptest.Server
	schemaRepo *memSchemaRepo
	serviceRepo *memServiceRepo
}

func setupTestEnv() *testEnv {
	schemaRepo := newMemSchemaRepo()
	serviceRepo := newMemServiceRepo()
	tenantRepo := &memTenantRepo{}

	sr := usecase.NewSchemaRegistry(schemaRepo)
	sd := usecase.NewServiceDiscoveryManager(serviceRepo)
	vv := usecase.NewViewValidator(tenantRepo)

	syncHandler := handler.NewSyncHandler(sr, sd, vv)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/sync", syncHandler.HandleSync)

	server := httptest.NewServer(router)

	return &testEnv{
		server:      server,
		schemaRepo:  schemaRepo,
		serviceRepo: serviceRepo,
	}
}

func (env *testEnv) close() {
	env.server.Close()
}

// --- Test Structs ---

type Merchant struct {
	MerchantID string `json:"merchant_id" datahub:"id"`
	Name       string `json:"name" datahub:"field"`
	Address    string `json:"address" datahub:"field"`
}

type Product struct {
	ProductID  string `json:"product_id" datahub:"id"`
	MerchantID string `json:"merchant_id" datahub:"field"`
	Title      string `json:"title" datahub:"field"`
	Price      int    `json:"price" datahub:"field"`
}

type ProductExtended struct {
	ProductID  string `json:"product_id" datahub:"id"`
	MerchantID string `json:"merchant_id" datahub:"field"`
	Title      string `json:"title" datahub:"field"`
	Price      int    `json:"price" datahub:"field"`
	Category   string `json:"category" datahub:"field"`
}

type ProductReduced struct {
	ProductID string `json:"product_id" datahub:"id"`
	Title     string `json:"title" datahub:"field"`
	Price     int    `json:"price" datahub:"field"`
}

// --- Integration Tests ---

// TestIntegration_NewServiceSync verifies that registering entities and syncing
// to the Governance Registry creates a new schema version correctly.
func TestIntegration_NewServiceSync(t *testing.T) {
	env := setupTestEnv()
	defer env.close()

	// Reset the default registry for a clean state
	datahub.ResetRegistry()

	// Register entities
	if err := datahub.Register("Merchant", Merchant{}); err != nil {
		t.Fatalf("failed to register Merchant: %v", err)
	}
	if err := datahub.Register("Product", Product{}); err != nil {
		t.Fatalf("failed to register Product: %v", err)
	}

	// Declare a relation
	if err := datahub.Relate("Product", "merchant_id", "Merchant", "merchant_id"); err != nil {
		t.Fatalf("failed to declare relation: %v", err)
	}

	// Sync to the governance registry
	result, err := datahub.Sync(datahub.SyncConfig{
		GovernanceURL: env.server.URL,
		Services: []datahub.ServiceConfig{
			{
				Name:     "merchant-service",
				Path:     "/merchants",
				Entities: []string{"Merchant", "Product"},
			},
		},
	})
	if err != nil {
		t.Fatalf("sync failed: %v", err)
	}

	// Verify result
	if result.SchemaVersionID == "" {
		t.Fatal("expected non-empty schema version ID")
	}
	if len(result.Services) != 1 {
		t.Fatalf("expected 1 service status, got %d", len(result.Services))
	}
	if result.Services[0].Name != "merchant-service" {
		t.Fatalf("expected service name 'merchant-service', got %q", result.Services[0].Name)
	}
	if result.Services[0].Status != "created" {
		t.Fatalf("expected status 'created', got %q", result.Services[0].Status)
	}

	// Verify schema was stored correctly in the repository
	storedVersion := env.schemaRepo.versions["merchant-service"]
	if storedVersion == nil {
		t.Fatal("expected schema version to be stored")
	}
	if storedVersion.Version != 1 {
		t.Fatalf("expected version 1, got %d", storedVersion.Version)
	}

	// Verify entities in stored schema
	if len(storedVersion.Schema.Entities) != 2 {
		t.Fatalf("expected 2 entities in stored schema, got %d", len(storedVersion.Schema.Entities))
	}

	// Build entity map for verification
	entityMap := make(map[string]domain.EntitySchema)
	for _, e := range storedVersion.Schema.Entities {
		entityMap[e.Name] = e
	}

	// Verify Merchant entity
	merchant, ok := entityMap["Merchant"]
	if !ok {
		t.Fatal("expected Merchant entity in stored schema")
	}
	merchantFields := fieldMap(merchant.Fields)
	assertField(t, merchantFields, "merchant_id", "string", true)
	assertField(t, merchantFields, "name", "string", false)
	assertField(t, merchantFields, "address", "string", false)

	// Verify Product entity
	product, ok := entityMap["Product"]
	if !ok {
		t.Fatal("expected Product entity in stored schema")
	}
	productFields := fieldMap(product.Fields)
	assertField(t, productFields, "product_id", "string", true)
	assertField(t, productFields, "merchant_id", "string", false)
	assertField(t, productFields, "title", "string", false)
	assertField(t, productFields, "price", "int", false)

	// Verify relations stored
	if len(storedVersion.Schema.Relations) != 1 {
		t.Fatalf("expected 1 relation in stored schema, got %d", len(storedVersion.Schema.Relations))
	}
	rel := storedVersion.Schema.Relations[0]
	if rel.SourceEntity != "Product" || rel.SourceField != "merchant_id" ||
		rel.TargetEntity != "Merchant" || rel.TargetField != "merchant_id" {
		t.Fatalf("unexpected relation: %+v", rel)
	}

	// Verify service was registered in service discovery
	svc := env.serviceRepo.services["merchant-service"]
	if svc == nil {
		t.Fatal("expected service to be registered in service discovery")
	}
	if svc.Path != "/merchants" {
		t.Fatalf("expected service path '/merchants', got %q", svc.Path)
	}
}

// TestIntegration_IdempotentSync verifies that syncing the same schema twice
// returns the same version ID without creating a new version.
func TestIntegration_IdempotentSync(t *testing.T) {
	env := setupTestEnv()
	defer env.close()

	// Reset the default registry for a clean state
	datahub.ResetRegistry()

	// Register entities
	if err := datahub.Register("Merchant", Merchant{}); err != nil {
		t.Fatalf("failed to register Merchant: %v", err)
	}

	syncConfig := datahub.SyncConfig{
		GovernanceURL: env.server.URL,
		Services: []datahub.ServiceConfig{
			{
				Name:     "merchant-service",
				Path:     "/merchants",
				Entities: []string{"Merchant"},
			},
		},
	}

	// First sync
	result1, err := datahub.Sync(syncConfig)
	if err != nil {
		t.Fatalf("first sync failed: %v", err)
	}

	// Second sync with same schema
	result2, err := datahub.Sync(syncConfig)
	if err != nil {
		t.Fatalf("second sync failed: %v", err)
	}

	// Verify same version ID returned (idempotent)
	if result1.SchemaVersionID != result2.SchemaVersionID {
		t.Fatalf("idempotence violated: first sync returned %q, second returned %q",
			result1.SchemaVersionID, result2.SchemaVersionID)
	}

	// Verify only one version exists in the repository
	storedVersion := env.schemaRepo.versions["merchant-service"]
	if storedVersion == nil {
		t.Fatal("expected schema version to be stored")
	}
	if storedVersion.Version != 1 {
		t.Fatalf("expected version 1 (no new version created), got %d", storedVersion.Version)
	}
}

// TestIntegration_SchemaUpdate verifies that syncing with additional fields
// creates a new version with the changes recorded.
func TestIntegration_SchemaUpdate(t *testing.T) {
	env := setupTestEnv()
	defer env.close()

	// Reset the default registry for a clean state
	datahub.ResetRegistry()

	// First: register and sync with original Product
	if err := datahub.Register("Product", Product{}); err != nil {
		t.Fatalf("failed to register Product: %v", err)
	}

	syncConfig := datahub.SyncConfig{
		GovernanceURL: env.server.URL,
		Services: []datahub.ServiceConfig{
			{
				Name:     "product-service",
				Path:     "/products",
				Entities: []string{"Product"},
			},
		},
	}

	result1, err := datahub.Sync(syncConfig)
	if err != nil {
		t.Fatalf("first sync failed: %v", err)
	}

	// Second: re-register with extended Product (added "category" field)
	datahub.ResetRegistry()
	if err := datahub.Register("Product", ProductExtended{}); err != nil {
		t.Fatalf("failed to register ProductExtended: %v", err)
	}

	result2, err := datahub.Sync(syncConfig)
	if err != nil {
		t.Fatalf("second sync failed: %v", err)
	}

	// Verify new version was created
	if result1.SchemaVersionID == result2.SchemaVersionID {
		t.Fatal("expected different schema version IDs for updated schema")
	}

	// Verify version 2 was stored
	storedVersion := env.schemaRepo.versions["product-service"]
	if storedVersion == nil {
		t.Fatal("expected schema version to be stored")
	}
	if storedVersion.Version != 2 {
		t.Fatalf("expected version 2, got %d", storedVersion.Version)
	}

	// Verify changes were recorded
	if len(storedVersion.Changes) == 0 {
		t.Fatal("expected changes to be recorded for schema update")
	}

	// Verify the "category" field was added
	foundCategoryAdded := false
	for _, change := range storedVersion.Changes {
		if change.Type == "added" && change.Entity == "Product" && change.Field == "category" {
			foundCategoryAdded = true
			break
		}
	}
	if !foundCategoryAdded {
		t.Fatalf("expected 'category' field addition in changes, got: %+v", storedVersion.Changes)
	}
}

// TestIntegration_CompatibilityRejection verifies that syncing with a schema
// that violates the compatibility mode is rejected.
func TestIntegration_CompatibilityRejection(t *testing.T) {
	env := setupTestEnv()
	defer env.close()

	// Reset the default registry for a clean state
	datahub.ResetRegistry()

	// First: register and sync with original Product
	if err := datahub.Register("Product", Product{}); err != nil {
		t.Fatalf("failed to register Product: %v", err)
	}

	syncConfig := datahub.SyncConfig{
		GovernanceURL: env.server.URL,
		Services: []datahub.ServiceConfig{
			{
				Name:     "product-service",
				Path:     "/products",
				Entities: []string{"Product"},
			},
		},
	}

	_, err := datahub.Sync(syncConfig)
	if err != nil {
		t.Fatalf("first sync failed: %v", err)
	}

	// Set BACKWARD compatibility mode
	env.schemaRepo.compatModes["product-service"] = domain.CompatBackward

	// Second: re-register with reduced Product (removed "merchant_id" field)
	// This should be rejected under BACKWARD mode
	datahub.ResetRegistry()
	if err := datahub.Register("Product", ProductReduced{}); err != nil {
		t.Fatalf("failed to register ProductReduced: %v", err)
	}

	// Use MaxRetries=1 and short backoff to avoid retry delays in tests
	syncConfigNoRetry := datahub.SyncConfig{
		GovernanceURL: env.server.URL,
		MaxRetries:    1,
		RetryBackoff:  1, // 1 nanosecond
		Services: []datahub.ServiceConfig{
			{
				Name:     "product-service",
				Path:     "/products",
				Entities: []string{"Product"},
			},
		},
	}

	_, err = datahub.Sync(syncConfigNoRetry)
	if err == nil {
		t.Fatal("expected sync to fail due to compatibility violation")
	}

	// Verify the error message indicates a compatibility issue (HTTP 409)
	errMsg := err.Error()
	if !containsAny(errMsg, "409", "incompatible") {
		t.Fatalf("expected error to mention compatibility violation, got: %s", errMsg)
	}

	// Verify the original version is still stored (not overwritten)
	storedVersion := env.schemaRepo.versions["product-service"]
	if storedVersion == nil {
		t.Fatal("expected original schema version to still be stored")
	}
	if storedVersion.Version != 1 {
		t.Fatalf("expected version 1 to remain unchanged, got %d", storedVersion.Version)
	}
}

// --- Helpers ---

func fieldMap(fields []domain.FieldSchema) map[string]domain.FieldSchema {
	m := make(map[string]domain.FieldSchema)
	for _, f := range fields {
		m[f.Name] = f
	}
	return m
}

func assertField(t *testing.T, fields map[string]domain.FieldSchema, name, expectedType string, expectedIsID bool) {
	t.Helper()
	f, ok := fields[name]
	if !ok {
		t.Fatalf("expected field %q in schema", name)
	}
	if f.Type != expectedType {
		t.Fatalf("field %q: expected type %q, got %q", name, expectedType, f.Type)
	}
	if f.IsID != expectedIsID {
		t.Fatalf("field %q: expected IsID=%v, got %v", name, expectedIsID, f.IsID)
	}
}

func containsAny(s string, substrs ...string) bool {
	for _, sub := range substrs {
		if contains(s, sub) {
			return true
		}
	}
	return false
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && searchString(s, substr)
}

func searchString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// Ensure json package is used (for potential future use in assertions)
var _ = json.Marshal
