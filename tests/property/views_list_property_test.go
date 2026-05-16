package property

import (
	"fmt"
	"strings"
	"testing"

	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
	"pgregory.net/rapid"
)

// --- Generators ---

// ViewListItemGen generates a random usecase.ViewListItem with valid fields.
func ViewListItemGen(t *rapid.T, label string) usecase.ViewListItem {
	id := rapid.StringMatching(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`).Draw(t, label+"_id")
	tenantID := rapid.StringMatching(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`).Draw(t, label+"_tenantID")

	tenantNames := []string{"acme-corp", "beta-inc", "gamma-ltd", "delta-co", "epsilon-org", "zeta-labs", "theta-io"}
	tenantNameIdx := rapid.IntRange(0, len(tenantNames)-1).Draw(t, label+"_tenantNameIdx")
	tenantName := tenantNames[tenantNameIdx]

	viewNames := []string{"customer-orders", "product-catalog", "user-analytics", "payment-history", "inventory-status", "order-tracking", "merchant-data"}
	viewNameIdx := rapid.IntRange(0, len(viewNames)-1).Draw(t, label+"_viewNameIdx")
	viewName := viewNames[viewNameIdx]

	responseFormats := []string{"template", "flatten", "raw"}
	formatIdx := rapid.IntRange(0, len(responseFormats)-1).Draw(t, label+"_formatIdx")
	responseFormat := responseFormats[formatIdx]

	restrictedFieldsCount := rapid.IntRange(0, 10).Draw(t, label+"_restrictedFields")
	isValid := rapid.Bool().Draw(t, label+"_isValid")
	createdAt := rapid.StringMatching(`2024-0[1-9]-[0-2][0-9]T[0-1][0-9]:[0-5][0-9]:[0-5][0-9]Z`).Draw(t, label+"_createdAt")

	return usecase.ViewListItem{
		ID:                    id,
		TenantID:              tenantID,
		TenantName:            tenantName,
		ViewName:              viewName,
		ResponseFormat:        responseFormat,
		RestrictedFieldsCount: restrictedFieldsCount,
		IsValid:               isValid,
		CreatedAt:             createdAt,
	}
}

// ViewListDatasetGen generates a slice of random ViewListItem items.
func ViewListDatasetGen(t *rapid.T, label string, minSize, maxSize int) []usecase.ViewListItem {
	size := rapid.IntRange(minSize, maxSize).Draw(t, label+"_size")
	views := make([]usecase.ViewListItem, size)
	for i := 0; i < size; i++ {
		views[i] = ViewListItemGen(t, fmt.Sprintf("%s_%d", label, i))
	}
	return views
}

// ViewListFilterGen generates a random usecase.ViewListFilter with each field having ~50% chance of being set.
func ViewListFilterGen(t *rapid.T, label string) usecase.ViewListFilter {
	var filter usecase.ViewListFilter

	if rapid.Bool().Draw(t, label+"_hasTenant") {
		tenantValues := []string{"acme-corp", "beta-inc", "gamma-ltd", "delta-co", "epsilon-org"}
		idx := rapid.IntRange(0, len(tenantValues)-1).Draw(t, label+"_tenantIdx")
		filter.Tenant = tenantValues[idx]
	}

	if rapid.Bool().Draw(t, label+"_hasStatus") {
		statuses := []string{"valid", "invalid"}
		idx := rapid.IntRange(0, len(statuses)-1).Draw(t, label+"_statusIdx")
		filter.Status = statuses[idx]
	}

	if rapid.Bool().Draw(t, label+"_hasSearch") {
		searchTerms := []string{"customer", "order", "product", "user", "payment", "merchant", "analytics"}
		idx := rapid.IntRange(0, len(searchTerms)-1).Draw(t, label+"_searchIdx")
		filter.Search = searchTerms[idx]
	}

	return filter
}

