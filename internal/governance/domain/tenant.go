package domain

import "time"

// Tenant represents a registered tenant in the governance system.
// Supports soft-delete via IsActive flag and DeletedAt timestamp (Req 13.9).
type Tenant struct {
	ID        string
	Name      string
	APIKey    string
	IsActive  bool
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt *time.Time
}

// SoftDelete marks the tenant as inactive and records the deletion time.
func (t *Tenant) SoftDelete() {
	t.IsActive = false
	now := time.Now()
	t.DeletedAt = &now
	t.UpdatedAt = now
}

// IsDeleted returns true if the tenant has been soft-deleted.
func (t *Tenant) IsDeleted() bool {
	return !t.IsActive && t.DeletedAt != nil
}
