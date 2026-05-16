package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
)

// --- Mock TenantRepository ---

type mockTenantRepository struct {
	tenants    map[string]*domain.Tenant
	views      map[string]*domain.TenantView
	viewsByTen map[string][]domain.TenantView
	auditLogs  map[string]bool

	createTenantErr  error
	getTenantErr     error
	getTenantByName  error
	updateTenantErr  error
	listTenantsErr   error
	hasAuditLogsErr  error
	deleteTenantErr  error
	createViewErr    error
	getViewErr       error
	getViewByIDErr   error
	updateViewErr    error
	deleteViewErr    error
	listViewsErr     error
	viewNameExistErr error
}

func newMockTenantRepository() *mockTenantRepository {
	return &mockTenantRepository{
		tenants:    make(map[string]*domain.Tenant),
		views:      make(map[string]*domain.TenantView),
		viewsByTen: make(map[string][]domain.TenantView),
		auditLogs:  make(map[string]bool),
	}
}

func (m *mockTenantRepository) CreateTenant(_ context.Context, tenant *domain.Tenant) error {
	if m.createTenantErr != nil {
		return m.createTenantErr
	}
	m.tenants[tenant.ID] = tenant
	return nil
}

func (m *mockTenantRepository) GetTenant(_ context.Context, id string) (*domain.Tenant, error) {
	if m.getTenantErr != nil {
		return nil, m.getTenantErr
	}
	t, ok := m.tenants[id]
	if !ok {
		return nil, nil
	}
	return t, nil
}

func (m *mockTenantRepository) GetTenantByName(_ context.Context, name string) (*domain.Tenant, error) {
	if m.getTenantByName != nil {
		return nil, m.getTenantByName
	}
	for _, t := range m.tenants {
		if t.Name == name {
			return t, nil
		}
	}
	return nil, nil
}

func (m *mockTenantRepository) UpdateTenant(_ context.Context, tenant *domain.Tenant) error {
	if m.updateTenantErr != nil {
		return m.updateTenantErr
	}
	m.tenants[tenant.ID] = tenant
	return nil
}

func (m *mockTenantRepository) ListTenants(_ context.Context) ([]domain.Tenant, error) {
	if m.listTenantsErr != nil {
		return nil, m.listTenantsErr
	}
	var result []domain.Tenant
	for _, t := range m.tenants {
		result = append(result, *t)
	}
	return result, nil
}

func (m *mockTenantRepository) HasAuditLogs(_ context.Context, tenantID string) (bool, error) {
	if m.hasAuditLogsErr != nil {
		return false, m.hasAuditLogsErr
	}
	return m.auditLogs[tenantID], nil
}

func (m *mockTenantRepository) DeleteTenant(_ context.Context, tenantID string) error {
	if m.deleteTenantErr != nil {
		return m.deleteTenantErr
	}
	delete(m.tenants, tenantID)
	return nil
}

func (m *mockTenantRepository) CreateView(_ context.Context, view *domain.TenantView) error {
	if m.createViewErr != nil {
		return m.createViewErr
	}
	m.views[view.ID] = view
	m.viewsByTen[view.TenantID] = append(m.viewsByTen[view.TenantID], *view)
	return nil
}

func (m *mockTenantRepository) GetView(_ context.Context, tenantID, viewName string) (*domain.TenantView, error) {
	if m.getViewErr != nil {
		return nil, m.getViewErr
	}
	for _, v := range m.views {
		if v.TenantID == tenantID && v.Name == viewName {
			return v, nil
		}
	}
	return nil, nil
}

func (m *mockTenantRepository) GetViewByID(_ context.Context, viewID string) (*domain.TenantView, error) {
	if m.getViewByIDErr != nil {
		return nil, m.getViewByIDErr
	}
	v, ok := m.views[viewID]
	if !ok {
		return nil, nil
	}
	return v, nil
}

func (m *mockTenantRepository) UpdateView(_ context.Context, view *domain.TenantView) error {
	if m.updateViewErr != nil {
		return m.updateViewErr
	}
	m.views[view.ID] = view
	return nil
}

