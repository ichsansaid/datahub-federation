package postgres

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AuditRepo implements usecase.AuditRepository using PostgreSQL.
type AuditRepo struct {
	pool *pgxpool.Pool
}

// NewAuditRepo creates a new AuditRepo.
func NewAuditRepo(pool *pgxpool.Pool) *AuditRepo {
	return &AuditRepo{pool: pool}
}

// ListAuditLogs returns paginated audit logs with optional filters.
func (r *AuditRepo) ListAuditLogs(ctx context.Context, filter usecase.AuditFilter, params domain.PaginationParams) ([]usecase.AuditLogEntry, int, error) {
	var conditions []string
	var args []interface{}
	argIdx := 1

	if filter.TenantID != "" {
		conditions = append(conditions, fmt.Sprintf("tenant_id = $%d", argIdx))
		args = append(args, filter.TenantID)
		argIdx++
	}

	if filter.ViewName != "" {
		conditions = append(conditions, fmt.Sprintf("view_name = $%d", argIdx))
		args = append(args, filter.ViewName)
		argIdx++
	}

	if filter.StartDate != "" {
		t, err := time.Parse(time.RFC3339, filter.StartDate)
		if err != nil {
			return nil, 0, fmt.Errorf("invalid start_date format: %w", err)
		}
		conditions = append(conditions, fmt.Sprintf("created_at >= $%d", argIdx))
		args = append(args, t)
		argIdx++
	}

	if filter.EndDate != "" {
		t, err := time.Parse(time.RFC3339, filter.EndDate)
		if err != nil {
			return nil, 0, fmt.Errorf("invalid end_date format: %w", err)
		}
		conditions = append(conditions, fmt.Sprintf("created_at <= $%d", argIdx))
		args = append(args, t)
		argIdx++
	}

	if filter.Status != "" {
		statusCondition, statusArgs, err := parseStatusFilter(filter.Status, argIdx)
		if err != nil {
			return nil, 0, err
		}
		conditions = append(conditions, statusCondition)
		args = append(args, statusArgs...)
		argIdx += len(statusArgs)
	}

	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}

	// Count total
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM audit_logs %s", whereClause)
	var total int
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count audit logs: %w", err)
	}

	// Fetch paginated results
	query := fmt.Sprintf(`
		SELECT id, tenant_id, view_name, entities, status, duration_ms, request_path, created_at
		FROM audit_logs
		%s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d`, whereClause, argIdx, argIdx+1)

	args = append(args, params.Limit, params.Offset)

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list audit logs: %w", err)
	}
	defer rows.Close()

	var logs []usecase.AuditLogEntry
	for rows.Next() {
		var entry usecase.AuditLogEntry
		var tenantID *string
		var viewName *string
		var entities []string
		var status *int
		var durationMs *int64
		var requestPath *string
		var createdAt time.Time

		if err := rows.Scan(&entry.ID, &tenantID, &viewName, &entities, &status, &durationMs, &requestPath, &createdAt); err != nil {
			return nil, 0, fmt.Errorf("scan audit log: %w", err)
		}

		if tenantID != nil {
			entry.TenantID = *tenantID
		}
		if viewName != nil {
			entry.ViewName = *viewName
		}
		entry.Entities = entities
		if status != nil {
			entry.Status = *status
		}
		if durationMs != nil {
			entry.DurationMs = *durationMs
		}
		if requestPath != nil {
			entry.RequestPath = *requestPath
		}
		entry.CreatedAt = createdAt.Format(time.RFC3339)

		logs = append(logs, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate audit logs: %w", err)
	}

	return logs, total, nil
}

// parseStatusFilter parses the status filter value.
// Supports exact codes (200, 404) and categories (2xx, 4xx, 5xx).
func parseStatusFilter(status string, argIdx int) (string, []interface{}, error) {
	// Check for category pattern (e.g., 2xx, 4xx, 5xx)
	if len(status) == 3 && strings.HasSuffix(status, "xx") {
		prefix := status[0:1]
		prefixNum, err := strconv.Atoi(prefix)
		if err != nil || prefixNum < 1 || prefixNum > 5 {
			return "", nil, fmt.Errorf("invalid status category: %s", status)
		}
		lower := prefixNum * 100
		upper := lower + 99
		condition := fmt.Sprintf("status >= $%d AND status <= $%d", argIdx, argIdx+1)
		return condition, []interface{}{lower, upper}, nil
	}

	// Exact status code
	code, err := strconv.Atoi(status)
	if err != nil {
		return "", nil, fmt.Errorf("invalid status: %s", status)
	}
	condition := fmt.Sprintf("status = $%d", argIdx)
	return condition, []interface{}{code}, nil
}
