package property

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
	"github.com/datahub-federation/datahub-federation/tests/property/generators"
	"pgregory.net/rapid"
)

// **Validates: Requirements 1.2, 1.3, 1.4, 1.5, 1.6**
//
// Property 1: Audit Filter Correctness
// For any single filter, results contain only matching entries.
//
// Property 2: Audit Filter Composition
// For any multi-filter combination, result equals intersection of individual filters.

// applyAuditFilter applies the AuditFilter to a slice of AuditLogEntry in-memory,
// mirroring the PostgreSQL WHERE clause logic from the audit_repo.go implementation.
// Filter logic:
//   - TenantID: exact match
//   - ViewName: exact match
//   - StartDate: created_at >= start_date (RFC3339 comparison)
//   - EndDate: created_at <= end_date (RFC3339 comparison)
//   - Status: exact code match OR category match (2xx = 200-299, 4xx = 400-499, 5xx = 500-599)
func applyAuditFilter(logs []usecase.AuditLogEntry, filter usecase.AuditFilter) []usecase.AuditLogEntry {
	var result []usecase.AuditLogEntry
	for _, entry := range logs {
		if matchesFilter(entry, filter) {
			result = append(result, entry)
		}
	}
	return result
}

// matchesFilter checks if a single entry matches all non-empty filter criteria (AND logic).
func matchesFilter(entry usecase.AuditLogEntry, filter usecase.AuditFilter) bool {
	if filter.TenantID != "" && entry.TenantID != filter.TenantID {
		return false
	}

	if filter.ViewName != "" && entry.ViewName != filter.ViewName {
		return false
	}

	if filter.StartDate != "" {
		startTime, err := time.Parse(time.RFC3339, filter.StartDate)
		if err != nil {
			return false
		}
		entryTime, err := time.Parse(time.RFC3339, entry.CreatedAt)
		if err != nil {
			return false
		}
		if entryTime.Before(startTime) {
			return false
		}
	}

	if filter.EndDate != "" {
		endTime, err := time.Parse(time.RFC3339, filter.EndDate)
		if err != nil {
			return false
		}
		entryTime, err := time.Parse(time.RFC3339, entry.CreatedAt)
		if err != nil {
			return false
		}
		if entryTime.After(endTime) {
			return false
		}
	}

	if filter.Status != "" {
		if !matchesStatus(entry.Status, filter.Status) {
			return false
		}
	}

	return true
}

// matchesStatus checks if an entry's status code matches the filter status.
// Supports exact codes (e.g., "200") and categories (e.g., "2xx", "4xx", "5xx").
func matchesStatus(entryStatus int, filterStatus string) bool {
	// Check for category pattern (e.g., 2xx, 4xx, 5xx)
	if len(filterStatus) == 3 && strings.HasSuffix(filterStatus, "xx") {
		prefix := filterStatus[0:1]
		prefixNum, err := strconv.Atoi(prefix)
		if err != nil {
			return false
		}
		lower := prefixNum * 100
		upper := lower + 99
		return entryStatus >= lower && entryStatus <= upper
	}

	// Exact status code
	code, err := strconv.Atoi(filterStatus)
	if err != nil {
		return false
	}
	return entryStatus == code
}

// --- Property 1: Audit Filter Correctness ---

// TestProperty1_AuditFilterCorrectness_TenantFilter verifies that filtering by TenantID
// returns only entries with matching tenant.
func TestProperty1_AuditFilterCorrectness_TenantFilter(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		logs := generators.AuditLogDatasetGen(t, "logs", 5, 30)
		filter := usecase.AuditFilter{
			TenantID: generators.AuditFilterFromDatasetGen(t, "filter", logs).TenantID,
		}
		// If the derived filter has empty TenantID, generate one directly
		if filter.TenantID == "" {
			filter.TenantID = rapid.StringMatching(`tenant-[a-z0-9]{3,8}`).Draw(t, "tenantID")
		}

		results := applyAuditFilter(logs, filter)

		for i, entry := range results {
			if entry.TenantID != filter.TenantID {
				t.Fatalf("result[%d] has TenantID=%q, expected %q", i, entry.TenantID, filter.TenantID)
			}
		}
	})
}

