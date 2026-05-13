package postgres

import (
	"context"
	"fmt"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ServiceRepo implements port.ServiceRepository using PostgreSQL.
type ServiceRepo struct {
	pool *pgxpool.Pool
}

// NewServiceRepo creates a new ServiceRepo.
func NewServiceRepo(pool *pgxpool.Pool) *ServiceRepo {
	return &ServiceRepo{pool: pool}
}

// UpsertService creates or updates a service with its path and entities.
func (r *ServiceRepo) UpsertService(ctx context.Context, name, path, rootPath string, entities []string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// Upsert the service record
	var serviceID string
	err = tx.QueryRow(ctx, `
		INSERT INTO services (name, root_path, created_at, updated_at)
		VALUES ($1, $2, NOW(), NOW())
		ON CONFLICT (name) DO UPDATE SET root_path = $2, updated_at = NOW()
		RETURNING id`, name, rootPath).Scan(&serviceID)
	if err != nil {
		return fmt.Errorf("upsert service: %w", err)
	}

	// Upsert the service path
	if path != "" {
		_, err = tx.Exec(ctx, `
			INSERT INTO service_paths (service_id, path)
			VALUES ($1, $2)
			ON CONFLICT (service_id, path) DO NOTHING`, serviceID, path)
		if err != nil {
			return fmt.Errorf("upsert service path: %w", err)
		}
	}

	// Replace entities: remove old ones and insert new ones
	_, err = tx.Exec(ctx, `DELETE FROM service_entities WHERE service_id = $1`, serviceID)
	if err != nil {
		return fmt.Errorf("delete old entities: %w", err)
	}

	for _, entity := range entities {
		_, err = tx.Exec(ctx, `
			INSERT INTO service_entities (service_id, entity_name)
			VALUES ($1, $2)`, serviceID, entity)
		if err != nil {
			return fmt.Errorf("insert entity %q: %w", entity, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

// SetBaseURL updates the base URL for a service.
func (r *ServiceRepo) SetBaseURL(ctx context.Context, serviceName, baseURL string) error {
	query := `UPDATE services SET base_url = $2, updated_at = NOW() WHERE name = $1`

	result, err := r.pool.Exec(ctx, query, serviceName, baseURL)
	if err != nil {
		return fmt.Errorf("set base url: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("service %q not found", serviceName)
	}

	return nil
}

// GetServiceByName retrieves a service by its name, including path and entities.
func (r *ServiceRepo) GetServiceByName(ctx context.Context, name string) (*domain.ServiceInfo, error) {
	query := `
		SELECT id, name, base_url, root_path, created_at, updated_at
		FROM services
		WHERE name = $1`

	var svc domain.ServiceInfo
	var baseURL *string
	var rootPath *string

	err := r.pool.QueryRow(ctx, query, name).Scan(
		&svc.ID, &svc.Name, &baseURL, &rootPath, &svc.CreatedAt, &svc.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get service by name: %w", err)
	}

	if baseURL != nil {
		svc.BaseURL = *baseURL
	}
	if rootPath != nil {
		svc.RootPath = *rootPath
	}

	// Load the first service path
	var path *string
	err = r.pool.QueryRow(ctx, `
		SELECT path FROM service_paths WHERE service_id = $1 LIMIT 1`, svc.ID).Scan(&path)
	if err != nil && err != pgx.ErrNoRows {
		return nil, fmt.Errorf("get service path: %w", err)
	}
	if path != nil {
		svc.Path = *path
	}

	// Load entities
	entities, err := r.loadEntities(ctx, svc.ID)
	if err != nil {
		return nil, err
	}
	svc.Entities = entities

	return &svc, nil
}

// GetServiceForEntity finds the service that serves a given entity.
func (r *ServiceRepo) GetServiceForEntity(ctx context.Context, entityName string) (*domain.ServiceInfo, error) {
	query := `
		SELECT s.id, s.name, s.base_url, s.root_path, s.created_at, s.updated_at
		FROM services s
		JOIN service_entities se ON se.service_id = s.id
		WHERE se.entity_name = $1
		LIMIT 1`

	var svc domain.ServiceInfo
	var baseURL *string
	var rootPath *string

	err := r.pool.QueryRow(ctx, query, entityName).Scan(
		&svc.ID, &svc.Name, &baseURL, &rootPath, &svc.CreatedAt, &svc.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get service for entity: %w", err)
	}

	if baseURL != nil {
		svc.BaseURL = *baseURL
	}
	if rootPath != nil {
		svc.RootPath = *rootPath
	}

	// Load the first service path
	var path *string
	err = r.pool.QueryRow(ctx, `
		SELECT path FROM service_paths WHERE service_id = $1 LIMIT 1`, svc.ID).Scan(&path)
	if err != nil && err != pgx.ErrNoRows {
		return nil, fmt.Errorf("get service path: %w", err)
	}
	if path != nil {
		svc.Path = *path
	}

	// Load entities
	entities, err := r.loadEntities(ctx, svc.ID)
	if err != nil {
		return nil, err
	}
	svc.Entities = entities

	return &svc, nil
}

// ListServices returns all registered services with their paths and entities.
func (r *ServiceRepo) ListServices(ctx context.Context) ([]domain.ServiceInfo, error) {
	query := `
		SELECT id, name, base_url, root_path, created_at, updated_at
		FROM services
		ORDER BY name`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list services: %w", err)
	}
	defer rows.Close()

	var services []domain.ServiceInfo
	for rows.Next() {
		var svc domain.ServiceInfo
		var baseURL *string
		var rootPath *string

		if err := rows.Scan(&svc.ID, &svc.Name, &baseURL, &rootPath, &svc.CreatedAt, &svc.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan service: %w", err)
		}

		if baseURL != nil {
			svc.BaseURL = *baseURL
		}
		if rootPath != nil {
			svc.RootPath = *rootPath
		}

		services = append(services, svc)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate services: %w", err)
	}

	// Load paths and entities for each service
	for i := range services {
		var path *string
		err = r.pool.QueryRow(ctx, `
			SELECT path FROM service_paths WHERE service_id = $1 LIMIT 1`, services[i].ID).Scan(&path)
		if err != nil && err != pgx.ErrNoRows {
			return nil, fmt.Errorf("get service path: %w", err)
		}
		if path != nil {
			services[i].Path = *path
		}

		entities, err := r.loadEntities(ctx, services[i].ID)
		if err != nil {
			return nil, err
		}
		services[i].Entities = entities
	}

	return services, nil
}

// CreateCrossServiceRelation inserts a new cross-service relation.
func (r *ServiceRepo) CreateCrossServiceRelation(ctx context.Context, rel *domain.CrossServiceRelation) error {
	query := `
		INSERT INTO cross_service_relations (id, source_service_id, source_entity, source_field, target_service_id, target_entity, target_field, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

	_, err := r.pool.Exec(ctx, query,
		rel.ID,
		rel.SourceServiceID,
		rel.SourceEntity,
		rel.SourceField,
		rel.TargetServiceID,
		rel.TargetEntity,
		rel.TargetField,
		rel.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert cross-service relation: %w", err)
	}

	return nil
}

// ListCrossServiceRelations returns all cross-service relations.
func (r *ServiceRepo) ListCrossServiceRelations(ctx context.Context) ([]domain.CrossServiceRelation, error) {
	query := `
		SELECT id, source_service_id, source_entity, source_field, target_service_id, target_entity, target_field, created_at
		FROM cross_service_relations
		ORDER BY created_at`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list cross-service relations: %w", err)
	}
	defer rows.Close()

	var relations []domain.CrossServiceRelation
	for rows.Next() {
		var rel domain.CrossServiceRelation
		if err := rows.Scan(
			&rel.ID, &rel.SourceServiceID, &rel.SourceEntity, &rel.SourceField,
			&rel.TargetServiceID, &rel.TargetEntity, &rel.TargetField, &rel.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan cross-service relation: %w", err)
		}
		relations = append(relations, rel)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate cross-service relations: %w", err)
	}

	return relations, nil
}

// ListCrossServiceRelationsPaginated returns cross-service relations with pagination.
func (r *ServiceRepo) ListCrossServiceRelationsPaginated(ctx context.Context, params domain.PaginationParams) ([]domain.CrossServiceRelation, int, error) {
	// Get total count
	var total int
	countQuery := `SELECT COUNT(*) FROM cross_service_relations`
	if err := r.pool.QueryRow(ctx, countQuery).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count cross-service relations: %w", err)
	}

	// Get paginated results
	query := `
		SELECT id, source_service_id, source_entity, source_field, target_service_id, target_entity, target_field, created_at
		FROM cross_service_relations
		ORDER BY created_at
		LIMIT $1 OFFSET $2`

	rows, err := r.pool.Query(ctx, query, params.Limit, params.Offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list cross-service relations paginated: %w", err)
	}
	defer rows.Close()

	var relations []domain.CrossServiceRelation
	for rows.Next() {
		var rel domain.CrossServiceRelation
		if err := rows.Scan(
			&rel.ID, &rel.SourceServiceID, &rel.SourceEntity, &rel.SourceField,
			&rel.TargetServiceID, &rel.TargetEntity, &rel.TargetField, &rel.CreatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan cross-service relation: %w", err)
		}
		relations = append(relations, rel)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate cross-service relations: %w", err)
	}

	return relations, total, nil
}

// loadEntities loads all entity names for a service.
func (r *ServiceRepo) loadEntities(ctx context.Context, serviceID string) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT entity_name FROM service_entities WHERE service_id = $1 ORDER BY entity_name`, serviceID)
	if err != nil {
		return nil, fmt.Errorf("load entities: %w", err)
	}
	defer rows.Close()

	var entities []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("scan entity: %w", err)
		}
		entities = append(entities, name)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate entities: %w", err)
	}

	return entities, nil
}

// GetCrossServiceRelation retrieves a cross-service relation by ID.
func (r *ServiceRepo) GetCrossServiceRelation(ctx context.Context, id string) (*domain.CrossServiceRelation, error) {
	query := `
		SELECT id, source_service_id, source_entity, source_field, target_service_id, target_entity, target_field, created_at
		FROM cross_service_relations
		WHERE id = $1`

	var rel domain.CrossServiceRelation
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&rel.ID, &rel.SourceServiceID, &rel.SourceEntity, &rel.SourceField,
		&rel.TargetServiceID, &rel.TargetEntity, &rel.TargetField, &rel.CreatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get cross-service relation: %w", err)
	}

	return &rel, nil
}

// DeleteCrossServiceRelation deletes a cross-service relation by ID.
func (r *ServiceRepo) DeleteCrossServiceRelation(ctx context.Context, id string) error {
	query := `DELETE FROM cross_service_relations WHERE id = $1`

	result, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("delete cross-service relation: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("relation %q not found", id)
	}

	return nil
}
