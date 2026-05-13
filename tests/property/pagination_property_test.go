package property

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"pgregory.net/rapid"
)

// **Validates: Requirements 6.1, 6.3, 6.4**
//
// Property 4: Pagination Correctness
//
// For any valid limit/offset, the paginated response contains at most `limit` items,
// and pagination.has_next == (offset + limit < total).

// TestProperty4_PaginationCorrectness_AtMostLimitItems verifies that for any valid
// limit/offset and any dataset, the paginated result contains at most `limit` items.
func TestProperty4_PaginationCorrectness_AtMostLimitItems(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a random total number of items (0 to 500).
		total := rapid.IntRange(0, 500).Draw(t, "total")

		// Generate valid limit (1 to MaxLimit) and offset (0 to total+50).
		limit := rapid.IntRange(1, domain.MaxLimit).Draw(t, "limit")
		offset := rapid.IntRange(0, total+50).Draw(t, "offset")

		// Create a slice of items to paginate.
		items := make([]int, total)
		for i := range items {
			items[i] = i
		}

		params := domain.PaginationParams{Limit: limit, Offset: offset}

		// Apply pagination using the same logic as the production code.
		start := params.Offset
		if start > total {
			start = total
		}
		end := start + params.Limit
		if end > total {
			end = total
		}
		result := items[start:end]
		meta := domain.NewPaginationMetadata(params, total)

		// Property: result contains at most `limit` items.
		if len(result) > limit {
			t.Fatalf("paginated result has %d items, expected at most %d (total=%d, offset=%d)",
				len(result), limit, total, offset)
		}

		// Property: metadata limit matches the requested limit.
		if meta.Limit != limit {
			t.Fatalf("metadata.Limit = %d, expected %d", meta.Limit, limit)
		}

		// Property: metadata offset matches the requested offset.
		if meta.Offset != offset {
			t.Fatalf("metadata.Offset = %d, expected %d", meta.Offset, offset)
		}

		// Property: metadata total matches the actual total.
		if meta.Total != total {
			t.Fatalf("metadata.Total = %d, expected %d", meta.Total, total)
		}
	})
}

// TestProperty4_PaginationCorrectness_HasNext verifies that for any valid limit/offset,
// pagination.has_next == (offset + limit < total).
func TestProperty4_PaginationCorrectness_HasNext(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a random total number of items.
		total := rapid.IntRange(0, 500).Draw(t, "total")

		// Generate valid limit and offset.
		limit := rapid.IntRange(1, domain.MaxLimit).Draw(t, "limit")
		offset := rapid.IntRange(0, total+50).Draw(t, "offset")

		params := domain.PaginationParams{Limit: limit, Offset: offset}
		meta := domain.NewPaginationMetadata(params, total)

		// Property: has_next == (offset + limit < total)
		expectedHasNext := (offset + limit) < total
		if meta.HasNext != expectedHasNext {
			t.Fatalf("has_next = %v, expected %v (total=%d, limit=%d, offset=%d)",
				meta.HasNext, expectedHasNext, total, limit, offset)
		}
	})
}

// TestProperty4_PaginationCorrectness_ParseAndPaginate verifies the full flow:
// ParsePagination with valid string inputs produces correct pagination behavior.
func TestProperty4_PaginationCorrectness_ParseAndPaginate(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate valid limit (1 to MaxLimit) and offset (0 to 1000).
		limit := rapid.IntRange(1, domain.MaxLimit).Draw(t, "limit")
		offset := rapid.IntRange(0, 1000).Draw(t, "offset")
		total := rapid.IntRange(0, 500).Draw(t, "total")

		// Parse pagination from string representations.
		limitStr := strconv.Itoa(limit)
		offsetStr := strconv.Itoa(offset)

		params, err := domain.ParsePagination(limitStr, offsetStr)
		if err != nil {
			t.Fatalf("unexpected error parsing valid pagination (limit=%d, offset=%d): %v",
				limit, offset, err)
		}

		// Create items and paginate.
		items := make([]int, total)
		for i := range items {
			items[i] = i
		}

		start := params.Offset
		if start > total {
			start = total
		}
		end := start + params.Limit
		if end > total {
			end = total
		}
		result := items[start:end]
		meta := domain.NewPaginationMetadata(params, total)

		// Property: result length <= limit.
		if len(result) > params.Limit {
			t.Fatalf("result has %d items, expected at most %d", len(result), params.Limit)
		}

		// Property: has_next correctness.
		expectedHasNext := (params.Offset + params.Limit) < total
		if meta.HasNext != expectedHasNext {
			t.Fatalf("has_next = %v, expected %v (total=%d, limit=%d, offset=%d)",
				meta.HasNext, expectedHasNext, total, params.Limit, params.Offset)
		}
	})
}

