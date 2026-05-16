package property

import (
	"context"
	"testing"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
	"pgregory.net/rapid"
)

// **Validates: Requirements 13.7, 13.9**
//
// Property 23: View Creation Validation
//
// For any view creation request, if the view name already exists within the same
// tenant, CreateView SHALL return an error. View names must be unique within a tenant.
//
// Property 24: Tenant Soft-Delete Preservation
//
// For any tenant that has audit logs, DeleteTenant SHALL soft-delete the tenant
// (set IsActive=false, set DeletedAt) rather than hard-deleting it. The tenant
// record SHALL be preserved.

// --- Mock TenantRepository for Property Tests ---

type propTenantRepository struct {
	tenants    map[string]*domain.Tenant
	views      map[string]*domain.TenantView
	viewsByTen map[string][]domain.TenantView
	auditLogs  map[string]bool
}

func newPropTenantRepository() *propTenantRepository {
	return &propTenantRepository{
		tenants:    make(map[string]*domain.Tenant),
		views:      make(map[string]*domain.TenantView),
		viewsByTen: make(map[string][]domain.TenantView),
		auditLogs:  make(map[string]bool),
	}
}

func (m *propTenantRepository) CreateTenant(_ context.Context, tenant *domain.Tenant) error {
	m.tenants[tenant.ID] = tenant
	return nil
}

func (m *propTenantRepository) GetTenant(_ context.Context, id string) (*domain.Tenant, error) {
	t, ok := m.tenants[id]
	if !ok {
		return nil, nil
	}
	return t, nil
}

func (m *propTenantRepository) GetTenantByName(_ context.Context, name string) (*domain.Tenant, error) {
	for _, t := range m.tenants {
		if t.Name == name {
			return t, nil
		}
	}
	return nil, nil
}

func (m *propTenantRepository) UpdateTenant(_ context.Context, tenant *domain.Tenant) error {
	m.tenants[tenant.ID] = tenant
	return nil
}

func (m *propTenantRepository) ListTenants(_ context.Context) ([]domain.Tenant, error) {
	var result []domain.Tenant
	for _, t := range m.tenants {
		result = append(result, *t)
	}
	return result, nil
}

func (m *propTenantRepository) HasAuditLogs(_ context.Context, tenantID string) (bool, error) {
	return m.auditLogs[tenantID], nil
}

func (m *propTenantRepository) DeleteTenant(_ context.Context, tenantID string) error {
	delete(m.tenants, tenantID)
	return nil
}

func (m *propTenantRepository) CreateView(_ context.Context, view *domain.TenantView) error {
	m.views[view.ID] = view
	m.viewsByTen[view.TenantID] = append(m.viewsByTen[view.TenantID], *view)
	return nil
}

func (m *propTenantRepository) GetView(_ context.Context, tenantID, viewName string) (*domain.TenantView, error) {
	for _, v := range m.views {
		if v.TenantID == tenantID && v.Name == viewName {
			return v, nil
		}
	}
	return nil, nil
}

func (m *propTenantRepository) GetViewByID(_ context.Context, viewID string) (*domain.TenantView, error) {
	v, ok := m.views[viewID]
	if !ok {
		return nil, nil
	}
	return v, nil
}

func (m *propTenantRepository) UpdateView(_ context.Context, view *domain.TenantView) error {
	m.views[view.ID] = view
	return nil
}

func (m *propTenantRepository) DeleteView(_ context.Context, viewID string) error {
	delete(m.views, viewID)
	return nil
}

func (m *propTenantRepository) ListViews(_ context.Context, tenantID string) ([]domain.TenantView, error) {
	return m.viewsByTen[tenantID], nil
}

func (m *propTenantRepository) ViewNameExists(_ context.Context, tenantID, viewName string) (bool, error) {
	for _, v := range m.views {
		if v.TenantID == tenantID && v.Name == viewName {
			return true, nil
		}
	}
	return false, nil
}

func (m *propTenantRepository) ListAllViewsPaginated(_ context.Context, _ usecase.ViewListFilter, _ domain.PaginationParams) ([]usecase.ViewListItem, int, error) {
	return nil, 0, nil
}

// --- Mock SchemaRepository for Property Tests ---

type propSchemaRepository struct {
	versions map[string]*domain.SchemaVersion
}

func newPropSchemaRepository() *propSchemaRepository {
	return &propSchemaRepository{
		versions: make(map[string]*domain.SchemaVersion),
	}
}

