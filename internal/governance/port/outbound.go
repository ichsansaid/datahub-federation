package port

import (
	"context"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
)

// SchemaRepository handles schema version persistence.
type SchemaRepository interface {
	GetLatestVersion(ctx context.Context, serviceName string) (*domain.SchemaVersion, error)
	GetCompatibilityMode(ctx context.Context, serviceName string) (domain.CompatibilityMode, error)
	SaveVersion(ctx context.Context, version *domain.SchemaVersion) error
	SetCompatibilityMode(ctx context.Context, serviceName string, mode domain.CompatibilityMode) error
	GetVersionHistory(ctx context.Context, serviceName string, limit int) ([]domain.SchemaVersion, error)
	ListSchemaVersions(ctx context.Context, serviceName string, params domain.PaginationParams) ([]domain.SchemaVersionWithCompat, int, error)
	DeleteOldVersions(ctx context.Context, serviceName string, keepCount int) error
}

// TenantRepository handles tenant and view persistence.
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
}

// ServiceRepository handles service discovery persistence.
type ServiceRepository interface {
	UpsertService(ctx context.Context, name, path, rootPath string, entities []string) error
	SetBaseURL(ctx context.Context, serviceName, baseURL string) error
	GetServiceByName(ctx context.Context, name string) (*domain.ServiceInfo, error)
	GetServiceForEntity(ctx context.Context, entityName string) (*domain.ServiceInfo, error)
	ListServices(ctx context.Context) ([]domain.ServiceInfo, error)

	// Cross-service relations
	CreateCrossServiceRelation(ctx context.Context, rel *domain.CrossServiceRelation) error
	ListCrossServiceRelations(ctx context.Context) ([]domain.CrossServiceRelation, error)
	GetCrossServiceRelation(ctx context.Context, id string) (*domain.CrossServiceRelation, error)
	DeleteCrossServiceRelation(ctx context.Context, id string) error
}

// CachePort handles cache operations.
type CachePort interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	Delete(ctx context.Context, key string) error
	DeletePattern(ctx context.Context, pattern string) error
}
