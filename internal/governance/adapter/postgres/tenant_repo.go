package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TenantRepo implements port.TenantRepository using PostgreSQL.
type TenantRepo struct {
	pool *pgxpool.Pool
}

// NewTenantRepo creates a new TenantRepo.
func NewTenantRepo(pool *pgxpool.Pool) *TenantRepo {
	return &TenantRepo{pool: pool}
}

// CreateTenant inserts a new tenant.
func (r *TenantRepo) CreateTenant(ctx context.Context, tenant *domain.Tenant) error {
	query := `
		INSERT INTO tenants (id, name, api_key, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)`

	_, err := r.pool.Exec(ctx, query,
		tenant.ID,
		tenant.Name,
		tenant.APIKey,
		tenant.IsActive,
		tenant.CreatedAt,
		tenant.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert tenant: %w", err)
	}

	return nil
}

// GetTenant retrieves a tenant by ID.
func (r *TenantRepo) GetTenant(ctx context.Context, id string) (*domain.Tenant, error) {
	query := `
		SELECT id, name, api_key, is_active, created_at, updated_at
		FROM tenants
		WHERE id = $1`

	var t domain.Tenant
	var apiKey *string

	err := r.pool.QueryRow(ctx, query, id).Scan(
		&t.ID, &t.Name, &apiKey, &t.IsActive, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get tenant: %w", err)
	}

	if apiKey != nil {
		t.APIKey = *apiKey
	}

	return &t, nil
}

// GetTenantByName retrieves a tenant by name.
func (r *TenantRepo) GetTenantByName(ctx context.Context, name string) (*domain.Tenant, error) {
	query := `
		SELECT id, name, api_key, is_active, created_at, updated_at
		FROM tenants
		WHERE name = $1`

	var t domain.Tenant
	var apiKey *string

	err := r.pool.QueryRow(ctx, query, name).Scan(
		&t.ID, &t.Name, &apiKey, &t.IsActive, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get tenant by name: %w", err)
	}

	if apiKey != nil {
		t.APIKey = *apiKey
	}

	return &t, nil
}

// UpdateTenant updates an existing tenant.
func (r *TenantRepo) UpdateTenant(ctx context.Context, tenant *domain.Tenant) error {
	query := `
		UPDATE tenants
		SET name = $2, api_key = $3, is_active = $4, updated_at = $5
		WHERE id = $1`

	result, err := r.pool.Exec(ctx, query,
		tenant.ID,
		tenant.Name,
		tenant.APIKey,
		tenant.IsActive,
		tenant.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("update tenant: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("tenant %q not found", tenant.ID)
	}

	return nil
}

// ListTenants returns all tenants.
func (r *TenantRepo) ListTenants(ctx context.Context) ([]domain.Tenant, error) {
	query := `
		SELECT id, name, api_key, is_active, created_at, updated_at
		FROM tenants
		ORDER BY created_at`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list tenants: %w", err)
	}
	defer rows.Close()

	var tenants []domain.Tenant
	for rows.Next() {
		var t domain.Tenant
		var apiKey *string

		if err := rows.Scan(&t.ID, &t.Name, &apiKey, &t.IsActive, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan tenant: %w", err)
		}

		if apiKey != nil {
			t.APIKey = *apiKey
		}

		tenants = append(tenants, t)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tenants: %w", err)
	}

	return tenants, nil
}

// HasAuditLogs checks if a tenant has any audit log entries.
func (r *TenantRepo) HasAuditLogs(ctx context.Context, tenantID string) (bool, error) {
	query := `SELECT EXISTS(SELECT 1 FROM audit_logs WHERE tenant_id = $1)`

	var exists bool
	err := r.pool.QueryRow(ctx, query, tenantID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check audit logs: %w", err)
	}

	return exists, nil
}

