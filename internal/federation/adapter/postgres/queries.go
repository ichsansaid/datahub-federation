package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/datahub-federation/datahub-federation/internal/federation/domain"
	"github.com/datahub-federation/datahub-federation/internal/federation/port"
	"github.com/datahub-federation/datahub-federation/internal/federation/usecase"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Adapter implements port.TenantPolicyClient, port.SchemaRegistryClient,
// and port.ServiceDiscoveryClient by reading from PostgreSQL.
// Used as fallback when cache misses.
type Adapter struct {
	pool *pgxpool.Pool
}

// Compile-time checks for interface implementations.
var (
	_ port.TenantPolicyClient    = (*Adapter)(nil)
	_ port.SchemaRegistryClient  = (*Adapter)(nil)
	_ port.ServiceDiscoveryClient = (*Adapter)(nil)
)

// NewAdapter creates a new PostgreSQL adapter.
func NewAdapter(pool *pgxpool.Pool) *Adapter {
	return &Adapter{pool: pool}
}

// --- TenantPolicyClient Implementation ---

// GetViewConfig retrieves a tenant's view configuration from PostgreSQL.
func (a *Adapter) GetViewConfig(ctx context.Context, tenantID, viewName string) (*domain.ViewConfig, error) {
	query := `
		SELECT id, tenant_id, name, response_format, response_template, restricted_fields
		FROM tenant_views
		WHERE tenant_id = $1 AND name = $2`

	var vc domain.ViewConfig
	var format string
	var templateJSON []byte
	var restrictedJSON []byte

	err := a.pool.QueryRow(ctx, query, tenantID, viewName).Scan(
		&vc.ID, &vc.TenantID, &vc.Name, &format, &templateJSON, &restrictedJSON,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get view config: %w", err)
	}

	vc.ResponseFormat = domain.TransformMode(format)

	if templateJSON != nil {
		var tmpl domain.ResponseTemplate
		if err := json.Unmarshal(templateJSON, &tmpl); err != nil {
			return nil, fmt.Errorf("unmarshal response template: %w", err)
		}
		vc.ResponseTemplate = &tmpl
	}

	if restrictedJSON != nil {
		if err := json.Unmarshal(restrictedJSON, &vc.RestrictedFields); err != nil {
			return nil, fmt.Errorf("unmarshal restricted fields: %w", err)
		}
	}

	return &vc, nil
}

// GetTenantByAPIKey retrieves a tenant by their API key from PostgreSQL.
func (a *Adapter) GetTenantByAPIKey(ctx context.Context, apiKey string) (*domain.Tenant, error) {
	query := `
		SELECT id, name, api_key
		FROM tenants
		WHERE api_key = $1 AND is_active = true`

	var t domain.Tenant
	err := a.pool.QueryRow(ctx, query, apiKey).Scan(&t.ID, &t.Name, &t.APIKey)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get tenant by api key: %w", err)
	}

	return &t, nil
}

// --- SchemaRegistryClient Implementation ---

// GetEntitySchema retrieves an entity's schema from PostgreSQL.
func (a *Adapter) GetEntitySchema(ctx context.Context, entityName string) (*domain.EntitySchema, error) {
	// First find the latest schema version that contains this entity
	query := `
		SELECT sv.schema_metadata
		FROM schema_versions sv
		JOIN service_entities se ON se.service_name = sv.service_name
		WHERE se.entity_name = $1
		ORDER BY sv.created_at DESC
		LIMIT 1`

	var metadataJSON []byte
	err := a.pool.QueryRow(ctx, query, entityName).Scan(&metadataJSON)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get entity schema: %w", err)
	}

	// Parse the schema metadata to find the entity
	var metadata schemaMetadata
	if err := json.Unmarshal(metadataJSON, &metadata); err != nil {
		return nil, fmt.Errorf("unmarshal schema metadata: %w", err)
	}

	// Find the entity in the metadata
	for _, entity := range metadata.Entities {
		if entity.Name == entityName {
			schema := &domain.EntitySchema{
				Name:   entity.Name,
				Fields: make([]domain.FieldSchema, 0, len(entity.Fields)),
			}
			for _, f := range entity.Fields {
				schema.Fields = append(schema.Fields, domain.FieldSchema{
					Name: f.Name,
					Type: f.Type,
					IsID: f.IsID,
				})
			}
			return schema, nil
		}
	}

	return nil, nil
}

// schemaMetadata is an internal type for parsing stored schema JSON.
type schemaMetadata struct {
	Entities []schemaEntity `json:"entities"`
}

type schemaEntity struct {
	Name   string        `json:"name"`
	Fields []schemaField `json:"fields"`
}

type schemaField struct {
	Name string `json:"name"`
	Type string `json:"type"`
	IsID bool   `json:"is_id"`
}

// --- ServiceDiscoveryClient Implementation ---

// GetServiceForEntity resolves which service serves the given entity.
func (a *Adapter) GetServiceForEntity(ctx context.Context, entityName string) (*usecase.ServiceInfo, error) {
	query := `
		SELECT s.name, sp.path, sp.root_path
		FROM services s
		JOIN service_paths sp ON sp.service_name = s.name
		JOIN service_entities se ON se.service_name = s.name
		WHERE se.entity_name = $1
		LIMIT 1`

	var info usecase.ServiceInfo
	var rootPath *string

	err := a.pool.QueryRow(ctx, query, entityName).Scan(&info.Name, &info.Path, &rootPath)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get service for entity %q: %w", entityName, err)
	}

	if rootPath != nil {
		info.RootPath = *rootPath
	}

	// Get all entities for this service
	entitiesQuery := `SELECT entity_name FROM service_entities WHERE service_name = $1`
	rows, err := a.pool.Query(ctx, entitiesQuery, info.Name)
	if err != nil {
		return nil, fmt.Errorf("get service entities: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("scan entity name: %w", err)
		}
		info.Entities = append(info.Entities, name)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate entities: %w", err)
	}

	return &info, nil
}

// ResolveFullURL constructs the full URL for a service by combining base URL + root path + service path.
func (a *Adapter) ResolveFullURL(ctx context.Context, serviceName string) (string, error) {
	query := `
		SELECT s.base_url, sp.root_path, sp.path
		FROM services s
		JOIN service_paths sp ON sp.service_name = s.name
		WHERE s.name = $1
		LIMIT 1`

	var baseURL string
	var rootPath, path *string

	err := a.pool.QueryRow(ctx, query, serviceName).Scan(&baseURL, &rootPath, &path)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", fmt.Errorf("service %q not found", serviceName)
		}
		return "", fmt.Errorf("resolve full URL for %q: %w", serviceName, err)
	}

	fullURL := baseURL
	if rootPath != nil && *rootPath != "" {
		fullURL += *rootPath
	}
	if path != nil && *path != "" {
		fullURL += *path
	}

	return fullURL, nil
}
