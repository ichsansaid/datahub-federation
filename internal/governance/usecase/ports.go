package usecase

import (
	"context"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
)

// UserRepository is the port interface for user/role persistence.
type UserRepository interface {
	GetByUsername(ctx context.Context, username string) (*domain.User, error)
	GetByID(ctx context.Context, id string) (*domain.User, error)
	Create(ctx context.Context, user *domain.User) error
	Update(ctx context.Context, user *domain.User) error
	Delete(ctx context.Context, id string) error
	List(ctx context.Context, params domain.PaginationParams) ([]domain.User, int, error)
	GetUserRoles(ctx context.Context, userID string) ([]domain.Role, error)
	AssignRole(ctx context.Context, userID, roleID string) error
	RemoveRole(ctx context.Context, userID, roleID string) error
	GetRoleByName(ctx context.Context, name string) (*domain.Role, error)
}

// AuditRepository is the port interface for audit log queries.
type AuditRepository interface {
	ListAuditLogs(ctx context.Context, filter AuditFilter, params domain.PaginationParams) ([]AuditLogEntry, int, error)
}

// AuditLogEntry represents an audit log entry returned from the database.
type AuditLogEntry struct {
	ID          string   `json:"id"`
	TenantID    string   `json:"tenant_id"`
	ViewName    string   `json:"view_name"`
	Entities    []string `json:"entities"`
	Status      int      `json:"status"`
	DurationMs  int64    `json:"duration_ms"`
	RequestPath string   `json:"request_path"`
	CreatedAt   string   `json:"created_at"`
}

// AuditFilter holds the filter criteria for audit log queries.
type AuditFilter struct {
	TenantID  string
	ViewName  string
	StartDate string
	EndDate   string
	Status    string
}

// ViewListFilter holds filter criteria for the all-views list endpoint.
type ViewListFilter struct {
	Tenant string // filter by tenant name or ID
	Status string // "valid" or "invalid"
	Search string // case-insensitive partial match on view name
}

// ViewListItem represents a single view in the all-views list response.
type ViewListItem struct {
	ID                    string `json:"id"`
	TenantID              string `json:"tenant_id"`
	TenantName            string `json:"tenant_name"`
	ViewName              string `json:"view_name"`
	ResponseFormat        string `json:"response_format"`
	RestrictedFieldsCount int    `json:"restricted_fields_count"`
	IsValid               bool   `json:"is_valid"`
	CreatedAt             string `json:"created_at"`
}

// RelationRepository is the port interface for cross-service relation operations.
type RelationRepository interface {
	CreateCrossServiceRelation(ctx context.Context, rel *domain.CrossServiceRelation) error
	ListCrossServiceRelations(ctx context.Context, params domain.PaginationParams) ([]domain.CrossServiceRelation, int, error)
	DeleteCrossServiceRelation(ctx context.Context, id string) error
	GetCrossServiceRelation(ctx context.Context, id string) (*domain.CrossServiceRelation, error)
}
