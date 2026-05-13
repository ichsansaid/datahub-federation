package domain

// Tenant represents a tenant identity in the Federation Engine.
type Tenant struct {
	ID     string
	Name   string
	APIKey string
}