func (m *mockTenantRepository) DeleteView(_ context.Context, viewID string) error {
	if m.deleteViewErr != nil {
		return m.deleteViewErr
	}
	delete(m.views, viewID)
	return nil
}

func (m *mockTenantRepository) ListViews(_ context.Context, tenantID string) ([]domain.TenantView, error) {
	if m.listViewsErr != nil {
		return nil, m.listViewsErr
	}
	return m.viewsByTen[tenantID], nil
}

func (m *mockTenantRepository) ViewNameExists(_ context.Context, tenantID, viewName string) (bool, error) {
	if m.viewNameExistErr != nil {
		return false, m.viewNameExistErr
	}
	for _, v := range m.views {
		if v.TenantID == tenantID && v.Name == viewName {
			return true, nil
		}
	}
	return false, nil
}

func (m *mockTenantRepository) ListAllViewsPaginated(_ context.Context, _ ViewListFilter, _ domain.PaginationParams) ([]ViewListItem, int, error) {
	return nil, 0, nil
}

// --- Mock SchemaRepository ---

type mockSchemaRepoForTenant struct {
	versions map[string]*domain.SchemaVersion

	getLatestErr error
}

func newMockSchemaRepoForTenant() *mockSchemaRepoForTenant {
	return &mockSchemaRepoForTenant{
		versions: make(map[string]*domain.SchemaVersion),
	}
}

func (m *mockSchemaRepoForTenant) GetLatestVersion(_ context.Context, serviceName string) (*domain.SchemaVersion, error) {
	if m.getLatestErr != nil {
		return nil, m.getLatestErr
	}
	v, ok := m.versions[serviceName]
	if !ok {
		return nil, nil
	}
	return v, nil
}

func (m *mockSchemaRepoForTenant) GetCompatibilityMode(_ context.Context, _ string) (domain.CompatibilityMode, error) {
	return domain.CompatNone, nil
}

func (m *mockSchemaRepoForTenant) SaveVersion(_ context.Context, _ *domain.SchemaVersion) error {
	return nil
}

func (m *mockSchemaRepoForTenant) SetCompatibilityMode(_ context.Context, _ string, _ domain.CompatibilityMode) error {
	return nil
}

func (m *mockSchemaRepoForTenant) GetVersionHistory(_ context.Context, _ string, _ int) ([]domain.SchemaVersion, error) {
	return nil, nil
}

func (m *mockSchemaRepoForTenant) ListSchemaVersions(_ context.Context, _ string, _ domain.PaginationParams) ([]domain.SchemaVersionWithCompat, int, error) {
	return nil, 0, nil
}

func (m *mockSchemaRepoForTenant) DeleteOldVersions(_ context.Context, _ string, _ int) error {
	return nil
}

// --- Mock CachePort ---

type mockCachePort struct {
	deletedKeys     []string
	deletedPatterns []string
	deleteErr       error
	deletePatErr    error
}

func newMockCachePort() *mockCachePort {
	return &mockCachePort{}
}

func (m *mockCachePort) Delete(_ context.Context, key string) error {
	if m.deleteErr != nil {
		return m.deleteErr
	}
	m.deletedKeys = append(m.deletedKeys, key)
	return nil
}

func (m *mockCachePort) DeletePattern(_ context.Context, pattern string) error {
	if m.deletePatErr != nil {
		return m.deletePatErr
	}
	m.deletedPatterns = append(m.deletedPatterns, pattern)
	return nil
}

// --- CreateTenant Tests ---

func TestCreateTenant_Success(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	tenant, err := mgr.CreateTenant(context.Background(), "acme-corp", "api-key-123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tenant == nil {
		t.Fatal("expected tenant, got nil")
	}
	if tenant.Name != "acme-corp" {
		t.Errorf("expected name 'acme-corp', got %q", tenant.Name)
	}
	if tenant.APIKey != "api-key-123" {
		t.Errorf("expected API key 'api-key-123', got %q", tenant.APIKey)
	}
	if !tenant.IsActive {
		t.Error("expected tenant to be active")
	}
	if tenant.ID == "" {
		t.Error("expected tenant ID to be set")
	}
}

func TestCreateTenant_EmptyName_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	_, err := mgr.CreateTenant(context.Background(), "", "api-key-123")
	if err == nil {
		t.Fatal("expected error for empty name, got nil")
	}
}

