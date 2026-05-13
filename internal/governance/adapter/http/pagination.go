package handler

import "github.com/datahub-federation/datahub-federation/internal/governance/domain"

// paginateSlice applies limit/offset to a slice and returns the paginated subset.
func paginateSlice[T any](items []T, params domain.PaginationParams) ([]T, domain.PaginationMetadata) {
	total := len(items)
	start := params.Offset
	if start > total {
		start = total
	}
	end := start + params.Limit
	if end > total {
		end = total
	}
	meta := domain.NewPaginationMetadata(params, total)
	return items[start:end], meta
}
