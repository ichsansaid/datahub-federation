package domain

import (
	"fmt"
	"strconv"
)

const (
	// DefaultLimit is the default page size when not specified.
	DefaultLimit = 20
	// MaxLimit is the maximum allowed page size.
	MaxLimit = 100
)

// PaginationParams holds pagination input parameters.
type PaginationParams struct {
	Limit  int
	Offset int
}

// PaginationMetadata contains pagination state in responses.
type PaginationMetadata struct {
	Total   int  `json:"total"`
	Limit   int  `json:"limit"`
	Offset  int  `json:"offset"`
	HasNext bool `json:"has_next"`
}

// NewPaginationMetadata creates metadata from params and total count.
func NewPaginationMetadata(params PaginationParams, total int) PaginationMetadata {
	return PaginationMetadata{
		Total:   total,
		Limit:   params.Limit,
		Offset:  params.Offset,
		HasNext: (params.Offset + params.Limit) < total,
	}
}

// ParsePagination extracts and validates pagination params from query strings.
// Returns error if limit < 1 or offset < 0.
func ParsePagination(limitStr, offsetStr string) (PaginationParams, error) {
	limit := DefaultLimit
	offset := 0

	if limitStr != "" {
		l, err := strconv.Atoi(limitStr)
		if err != nil {
			return PaginationParams{}, fmt.Errorf("invalid limit: %s", limitStr)
		}
		if l < 1 {
			return PaginationParams{}, fmt.Errorf("limit must be >= 1")
		}
		limit = l
	}

	if offsetStr != "" {
		o, err := strconv.Atoi(offsetStr)
		if err != nil {
			return PaginationParams{}, fmt.Errorf("invalid offset: %s", offsetStr)
		}
		if o < 0 {
			return PaginationParams{}, fmt.Errorf("offset must be >= 0")
		}
		offset = o
	}

	// Cap limit at MaxLimit
	if limit > MaxLimit {
		limit = MaxLimit
	}

	return PaginationParams{Limit: limit, Offset: offset}, nil
}