// **Validates: Requirements 6.1, 6.3, 6.4**
//
// Property 5: Pagination Limit Cap
//
// For any limit > 100, the system proceeds with limit=100.
// ParsePagination caps the limit at MaxLimit (100).

// TestProperty5_PaginationLimitCap verifies that for any limit > 100,
// ParsePagination caps it at MaxLimit (100).
func TestProperty5_PaginationLimitCap(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a limit that exceeds MaxLimit.
		limit := rapid.IntRange(domain.MaxLimit+1, 10000).Draw(t, "limit")
		offset := rapid.IntRange(0, 1000).Draw(t, "offset")

		limitStr := strconv.Itoa(limit)
		offsetStr := strconv.Itoa(offset)

		params, err := domain.ParsePagination(limitStr, offsetStr)
		if err != nil {
			t.Fatalf("unexpected error for limit=%d, offset=%d: %v", limit, offset, err)
		}

		// Property: limit is capped at MaxLimit.
		if params.Limit != domain.MaxLimit {
			t.Fatalf("expected limit to be capped at %d for input limit=%d, got %d",
				domain.MaxLimit, limit, params.Limit)
		}

		// Property: offset is preserved unchanged.
		if params.Offset != offset {
			t.Fatalf("expected offset %d to be preserved, got %d", offset, params.Offset)
		}
	})
}

// TestProperty5_PaginationLimitCap_WithinRange verifies that for any limit <= 100,
// ParsePagination preserves the limit as-is (no capping).
func TestProperty5_PaginationLimitCap_WithinRange(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a limit within the valid range (1 to MaxLimit).
		limit := rapid.IntRange(1, domain.MaxLimit).Draw(t, "limit")
		offset := rapid.IntRange(0, 1000).Draw(t, "offset")

		limitStr := strconv.Itoa(limit)
		offsetStr := strconv.Itoa(offset)

		params, err := domain.ParsePagination(limitStr, offsetStr)
		if err != nil {
			t.Fatalf("unexpected error for limit=%d, offset=%d: %v", limit, offset, err)
		}

		// Property: limit is preserved as-is when within range.
		if params.Limit != limit {
			t.Fatalf("expected limit %d to be preserved (within MaxLimit), got %d",
				limit, params.Limit)
		}
	})
}

// TestProperty5_PaginationLimitCap_PaginationStillCorrect verifies that even when
// the limit is capped, the pagination metadata remains correct.
func TestProperty5_PaginationLimitCap_PaginationStillCorrect(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a limit that exceeds MaxLimit.
		limit := rapid.IntRange(domain.MaxLimit+1, 5000).Draw(t, "limit")
		offset := rapid.IntRange(0, 500).Draw(t, "offset")
		total := rapid.IntRange(0, 1000).Draw(t, "total")

		limitStr := strconv.Itoa(limit)
		offsetStr := strconv.Itoa(offset)

		params, err := domain.ParsePagination(limitStr, offsetStr)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Create items and paginate with capped limit.
		items := make([]int, total)
		for i := range items {
			items[i] = i
		}

		start := params.Offset
		if start > total {
			start = total
		}
		end := start + params.Limit
		if end > total {
			end = total
		}
		result := items[start:end]
		meta := domain.NewPaginationMetadata(params, total)

		// Property: result length <= MaxLimit (since limit was capped).
		if len(result) > domain.MaxLimit {
			t.Fatalf("result has %d items after cap, expected at most %d",
				len(result), domain.MaxLimit)
		}

		// Property: metadata reflects the capped limit, not the original.
		if meta.Limit != domain.MaxLimit {
			t.Fatalf("metadata.Limit = %d, expected capped value %d", meta.Limit, domain.MaxLimit)
		}

		// Property: has_next uses the capped limit for calculation.
		expectedHasNext := (offset + domain.MaxLimit) < total
		if meta.HasNext != expectedHasNext {
			t.Fatalf("has_next = %v, expected %v (total=%d, capped_limit=%d, offset=%d)",
				meta.HasNext, expectedHasNext, total, domain.MaxLimit, offset)
		}
	})
}

