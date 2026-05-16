package usecase

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
)

// TenantRepository is the port interface for tenant and view persistence.
type TenantRepository interface {
	CreateTenant(ctx context.Context, tenant *domain.Tenant) error
	GetTenant(ctx context.Context, id string) (*domain.Tenant, error)
	GetTenantByName(ctx context.Context, name string) (*domain.Tenant, error)
	UpdateTenant(ctx context.Context, tenant *domain.Tenant) error
	ListTenants(ctx context.Context) ([]domain.Tenant, error)
	HasAuditLogs(ctx context.Context, tenantID string) (bool, error)
	DeleteTenant(ctx context.Context, tenantID string) error

	CreateView(ctx context.Context, view *domain.TenantView) error
	GetView(ctx context.Context, tenantID, viewName string) (*domain.TenantView, error)
	GetViewByID(ctx context.Context, viewID string) (*domain.TenantView, error)
	UpdateView(ctx context.Context, view *domain.TenantView) error
	DeleteView(ctx context.Context, viewID string) error
	ListViews(ctx context.Context, tenantID string) ([]domain.TenantView, error)
	ViewNameExists(ctx context.Context, tenantID, viewName string) (bool, error)
	ListAllViewsPaginated(ctx context.Context, filter ViewListFilter, params domain.PaginationParams) ([]ViewListItem, int, error)
}

// CachePort is the port interface for cache invalidation.
type CachePort interface {
	Delete(ctx context.Context, key string) error
	DeletePattern(ctx context.Context, pattern string) error
}

// TenantPolicyManager implements the tenant and view management use case.
type TenantPolicyManager struct {
	tenantRepo TenantRepository
	schemaRepo SchemaRepository // for validating entity/field references
	cache      CachePort        // for invalidation
}

// NewTenantPolicyManager creates a new TenantPolicyManager with the given dependencies.
func NewTenantPolicyManager(tenantRepo TenantRepository, schemaRepo SchemaRepository, cache CachePort) *TenantPolicyManager {
	return &TenantPolicyManager{
		tenantRepo: tenantRepo,
		schemaRepo: schemaRepo,
		cache:      cache,
	}
}