func (m *propSchemaRepository) GetLatestVersion(_ context.Context, serviceName string) (*domain.SchemaVersion, error) {
	v, ok := m.versions[serviceName]
	if !ok {
		return nil, nil
	}
	return v, nil
}

func (m *propSchemaRepository) GetCompatibilityMode(_ context.Context, _ string) (domain.CompatibilityMode, error) {
	return domain.CompatNone, nil
}

func (m *propSchemaRepository) SaveVersion(_ context.Context, _ *domain.SchemaVersion) error {
	return nil
}

func (m *propSchemaRepository) SetCompatibilityMode(_ context.Context, _ string, _ domain.CompatibilityMode) error {
	return nil
}

func (m *propSchemaRepository) GetVersionHistory(_ context.Context, _ string, _ int) ([]domain.SchemaVersion, error) {
	return nil, nil
}

func (m *propSchemaRepository) ListSchemaVersions(_ context.Context, _ string, _ domain.PaginationParams) ([]domain.SchemaVersionWithCompat, int, error) {
	return nil, 0, nil
}

func (m *propSchemaRepository) DeleteOldVersions(_ context.Context, _ string, _ int) error {
	return nil
}

// --- Mock CachePort for Property Tests ---

type propCachePort struct{}

func newPropCachePort() *propCachePort {
	return &propCachePort{}
}

func (m *propCachePort) Delete(_ context.Context, _ string) error {
	return nil
}

func (m *propCachePort) DeletePattern(_ context.Context, _ string) error {
	return nil
}

// --- Generators ---

// genTenantName generates a random valid tenant name.
func genTenantName(t *rapid.T, label string) string {
	return rapid.StringMatching(`[a-z][a-z0-9\-]{2,15}`).Draw(t, label)
}

// genTenantID generates a random valid tenant ID.
func genTenantID(t *rapid.T, label string) string {
	return "tenant-" + rapid.StringMatching(`[a-z][a-z0-9]{3,10}`).Draw(t, label)
}

// genViewName generates a random valid view name.
func genViewName(t *rapid.T, label string) string {
	return rapid.StringMatching(`[a-z][a-z0-9\-]{2,12}`).Draw(t, label)
}

// --- Property 23: View Creation Validation ---

// TestProperty23_ViewCreationValidation_DuplicateNameRejected verifies that for
// any view creation request, if the view name already exists within the same
// tenant, CreateView SHALL return an error.
func TestProperty23_ViewCreationValidation_DuplicateNameRejected(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate random tenant ID and view name
		tenantID := genTenantID(t, "tenantID")
		viewName := genViewName(t, "viewName")

		// Setup mocks
		tenantRepo := newPropTenantRepository()
		schemaRepo := newPropSchemaRepository()
		cache := newPropCachePort()
		mgr := usecase.NewTenantPolicyManager(tenantRepo, schemaRepo, cache)
		ctx := context.Background()

		// Create the first view — should succeed
		view1 := &domain.TenantView{
			Name:           viewName,
			ResponseFormat: domain.TransformFlatten,
		}
		result, err := mgr.CreateView(ctx, tenantID, view1)
		if err != nil {
			t.Fatalf("first view creation failed: %v", err)
		}
		if result == nil {
			t.Fatal("first view creation returned nil")
		}

		// Attempt to create a second view with the same name — should fail
		view2 := &domain.TenantView{
			Name:           viewName,
			ResponseFormat: domain.TransformTemplate,
		}
		_, err = mgr.CreateView(ctx, tenantID, view2)

		// Property: duplicate view name within same tenant MUST return an error
		if err == nil {
			t.Fatalf("view creation validation violated: creating view with duplicate name %q for tenant %q should have returned an error",
				viewName, tenantID)
		}
	})
}