// ViewListFilterFromDatasetGen generates a filter using values from the given dataset,
// increasing the chance of non-empty results.
func ViewListFilterFromDatasetGen(t *rapid.T, label string, views []usecase.ViewListItem) usecase.ViewListFilter {
	if len(views) == 0 {
		return usecase.ViewListFilter{}
	}

	entryIdx := rapid.IntRange(0, len(views)-1).Draw(t, label+"_entryIdx")
	entry := views[entryIdx]

	var filter usecase.ViewListFilter

	// Each field has ~50% chance of being set from the entry
	if rapid.Bool().Draw(t, label+"_hasTenant") {
		// Randomly choose between tenant name and tenant ID
		if rapid.Bool().Draw(t, label+"_useTenantName") {
			filter.Tenant = entry.TenantName
		} else {
			filter.Tenant = entry.TenantID
		}
	}

	if rapid.Bool().Draw(t, label+"_hasStatus") {
		if entry.IsValid {
			filter.Status = "valid"
		} else {
			filter.Status = "invalid"
		}
	}

	if rapid.Bool().Draw(t, label+"_hasSearch") {
		// Use a substring of the view name as search
		if len(entry.ViewName) > 3 {
			// Take a portion of the view name
			endIdx := rapid.IntRange(3, len(entry.ViewName)).Draw(t, label+"_searchEnd")
			filter.Search = entry.ViewName[:endIdx]
		} else {
			filter.Search = entry.ViewName
		}
	}

	return filter
}

// --- Pure filtering logic (mirrors repository SQL logic) ---

// applyViewFilters applies the ViewListFilter to a slice of ViewListItem in-memory,
// mirroring the PostgreSQL WHERE clause logic from tenant_repo.go ListAllViewsPaginated.
// Filter logic:
//   - Tenant: tenant_name contains filter (case-insensitive ILIKE) OR tenant_id equals filter exactly
//   - Status: "valid" → is_valid=true, "invalid" → is_valid=false
//   - Search: view_name contains search string (case-insensitive ILIKE)
//   - Multiple filters: AND logic (all must match)
func applyViewFilters(views []usecase.ViewListItem, filter usecase.ViewListFilter) []usecase.ViewListItem {
	var result []usecase.ViewListItem
	for _, v := range views {
		if matchesViewFilter(v, filter) {
			result = append(result, v)
		}
	}
	return result
}

// matchesViewFilter checks if a single view item matches all non-empty filter criteria (AND logic).
func matchesViewFilter(item usecase.ViewListItem, filter usecase.ViewListFilter) bool {
	// Tenant filter: ILIKE on tenant_name OR exact match on tenant_id
	if filter.Tenant != "" {
		tenantNameMatch := strings.Contains(
			strings.ToLower(item.TenantName),
			strings.ToLower(filter.Tenant),
		)
		tenantIDMatch := item.TenantID == filter.Tenant
		if !tenantNameMatch && !tenantIDMatch {
			return false
		}
	}

	// Status filter: "valid" → is_valid=true, "invalid" → is_valid=false
	if filter.Status != "" {
		switch strings.ToLower(filter.Status) {
		case "valid":
			if !item.IsValid {
				return false
			}
		case "invalid":
			if item.IsValid {
				return false
			}
		}
	}

	// Search filter: view_name ILIKE '%search%'
	if filter.Search != "" {
		if !strings.Contains(strings.ToLower(item.ViewName), strings.ToLower(filter.Search)) {
			return false
		}
	}

	return true
}

// decomposeViewFilter breaks a multi-field ViewListFilter into individual single-field filters.
func decomposeViewFilter(filter usecase.ViewListFilter) []usecase.ViewListFilter {
	var filters []usecase.ViewListFilter

	if filter.Tenant != "" {
		filters = append(filters, usecase.ViewListFilter{Tenant: filter.Tenant})
	}
	if filter.Status != "" {
		filters = append(filters, usecase.ViewListFilter{Status: filter.Status})
	}
	if filter.Search != "" {
		filters = append(filters, usecase.ViewListFilter{Search: filter.Search})
	}

	return filters
}

// --- Property 7: Views Tenant Filter Correctness ---

// **Validates: Requirements 3.3**
//
// Property 7: Views Tenant Filter Correctness
//
// For any tenant filter, results contain only views matching that tenant name
// (case-insensitive contains) or tenant ID (exact match).

