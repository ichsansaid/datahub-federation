package datahub

import (
	"fmt"
	"sync"
	"testing"
)

// --- Test structs for relation tests ---

type OrderEntity struct {
	OrderID    string `json:"order_id" datahub:"id"`
	MerchantID string `json:"merchant_id" datahub:"field"`
	Amount     int    `json:"amount" datahub:"field"`
}

type MerchantEntity struct {
	MerchantID string `json:"merchant_id" datahub:"id"`
	Name       string `json:"name" datahub:"field"`
}

// --- Tests ---

func TestRelate_Success(t *testing.T) {
	r := NewRegistry()
	_ = r.Register("order", OrderEntity{})
	_ = r.Register("merchant", MerchantEntity{})

	err := r.Relate("order", "merchant_id", "merchant", "merchant_id")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	relations := r.GetRelations()
	if len(relations) != 1 {
		t.Fatalf("expected 1 relation, got %d", len(relations))
	}

	rel := relations[0]
	if rel.SourceEntity != "order" {
		t.Errorf("expected SourceEntity 'order', got %q", rel.SourceEntity)
	}
	if rel.SourceField != "merchant_id" {
		t.Errorf("expected SourceField 'merchant_id', got %q", rel.SourceField)
	}
	if rel.TargetEntity != "merchant" {
		t.Errorf("expected TargetEntity 'merchant', got %q", rel.TargetEntity)
	}
	if rel.TargetField != "merchant_id" {
		t.Errorf("expected TargetField 'merchant_id', got %q", rel.TargetField)
	}
}

func TestRelate_SourceEntityNotRegistered(t *testing.T) {
	r := NewRegistry()
	_ = r.Register("merchant", MerchantEntity{})

	err := r.Relate("nonexistent", "merchant_id", "merchant", "merchant_id")
	if err == nil {
		t.Fatal("expected error for unregistered source entity")
	}
}

func TestRelate_TargetEntityNotRegistered(t *testing.T) {
	r := NewRegistry()
	_ = r.Register("order", OrderEntity{})

	err := r.Relate("order", "merchant_id", "nonexistent", "merchant_id")
	if err == nil {
		t.Fatal("expected error for unregistered target entity")
	}
}

func TestRelate_SourceFieldNotFound(t *testing.T) {
	r := NewRegistry()
	_ = r.Register("order", OrderEntity{})
	_ = r.Register("merchant", MerchantEntity{})

	err := r.Relate("order", "nonexistent_field", "merchant", "merchant_id")
	if err == nil {
		t.Fatal("expected error for nonexistent source field")
	}
}

func TestRelate_TargetFieldNotFound(t *testing.T) {
	r := NewRegistry()
	_ = r.Register("order", OrderEntity{})
	_ = r.Register("merchant", MerchantEntity{})

	err := r.Relate("order", "merchant_id", "merchant", "nonexistent_field")
	if err == nil {
		t.Fatal("expected error for nonexistent target field")
	}
}

func TestRelate_MultipleRelations(t *testing.T) {
	r := NewRegistry()
	_ = r.Register("order", OrderEntity{})
	_ = r.Register("merchant", MerchantEntity{})

	err := r.Relate("order", "merchant_id", "merchant", "merchant_id")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Self-relation is valid
	err = r.Relate("order", "order_id", "order", "order_id")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	relations := r.GetRelations()
	if len(relations) != 2 {
		t.Fatalf("expected 2 relations, got %d", len(relations))
	}
}

func TestRelate_DefaultRegistry(t *testing.T) {
	ResetRegistry()
	defer ResetRegistry()

	_ = Register("order", OrderEntity{})
	_ = Register("merchant", MerchantEntity{})

	err := Relate("order", "merchant_id", "merchant", "merchant_id")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	relations := GetRelations()
	if len(relations) != 1 {
		t.Fatalf("expected 1 relation, got %d", len(relations))
	}
}

func TestRelate_ConcurrentAccess(t *testing.T) {
	r := NewRegistry()
	_ = r.Register("order", OrderEntity{})
	_ = r.Register("merchant", MerchantEntity{})

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = r.Relate("order", "merchant_id", "merchant", "merchant_id")
		}()
	}

	// Concurrent reads
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.GetRelations()
		}()
	}

	wg.Wait()

	relations := r.GetRelations()
	if len(relations) != 50 {
		t.Errorf("expected 50 relations from concurrent writes, got %d", len(relations))
	}
}

func TestRelate_DescriptiveErrors(t *testing.T) {
	r := NewRegistry()
	_ = r.Register("order", OrderEntity{})
	_ = r.Register("merchant", MerchantEntity{})

	tests := []struct {
		name         string
		sourceEntity string
		sourceField  string
		targetEntity string
		targetField  string
		wantContains string
	}{
		{
			name:         "unregistered source entity",
			sourceEntity: "unknown",
			sourceField:  "merchant_id",
			targetEntity: "merchant",
			targetField:  "merchant_id",
			wantContains: `source entity "unknown" is not registered`,
		},
		{
			name:         "unregistered target entity",
			sourceEntity: "order",
			sourceField:  "merchant_id",
			targetEntity: "unknown",
			targetField:  "merchant_id",
			wantContains: `target entity "unknown" is not registered`,
		},
		{
			name:         "nonexistent source field",
			sourceEntity: "order",
			sourceField:  "bad_field",
			targetEntity: "merchant",
			targetField:  "merchant_id",
			wantContains: `field "bad_field" does not exist in entity "order"`,
		},
		{
			name:         "nonexistent target field",
			sourceEntity: "order",
			sourceField:  "merchant_id",
			targetEntity: "merchant",
			targetField:  "bad_field",
			wantContains: `field "bad_field" does not exist in entity "merchant"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := r.Relate(tc.sourceEntity, tc.sourceField, tc.targetEntity, tc.targetField)
			if err == nil {
				t.Fatal("expected error")
			}
			errMsg := err.Error()
			if !contains(errMsg, tc.wantContains) {
				t.Errorf("error %q does not contain %q", errMsg, tc.wantContains)
			}
		})
	}
}

func TestGetRelations_ReturnsEmptySlice(t *testing.T) {
	r := NewRegistry()
	relations := r.GetRelations()
	if relations == nil {
		t.Fatal("expected non-nil slice")
	}
	if len(relations) != 0 {
		t.Errorf("expected 0 relations, got %d", len(relations))
	}
}

func TestGetRelations_ReturnsCopy(t *testing.T) {
	r := NewRegistry()
	_ = r.Register("order", OrderEntity{})
	_ = r.Register("merchant", MerchantEntity{})
	_ = r.Relate("order", "merchant_id", "merchant", "merchant_id")

	relations := r.GetRelations()
	// Modify the returned slice
	relations[0].SourceEntity = "modified"

	// Original should be unchanged
	original := r.GetRelations()
	if original[0].SourceEntity != "order" {
		t.Error("GetRelations did not return a copy; original was modified")
	}
}

// contains checks if s contains substr (helper for error message assertions).
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsSubstring(s, substr))
}

func containsSubstring(s, substr string) bool {
	return fmt.Sprintf("%s", s) != "" && len(substr) > 0 && findSubstring(s, substr)
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