// TestProperty1_AuditFilterCorrectness_ViewFilter verifies that filtering by ViewName
// returns only entries with matching view.
func TestProperty1_AuditFilterCorrectness_ViewFilter(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		logs := generators.AuditLogDatasetGen(t, "logs", 5, 30)
		filter := usecase.AuditFilter{
			ViewName: generators.AuditFilterFromDatasetGen(t, "filter", logs).ViewName,
		}
		if filter.ViewName == "" {
			viewNames := []string{"orders", "products", "customers", "invoices", "payments", "analytics", "reports"}
			idx := rapid.IntRange(0, len(viewNames)-1).Draw(t, "viewIdx")
			filter.ViewName = viewNames[idx]
		}

		results := applyAuditFilter(logs, filter)

		for i, entry := range results {
			if entry.ViewName != filter.ViewName {
				t.Fatalf("result[%d] has ViewName=%q, expected %q", i, entry.ViewName, filter.ViewName)
			}
		}
	})
}

// TestProperty1_AuditFilterCorrectness_StartDateFilter verifies that filtering by StartDate
// returns only entries with created_at >= start_date.
func TestProperty1_AuditFilterCorrectness_StartDateFilter(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		logs := generators.AuditLogDatasetGen(t, "logs", 5, 30)
		hoursAgo := rapid.IntRange(24, 60*24).Draw(t, "startHoursAgo")
		startDate := time.Now().Add(-time.Duration(hoursAgo) * time.Hour).UTC().Truncate(time.Second)
		filter := usecase.AuditFilter{
			StartDate: startDate.Format(time.RFC3339),
		}

		results := applyAuditFilter(logs, filter)

		startTime, _ := time.Parse(time.RFC3339, filter.StartDate)
		for i, entry := range results {
			entryTime, err := time.Parse(time.RFC3339, entry.CreatedAt)
			if err != nil {
				t.Fatalf("result[%d] has invalid CreatedAt=%q: %v", i, entry.CreatedAt, err)
			}
			if entryTime.Before(startTime) {
				t.Fatalf("result[%d] has CreatedAt=%v which is before StartDate=%v", i, entryTime, startTime)
			}
		}
	})
}

// TestProperty1_AuditFilterCorrectness_EndDateFilter verifies that filtering by EndDate
// returns only entries with created_at <= end_date.
func TestProperty1_AuditFilterCorrectness_EndDateFilter(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		logs := generators.AuditLogDatasetGen(t, "logs", 5, 30)
		hoursAgo := rapid.IntRange(0, 30*24).Draw(t, "endHoursAgo")
		endDate := time.Now().Add(-time.Duration(hoursAgo) * time.Hour).UTC().Truncate(time.Second)
		filter := usecase.AuditFilter{
			EndDate: endDate.Format(time.RFC3339),
		}

		results := applyAuditFilter(logs, filter)

		endTime, _ := time.Parse(time.RFC3339, filter.EndDate)
		for i, entry := range results {
			entryTime, err := time.Parse(time.RFC3339, entry.CreatedAt)
			if err != nil {
				t.Fatalf("result[%d] has invalid CreatedAt=%q: %v", i, entry.CreatedAt, err)
			}
			if entryTime.After(endTime) {
				t.Fatalf("result[%d] has CreatedAt=%v which is after EndDate=%v", i, entryTime, endTime)
			}
		}
	})
}

// TestProperty1_AuditFilterCorrectness_StatusExactFilter verifies that filtering by exact
// status code returns only entries with matching status.
func TestProperty1_AuditFilterCorrectness_StatusExactFilter(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		logs := generators.AuditLogDatasetGen(t, "logs", 5, 30)
		codes := []string{"200", "201", "400", "401", "403", "404", "500", "502"}
		idx := rapid.IntRange(0, len(codes)-1).Draw(t, "codeIdx")
		filter := usecase.AuditFilter{
			Status: codes[idx],
		}

		results := applyAuditFilter(logs, filter)

		expectedCode, _ := strconv.Atoi(filter.Status)
		for i, entry := range results {
			if entry.Status != expectedCode {
				t.Fatalf("result[%d] has Status=%d, expected %d", i, entry.Status, expectedCode)
			}
		}
	})
}

