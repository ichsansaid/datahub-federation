package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SchemaRepo implements port.SchemaRepository using PostgreSQL.
type SchemaRepo struct {
	pool *pgxpool.Pool
}

// NewSchemaRepo creates a new SchemaRepo.
func NewSchemaRepo(pool *pgxpool.Pool) *SchemaRepo {
	return &SchemaRepo{pool: pool}
}

// GetLatestVersion returns the most recent schema version for a service.
func (r *SchemaRepo) GetLatestVersion(ctx context.Context, serviceName string) (*domain.SchemaVersion, error) {
	query := `
		SELECT sv.id, s.name, sv.version, sv.schema_metadata, sv.changes, sv.created_at
		FROM schema_versions sv
		JOIN services s ON s.id = sv.service_id
		WHERE s.name = $1
		ORDER BY sv.version DESC
		LIMIT 1`

	row := r.pool.QueryRow(ctx, query, serviceName)

	var sv domain.SchemaVersion
	var metadataJSON []byte
	var changesJSON []byte

	err := row.Scan(&sv.ID, &sv.ServiceName, &sv.Version, &metadataJSON, &changesJSON, &sv.CreatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get latest version: %w", err)
	}

	if err := json.Unmarshal(metadataJSON, &sv.Schema); err != nil {
		return nil, fmt.Errorf("unmarshal schema metadata: %w", err)
	}

	if changesJSON != nil {
		if err := json.Unmarshal(changesJSON, &sv.Changes); err != nil {
			return nil, fmt.Errorf("unmarshal changes: %w", err)
		}
	}

	return &sv, nil
}

// GetCompatibilityMode returns the compatibility mode for the latest schema version of a service.
func (r *SchemaRepo) GetCompatibilityMode(ctx context.Context, serviceName string) (domain.CompatibilityMode, error) {
	query := `
		SELECT sv.compatibility_mode
		FROM schema_versions sv
		JOIN services s ON s.id = sv.service_id
		WHERE s.name = $1
		ORDER BY sv.version DESC
		LIMIT 1`

	var mode string
	err := r.pool.QueryRow(ctx, query, serviceName).Scan(&mode)
	if err != nil {
		if err == pgx.ErrNoRows {
			return domain.CompatBackward, nil
		}
		return "", fmt.Errorf("get compatibility mode: %w", err)
	}

	return domain.CompatibilityMode(mode), nil
}

// SaveVersion persists a new schema version.
func (r *SchemaRepo) SaveVersion(ctx context.Context, version *domain.SchemaVersion) error {
	metadataJSON, err := json.Marshal(version.Schema)
	if err != nil {
		return fmt.Errorf("marshal schema metadata: %w", err)
	}

	var changesJSON []byte
	if version.Changes != nil {
		changesJSON, err = json.Marshal(version.Changes)
		if err != nil {
			return fmt.Errorf("marshal changes: %w", err)
		}
	}

	// Get the service_id from the service name
	var serviceID string
	err = r.pool.QueryRow(ctx, `SELECT id FROM services WHERE name = $1`, version.ServiceName).Scan(&serviceID)
	if err != nil {
		return fmt.Errorf("lookup service %q: %w", version.ServiceName, err)
	}

	// Get the current compatibility mode for this service (from latest version)
	compatMode := string(domain.CompatBackward)
	var existingMode *string
	err = r.pool.QueryRow(ctx, `
		SELECT compatibility_mode FROM schema_versions
		WHERE service_id = $1
		ORDER BY version DESC LIMIT 1`, serviceID).Scan(&existingMode)
	if err == nil && existingMode != nil {
		compatMode = *existingMode
	}

	query := `
		INSERT INTO schema_versions (id, service_id, version, schema_metadata, changes, compatibility_mode, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`

	_, err = r.pool.Exec(ctx, query,
		version.ID,
		serviceID,
		version.Version,
		metadataJSON,
		changesJSON,
		compatMode,
		version.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert schema version: %w", err)
	}

	return nil
}