func TestCreateTenant_EmptyAPIKey_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	_, err := mgr.CreateTenant(context.Background(), "acme-corp", "")
	if err == nil {
		t.Fatal("expected error for empty API key, got nil")
	}
}

func TestCreateTenant_DuplicateName_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	// Create first tenant.
	_, err := mgr.CreateTenant(context.Background(), "acme-corp", "key-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Try to create duplicate.
	_, err = mgr.CreateTenant(context.Background(), "acme-corp", "key-2")
	if err == nil {
		t.Fatal("expected error for duplicate name, got nil")
	}
}

func TestCreateTenant_RepositoryError_Propagates(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.createTenantErr = errors.New("db write failed")
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	_, err := mgr.CreateTenant(context.Background(), "acme-corp", "api-key-123")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- DeleteTenant Tests ---

func TestDeleteTenant_HardDelete_NoAuditLogs(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.tenants["tenant-acme"] = &domain.Tenant{
		ID:       "tenant-acme",
		Name:     "acme",
		IsActive: true,
	}
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	err := mgr.DeleteTenant(context.Background(), "tenant-acme")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Tenant should be removed.
	if _, exists := tenantRepo.tenants["tenant-acme"]; exists {
		t.Error("expected tenant to be hard-deleted")
	}
}

func TestDeleteTenant_SoftDelete_WithAuditLogs(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.tenants["tenant-acme"] = &domain.Tenant{
		ID:       "tenant-acme",
		Name:     "acme",
		IsActive: true,
	}
	tenantRepo.auditLogs["tenant-acme"] = true
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	err := mgr.DeleteTenant(context.Background(), "tenant-acme")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Tenant should still exist but be inactive.
	tenant := tenantRepo.tenants["tenant-acme"]
	if tenant == nil {
		t.Fatal("expected tenant to still exist (soft-deleted)")
	}
	if tenant.IsActive {
		t.Error("expected tenant to be inactive after soft-delete")
	}
	if tenant.DeletedAt == nil {
		t.Error("expected DeletedAt to be set after soft-delete")
	}
}

func TestDeleteTenant_EmptyID_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	err := mgr.DeleteTenant(context.Background(), "")
	if err == nil {
		t.Fatal("expected error for empty ID, got nil")
	}
}

func TestDeleteTenant_NotFound_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	err := mgr.DeleteTenant(context.Background(), "nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent tenant, got nil")
	}
}

// --- CreateView Tests ---

func TestCreateView_Success(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	view := &domain.TenantView{
		Name:           "default-view",
		ResponseFormat: domain.TransformFlatten,
	}

	result, err := mgr.CreateView(context.Background(), "tenant-acme", view)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected view, got nil")
	}
	if result.Name != "default-view" {
		t.Errorf("expected name 'default-view', got %q", result.Name)
	}
	if result.TenantID != "tenant-acme" {
		t.Errorf("expected tenant ID 'tenant-acme', got %q", result.TenantID)
	}
	if !result.IsValid {
		t.Error("expected view to be valid")
	}
	if result.ID == "" {
		t.Error("expected view ID to be set")
	}
}

func TestCreateView_DuplicateName_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	view1 := &domain.TenantView{
		Name:           "my-view",
		ResponseFormat: domain.TransformFlatten,
	}
	_, err := mgr.CreateView(context.Background(), "tenant-acme", view1)
	if err != nil {
		t.Fatalf("unexpected error creating first view: %v", err)
	}

	// Try to create duplicate.
	view2 := &domain.TenantView{
		Name:           "my-view",
		ResponseFormat: domain.TransformTemplate,
	}
	_, err = mgr.CreateView(context.Background(), "tenant-acme", view2)
	if err == nil {
		t.Fatal("expected error for duplicate view name, got nil")
	}
}

func TestCreateView_EmptyTenantID_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	view := &domain.TenantView{Name: "v1", ResponseFormat: domain.TransformFlatten}
	_, err := mgr.CreateView(context.Background(), "", view)
	if err == nil {
		t.Fatal("expected error for empty tenant ID, got nil")
	}
}