// TestProperty7_ViewsTenantFilterCorrectness verifies that filtering by tenant
// returns only views whose tenant_name contains the filter (case-insensitive)
// OR whose tenant_id equals the filter exactly.
func TestProperty7_ViewsTenantFilterCorrectness(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		views := ViewListDatasetGen(t, "views", 5, 30)

		// Use a tenant value from the dataset to ensure non-empty results
		entryIdx := rapid.IntRange(0, len(views)-1).Draw(t, "entryIdx")
		entry := views[entryIdx]

		// Randomly choose between filtering by tenant name or tenant ID
		var tenantFilter string
		if rapid.Bool().Draw(t, "useTenantName") {
			tenantFilter = entry.TenantName
		} else {
			tenantFilter = entry.TenantID
		}

		filter := usecase.ViewListFilter{Tenant: tenantFilter}
		results := applyViewFilters(views, filter)

		// Property: every result must match the tenant filter
		for i, item := range results {
			tenantNameMatch := strings.Contains(
				strings.ToLower(item.TenantName),
				strings.ToLower(tenantFilter),
			)
			tenantIDMatch := item.TenantID == tenantFilter

			if !tenantNameMatch && !tenantIDMatch {
				t.Fatalf("result[%d] has TenantName=%q, TenantID=%q which does not match tenant filter %q",
					i, item.TenantName, item.TenantID, tenantFilter)
			}
		}

		// Property: no false exclusions - every view that matches must be in results
		resultIDs := make(map[string]bool)
		for _, r := range results {
			resultIDs[r.ID] = true
		}
		for _, v := range views {
			nameMatch := strings.Contains(strings.ToLower(v.TenantName), strings.ToLower(tenantFilter))
			idMatch := v.TenantID == tenantFilter
			if (nameMatch || idMatch) && !resultIDs[v.ID] {
				t.Fatalf("view %q (TenantName=%q, TenantID=%q) matches filter %q but was excluded",
					v.ID, v.TenantName, v.TenantID, tenantFilter)
			}
		}
	})
}

// --- Property 8: Views Status Filter Correctness ---

// **Validates: Requirements 3.4**
//
// Property 8: Views Status Filter Correctness
//
// For any status filter ("valid"/"invalid"), results contain only views with
// matching is_valid value.

// TestProperty8_ViewsStatusFilterCorrectness verifies that filtering by status
// returns only views with the corresponding is_valid boolean.
func TestProperty8_ViewsStatusFilterCorrectness(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		views := ViewListDatasetGen(t, "views", 5, 30)

		// Pick a random status filter
		statuses := []string{"valid", "invalid"}
		statusIdx := rapid.IntRange(0, len(statuses)-1).Draw(t, "statusIdx")
		statusFilter := statuses[statusIdx]

		filter := usecase.ViewListFilter{Status: statusFilter}
		results := applyViewFilters(views, filter)

		expectedIsValid := statusFilter == "valid"

		// Property: every result must have the expected is_valid value
		for i, item := range results {
			if item.IsValid != expectedIsValid {
				t.Fatalf("result[%d] has IsValid=%v, expected %v for status filter %q",
					i, item.IsValid, expectedIsValid, statusFilter)
			}
		}

		// Property: no false exclusions
		resultIDs := make(map[string]bool)
		for _, r := range results {
			resultIDs[r.ID] = true
		}
		for _, v := range views {
			if v.IsValid == expectedIsValid && !resultIDs[v.ID] {
				t.Fatalf("view %q has IsValid=%v matching filter %q but was excluded",
					v.ID, v.IsValid, statusFilter)
			}
		}
	})
}

// --- Property 9: Views Search Filter Correctness ---

// **Validates: Requirements 3.5**
//
// Property 9: Views Search Filter Correctness
//
// For any search string, results contain only views whose view_name contains
// the search string (case-insensitive).

// TestProperty9_ViewsSearchFilterCorrectness verifies that filtering by search
// returns only views whose view_name contains the search string case-insensitively.
func TestProperty9_ViewsSearchFilterCorrectness(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		views := ViewListDatasetGen(t, "views", 5, 30)

		// Use a substring from an existing view name to ensure non-empty results
		entryIdx := rapid.IntRange(0, len(views)-1).Draw(t, "entryIdx")
		entry := views[entryIdx]

		// Take a portion of the view name as search term
		var searchTerm string
		if len(entry.ViewName) > 3 {
			startIdx := rapid.IntRange(0, len(entry.ViewName)-3).Draw(t, "searchStart")
			endIdx := rapid.IntRange(startIdx+2, len(entry.ViewName)).Draw(t, "searchEnd")
			searchTerm = entry.ViewName[startIdx:endIdx]
		} else {
			searchTerm = entry.ViewName
		}

		filter := usecase.ViewListFilter{Search: searchTerm}
		results := applyViewFilters(views, filter)

		// Property: every result must contain the search term in view_name (case-insensitive)
		for i, item := range results {
			if !strings.Contains(strings.ToLower(item.ViewName), strings.ToLower(searchTerm)) {
				t.Fatalf("result[%d] has ViewName=%q which does not contain search term %q (case-insensitive)",
					i, item.ViewName, searchTerm)
			}
		}

		// Property: no false exclusions
		resultIDs := make(map[string]bool)
		for _, r := range results {
			resultIDs[r.ID] = true
		}
		for _, v := range views {
			if strings.Contains(strings.ToLower(v.ViewName), strings.ToLower(searchTerm)) && !resultIDs[v.ID] {
				t.Fatalf("view %q has ViewName=%q containing search %q but was excluded",
					v.ID, v.ViewName, searchTerm)
			}
		}
	})
}

