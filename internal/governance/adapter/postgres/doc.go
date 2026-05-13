// Package postgres provides PostgreSQL implementations of the governance port interfaces.
package postgres

import "github.com/datahub-federation/datahub-federation/internal/governance/port"

// Compile-time interface compliance checks.
var (
	_ port.SchemaRepository  = (*SchemaRepo)(nil)
	_ port.TenantRepository  = (*TenantRepo)(nil)
	_ port.ServiceRepository = (*ServiceRepo)(nil)
)
