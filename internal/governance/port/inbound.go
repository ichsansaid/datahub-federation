package port

import (
	"context"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/getkin/kin-openapi/openapi3"
)

// SyncHandler handles schema sync requests from API Sources.
type SyncHandler interface {
	HandleSync(ctx context.Context, req *SyncRequest) (*SyncResponse, error)
}

// SyncRequest represents a schema sync request from an API Source.
type SyncRequest struct {
	RootPath string
	Services []SyncServiceRequest
}

// SyncServiceRequest represents a single service within a sync request.
type SyncServiceRequest struct {
	Name      string
	Path      string
	Entities  []domain.EntitySchema
	Relations []domain.StoredRelation
}

// SyncResponse represents the result of a schema sync operation.
type SyncResponse struct {
	SchemaVersionID string
	Services        []SyncServiceStatus
}

// SyncServiceStatus represents the sync result for a single service.
type SyncServiceStatus struct {
	Name            string
	SchemaVersionID string
	Status          string // "created", "updated", "unchanged"
}

// AdminHandler handles admin API requests.
type AdminHandler interface {
	// Tenant management
	CreateTenant(ctx context.Context, name, apiKey string) (*domain.Tenant, error)
	DeleteTenant(ctx context.Context, tenantID string) error
	ListTenants(ctx context.Context) ([]domain.Tenant, error)

	// View management
	CreateView(ctx context.Context, tenantID string, view *domain.TenantView) (*domain.TenantView, error)
	UpdateView(ctx context.Context, viewID string, update *domain.TenantView) (*domain.TenantView, error)
	DeleteView(ctx context.Context, viewID string) error
	ListViews(ctx context.Context, tenantID string) ([]domain.TenantView, error)

	// Service management
	SetBaseURL(ctx context.Context, serviceName, baseURL string) error
	SetCompatibilityMode(ctx context.Context, serviceName string, mode domain.CompatibilityMode) error

	// Cross-service relations
	CreateCrossServiceRelation(ctx context.Context, rel *domain.CrossServiceRelation) error

	// Documentation
	GenerateDoc(ctx context.Context, tenantID, viewName string) (*openapi3.T, error)
}