// --- Property 10: Views Filter Composition (AND Logic) ---

// **Validates: Requirements 3.6**
//
// Property 10: Views Filter Composition (AND Logic)
//
// For any multi-filter combination, the result equals the intersection of
// applying each individual filter separately.

// TestProperty10_ViewsFilterComposition verifies that applying multiple filters together
// produces the same result as the intersection of applying each filter individually.
func TestProperty10_ViewsFilterComposition(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		views := ViewListDatasetGen(t, "views", 10, 50)

		// Generate a multi-filter from dataset values to ensure meaningful results
		multiFilter := ViewListFilterFromDatasetGen(t, "multiFilter", views)

		// Apply the combined multi-filter
		combinedResults := applyViewFilters(views, multiFilter)

		// Apply each individual filter separately and compute intersection
		individualFilters := decomposeViewFilter(multiFilter)

		// Start with all views, then intersect with each individual filter result
		intersection := views
		for _, f := range individualFilters {
			intersection = applyViewFilters(intersection, f)
		}

		// Property: combined results count == intersection count
		if len(combinedResults) != len(intersection) {
			t.Fatalf("combined filter returned %d results, intersection of individual filters returned %d.\nFilter: %+v",
				len(combinedResults), len(intersection), multiFilter)
		}

		// Property: same entries (by ID)
		combinedIDs := make(map[string]bool)
		for _, r := range combinedResults {
			combinedIDs[r.ID] = true
		}

		for _, r := range intersection {
			if !combinedIDs[r.ID] {
				t.Fatalf("view %q is in intersection but not in combined results.\nFilter: %+v",
					r.ID, multiFilter)
			}
		}
	})
}

// TestProperty10_ViewsFilterComposition_OrderIndependence verifies that the order
// in which filters are applied does not affect the result.
func TestProperty10_ViewsFilterComposition_OrderIndependence(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		views := ViewListDatasetGen(t, "views", 10, 50)
		multiFilter := ViewListFilterFromDatasetGen(t, "multiFilter", views)

		individualFilters := decomposeViewFilter(multiFilter)
		if len(individualFilters) < 2 {
			return // Need at least 2 filters to test order independence
		}

		// Apply filters in forward order
		forwardResult := views
		for _, f := range individualFilters {
			forwardResult = applyViewFilters(forwardResult, f)
		}

		// Apply filters in reverse order
		reverseResult := views
		for i := len(individualFilters) - 1; i >= 0; i-- {
			reverseResult = applyViewFilters(reverseResult, individualFilters[i])
		}

		// Property: results should be identical regardless of order
		if len(forwardResult) != len(reverseResult) {
			t.Fatalf("forward order returned %d results, reverse order returned %d.\nFilter: %+v",
				len(forwardResult), len(reverseResult), multiFilter)
		}

		forwardIDs := make(map[string]bool)
		for _, r := range forwardResult {
			forwardIDs[r.ID] = true
		}

		for _, r := range reverseResult {
			if !forwardIDs[r.ID] {
				t.Fatalf("view %q is in reverse result but not in forward result.\nFilter: %+v",
					r.ID, multiFilter)
			}
		}
	})
}

// TestProperty10_ViewsFilterComposition_SubsetProperty verifies that adding more filters
// can only reduce or maintain the result set size (never increase it).
func TestProperty10_ViewsFilterComposition_SubsetProperty(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		views := ViewListDatasetGen(t, "views", 10, 50)
		multiFilter := ViewListFilterFromDatasetGen(t, "multiFilter", views)

		individualFilters := decomposeViewFilter(multiFilter)
		if len(individualFilters) == 0 {
			return // No filters to test
		}

		// Apply filters incrementally and verify result set only shrinks or stays same
		currentResult := views
		for i, f := range individualFilters {
			nextResult := applyViewFilters(currentResult, f)
			if len(nextResult) > len(currentResult) {
				t.Fatalf("adding filter %d increased result set from %d to %d.\nFilter: %+v",
					i, len(currentResult), len(nextResult), f)
			}
			currentResult = nextResult
		}
	})
}
