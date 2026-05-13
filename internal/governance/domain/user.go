package domain

import "time"

// Permission represents a granular access right.
type Permission string

const (
	PermManageTenants   Permission = "manage_tenants"
	PermManageViews     Permission = "manage_views"
	PermManageServices  Permission = "manage_services"
	PermManageRelations Permission = "manage_relations"
	PermViewAudit       Permission = "view_audit"
	PermManageSchemas   Permission = "manage_schemas"
	PermManageUsers     Permission = "manage_users"
)

// User represents a dashboard user account.
type User struct {
	ID           string
	Username     string
	PasswordHash string
	DisplayName  string
	IsActive     bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Role represents a predefined role with a set of permissions.
type Role struct {
	ID          string
	Name        string
	Description string
	Permissions []Permission
	CreatedAt   time.Time
}

// UserRole represents the assignment of a role to a user.
type UserRole struct {
	UserID     string
	RoleID     string
	AssignedAt time.Time
}