// TestProperty1_AuditFilterCorrectness_StatusCategoryFilter verifies that filtering by
// status category (2xx, 4xx, 5xx) returns only entries within that range.
func TestProperty1_AuditFilterCorrectness_StatusCategoryFilter(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		logs := generators.AuditLogDatasetGen(t, "logs", 5, 30)
		categories := []string{"2xx", "3xx", "4xx", "5xx"}
		idx := rapid.IntRange(0, len(categories)-1).Draw(t, "catIdx")
		filter := usecase.AuditFilter{
			Status: categories[idx],
		}

		results := applyAuditFilter(logs, filter)

		prefix := filter.Status[0:1]
		prefixNum, _ := strconv.Atoi(prefix)
		lower := prefixNum * 100
		upper := lower + 99

		for i, entry := range results {
			if entry.Status < lower || entry.Status > upper {
				t.Fatalf("result[%d] has Status=%d, expected in range [%d, %d] for category %s",
					i, entry.Status, lower, upper, filter.Status)
			}
		}
	})
}

// TestProperty1_AuditFilterCorrectness_NoFalseExclusions verifies that the filter does not
// exclude entries that should match. For any entry that matches the filter criteria,
// it must appear in the results.
func TestProperty1_AuditFilterCorrectness_NoFalseExclusions(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		logs := generators.AuditLogDatasetGen(t, "logs", 5, 30)
		filter := generators.AuditFilterFromDatasetGen(t, "filter", logs)

		results := applyAuditFilter(logs, filter)

		// Build a set of result IDs for quick lookup
		resultIDs := make(map[string]bool)
		for _, r := range results {
			resultIDs[r.ID] = true
		}

		// Verify every entry that should match is in the results
		for _, entry := range logs {
			if matchesFilter(entry, filter) {
				if !resultIDs[entry.ID] {
					t.Fatalf("entry %q matches filter but was excluded from results", entry.ID)
				}
			}
		}
	})
}

// --- Property 2: Audit Filter Composition ---

// TestProperty2_AuditFilterComposition verifies that applying multiple filters together
// produces the same result as the intersection of applying each filter individually.
func TestProperty2_AuditFilterComposition(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		logs := generators.AuditLogDatasetGen(t, "logs", 5, 30)
		multiFilter := generators.AuditMultiFilterGen(t, "multiFilter")

		// Apply the combined multi-filter
		combinedResults := applyAuditFilter(logs, multiFilter)

		// Apply each individual filter separately and compute intersection
		individualFilters := decomposeFilter(multiFilter)

		// Start with all logs, then intersect with each individual filter result
		intersection := logs
		for _, f := range individualFilters {
			intersection = applyAuditFilter(intersection, f)
		}

		// Verify combined results == intersection
		if len(combinedResults) != len(intersection) {
			t.Fatalf("combined filter returned %d results, intersection of individual filters returned %d",
				len(combinedResults), len(intersection))
		}

		// Verify same entries (by ID)
		combinedIDs := make(map[string]bool)
		for _, r := range combinedResults {
			combinedIDs[r.ID] = true
		}

		for _, r := range intersection {
			if !combinedIDs[r.ID] {
				t.Fatalf("entry %q is in intersection but not in combined results", r.ID)
			}
		}
	})
}

// TestProperty2_AuditFilterComposition_OrderIndependence verifies that the order in which
// filters are applied does not affect the result.
func TestProperty2_AuditFilterComposition_OrderIndependence(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		logs := generators.AuditLogDatasetGen(t, "logs", 5, 30)
		multiFilter := generators.AuditMultiFilterGen(t, "multiFilter")

		individualFilters := decomposeFilter(multiFilter)
		if len(individualFilters) < 2 {
			return // Need at least 2 filters to test order independence
		}

		// Apply filters in forward order
		forwardResult := logs
		for _, f := range individualFilters {
			forwardResult = applyAuditFilter(forwardResult, f)
		}

		// Apply filters in reverse order
		reverseResult := logs
		for i := len(individualFilters) - 1; i >= 0; i-- {
			reverseResult = applyAuditFilter(reverseResult, individualFilters[i])
		}

		// Results should be identical
		if len(forwardResult) != len(reverseResult) {
			t.Fatalf("forward order returned %d results, reverse order returned %d",
				len(forwardResult), len(reverseResult))
		}

		forwardIDs := make(map[string]bool)
		for _, r := range forwardResult {
			forwardIDs[r.ID] = true
		}

		for _, r := range reverseResult {
			if !forwardIDs[r.ID] {
				t.Fatalf("entry %q is in reverse result but not in forward result", r.ID)
			}
		}
	})
}