// CreateTenant creates a new tenant with the given name and API key.
func (tpm *TenantPolicyManager) CreateTenant(ctx context.Context, name, apiKey string) (*domain.Tenant, error) {
	if name == "" {
		return nil, fmt.Errorf("tenant name must not be empty")
	}
	if apiKey == "" {
		return nil, fmt.Errorf("tenant API key must not be empty")
	}

	// Check if tenant name already exists.
	existing, err := tpm.tenantRepo.GetTenantByName(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("failed to check tenant name: %w", err)
	}
	if existing != nil {
		return nil, fmt.Errorf("tenant with name %q already exists", name)
	}

	now := time.Now()
	tenant := &domain.Tenant{
		ID:        uuid.New().String(),
		Name:      name,
		APIKey:    apiKey,
		IsActive:  true,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := tpm.tenantRepo.CreateTenant(ctx, tenant); err != nil {
		return nil, fmt.Errorf("failed to create tenant: %w", err)
	}

	return tenant, nil
}

// DeleteTenant deletes a tenant. If the tenant has audit logs, it performs a soft-delete
// (sets IsActive=false and DeletedAt). Otherwise, it performs a hard delete.
func (tpm *TenantPolicyManager) DeleteTenant(ctx context.Context, tenantID string) error {
	if tenantID == "" {
		return fmt.Errorf("tenant ID must not be empty")
	}

	tenant, err := tpm.tenantRepo.GetTenant(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("failed to get tenant: %w", err)
	}
	if tenant == nil {
		return fmt.Errorf("tenant %q not found", tenantID)
	}

	hasLogs, err := tpm.tenantRepo.HasAuditLogs(ctx, tenantID)
	if err != nil {
		return fmt.Errorf("failed to check audit logs: %w", err)
	}

	if hasLogs {
		// Soft-delete: mark as inactive and set DeletedAt.
		tenant.SoftDelete()
		if err := tpm.tenantRepo.UpdateTenant(ctx, tenant); err != nil {
			return fmt.Errorf("failed to soft-delete tenant: %w", err)
		}
	} else {
		// Hard delete: remove from database.
		if err := tpm.tenantRepo.DeleteTenant(ctx, tenantID); err != nil {
			return fmt.Errorf("failed to delete tenant: %w", err)
		}
	}

	return nil
}

// CreateView creates a new view for a tenant after validating name uniqueness
// and entity/field references against the schema registry.
func (tpm *TenantPolicyManager) CreateView(ctx context.Context, tenantID string, view *domain.TenantView) (*domain.TenantView, error) {
	if tenantID == "" {
		return nil, fmt.Errorf("tenant ID must not be empty")
	}
	if view == nil {
		return nil, fmt.Errorf("view must not be nil")
	}
	if view.Name == "" {
		return nil, fmt.Errorf("view name must not be empty")
	}

	// Validate view name uniqueness within tenant.
	exists, err := tpm.tenantRepo.ViewNameExists(ctx, tenantID, view.Name)
	if err != nil {
		return nil, fmt.Errorf("failed to check view name uniqueness: %w", err)
	}
	if exists {
		return nil, fmt.Errorf("view name %q already exists for tenant %q", view.Name, tenantID)
	}

	// Validate entity/field references in schema registry.
	if err := tpm.validateViewConfig(ctx, view); err != nil {
		return nil, err
	}

	now := time.Now()
	view.ID = uuid.New().String()
	view.TenantID = tenantID
	view.IsValid = true
	view.CreatedAt = now
	view.UpdatedAt = now

	if err := tpm.tenantRepo.CreateView(ctx, view); err != nil {
		return nil, fmt.Errorf("failed to create view: %w", err)
	}

	return view, nil
}

// UpdateView updates an existing view's configuration and invalidates the cache.
func (tpm *TenantPolicyManager) UpdateView(ctx context.Context, viewID string, update *domain.TenantView) (*domain.TenantView, error) {
	if viewID == "" {
		return nil, fmt.Errorf("view ID must not be empty")
	}
	if update == nil {
		return nil, fmt.Errorf("view update must not be nil")
	}

	existing, err := tpm.tenantRepo.GetViewByID(ctx, viewID)
	if err != nil {
		return nil, fmt.Errorf("failed to get view: %w", err)
	}
	if existing == nil {
		return nil, fmt.Errorf("view %q not found", viewID)
	}

	// Apply updates to existing view.
	existing.ResponseFormat = update.ResponseFormat
	existing.ResponseTemplate = update.ResponseTemplate
	existing.RestrictedFields = update.RestrictedFields
	existing.UpdatedAt = time.Now()

	// Validate entity/field references in schema registry.
	if err := tpm.validateViewConfig(ctx, existing); err != nil {
		return nil, err
	}

	if err := tpm.tenantRepo.UpdateView(ctx, existing); err != nil {
		return nil, fmt.Errorf("failed to update view: %w", err)
	}

	// Invalidate cache for this view.
	cacheKey := fmt.Sprintf("view:%s:%s", existing.TenantID, existing.Name)
	if tpm.cache != nil {
		_ = tpm.cache.Delete(ctx, cacheKey)
	}

	return existing, nil
}

// DeleteView deletes a view by its ID.
func (tpm *TenantPolicyManager) DeleteView(ctx context.Context, viewID string) error {
	if viewID == "" {
		return fmt.Errorf("view ID must not be empty")
	}

	existing, err := tpm.tenantRepo.GetViewByID(ctx, viewID)
	if err != nil {
		return fmt.Errorf("failed to get view: %w", err)
	}
	if existing == nil {
		return fmt.Errorf("view %q not found", viewID)
	}

	if err := tpm.tenantRepo.DeleteView(ctx, viewID); err != nil {
		return fmt.Errorf("failed to delete view: %w", err)
	}

	// Invalidate cache for the deleted view.
	cacheKey := fmt.Sprintf("view:%s:%s", existing.TenantID, existing.Name)
	if tpm.cache != nil {
		_ = tpm.cache.Delete(ctx, cacheKey)
	}

	return nil
}

// ListTenants returns all active tenants.
func (tpm *TenantPolicyManager) ListTenants(ctx context.Context) ([]domain.Tenant, error) {
	tenants, err := tpm.tenantRepo.ListTenants(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to list tenants: %w", err)
	}

	// Filter to only active tenants.
	active := make([]domain.Tenant, 0, len(tenants))
	for _, t := range tenants {
		if t.IsActive {
			active = append(active, t)
		}
	}
	return active, nil
}

// GetTenant returns a tenant by ID.
func (tpm *TenantPolicyManager) GetTenant(ctx context.Context, id string) (*domain.Tenant, error) {
	if id == "" {
		return nil, fmt.Errorf("tenant ID must not be empty")
	}
	tenant, err := tpm.tenantRepo.GetTenant(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get tenant: %w", err)
	}
	return tenant, nil
}

// ListViews returns all views for a given tenant.
func (tpm *TenantPolicyManager) ListViews(ctx context.Context, tenantID string) ([]domain.TenantView, error) {
	if tenantID == "" {
		return nil, fmt.Errorf("tenant ID must not be empty")
	}
	return tpm.tenantRepo.ListViews(ctx, tenantID)
}

// ListAllViews returns a paginated list of all views across all tenants,
// with optional filtering by tenant, status, and search.
func (tpm *TenantPolicyManager) ListAllViews(
	ctx context.Context,
	filter ViewListFilter,
	params domain.PaginationParams,
) ([]ViewListItem, int, error) {
	return tpm.tenantRepo.ListAllViewsPaginated(ctx, filter, params)
}

// validateViewConfig validates that entities and fields referenced in the view
// configuration exist in the schema registry.
func (tpm *TenantPolicyManager) validateViewConfig(ctx context.Context, view *domain.TenantView) error {
	// Collect all entity names referenced in the ResponseTemplate.
	var referencedEntities []string
	if view.ResponseTemplate != nil {
		referencedEntities = collectEntities(&view.ResponseTemplate.Root)
	}

	// Collect entity.field pairs from restricted fields.
	var restrictedEntityFields []entityFieldRef
	for _, rf := range view.RestrictedFields {
		parts := strings.SplitN(rf, ".", 2)
		if len(parts) == 2 {
			restrictedEntityFields = append(restrictedEntityFields, entityFieldRef{
				Entity: parts[0],
				Field:  parts[1],
			})
			// Also track the entity.
			referencedEntities = append(referencedEntities, parts[0])
		}
	}

	// Deduplicate entities.
	entitySet := make(map[string]bool)
	for _, e := range referencedEntities {
		entitySet[e] = true
	}

	// Validate each referenced entity exists in the schema registry.
	// We look up the latest schema for each service that might contain the entity.
	// For simplicity, we check all entities by iterating known services.
	var missingEntities []string
	var missingFields []string

	for entity := range entitySet {
		found := false
		// Check if entity exists in any service's schema.
		if tpm.schemaRepo != nil {
			found = tpm.entityExistsInSchema(ctx, entity)
		}
		if !found {
			missingEntities = append(missingEntities, entity)
		}
	}

	// Validate restricted field references.
	for _, ref := range restrictedEntityFields {
		if tpm.schemaRepo != nil {
			if !tpm.fieldExistsInSchema(ctx, ref.Entity, ref.Field) {
				missingFields = append(missingFields, fmt.Sprintf("%s.%s", ref.Entity, ref.Field))
			}
		}
	}

	if len(missingEntities) > 0 || len(missingFields) > 0 {
		var errParts []string
		if len(missingEntities) > 0 {
			errParts = append(errParts, fmt.Sprintf("entities not found in schema registry: %s", strings.Join(missingEntities, ", ")))
		}
		if len(missingFields) > 0 {
			errParts = append(errParts, fmt.Sprintf("fields not found in schema registry: %s", strings.Join(missingFields, ", ")))
		}
		return fmt.Errorf("view config validation failed: %s", strings.Join(errParts, "; "))
	}

	return nil
}

// entityExistsInSchema checks if an entity exists in any service's latest schema.
func (tpm *TenantPolicyManager) entityExistsInSchema(ctx context.Context, entityName string) bool {
	// Use GetLatestVersion with a wildcard approach: iterate known schemas.
	// For simplicity, we attempt to find the entity by checking all services.
	// In a real implementation, we'd have an index. Here we use a convention:
	// the schema repo stores versions by service name, so we check if any version
	// contains this entity.
	version, err := tpm.schemaRepo.GetLatestVersion(ctx, entityName)
	if err == nil && version != nil {
		return true
	}

	// The entity might be in a service with a different name.
	// We'll rely on a broader lookup — check if the entity is referenced
	// in any schema. For this use case, we use a simple heuristic:
	// the caller should ensure the schema repo can look up entities.
	return false
}

// fieldExistsInSchema checks if a specific field exists for an entity in the schema.
func (tpm *TenantPolicyManager) fieldExistsInSchema(ctx context.Context, entityName, fieldName string) bool {
	// Look up the entity's schema to check if the field exists.
	version, err := tpm.schemaRepo.GetLatestVersion(ctx, entityName)
	if err != nil || version == nil {
		return false
	}

	for _, entity := range version.Schema.Entities {
		if entity.Name == entityName {
			for _, field := range entity.Fields {
				if field.Name == fieldName {
					return true
				}
			}
		}
	}
	return false
}

// entityFieldRef represents a reference to an entity's field.
type entityFieldRef struct {
	Entity string
	Field  string
}

// collectEntities recursively collects all entity names from a template node tree.
func collectEntities(node *domain.TemplateNode) []string {
	if node == nil {
		return nil
	}
	var entities []string
	if node.Entity != "" {
		entities = append(entities, node.Entity)
	}
	for i := range node.Children {
		entities = append(entities, collectEntities(&node.Children[i])...)
	}
	return entities
}
