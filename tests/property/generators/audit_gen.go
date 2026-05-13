package generators

import (
	"fmt"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
	"pgregory.net/rapid"
)

// AuditLogGen generates a random usecase.AuditLogEntry with valid fields.
func AuditLogGen(t *rapid.T, label string) usecase.AuditLogEntry {
	id := rapid.StringMatching(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`).Draw(t, label+"_id")
	tenantID := rapid.StringMatching(`tenant-[a-z0-9]{3,8}`).Draw(t, label+"_tenantID")

	viewNames := []string{"orders", "products", "customers", "invoices", "payments", "analytics", "reports"}
	viewIdx := rapid.IntRange(0, len(viewNames)-1).Draw(t, label+"_viewIdx")
	viewName := viewNames[viewIdx]

	entityPool := []string{"Order", "Customer", "Product", "Invoice", "Payment", "Shipment", "Review", "User"}
	numEntities := rapid.IntRange(1, 4).Draw(t, label+"_numEntities")
	entities := make([]string, numEntities)
	for i := 0; i < numEntities; i++ {
		idx := rapid.IntRange(0, len(entityPool)-1).Draw(t, fmt.Sprintf("%s_entity_%d", label, i))
		entities[i] = entityPool[idx]
	}

	// Generate a status code from realistic HTTP status codes
	statusPool := []int{200, 201, 204, 301, 400, 401, 403, 404, 422, 500, 502, 503}
	statusIdx := rapid.IntRange(0, len(statusPool)-1).Draw(t, label+"_statusIdx")
	status := statusPool[statusIdx]

	durationMs := int64(rapid.IntRange(1, 30000).Draw(t, label+"_durationMs"))

	requestPath := rapid.StringMatching(`/api/v1/[a-z]{3,10}/[a-z0-9]{3,8}`).Draw(t, label+"_requestPath")

	// Generate a timestamp within the last 90 days
	hoursAgo := rapid.IntRange(0, 90*24).Draw(t, label+"_hoursAgo")
	createdAt := time.Now().Add(-time.Duration(hoursAgo) * time.Hour).UTC().Truncate(time.Second)

	return usecase.AuditLogEntry{
		ID:          id,
		TenantID:    tenantID,
		ViewName:    viewName,
		Entities:    entities,
		Status:      status,
		DurationMs:  durationMs,
		RequestPath: requestPath,
		CreatedAt:   createdAt.Format(time.RFC3339),
	}
}

// AuditLogDatasetGen generates a slice of random AuditLogEntry items.
func AuditLogDatasetGen(t *rapid.T, label string, minSize, maxSize int) []usecase.AuditLogEntry {
	size := rapid.IntRange(minSize, maxSize).Draw(t, label+"_size")
	logs := make([]usecase.AuditLogEntry, size)
	for i := 0; i < size; i++ {
		logs[i] = AuditLogGen(t, fmt.Sprintf("%s_%d", label, i))
	}
	return logs
}

// AuditFilterGen generates a random usecase.AuditFilter with at most one field set.
// This is useful for testing single-filter correctness.
func AuditFilterGen(t *rapid.T, label string) usecase.AuditFilter {
	// Pick which single filter field to set (0-4)
	field := rapid.IntRange(0, 4).Draw(t, label+"_field")

	var filter usecase.AuditFilter
	switch field {
	case 0:
		filter.TenantID = rapid.StringMatching(`tenant-[a-z0-9]{3,8}`).Draw(t, label+"_tenantID")
	case 1:
		viewNames := []string{"orders", "products", "customers", "invoices", "payments", "analytics", "reports"}
		idx := rapid.IntRange(0, len(viewNames)-1).Draw(t, label+"_viewIdx")
		filter.ViewName = viewNames[idx]
	case 2:
		// StartDate only
		hoursAgo := rapid.IntRange(24, 60*24).Draw(t, label+"_startHoursAgo")
		startDate := time.Now().Add(-time.Duration(hoursAgo) * time.Hour).UTC().Truncate(time.Second)
		filter.StartDate = startDate.Format(time.RFC3339)
	case 3:
		// EndDate only
		hoursAgo := rapid.IntRange(0, 30*24).Draw(t, label+"_endHoursAgo")
		endDate := time.Now().Add(-time.Duration(hoursAgo) * time.Hour).UTC().Truncate(time.Second)
		filter.EndDate = endDate.Format(time.RFC3339)
	case 4:
		// Status - either exact code or category
		statusType := rapid.IntRange(0, 1).Draw(t, label+"_statusType")
		if statusType == 0 {
			// Exact code
			codes := []string{"200", "201", "400", "401", "403", "404", "500", "502"}
			idx := rapid.IntRange(0, len(codes)-1).Draw(t, label+"_codeIdx")
			filter.Status = codes[idx]
		} else {
			// Category
			categories := []string{"2xx", "3xx", "4xx", "5xx"}
			idx := rapid.IntRange(0, len(categories)-1).Draw(t, label+"_catIdx")
			filter.Status = categories[idx]
		}
	}

	return filter
}

// AuditMultiFilterGen generates a random usecase.AuditFilter with multiple fields set.
// Each field has a chance of being populated.
func AuditMultiFilterGen(t *rapid.T, label string) usecase.AuditFilter {
	var filter usecase.AuditFilter

	// Each field has ~50% chance of being set
	if rapid.Bool().Draw(t, label+"_hasTenant") {
		filter.TenantID = rapid.StringMatching(`tenant-[a-z0-9]{3,8}`).Draw(t, label+"_tenantID")
	}

	if rapid.Bool().Draw(t, label+"_hasView") {
		viewNames := []string{"orders", "products", "customers", "invoices", "payments", "analytics", "reports"}
		idx := rapid.IntRange(0, len(viewNames)-1).Draw(t, label+"_viewIdx")
		filter.ViewName = viewNames[idx]
	}

	if rapid.Bool().Draw(t, label+"_hasStartDate") {
		hoursAgo := rapid.IntRange(24, 60*24).Draw(t, label+"_startHoursAgo")
		startDate := time.Now().Add(-time.Duration(hoursAgo) * time.Hour).UTC().Truncate(time.Second)
		filter.StartDate = startDate.Format(time.RFC3339)
	}

	if rapid.Bool().Draw(t, label+"_hasEndDate") {
		hoursAgo := rapid.IntRange(0, 30*24).Draw(t, label+"_endHoursAgo")
		endDate := time.Now().Add(-time.Duration(hoursAgo) * time.Hour).UTC().Truncate(time.Second)
		filter.EndDate = endDate.Format(time.RFC3339)
	}

	if rapid.Bool().Draw(t, label+"_hasStatus") {
		statusType := rapid.IntRange(0, 1).Draw(t, label+"_statusType")
		if statusType == 0 {
			codes := []string{"200", "201", "400", "401", "403", "404", "500", "502"}
			idx := rapid.IntRange(0, len(codes)-1).Draw(t, label+"_codeIdx")
			filter.Status = codes[idx]
		} else {
			categories := []string{"2xx", "3xx", "4xx", "5xx"}
			idx := rapid.IntRange(0, len(categories)-1).Draw(t, label+"_catIdx")
			filter.Status = categories[idx]
		}
	}

	return filter
}

// AuditFilterFromDatasetGen generates a filter that uses values from the given dataset,
// increasing the chance of non-empty results. Picks one field to filter on.
func AuditFilterFromDatasetGen(t *rapid.T, label string, logs []usecase.AuditLogEntry) usecase.AuditFilter {
	if len(logs) == 0 {
		return usecase.AuditFilter{}
	}

	// Pick a random entry to derive filter values from
	entryIdx := rapid.IntRange(0, len(logs)-1).Draw(t, label+"_entryIdx")
	entry := logs[entryIdx]

	// Pick which field to filter on
	field := rapid.IntRange(0, 4).Draw(t, label+"_field")

	var filter usecase.AuditFilter
	switch field {
	case 0:
		filter.TenantID = entry.TenantID
	case 1:
		filter.ViewName = entry.ViewName
	case 2:
		filter.StartDate = entry.CreatedAt
	case 3:
		filter.EndDate = entry.CreatedAt
	case 4:
		filter.Status = fmt.Sprintf("%d", entry.Status)
	}

	return filter
}