// TestProperty4_PaginationCorrectness_DefaultValues verifies that when no limit/offset
// are provided, defaults are applied and pagination still works correctly.
func TestProperty4_PaginationCorrectness_DefaultValues(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		total := rapid.IntRange(0, 500).Draw(t, "total")

		// Parse with empty strings (defaults).
		params, err := domain.ParsePagination("", "")
		if err != nil {
			t.Fatalf("unexpected error with defaults: %v", err)
		}

		// Property: defaults are applied.
		if params.Limit != domain.DefaultLimit {
			t.Fatalf("expected default limit %d, got %d", domain.DefaultLimit, params.Limit)
		}
		if params.Offset != 0 {
			t.Fatalf("expected default offset 0, got %d", params.Offset)
		}

		// Property: pagination metadata is correct with defaults.
		meta := domain.NewPaginationMetadata(params, total)
		expectedHasNext := (0 + domain.DefaultLimit) < total
		if meta.HasNext != expectedHasNext {
			t.Fatalf("has_next = %v with defaults, expected %v (total=%d)",
				meta.HasNext, expectedHasNext, total)
		}
	})
}

// TestProperty4_PaginationCorrectness_InvalidInputsRejected verifies that invalid
// pagination inputs are properly rejected.
func TestProperty4_PaginationCorrectness_InvalidInputsRejected(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate invalid scenarios.
		scenario := rapid.IntRange(0, 2).Draw(t, "scenario")

		var limitStr, offsetStr string
		switch scenario {
		case 0:
			// Negative offset
			negOffset := rapid.IntRange(-1000, -1).Draw(t, "negOffset")
			limitStr = strconv.Itoa(rapid.IntRange(1, 100).Draw(t, "limit"))
			offsetStr = strconv.Itoa(negOffset)
		case 1:
			// Zero limit
			limitStr = "0"
			offsetStr = strconv.Itoa(rapid.IntRange(0, 100).Draw(t, "offset"))
		case 2:
			// Negative limit
			negLimit := rapid.IntRange(-1000, -1).Draw(t, "negLimit")
			limitStr = strconv.Itoa(negLimit)
			offsetStr = strconv.Itoa(rapid.IntRange(0, 100).Draw(t, "offset"))
		}

		_, err := domain.ParsePagination(limitStr, offsetStr)

		// Property: invalid inputs MUST return an error.
		if err == nil {
			t.Fatalf("expected error for invalid pagination (limit=%q, offset=%q), got nil",
				limitStr, offsetStr)
		}
	})
}

// TestProperty4_PaginationCorrectness_NonNumericInputsRejected verifies that
// non-numeric pagination inputs are properly rejected.
func TestProperty4_PaginationCorrectness_NonNumericInputsRejected(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate non-numeric strings.
		nonNumeric := rapid.StringMatching(`[a-zA-Z][a-zA-Z0-9]{0,10}`).Draw(t, "nonNumeric")

		scenario := rapid.IntRange(0, 1).Draw(t, "scenario")

		var limitStr, offsetStr string
		switch scenario {
		case 0:
			// Non-numeric limit
			limitStr = nonNumeric
			offsetStr = fmt.Sprintf("%d", rapid.IntRange(0, 100).Draw(t, "offset"))
		case 1:
			// Non-numeric offset
			limitStr = fmt.Sprintf("%d", rapid.IntRange(1, 100).Draw(t, "limit"))
			offsetStr = nonNumeric
		}

		_, err := domain.ParsePagination(limitStr, offsetStr)

		// Property: non-numeric inputs MUST return an error.
		if err == nil {
			t.Fatalf("expected error for non-numeric pagination (limit=%q, offset=%q), got nil",
				limitStr, offsetStr)
		}
	})
}
