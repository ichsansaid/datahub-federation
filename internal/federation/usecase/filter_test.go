package usecase

import (
	"encoding/json"
	"testing"
)

func TestNewFieldFilter(t *testing.T) {
	f := NewFieldFilter()
	if f == nil {
		t.Fatal("NewFieldFilter() returned nil")
	}
}

func TestFilter_NilData(t *testing.T) {
	f := NewFieldFilter()
	result := f.Filter(nil, []string{"password"})

	m, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("expected map[string]interface{}, got %T", result)
	}
	if len(m) != 0 {
		t.Fatalf("expected empty map, got %v", m)
	}
}

func TestFilter_EmptyRestrictedFields(t *testing.T) {
	f := NewFieldFilter()
	data := map[string]interface{}{
		"name":     "Alice",
		"password": "secret",
	}

	result := f.Filter(data, []string{})
	m, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("expected map[string]interface{}, got %T", result)
	}
	if m["name"] != "Alice" || m["password"] != "secret" {
		t.Fatalf("expected data unchanged, got %v", m)
	}
}

func TestFilter_TopLevelFields(t *testing.T) {
	f := NewFieldFilter()
	data := map[string]interface{}{
		"name":     "Alice",
		"email":    "alice@example.com",
		"password": "secret",
		"ssn":      "123-45-6789",
	}

	result := f.Filter(data, []string{"password", "ssn"})
	m, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("expected map[string]interface{}, got %T", result)
	}

	if _, exists := m["password"]; exists {
		t.Error("password field should be removed")
	}
	if _, exists := m["ssn"]; exists {
		t.Error("ssn field should be removed")
	}
	if m["name"] != "Alice" {
		t.Errorf("name should be preserved, got %v", m["name"])
	}
	if m["email"] != "alice@example.com" {
		t.Errorf("email should be preserved, got %v", m["email"])
	}
}

func TestFilter_NestedMap(t *testing.T) {
	f := NewFieldFilter()
	data := map[string]interface{}{
		"user": map[string]interface{}{
			"name":     "Bob",
			"password": "hidden",
			"profile": map[string]interface{}{
				"bio":      "Hello",
				"password": "also-hidden",
			},
		},
	}

	result := f.Filter(data, []string{"password"})
	m := result.(map[string]interface{})

	user := m["user"].(map[string]interface{})
	if _, exists := user["password"]; exists {
		t.Error("nested password field should be removed")
	}
	if user["name"] != "Bob" {
		t.Errorf("name should be preserved, got %v", user["name"])
	}

	profile := user["profile"].(map[string]interface{})
	if _, exists := profile["password"]; exists {
		t.Error("deeply nested password field should be removed")
	}
	if profile["bio"] != "Hello" {
		t.Errorf("bio should be preserved, got %v", profile["bio"])
	}
}

func TestFilter_ArrayOfObjects(t *testing.T) {
	f := NewFieldFilter()
	data := map[string]interface{}{
		"users": []interface{}{
			map[string]interface{}{
				"name":     "Alice",
				"password": "secret1",
			},
			map[string]interface{}{
				"name":     "Bob",
				"password": "secret2",
			},
		},
	}

	result := f.Filter(data, []string{"password"})
	m := result.(map[string]interface{})

	users := m["users"].([]interface{})
	if len(users) != 2 {
		t.Fatalf("expected 2 users, got %d", len(users))
	}

	for i, u := range users {
		user := u.(map[string]interface{})
		if _, exists := user["password"]; exists {
			t.Errorf("user[%d] password should be removed", i)
		}
		if user["name"] == nil {
			t.Errorf("user[%d] name should be preserved", i)
		}
	}
}

func TestFilter_QualifiedFieldNames(t *testing.T) {
	f := NewFieldFilter()
	data := map[string]interface{}{
		"name":     "Alice",
		"password": "secret",
		"token":    "abc123",
	}

	// "user.password" is qualified — the field part "password" should still be restricted
	result := f.Filter(data, []string{"user.password"})
	m := result.(map[string]interface{})

	if _, exists := m["password"]; exists {
		t.Error("password field should be removed (qualified as user.password)")
	}
	if m["name"] != "Alice" {
		t.Errorf("name should be preserved, got %v", m["name"])
	}
	if m["token"] != "abc123" {
		t.Errorf("token should be preserved, got %v", m["token"])
	}
}

func TestFilter_AllFieldsRestricted(t *testing.T) {
	f := NewFieldFilter()
	data := map[string]interface{}{
		"password": "secret",
		"ssn":      "123-45-6789",
	}

	result := f.Filter(data, []string{"password", "ssn"})
	m, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("expected map[string]interface{}, got %T", result)
	}
	if len(m) != 0 {
		t.Fatalf("expected empty map when all fields restricted, got %v", m)
	}
}

func TestFilter_ProducesValidJSON(t *testing.T) {
	f := NewFieldFilter()
	data := map[string]interface{}{
		"name":     "Alice",
		"password": "secret",
		"nested": map[string]interface{}{
			"key":    "value",
			"secret": "hidden",
		},
		"items": []interface{}{
			map[string]interface{}{
				"id":     1,
				"secret": "x",
			},
		},
	}

	result := f.Filter(data, []string{"password", "secret"})

	// Verify the result can be serialized to valid JSON
	jsonBytes, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("filtered result should produce valid JSON, got error: %v", err)
	}

	// Verify no null placeholders
	var parsed map[string]interface{}
	if err := json.Unmarshal(jsonBytes, &parsed); err != nil {
		t.Fatalf("JSON should be parseable: %v", err)
	}

	// Verify restricted fields are not present
	if _, exists := parsed["password"]; exists {
		t.Error("password should not be in JSON output")
	}
	if _, exists := parsed["secret"]; exists {
		t.Error("secret should not be in JSON output")
	}
}