// DeleteTenant removes a tenant by ID.
func (r *TenantRepo) DeleteTenant(ctx context.Context, tenantID string) error {
	query := `DELETE FROM tenants WHERE id = $1`

	result, err := r.pool.Exec(ctx, query, tenantID)
	if err != nil {
		return fmt.Errorf("delete tenant: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("tenant %q not found", tenantID)
	}

	return nil
}

// CreateView inserts a new tenant view and its entity references.
func (r *TenantRepo) CreateView(ctx context.Context, view *domain.TenantView) error {
	templateJSON, err := marshalNullableJSON(view.ResponseTemplate)
	if err != nil {
		return fmt.Errorf("marshal response template: %w", err)
	}

	restrictedJSON, err := json.Marshal(view.RestrictedFields)
	if err != nil {
		return fmt.Errorf("marshal restricted fields: %w", err)
	}

	query := `
		INSERT INTO tenant_views (id, tenant_id, name, response_format, response_template, restricted_fields, is_valid, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`

	_, err = r.pool.Exec(ctx, query,
		view.ID,
		view.TenantID,
		view.Name,
		string(view.ResponseFormat),
		templateJSON,
		restrictedJSON,
		view.IsValid,
		view.CreatedAt,
		view.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("insert view: %w", err)
	}

	return nil
}

// GetView retrieves a tenant view by tenant ID and view name.
func (r *TenantRepo) GetView(ctx context.Context, tenantID, viewName string) (*domain.TenantView, error) {
	query := `
		SELECT id, tenant_id, name, response_format, response_template, restricted_fields, is_valid, created_at, updated_at
		FROM tenant_views
		WHERE tenant_id = $1 AND name = $2`

	return r.scanView(ctx, r.pool.QueryRow(ctx, query, tenantID, viewName))
}

// GetViewByID retrieves a tenant view by its ID.
func (r *TenantRepo) GetViewByID(ctx context.Context, viewID string) (*domain.TenantView, error) {
	query := `
		SELECT id, tenant_id, name, response_format, response_template, restricted_fields, is_valid, created_at, updated_at
		FROM tenant_views
		WHERE id = $1`

	return r.scanView(ctx, r.pool.QueryRow(ctx, query, viewID))
}

// UpdateView updates an existing tenant view.
func (r *TenantRepo) UpdateView(ctx context.Context, view *domain.TenantView) error {
	templateJSON, err := marshalNullableJSON(view.ResponseTemplate)
	if err != nil {
		return fmt.Errorf("marshal response template: %w", err)
	}

	restrictedJSON, err := json.Marshal(view.RestrictedFields)
	if err != nil {
		return fmt.Errorf("marshal restricted fields: %w", err)
	}

	query := `
		UPDATE tenant_views
		SET name = $2, response_format = $3, response_template = $4, restricted_fields = $5, is_valid = $6, updated_at = $7
		WHERE id = $1`

	result, err := r.pool.Exec(ctx, query,
		view.ID,
		view.Name,
		string(view.ResponseFormat),
		templateJSON,
		restrictedJSON,
		view.IsValid,
		view.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("update view: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("view %q not found", view.ID)
	}

	return nil
}

// DeleteView removes a tenant view by ID.
func (r *TenantRepo) DeleteView(ctx context.Context, viewID string) error {
	query := `DELETE FROM tenant_views WHERE id = $1`

	result, err := r.pool.Exec(ctx, query, viewID)
	if err != nil {
		return fmt.Errorf("delete view: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("view %q not found", viewID)
	}

	return nil
}

// ListViews returns all views for a tenant.
func (r *TenantRepo) ListViews(ctx context.Context, tenantID string) ([]domain.TenantView, error) {
	query := `
		SELECT id, tenant_id, name, response_format, response_template, restricted_fields, is_valid, created_at, updated_at
		FROM tenant_views
		WHERE tenant_id = $1
		ORDER BY created_at`

	rows, err := r.pool.Query(ctx, query, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list views: %w", err)
	}
	defer rows.Close()

	var views []domain.TenantView
	for rows.Next() {
		v, err := r.scanViewFromRow(rows)
		if err != nil {
			return nil, err
		}
		views = append(views, *v)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate views: %w", err)
	}

	return views, nil
}

// ViewNameExists checks if a view name already exists for a tenant.
func (r *TenantRepo) ViewNameExists(ctx context.Context, tenantID, viewName string) (bool, error) {
	query := `SELECT EXISTS(SELECT 1 FROM tenant_views WHERE tenant_id = $1 AND name = $2)`

	var exists bool
	err := r.pool.QueryRow(ctx, query, tenantID, viewName).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check view name exists: %w", err)
	}

	return exists, nil
}

// ListAllViewsPaginated returns all views across tenants with filters and pagination.
// Joins tenant_views with tenants to get tenant_name.
func (r *TenantRepo) ListAllViewsPaginated(ctx context.Context, filter usecase.ViewListFilter, params domain.PaginationParams) ([]usecase.ViewListItem, int, error) {
	var conditions []string
	var args []interface{}
	argIdx := 1

	if filter.Tenant != "" {
		conditions = append(conditions, fmt.Sprintf("(t.name ILIKE $%d OR t.id::text = $%d)", argIdx, argIdx+1))
		args = append(args, "%"+filter.Tenant+"%", filter.Tenant)
		argIdx += 2
	}

	if filter.Status != "" {
		var isValid bool
		switch strings.ToLower(filter.Status) {
		case "valid":
			isValid = true
		case "invalid":
			isValid = false
		default:
			return nil, 0, fmt.Errorf("invalid status filter: %s (valid values: valid, invalid)", filter.Status)
		}
		conditions = append(conditions, fmt.Sprintf("tv.is_valid = $%d", argIdx))
		args = append(args, isValid)
		argIdx++
	}

	if filter.Search != "" {
		conditions = append(conditions, fmt.Sprintf("tv.name ILIKE $%d", argIdx))
		args = append(args, "%"+filter.Search+"%")
		argIdx++
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	// Count total matching rows
	countQuery := fmt.Sprintf(`
		SELECT COUNT(*)
		FROM tenant_views tv
		JOIN tenants t ON t.id = tv.tenant_id
		%s`, whereClause)

	var total int
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count all views: %w", err)
	}

	// Fetch paginated results
	query := fmt.Sprintf(`
		SELECT tv.id, tv.tenant_id, t.name AS tenant_name, tv.name AS view_name,
		       tv.response_format, COALESCE(jsonb_array_length(tv.restricted_fields), 0) AS restricted_fields_count,
		       tv.is_valid, tv.created_at
		FROM tenant_views tv
		JOIN tenants t ON t.id = tv.tenant_id
		%s
		ORDER BY tv.created_at DESC
		LIMIT $%d OFFSET $%d`, whereClause, argIdx, argIdx+1)

	args = append(args, params.Limit, params.Offset)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list all views: %w", err)
	}
	defer rows.Close()

	var views []usecase.ViewListItem
	for rows.Next() {
		var item usecase.ViewListItem
		var createdAt time.Time

		if err := rows.Scan(
			&item.ID,
			&item.TenantID,
			&item.TenantName,
			&item.ViewName,
			&item.ResponseFormat,
			&item.RestrictedFieldsCount,
			&item.IsValid,
			&createdAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan view list item: %w", err)
		}

		item.CreatedAt = createdAt.Format(time.RFC3339)
		views = append(views, item)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate all views: %w", err)
	}

	return views, total, nil
}

// scanView scans a single view row from a QueryRow result.
func (r *TenantRepo) scanView(_ context.Context, row pgx.Row) (*domain.TenantView, error) {
	var v domain.TenantView
	var format string
	var templateJSON []byte
	var restrictedJSON []byte

	err := row.Scan(
		&v.ID, &v.TenantID, &v.Name, &format, &templateJSON, &restrictedJSON, &v.IsValid, &v.CreatedAt, &v.UpdatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("scan view: %w", err)
	}

	v.ResponseFormat = domain.TransformMode(format)

	if templateJSON != nil {
		var tmpl domain.ResponseTemplate
		if err := json.Unmarshal(templateJSON, &tmpl); err != nil {
			return nil, fmt.Errorf("unmarshal response template: %w", err)
		}
		v.ResponseTemplate = &tmpl
	}

	if restrictedJSON != nil {
		if err := json.Unmarshal(restrictedJSON, &v.RestrictedFields); err != nil {
			return nil, fmt.Errorf("unmarshal restricted fields: %w", err)
		}
	}

	return &v, nil
}

// scanViewFromRow scans a view from a Rows iterator.
func (r *TenantRepo) scanViewFromRow(rows pgx.Rows) (*domain.TenantView, error) {
	var v domain.TenantView
	var format string
	var templateJSON []byte
	var restrictedJSON []byte

	err := rows.Scan(
		&v.ID, &v.TenantID, &v.Name, &format, &templateJSON, &restrictedJSON, &v.IsValid, &v.CreatedAt, &v.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("scan view row: %w", err)
	}

	v.ResponseFormat = domain.TransformMode(format)

	if templateJSON != nil {
		var tmpl domain.ResponseTemplate
		if err := json.Unmarshal(templateJSON, &tmpl); err != nil {
			return nil, fmt.Errorf("unmarshal response template: %w", err)
		}
		v.ResponseTemplate = &tmpl
	}

	if restrictedJSON != nil {
		if err := json.Unmarshal(restrictedJSON, &v.RestrictedFields); err != nil {
			return nil, fmt.Errorf("unmarshal restricted fields: %w", err)
		}
	}

	return &v, nil
}

// marshalNullableJSON marshals a value to JSON, returning nil if the value is nil.
func marshalNullableJSON(v interface{}) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	return json.Marshal(v)
}