// SetCompatibilityMode updates the compatibility mode for the latest schema version of a service.
func (r *SchemaRepo) SetCompatibilityMode(ctx context.Context, serviceName string, mode domain.CompatibilityMode) error {
	query := `
		UPDATE schema_versions
		SET compatibility_mode = $1
		WHERE service_id = (SELECT id FROM services WHERE name = $2)
		AND version = (
			SELECT MAX(version) FROM schema_versions
			WHERE service_id = (SELECT id FROM services WHERE name = $2)
		)`

	result, err := r.pool.Exec(ctx, query, string(mode), serviceName)
	if err != nil {
		return fmt.Errorf("set compatibility mode: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("no schema version found for service %q", serviceName)
	}

	return nil
}

// GetVersionHistory returns the most recent schema versions for a service.
func (r *SchemaRepo) GetVersionHistory(ctx context.Context, serviceName string, limit int) ([]domain.SchemaVersion, error) {
	query := `
		SELECT sv.id, s.name, sv.version, sv.schema_metadata, sv.changes, sv.created_at
		FROM schema_versions sv
		JOIN services s ON s.id = sv.service_id
		WHERE s.name = $1
		ORDER BY sv.version DESC
		LIMIT $2`

	rows, err := r.pool.Query(ctx, query, serviceName, limit)
	if err != nil {
		return nil, fmt.Errorf("get version history: %w", err)
	}
	defer rows.Close()

	var versions []domain.SchemaVersion
	for rows.Next() {
		var sv domain.SchemaVersion
		var metadataJSON []byte
		var changesJSON []byte

		if err := rows.Scan(&sv.ID, &sv.ServiceName, &sv.Version, &metadataJSON, &changesJSON, &sv.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan schema version: %w", err)
		}

		if err := json.Unmarshal(metadataJSON, &sv.Schema); err != nil {
			return nil, fmt.Errorf("unmarshal schema metadata: %w", err)
		}

		if changesJSON != nil {
			if err := json.Unmarshal(changesJSON, &sv.Changes); err != nil {
				return nil, fmt.Errorf("unmarshal changes: %w", err)
			}
		}

		versions = append(versions, sv)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate schema versions: %w", err)
	}

	return versions, nil
}

// ListSchemaVersions returns a paginated list of schema versions for a service,
// ordered by created_at descending (newest first), including compatibility_mode.
// Returns nil, 0, nil if the service has no schema versions.
func (r *SchemaRepo) ListSchemaVersions(ctx context.Context, serviceName string, params domain.PaginationParams) ([]domain.SchemaVersionWithCompat, int, error) {
	// First get the total count
	countQuery := `
		SELECT COUNT(*)
		FROM schema_versions sv
		JOIN services s ON s.id = sv.service_id
		WHERE s.name = $1`

	var total int
	err := r.pool.QueryRow(ctx, countQuery, serviceName).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count schema versions: %w", err)
	}

	if total == 0 {
		return nil, 0, nil
	}

	// Fetch paginated versions ordered by created_at descending
	query := `
		SELECT sv.id, s.name, sv.version, sv.schema_metadata, sv.changes, sv.compatibility_mode, sv.created_at
		FROM schema_versions sv
		JOIN services s ON s.id = sv.service_id
		WHERE s.name = $1
		ORDER BY sv.created_at DESC
		LIMIT $2 OFFSET $3`

	rows, err := r.pool.Query(ctx, query, serviceName, params.Limit, params.Offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list schema versions: %w", err)
	}
	defer rows.Close()

	var versions []domain.SchemaVersionWithCompat
	for rows.Next() {
		var sv domain.SchemaVersionWithCompat
		var metadataJSON []byte
		var changesJSON []byte
		var compatMode *string

		if err := rows.Scan(&sv.ID, &sv.ServiceName, &sv.Version, &metadataJSON, &changesJSON, &compatMode, &sv.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan schema version: %w", err)
		}

		if err := json.Unmarshal(metadataJSON, &sv.Schema); err != nil {
			return nil, 0, fmt.Errorf("unmarshal schema metadata: %w", err)
		}

		if changesJSON != nil {
			if err := json.Unmarshal(changesJSON, &sv.Changes); err != nil {
				return nil, 0, fmt.Errorf("unmarshal changes: %w", err)
			}
		}

		if compatMode != nil {
			sv.CompatibilityMode = domain.CompatibilityMode(*compatMode)
		}

		versions = append(versions, sv)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate schema versions: %w", err)
	}

	return versions, total, nil
}

// DeleteOldVersions removes old schema versions, keeping only the most recent keepCount versions.
func (r *SchemaRepo) DeleteOldVersions(ctx context.Context, serviceName string, keepCount int) error {
	query := `
		DELETE FROM schema_versions
		WHERE service_id = (SELECT id FROM services WHERE name = $1)
		AND id NOT IN (
			SELECT id FROM schema_versions
			WHERE service_id = (SELECT id FROM services WHERE name = $1)
			ORDER BY version DESC
			LIMIT $2
		)`

	_, err := r.pool.Exec(ctx, query, serviceName, keepCount)
	if err != nil {
		return fmt.Errorf("delete old versions: %w", err)
	}

	return nil
}
