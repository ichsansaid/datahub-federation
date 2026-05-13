package postgres

import (
	"testing"
)

func TestParseStatusFilter_ExactCode(t *testing.T) {
	tests := []struct {
		status   string
		expected string
		argCount int
	}{
		{"200", "status = $1", 1},
		{"404", "status = $1", 1},
		{"500", "status = $1", 1},
	}

	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			condition, args, err := parseStatusFilter(tt.status, 1)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if condition != tt.expected {
				t.Errorf("expected condition %q, got %q", tt.expected, condition)
			}
			if len(args) != tt.argCount {
				t.Errorf("expected %d args, got %d", tt.argCount, len(args))
			}
		})
	}
}

func TestParseStatusFilter_Category(t *testing.T) {
	tests := []struct {
		status    string
		expected  string
		lowerVal  int
		upperVal  int
	}{
		{"2xx", "status >= $1 AND status <= $2", 200, 299},
		{"4xx", "status >= $1 AND status <= $2", 400, 499},
		{"5xx", "status >= $1 AND status <= $2", 500, 599},
	}

	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			condition, args, err := parseStatusFilter(tt.status, 1)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if condition != tt.expected {
				t.Errorf("expected condition %q, got %q", tt.expected, condition)
			}
			if len(args) != 2 {
				t.Fatalf("expected 2 args, got %d", len(args))
			}
			if args[0].(int) != tt.lowerVal {
				t.Errorf("expected lower bound %d, got %v", tt.lowerVal, args[0])
			}
			if args[1].(int) != tt.upperVal {
				t.Errorf("expected upper bound %d, got %v", tt.upperVal, args[1])
			}
		})
	}
}

func TestParseStatusFilter_InvalidCategory(t *testing.T) {
	tests := []struct {
		name   string
		status string
	}{
		{"invalid prefix", "0xx"},
		{"too high prefix", "9xx"},
		{"non-numeric prefix", "axx"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := parseStatusFilter(tt.status, 1)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}
}

func TestParseStatusFilter_InvalidCode(t *testing.T) {
	tests := []struct {
		name   string
		status string
	}{
		{"non-numeric", "abc"},
		{"empty", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := parseStatusFilter(tt.status, 1)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
		})
	}
}

func TestParseStatusFilter_ArgIdxOffset(t *testing.T) {
	// Verify that argIdx is correctly used in the condition string
	condition, _, err := parseStatusFilter("200", 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if condition != "status = $5" {
		t.Errorf("expected 'status = $5', got %q", condition)
	}

	condition, _, err = parseStatusFilter("4xx", 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if condition != "status >= $3 AND status <= $4" {
		t.Errorf("expected 'status >= $3 AND status <= $4', got %q", condition)
	}
}