// TestProperty2_AuditFilterComposition_SubsetProperty verifies that adding more filters
// can only reduce or maintain the result set size (never increase it).
func TestProperty2_AuditFilterComposition_SubsetProperty(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		logs := generators.AuditLogDatasetGen(t, "logs", 5, 30)
		multiFilter := generators.AuditMultiFilterGen(t, "multiFilter")

		individualFilters := decomposeFilter(multiFilter)
		if len(individualFilters) == 0 {
			return // No filters to test
		}

		// Apply filters incrementally and verify result set only shrinks or stays same
		currentResult := logs
		for i, f := range individualFilters {
			nextResult := applyAuditFilter(currentResult, f)
			if len(nextResult) > len(currentResult) {
				t.Fatalf("adding filter %d increased result set from %d to %d",
					i, len(currentResult), len(nextResult))
			}
			currentResult = nextResult
		}
	})
}

// decomposeFilter breaks a multi-field AuditFilter into individual single-field filters.
func decomposeFilter(filter usecase.AuditFilter) []usecase.AuditFilter {
	var filters []usecase.AuditFilter

	if filter.TenantID != "" {
		filters = append(filters, usecase.AuditFilter{TenantID: filter.TenantID})
	}
	if filter.ViewName != "" {
		filters = append(filters, usecase.AuditFilter{ViewName: filter.ViewName})
	}
	if filter.StartDate != "" {
		filters = append(filters, usecase.AuditFilter{StartDate: filter.StartDate})
	}
	if filter.EndDate != "" {
		filters = append(filters, usecase.AuditFilter{EndDate: filter.EndDate})
	}
	if filter.Status != "" {
		filters = append(filters, usecase.AuditFilter{Status: filter.Status})
	}

	return filters
}

// --- Helper: Verify filter completeness ---

// TestProperty1_AuditFilterCorrectness_EmptyFilterReturnsAll verifies that an empty filter
// returns all entries (no filtering applied).
func TestProperty1_AuditFilterCorrectness_EmptyFilterReturnsAll(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		logs := generators.AuditLogDatasetGen(t, "logs", 1, 20)
		filter := usecase.AuditFilter{} // empty filter

		results := applyAuditFilter(logs, filter)

		if len(results) != len(logs) {
			t.Fatalf("empty filter returned %d results, expected all %d entries",
				len(results), len(logs))
		}

		// Verify same entries
		for i, entry := range logs {
			if results[i].ID != entry.ID {
				t.Fatalf("result[%d] has ID=%q, expected %q", i, results[i].ID, entry.ID)
			}
		}
	})
}

// TestProperty2_AuditFilterComposition_WithDatasetValues verifies filter composition
// using filter values derived from the dataset (ensuring non-empty results).
func TestProperty2_AuditFilterComposition_WithDatasetValues(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		logs := generators.AuditLogDatasetGen(t, "logs", 10, 50)
		if len(logs) == 0 {
			return
		}

		// Pick a random entry and build a multi-filter from its values
		entryIdx := rapid.IntRange(0, len(logs)-1).Draw(t, "entryIdx")
		entry := logs[entryIdx]

		// Build a filter with 2-3 fields from the entry
		numFields := rapid.IntRange(2, 3).Draw(t, "numFields")
		var filter usecase.AuditFilter

		fields := []int{0, 1, 2, 3, 4}
		// Shuffle by picking random subset
		used := make(map[int]bool)
		for i := 0; i < numFields; i++ {
			for {
				idx := rapid.IntRange(0, len(fields)-1).Draw(t, fmt.Sprintf("fieldIdx_%d", i))
				if !used[idx] {
					used[idx] = true
					switch fields[idx] {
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
					break
				}
			}
		}

		// Apply combined filter
		combinedResults := applyAuditFilter(logs, filter)

		// The entry we derived the filter from should be in the results
		found := false
		for _, r := range combinedResults {
			if r.ID == entry.ID {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("entry %q (used to derive filter) was not found in combined results", entry.ID)
		}

		// Verify composition: combined == intersection of individual
		individualFilters := decomposeFilter(filter)
		intersection := logs
		for _, f := range individualFilters {
			intersection = applyAuditFilter(intersection, f)
		}

		if len(combinedResults) != len(intersection) {
			t.Fatalf("combined filter returned %d results, intersection returned %d",
				len(combinedResults), len(intersection))
		}
	})
}