func TestCreateView_EmptyViewName_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	view := &domain.TenantView{Name: "", ResponseFormat: domain.TransformFlatten}
	_, err := mgr.CreateView(context.Background(), "tenant-acme", view)
	if err == nil {
		t.Fatal("expected error for empty view name, got nil")
	}
}

func TestCreateView_NilView_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	_, err := mgr.CreateView(context.Background(), "tenant-acme", nil)
	if err == nil {
		t.Fatal("expected error for nil view, got nil")
	}
}

func TestCreateView_WithTemplate_ValidatesEntities(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	// Add a schema version for "Merchant" entity.
	schemaRepo.versions["Merchant"] = &domain.SchemaVersion{
		ID:          "merchant-v1",
		ServiceName: "Merchant",
		Version:     1,
		Schema: domain.SchemaMetadata{
			Entities: []domain.EntitySchema{
				{
					Name: "Merchant",
					Fields: []domain.FieldSchema{
						{Name: "merchant_id", Type: "string", IsID: true},
						{Name: "name", Type: "string"},
					},
				},
			},
		},
	}
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	view := &domain.TenantView{
		Name:           "merchant-view",
		ResponseFormat: domain.TransformTemplate,
		ResponseTemplate: &domain.ResponseTemplate{
			Root: domain.TemplateNode{
				Entity: "Merchant",
			},
		},
	}

	result, err := mgr.CreateView(context.Background(), "tenant-acme", view)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Fatal("expected view, got nil")
	}
}

func TestCreateView_WithTemplate_InvalidEntity_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	// No schemas registered — entity won't be found.
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	view := &domain.TenantView{
		Name:           "bad-view",
		ResponseFormat: domain.TransformTemplate,
		ResponseTemplate: &domain.ResponseTemplate{
			Root: domain.TemplateNode{
				Entity: "NonExistentEntity",
			},
		},
	}

	_, err := mgr.CreateView(context.Background(), "tenant-acme", view)
	if err == nil {
		t.Fatal("expected error for invalid entity reference, got nil")
	}
}

func TestCreateView_WithRestrictedFields_InvalidField_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	// Add schema for Merchant but without "secret" field.
	schemaRepo.versions["Merchant"] = &domain.SchemaVersion{
		ID:          "merchant-v1",
		ServiceName: "Merchant",
		Version:     1,
		Schema: domain.SchemaMetadata{
			Entities: []domain.EntitySchema{
				{
					Name: "Merchant",
					Fields: []domain.FieldSchema{
						{Name: "merchant_id", Type: "string", IsID: true},
						{Name: "name", Type: "string"},
					},
				},
			},
		},
	}
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	view := &domain.TenantView{
		Name:             "restricted-view",
		ResponseFormat:   domain.TransformFlatten,
		RestrictedFields: []string{"Merchant.secret_field"},
	}

	_, err := mgr.CreateView(context.Background(), "tenant-acme", view)
	if err == nil {
		t.Fatal("expected error for invalid field reference, got nil")
	}
}

// --- UpdateView Tests ---

func TestUpdateView_Success(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	existingView := &domain.TenantView{
		ID:             "view-tenant-acme-default",
		TenantID:       "tenant-acme",
		Name:           "default",
		ResponseFormat: domain.TransformFlatten,
		IsValid:        true,
	}
	tenantRepo.views[existingView.ID] = existingView
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	update := &domain.TenantView{
		ResponseFormat: domain.TransformTemplate,
		ResponseTemplate: &domain.ResponseTemplate{
			Root: domain.TemplateNode{Entity: ""},
		},
	}

	result, err := mgr.UpdateView(context.Background(), "view-tenant-acme-default", update)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.ResponseFormat != domain.TransformTemplate {
		t.Errorf("expected format 'template', got %q", result.ResponseFormat)
	}

	// Check cache was invalidated.
	if len(cache.deletedKeys) != 1 {
		t.Fatalf("expected 1 cache deletion, got %d", len(cache.deletedKeys))
	}
	expectedKey := "view:tenant-acme:default"
	if cache.deletedKeys[0] != expectedKey {
		t.Errorf("expected cache key %q, got %q", expectedKey, cache.deletedKeys[0])
	}
}

