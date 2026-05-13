package port

import (
	"context"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/federation/domain"
	"github.com/datahub-federation/datahub-federation/internal/federation/usecase"
)

// ServiceDiscoveryClient resolves which service serves an entity and constructs full URLs.
type ServiceDiscoveryClient interface {
	GetServiceForEntity(ctx context.Context, entityName string) (*usecase.ServiceInfo, error)
	ResolveFullURL(ctx context.Context, serviceName string) (string, error)
}

// SchemaRegistryClient retrieves entity schemas for validation.
type SchemaRegistryClient interface {
	GetEntitySchema(ctx context.Context, entityName string) (*domain.EntitySchema, error)
}

// TenantPolicyClient retrieves tenant view configurations.
type TenantPolicyClient interface {
	GetViewConfig(ctx context.Context, tenantID, viewName string) (*domain.ViewConfig, error)
	GetTenantByAPIKey(ctx context.Context, apiKey string) (*domain.Tenant, error)
}

// CachePort handles cache operations for the Federation Engine.
type CachePort interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	Delete(ctx context.Context, key string) error
	DeletePattern(ctx context.Context, pattern string) error
}

// AuditStorage persists audit log entries.
type AuditStorage interface {
	WriteEntry(ctx context.Context, entry *usecase.AuditEntry) error
}

// APISourceClient fetches data from API Source endpoints via GraphQL.
type APISourceClient interface {
	Fetch(ctx context.Context, task domain.FetchTask) domain.FetchResult
}

// WorkerPool dispatches concurrent fetch tasks to API Sources.
type WorkerPool interface {
	Dispatch(ctx context.Context, tasks []domain.FetchTask) []domain.FetchResult
}
