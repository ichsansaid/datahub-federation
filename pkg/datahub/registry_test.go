package datahub

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
)

// --- Test structs ---

type SimpleEntity struct {
	MerchantID string `json:"merchant_id" datahub:"id"`
	Name       string `json:"name" datahub:"field"`
	Email      string `json:"email" datahub:"field"`
}

type CompositeKeyEntity struct {
	MerchantID string `json:"merchant_id" datahub:"id"`
	ProductID  string `json:"product_id" datahub:"id"`
	Quantity   int    `json:"quantity" datahub:"field"`
}

type NoJSONTagEntity struct {
	OrderID string `datahub:"id" json:"order_id"`
	Status  string `datahub:"field"`
}

type EmbeddedBase struct {
	BaseID string `json:"base_id" datahub:"id"`
}

type EntityWithEmbedded struct {
	EmbeddedBase
	Value string `json:"value" datahub:"field"`
}

type EntityWithPointerEmbed struct {
	*EmbeddedBase
	Extra string `json:"extra" datahub:"field"`
}

type NoDatahubTags struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type MixedFields struct {
	CustomerID string `json:"customer_id" datahub:"id"`
	Internal   string `json:"internal"`
	Visible    string `json:"visible" datahub:"field"`
}

type BadIDNaming struct {
	BadField string `json:"bad_field" datahub:"id"`
}

type IDAndField struct {
	OrderID   string `json:"order_id" datahub:"id"`
	ProductID string `json:"product_id" datahub:"id"`
	Amount    int    `json:"amount" datahub:"field"`
}

// --- Tests ---