func TestUpdateView_EmptyViewID_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	_, err := mgr.UpdateView(context.Background(), "", &domain.TenantView{})
	if err == nil {
		t.Fatal("expected error for empty view ID, got nil")
	}
}

func TestUpdateView_NotFound_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	_, err := mgr.UpdateView(context.Background(), "nonexistent", &domain.TenantView{})
	if err == nil {
		t.Fatal("expected error for nonexistent view, got nil")
	}
}

// --- DeleteView Tests ---

func TestDeleteView_Success(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	existingView := &domain.TenantView{
		ID:       "view-tenant-acme-default",
		TenantID: "tenant-acme",
		Name:     "default",
	}
	tenantRepo.views[existingView.ID] = existingView
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	err := mgr.DeleteView(context.Background(), "view-tenant-acme-default")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// View should be removed.
	if _, exists := tenantRepo.views["view-tenant-acme-default"]; exists {
		t.Error("expected view to be deleted")
	}

	// Cache should be invalidated.
	if len(cache.deletedKeys) != 1 {
		t.Fatalf("expected 1 cache deletion, got %d", len(cache.deletedKeys))
	}
}

func TestDeleteView_EmptyViewID_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	err := mgr.DeleteView(context.Background(), "")
	if err == nil {
		t.Fatal("expected error for empty view ID, got nil")
	}
}

func TestDeleteView_NotFound_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	err := mgr.DeleteView(context.Background(), "nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent view, got nil")
	}
}

// --- ListTenants Tests ---

func TestListTenants_ReturnsOnlyActive(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.tenants["t1"] = &domain.Tenant{ID: "t1", Name: "active-1", IsActive: true}
	tenantRepo.tenants["t2"] = &domain.Tenant{ID: "t2", Name: "inactive-1", IsActive: false}
	tenantRepo.tenants["t3"] = &domain.Tenant{ID: "t3", Name: "active-2", IsActive: true}
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	tenants, err := mgr.ListTenants(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tenants) != 2 {
		t.Fatalf("expected 2 active tenants, got %d", len(tenants))
	}
	for _, tenant := range tenants {
		if !tenant.IsActive {
			t.Errorf("expected only active tenants, got inactive: %q", tenant.Name)
		}
	}
}

func TestListTenants_RepositoryError_Propagates(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.listTenantsErr = errors.New("db read failed")
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	_, err := mgr.ListTenants(context.Background())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- ListViews Tests ---

func TestListViews_Success(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.viewsByTen["tenant-acme"] = []domain.TenantView{
		{ID: "v1", TenantID: "tenant-acme", Name: "view-1"},
		{ID: "v2", TenantID: "tenant-acme", Name: "view-2"},
	}
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	views, err := mgr.ListViews(context.Background(), "tenant-acme")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(views) != 2 {
		t.Fatalf("expected 2 views, got %d", len(views))
	}
}

func TestListViews_EmptyTenantID_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	cache := newMockCachePort()
	mgr := NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	_, err := mgr.ListViews(context.Background(), "")
	if err == nil {
		t.Fatal("expected error for empty tenant ID, got nil")
	}
}

// --- collectEntities Tests ---

func TestCollectEntities_NestedTemplate(t *testing.T) {
	root := &domain.TemplateNode{
		Entity: "Merchant",
		Children: []domain.TemplateNode{
			{
				Entity: "Store",
				Children: []domain.TemplateNode{
					{Entity: "Product"},
				},
			},
			{Entity: "Employee"},
		},
	}

	entities := collectEntities(root)
	expected := map[string]bool{
		"Merchant": true,
		"Store":    true,
		"Product":  true,
		"Employee": true,
	}

	if len(entities) != 4 {
		t.Fatalf("expected 4 entities, got %d: %v", len(entities), entities)
	}
	for _, e := range entities {
		if !expected[e] {
			t.Errorf("unexpected entity: %q", e)
		}
	}
}

func TestCollectEntities_NilNode(t *testing.T) {
	entities := collectEntities(nil)
	if len(entities) != 0 {
		t.Errorf("expected empty slice for nil node, got %v", entities)
	}
}
