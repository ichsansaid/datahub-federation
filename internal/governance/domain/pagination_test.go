package domain

import (
	"testing"
)

func TestParsePagination_Defaults(t *testing.T) {
	params, err := ParsePagination("", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if params.Limit != DefaultLimit {
		t.Errorf("expected limit %d, got %d", DefaultLimit, params.Limit)
	}
	if params.Offset != 0 {
		t.Errorf("expected offset 0, got %d", params.Offset)
	}
}

func TestParsePagination_ValidValues(t *testing.T) {
	params, err := ParsePagination("10", "5")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if params.Limit != 10 {
		t.Errorf("expected limit 10, got %d", params.Limit)
	}
	if params.Offset != 5 {
		t.Errorf("expected offset 5, got %d", params.Offset)
	}
}

func TestParsePagination_LimitCappedAtMax(t *testing.T) {
	params, err := ParsePagination("200", "0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if params.Limit != MaxLimit {
		t.Errorf("expected limit capped at %d, got %d", MaxLimit, params.Limit)
	}
}

func TestParsePagination_InvalidLimit(t *testing.T) {
	tests := []struct {
		name     string
		limit    string
		wantErr  bool
	}{
		{"non-numeric", "abc", true},
		{"zero", "0", true},
		{"negative", "-1", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParsePagination(tt.limit, "0")
			if (err != nil) != tt.wantErr {
				t.Errorf("ParsePagination(%q, \"0\") error = %v, wantErr %v", tt.limit, err, tt.wantErr)
			}
		})
	}
}

func TestParsePagination_InvalidOffset(t *testing.T) {
	tests := []struct {
		name    string
		offset  string
		wantErr bool
	}{
		{"non-numeric", "abc", true},
		{"negative", "-1", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParsePagination("10", tt.offset)
			if (err != nil) != tt.wantErr {
				t.Errorf("ParsePagination(\"10\", %q) error = %v, wantErr %v", tt.offset, err, tt.wantErr)
			}
		})
	}
}

func TestParsePagination_ZeroOffset(t *testing.T) {
	params, err := ParsePagination("10", "0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if params.Offset != 0 {
		t.Errorf("expected offset 0, got %d", params.Offset)
	}
}

func TestNewPaginationMetadata(t *testing.T) {
	tests := []struct {
		name    string
		params  PaginationParams
		total   int
		want    PaginationMetadata
	}{
		{
			name:   "has next page",
			params: PaginationParams{Limit: 20, Offset: 0},
			total:  50,
			want:   PaginationMetadata{Total: 50, Limit: 20, Offset: 0, HasNext: true},
		},
		{
			name:   "no next page - exact boundary",
			params: PaginationParams{Limit: 20, Offset: 30},
			total:  50,
			want:   PaginationMetadata{Total: 50, Limit: 20, Offset: 30, HasNext: false},
		},
		{
			name:   "no next page - past end",
			params: PaginationParams{Limit: 20, Offset: 40},
			total:  50,
			want:   PaginationMetadata{Total: 50, Limit: 20, Offset: 40, HasNext: false},
		},
		{
			name:   "empty result",
			params: PaginationParams{Limit: 20, Offset: 0},
			total:  0,
			want:   PaginationMetadata{Total: 0, Limit: 20, Offset: 0, HasNext: false},
		},
		{
			name:   "single page",
			params: PaginationParams{Limit: 20, Offset: 0},
			total:  5,
			want:   PaginationMetadata{Total: 5, Limit: 20, Offset: 0, HasNext: false},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NewPaginationMetadata(tt.params, tt.total)
			if got != tt.want {
				t.Errorf("NewPaginationMetadata(%+v, %d) = %+v, want %+v", tt.params, tt.total, got, tt.want)
			}
		})
	}
}