func TestRegister_SimpleEntity(t *testing.T) {
	r := NewRegistry()
	err := r.Register("merchant", SimpleEntity{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	meta, ok := r.GetEntity("merchant")
	if !ok {
		t.Fatal("entity not found after registration")
	}

	if meta.Name != "merchant" {
		t.Errorf("expected name 'merchant', got %q", meta.Name)
	}
	if len(meta.Fields) != 3 {
		t.Fatalf("expected 3 fields, got %d", len(meta.Fields))
	}

	// Check ID field
	idField := meta.Fields[0]
	if idField.GoName != "MerchantID" {
		t.Errorf("expected GoName 'MerchantID', got %q", idField.GoName)
	}
	if idField.JSONName != "merchant_id" {
		t.Errorf("expected JSONName 'merchant_id', got %q", idField.JSONName)
	}
	if !idField.IsID {
		t.Error("expected MerchantID to be marked as ID")
	}

	// Check regular field
	nameField := meta.Fields[1]
	if nameField.GoName != "Name" {
		t.Errorf("expected GoName 'Name', got %q", nameField.GoName)
	}
	if nameField.JSONName != "name" {
		t.Errorf("expected JSONName 'name', got %q", nameField.JSONName)
	}
	if nameField.IsID {
		t.Error("expected Name to NOT be marked as ID")
	}
}

func TestRegister_CompositeKeys(t *testing.T) {
	r := NewRegistry()
	err := r.Register("merchant_product", CompositeKeyEntity{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	meta, ok := r.GetEntity("merchant_product")
	if !ok {
		t.Fatal("entity not found")
	}

	idCount := 0
	for _, f := range meta.Fields {
		if f.IsID {
			idCount++
		}
	}
	if idCount != 2 {
		t.Errorf("expected 2 ID fields (composite key), got %d", idCount)
	}
}

func TestRegister_JSONFallback(t *testing.T) {
	r := NewRegistry()
	err := r.Register("order", NoJSONTagEntity{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	meta, ok := r.GetEntity("order")
	if !ok {
		t.Fatal("entity not found")
	}

	// Status field has no json tag, should fallback to Go field name
	var statusField *FieldMeta
	for i := range meta.Fields {
		if meta.Fields[i].GoName == "Status" {
			statusField = &meta.Fields[i]
			break
		}
	}
	if statusField == nil {
		t.Fatal("Status field not found")
	}
	if statusField.JSONName != "Status" {
		t.Errorf("expected JSONName fallback to 'Status', got %q", statusField.JSONName)
	}
}

func TestRegister_EmbeddedStruct(t *testing.T) {
	r := NewRegistry()
	err := r.Register("embedded_entity", EntityWithEmbedded{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	meta, ok := r.GetEntity("embedded_entity")
	if !ok {
		t.Fatal("entity not found")
	}

	if len(meta.Fields) != 2 {
		t.Fatalf("expected 2 fields (from embedded + own), got %d", len(meta.Fields))
	}

	// Check that embedded field is included
	var baseIDField *FieldMeta
	for i := range meta.Fields {
		if meta.Fields[i].GoName == "BaseID" {
			baseIDField = &meta.Fields[i]
			break
		}
	}
	if baseIDField == nil {
		t.Fatal("BaseID field from embedded struct not found")
	}
	if !baseIDField.IsID {
		t.Error("expected BaseID to be marked as ID")
	}
}

func TestRegister_PointerEmbeddedStruct(t *testing.T) {
	r := NewRegistry()
	err := r.Register("ptr_embedded", EntityWithPointerEmbed{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	meta, ok := r.GetEntity("ptr_embedded")
	if !ok {
		t.Fatal("entity not found")
	}

	if len(meta.Fields) != 2 {
		t.Fatalf("expected 2 fields, got %d", len(meta.Fields))
	}
}

func TestRegister_EmptyName(t *testing.T) {
	r := NewRegistry()
	err := r.Register("", SimpleEntity{})
	if err == nil {
		t.Fatal("expected error for empty entity name")
	}
}

func TestRegister_NilInstance(t *testing.T) {
	r := NewRegistry()
	err := r.Register("test", nil)
	if err == nil {
		t.Fatal("expected error for nil struct instance")
	}
}

func TestRegister_NonStruct(t *testing.T) {
	r := NewRegistry()
	err := r.Register("test", "not a struct")
	if err == nil {
		t.Fatal("expected error for non-struct instance")
	}
}

func TestRegister_PointerToStruct(t *testing.T) {
	r := NewRegistry()
	err := r.Register("merchant", &SimpleEntity{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	meta, ok := r.GetEntity("merchant")
	if !ok {
		t.Fatal("entity not found")
	}
	if meta.StructType.Kind() != reflect.Struct {
		t.Errorf("expected struct type, got %v", meta.StructType.Kind())
	}
}

func TestRegister_NoDatahubTags(t *testing.T) {
	r := NewRegistry()
	err := r.Register("no_tags", NoDatahubTags{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	meta, ok := r.GetEntity("no_tags")
	if !ok {
		t.Fatal("entity not found")
	}
	if len(meta.Fields) != 0 {
		t.Errorf("expected 0 fields (no datahub tags), got %d", len(meta.Fields))
	}
}

func TestRegister_MixedFields(t *testing.T) {
	r := NewRegistry()
	err := r.Register("mixed", MixedFields{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	meta, ok := r.GetEntity("mixed")
	if !ok {
		t.Fatal("entity not found")
	}
	// Only fields with datahub tags should be included
	if len(meta.Fields) != 2 {
		t.Errorf("expected 2 fields with datahub tags, got %d", len(meta.Fields))
	}
}

func TestRegister_IDNamingConvention(t *testing.T) {
	r := NewRegistry()
	err := r.Register("bad", BadIDNaming{})
	if err == nil {
		t.Fatal("expected error for ID field not following _id naming convention")
	}
}

func TestRegister_StructType(t *testing.T) {
	r := NewRegistry()
	err := r.Register("merchant", SimpleEntity{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	meta, _ := r.GetEntity("merchant")
	if meta.StructType != reflect.TypeOf(SimpleEntity{}) {
		t.Error("StructType does not match registered struct")
	}
}

func TestRegister_GoType(t *testing.T) {
	r := NewRegistry()
	err := r.Register("composite", CompositeKeyEntity{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	meta, _ := r.GetEntity("composite")
	for _, f := range meta.Fields {
		if f.GoName == "Quantity" {
			if f.GoType != "int" {
				t.Errorf("expected GoType 'int', got %q", f.GoType)
			}
		}
	}
}

func TestDefaultRegistry(t *testing.T) {
	ResetRegistry()
	defer ResetRegistry()

	err := Register("default_entity", SimpleEntity{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	meta, ok := GetEntity("default_entity")
	if !ok {
		t.Fatal("entity not found in default registry")
	}
	if meta.Name != "default_entity" {
		t.Errorf("expected name 'default_entity', got %q", meta.Name)
	}
}

func TestGetEntities(t *testing.T) {
	r := NewRegistry()
	_ = r.Register("entity_a", SimpleEntity{})
	_ = r.Register("entity_b", CompositeKeyEntity{})

	entities := r.GetEntities()
	if len(entities) != 2 {
		t.Errorf("expected 2 entities, got %d", len(entities))
	}
	if _, ok := entities["entity_a"]; !ok {
		t.Error("entity_a not found")
	}
	if _, ok := entities["entity_b"]; !ok {
		t.Error("entity_b not found")
	}
}

func TestRegistry_ConcurrentAccess(t *testing.T) {
	r := NewRegistry()
	var wg sync.WaitGroup

	// Concurrent writes
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			name := fmt.Sprintf("entity_%d_id", idx)
			type DynEntity struct {
				ID string `json:"entity_id" datahub:"id"`
			}
			_ = r.Register(name, DynEntity{})
		}(i)
	}

	// Concurrent reads
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			name := fmt.Sprintf("entity_%d_id", idx)
			r.GetEntity(name)
		}(i)
	}

	wg.Wait()
}

func TestRegister_OverwriteEntity(t *testing.T) {
	r := NewRegistry()

	err := r.Register("merchant", SimpleEntity{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Re-register with different struct
	err = r.Register("merchant", CompositeKeyEntity{})
	if err != nil {
		t.Fatalf("unexpected error on re-register: %v", err)
	}

	meta, ok := r.GetEntity("merchant")
	if !ok {
		t.Fatal("entity not found")
	}
	// Should have the new struct's fields
	if meta.StructType != reflect.TypeOf(CompositeKeyEntity{}) {
		t.Error("expected overwritten entity to have new struct type")
	}
}
