package generators

import (
	"fmt"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"pgregory.net/rapid"
)

// UserGen generates a random domain.User with valid fields.
func UserGen(t *rapid.T, label string) *domain.User {
	id := rapid.StringMatching(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`).Draw(t, label+"_id")
	username := rapid.StringMatching(`[a-z][a-z0-9_]{2,14}`).Draw(t, label+"_username")
	displayName := rapid.StringMatching(`[A-Z][a-z]{2,10} [A-Z][a-z]{2,10}`).Draw(t, label+"_displayName")

	return &domain.User{
		ID:           id,
		Username:     username,
		PasswordHash: "$2a$10$placeholder", // placeholder, tests that need real hashes generate them
		DisplayName:  displayName,
		IsActive:     rapid.Bool().Draw(t, label+"_isActive"),
		CreatedAt:    time.Now().Add(-time.Duration(rapid.IntRange(1, 365*24).Draw(t, label+"_createdHoursAgo")) * time.Hour),
		UpdatedAt:    time.Now(),
	}
}

// RoleGen generates a random domain.Role with a subset of permissions.
func RoleGen(t *rapid.T, label string) domain.Role {
	allPerms := []domain.Permission{
		domain.PermManageTenants,
		domain.PermManageViews,
		domain.PermManageServices,
		domain.PermManageRelations,
		domain.PermViewAudit,
		domain.PermManageSchemas,
		domain.PermManageUsers,
	}

	id := rapid.StringMatching(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`).Draw(t, label+"_id")
	name := rapid.StringMatching(`[a-z][a-z_]{2,14}`).Draw(t, label+"_name")

	// Select a random subset of permissions (0 to all)
	permCount := rapid.IntRange(0, len(allPerms)).Draw(t, label+"_permCount")
	perms := make([]domain.Permission, 0, permCount)
	used := make(map[int]bool)
	for i := 0; i < permCount; i++ {
		for {
			idx := rapid.IntRange(0, len(allPerms)-1).Draw(t, fmt.Sprintf("%s_perm_%d", label, i))
			if !used[idx] {
				used[idx] = true
				perms = append(perms, allPerms[idx])
				break
			}
		}
	}

	return domain.Role{
		ID:          id,
		Name:        name,
		Permissions: perms,
		CreatedAt:   time.Now(),
	}
}

// CredentialsGen generates a random domain.LoginCredentials with a username and password.
func CredentialsGen(t *rapid.T, label string) domain.LoginCredentials {
	username := rapid.StringMatching(`[a-z][a-z0-9_]{2,14}`).Draw(t, label+"_username")
	// Generate a password with mixed characters (8-20 chars)
	password := rapid.StringMatching(`[a-zA-Z0-9!@#$%]{8,20}`).Draw(t, label+"_password")

	return domain.LoginCredentials{
		Username: username,
		Password: password,
	}
}

// PermissionGen generates a random domain.Permission from the predefined set.
func PermissionGen(t *rapid.T, label string) domain.Permission {
	allPerms := []domain.Permission{
		domain.PermManageTenants,
		domain.PermManageViews,
		domain.PermManageServices,
		domain.PermManageRelations,
		domain.PermViewAudit,
		domain.PermManageSchemas,
		domain.PermManageUsers,
	}
	idx := rapid.IntRange(0, len(allPerms)-1).Draw(t, label)
	return allPerms[idx]
}

// AuthIdentityGen generates a random domain.AuthIdentity with given roles and permissions.
func AuthIdentityGen(t *rapid.T, label string) *domain.AuthIdentity {
	id := rapid.StringMatching(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`).Draw(t, label+"_id")
	username := rapid.StringMatching(`[a-z][a-z0-9_]{2,14}`).Draw(t, label+"_username")

	// Generate 0-3 roles
	roleCount := rapid.IntRange(0, 3).Draw(t, label+"_roleCount")
	roles := make([]string, roleCount)
	for i := 0; i < roleCount; i++ {
		roles[i] = rapid.StringMatching(`[a-z]{3,10}`).Draw(t, fmt.Sprintf("%s_role_%d", label, i))
	}

	// Generate 0-4 permissions
	allPerms := []domain.Permission{
		domain.PermManageTenants,
		domain.PermManageViews,
		domain.PermManageServices,
		domain.PermManageRelations,
		domain.PermViewAudit,
		domain.PermManageSchemas,
		domain.PermManageUsers,
	}
	permCount := rapid.IntRange(0, len(allPerms)).Draw(t, label+"_permCount")
	perms := make([]domain.Permission, 0, permCount)
	used := make(map[int]bool)
	for i := 0; i < permCount; i++ {
		for {
			idx := rapid.IntRange(0, len(allPerms)-1).Draw(t, fmt.Sprintf("%s_perm_%d", label, i))
			if !used[idx] {
				used[idx] = true
				perms = append(perms, allPerms[idx])
				break
			}
		}
	}

	return &domain.AuthIdentity{
		UserID:      id,
		Username:    username,
		Roles:       roles,
		Permissions: perms,
	}
}