func TestFilter_NoNullPlaceholders(t *testing.T) {
	f := NewFieldFilter()
	data := map[string]interface{}{
		"name":     "Alice",
		"password": "secret",
		"age":      30,
	}

	result := f.Filter(data, []string{"password"})
	jsonBytes, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	jsonStr := string(jsonBytes)
	// Ensure no "null" values for removed fields
	if filterTestContains(jsonStr, `"password"`) {
		t.Error("JSON should not contain password field at all (no null placeholder)")
	}
}

func TestFilter_DeeplyNestedStructure(t *testing.T) {
	f := NewFieldFilter()
	data := map[string]interface{}{
		"level1": map[string]interface{}{
			"level2": map[string]interface{}{
				"level3": map[string]interface{}{
					"name":     "deep",
					"password": "hidden",
				},
			},
		},
	}

	result := f.Filter(data, []string{"password"})
	m := result.(map[string]interface{})
	l1 := m["level1"].(map[string]interface{})
	l2 := l1["level2"].(map[string]interface{})
	l3 := l2["level3"].(map[string]interface{})

	if _, exists := l3["password"]; exists {
		t.Error("deeply nested password should be removed")
	}
	if l3["name"] != "deep" {
		t.Errorf("deeply nested name should be preserved, got %v", l3["name"])
	}
}

func TestFilter_MixedNestedAndArrays(t *testing.T) {
	f := NewFieldFilter()
	data := map[string]interface{}{
		"orders": []interface{}{
			map[string]interface{}{
				"order_id": "o1",
				"items": []interface{}{
					map[string]interface{}{
						"item_id":      "i1",
						"price":        100,
						"internal_ref": "ref-001",
					},
					map[string]interface{}{
						"item_id":      "i2",
						"price":        200,
						"internal_ref": "ref-002",
					},
				},
				"internal_ref": "order-ref",
			},
		},
	}

	result := f.Filter(data, []string{"internal_ref"})
	m := result.(map[string]interface{})
	orders := m["orders"].([]interface{})
	order := orders[0].(map[string]interface{})

	if _, exists := order["internal_ref"]; exists {
		t.Error("order internal_ref should be removed")
	}
	if order["order_id"] != "o1" {
		t.Errorf("order_id should be preserved, got %v", order["order_id"])
	}

	items := order["items"].([]interface{})
	for i, item := range items {
		itemMap := item.(map[string]interface{})
		if _, exists := itemMap["internal_ref"]; exists {
			t.Errorf("item[%d] internal_ref should be removed", i)
		}
	}
}

func TestFilter_MapSliceType(t *testing.T) {
	f := NewFieldFilter()
	// Test with []map[string]interface{} type directly
	data := []map[string]interface{}{
		{"name": "Alice", "password": "secret1"},
		{"name": "Bob", "password": "secret2"},
	}

	result := f.Filter(data, []string{"password"})
	slice, ok := result.([]map[string]interface{})
	if !ok {
		t.Fatalf("expected []map[string]interface{}, got %T", result)
	}

	for i, item := range slice {
		if _, exists := item["password"]; exists {
			t.Errorf("item[%d] password should be removed", i)
		}
		if item["name"] == nil {
			t.Errorf("item[%d] name should be preserved", i)
		}
	}
}

func TestFilter_NonMapData(t *testing.T) {
	f := NewFieldFilter()

	// Scalar values should be returned as-is
	result := f.Filter("hello", []string{"password"})
	if result != "hello" {
		t.Errorf("scalar value should be returned as-is, got %v", result)
	}

	result = f.Filter(42, []string{"password"})
	if result != 42 {
		t.Errorf("numeric value should be returned as-is, got %v", result)
	}
}

func TestFilter_EmptyMap(t *testing.T) {
	f := NewFieldFilter()
	data := map[string]interface{}{}

	result := f.Filter(data, []string{"password"})
	m, ok := result.(map[string]interface{})
	if !ok {
		t.Fatalf("expected map[string]interface{}, got %T", result)
	}
	if len(m) != 0 {
		t.Fatalf("expected empty map, got %v", m)
	}
}

func TestFilter_WhitespaceInRestrictedFields(t *testing.T) {
	f := NewFieldFilter()
	data := map[string]interface{}{
		"name":     "Alice",
		"password": "secret",
	}

	// Whitespace around field names should be trimmed
	result := f.Filter(data, []string{" password "})
	m := result.(map[string]interface{})

	if _, exists := m["password"]; exists {
		t.Error("password field should be removed even with whitespace in restricted list")
	}
}

func TestFilter_EmptyStringInRestrictedFields(t *testing.T) {
	f := NewFieldFilter()
	data := map[string]interface{}{
		"name":     "Alice",
		"password": "secret",
	}

	// Empty strings in restricted fields should be ignored
	result := f.Filter(data, []string{"", "password", "  "})
	m := result.(map[string]interface{})

	if _, exists := m["password"]; exists {
		t.Error("password field should be removed")
	}
	if m["name"] != "Alice" {
		t.Errorf("name should be preserved, got %v", m["name"])
	}
}

func filterTestContains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