// TestProperty23_ViewCreationValidation_SameNameDifferentTenant verifies that
// the same view name CAN be used across different tenants (uniqueness is per-tenant).
func TestProperty23_ViewCreationValidation_SameNameDifferentTenant(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate two different tenant IDs and a shared view name
		tenantID1 := genTenantID(t, "tenantID1")
		tenantID2 := genTenantID(t, "tenantID2")
		viewName := genViewName(t, "viewName")

		// Ensure tenant IDs are different
		if tenantID1 == tenantID2 {
			return // skip this case
		}

		// Setup mocks
		tenantRepo := newPropTenantRepository()
		schemaRepo := newPropSchemaRepository()
		cache := newPropCachePort()
		mgr := usecase.NewTenantPolicyManager(tenantRepo, schemaRepo, cache)
		ctx := context.Background()

		// Create view for first tenant
		view1 := &domain.TenantView{
			Name:           viewName,
			ResponseFormat: domain.TransformFlatten,
		}
		_, err := mgr.CreateView(ctx, tenantID1, view1)
		if err != nil {
			t.Fatalf("first tenant view creation failed: %v", err)
		}

		// Create view with same name for second tenant — should succeed
		view2 := &domain.TenantView{
			Name:           viewName,
			ResponseFormat: domain.TransformFlatten,
		}
		result, err := mgr.CreateView(ctx, tenantID2, view2)

		// Property: same view name in different tenants MUST succeed
		if err != nil {
			t.Fatalf("view creation validation violated: same view name %q should be allowed for different tenants (%q and %q), got error: %v",
				viewName, tenantID1, tenantID2, err)
		}
		if result == nil {
			t.Fatal("second tenant view creation returned nil")
		}
	})
}

// --- Property 24: Tenant Soft-Delete Preservation ---

// TestProperty24_TenantSoftDeletePreservation verifies that for any tenant that
// has audit logs, DeleteTenant SHALL soft-delete the tenant (set IsActive=false,
// set DeletedAt) rather than hard-deleting it. The tenant record SHALL be preserved.
func TestProperty24_TenantSoftDeletePreservation(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate random tenant
		tenantID := genTenantID(t, "tenantID")
		tenantName := genTenantName(t, "tenantName")

		// Setup mocks with a tenant that has audit logs
		tenantRepo := newPropTenantRepository()
		tenantRepo.tenants[tenantID] = &domain.Tenant{
			ID:       tenantID,
			Name:     tenantName,
			APIKey:   "key-" + tenantName,
			IsActive: true,
		}
		tenantRepo.auditLogs[tenantID] = true // has audit logs

		schemaRepo := newPropSchemaRepository()
		cache := newPropCachePort()
		mgr := usecase.NewTenantPolicyManager(tenantRepo, schemaRepo, cache)
		ctx := context.Background()

		// Delete the tenant
		err := mgr.DeleteTenant(ctx, tenantID)
		if err != nil {
			t.Fatalf("delete tenant failed: %v", err)
		}

		// Property: tenant record MUST still exist (preserved, not hard-deleted)
		tenant, exists := tenantRepo.tenants[tenantID]
		if !exists || tenant == nil {
			t.Fatalf("soft-delete preservation violated: tenant %q with audit logs was hard-deleted instead of soft-deleted",
				tenantID)
		}

		// Property: IsActive MUST be false
		if tenant.IsActive {
			t.Fatalf("soft-delete preservation violated: tenant %q IsActive should be false after soft-delete, got true",
				tenantID)
		}

		// Property: DeletedAt MUST be set
		if tenant.DeletedAt == nil {
			t.Fatalf("soft-delete preservation violated: tenant %q DeletedAt should be set after soft-delete, got nil",
				tenantID)
		}
	})
}

// TestProperty24_TenantHardDelete_NoAuditLogs verifies that tenants without
// audit logs MAY be hard-deleted (removed from storage entirely).
func TestProperty24_TenantHardDelete_NoAuditLogs(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate random tenant
		tenantID := genTenantID(t, "tenantID")
		tenantName := genTenantName(t, "tenantName")

		// Setup mocks with a tenant that has NO audit logs
		tenantRepo := newPropTenantRepository()
		tenantRepo.tenants[tenantID] = &domain.Tenant{
			ID:       tenantID,
			Name:     tenantName,
			APIKey:   "key-" + tenantName,
			IsActive: true,
		}
		tenantRepo.auditLogs[tenantID] = false // no audit logs

		schemaRepo := newPropSchemaRepository()
		cache := newPropCachePort()
		mgr := usecase.NewTenantPolicyManager(tenantRepo, schemaRepo, cache)
		ctx := context.Background()

		// Delete the tenant
		err := mgr.DeleteTenant(ctx, tenantID)
		if err != nil {
			t.Fatalf("delete tenant failed: %v", err)
		}

		// Property: tenant record MUST be removed (hard-deleted)
		_, exists := tenantRepo.tenants[tenantID]
		if exists {
			t.Fatalf("hard-delete violated: tenant %q without audit logs should have been hard-deleted but still exists",
				tenantID)
		}
	})
}
