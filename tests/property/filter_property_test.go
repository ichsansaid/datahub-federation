package property

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/datahub-federation/datahub-federation/internal/federation/usecase"
	"pgregory.net/rapid"
)

// **Validates: Requirements 6.1, 6.2, 6.3, 6.5**
//
// Property 14: Field Masking Invariant
// FOR ALL responses processed by the Field_Filter, the output SHALL NOT contain
// any field listed in the view's restricted fields configuration (invariant property).
// The output SHALL be valid JSON and SHALL NOT contain null placeholders for removed fields.

// --- Generators ---

// filterFieldNames is a pool of realistic field names for filter property tests.
var filterFieldNames = []string{
	"id", "name", "email", "password", "ssn", "token",
	"secret", "phone", "address", "salary", "credit_card",
	"dob", "status", "role", "age", "score", "ref_id",
	"internal_code", "api_key", "session_id",
}

// genFilterFieldName generates a random field name from a pool of realistic names.
func genFilterFieldName(t *rapid.T, label string) string {
	idx := rapid.IntRange(0, len(filterFieldNames)-1).Draw(t, label)
	return filterFieldNames[idx]
}

// genFilterScalarValue generates a random scalar value (string, int, float, bool).
func genFilterScalarValue(t *rapid.T, label string) interface{} {
	kind := rapid.IntRange(0, 3).Draw(t, label+"_kind")
	switch kind {
	case 0:
		return rapid.StringMatching(`[a-zA-Z0-9]{1,12}`).Draw(t, label+"_str")
	case 1:
		return rapid.IntRange(0, 10000).Draw(t, label+"_int")
	case 2:
		return rapid.Float64Range(-1000.0, 1000.0).Draw(t, label+"_float")
	default:
		return rapid.Bool().Draw(t, label+"_bool")
	}
}

// genFilterFlatMap generates a random flat map with 2-8 fields.
func genFilterFlatMap(t *rapid.T, label string) map[string]interface{} {
	numFields := rapid.IntRange(2, 8).Draw(t, label+"_numFields")
	m := make(map[string]interface{}, numFields)
	for i := 0; i < numFields; i++ {
		fieldName := genFilterFieldName(t, fmt.Sprintf("%s_field_%d", label, i))
		m[fieldName] = genFilterScalarValue(t, fmt.Sprintf("%s_val_%d", label, i))
	}
	return m
}

// genFilterNestedData generates a random nested data structure (map with possible nested maps and arrays).
// maxDepth controls the maximum nesting depth.
func genFilterNestedData(t *rapid.T, label string, maxDepth int) interface{} {
	if maxDepth <= 0 {
		return genFilterFlatMap(t, label)
	}

	m := make(map[string]interface{})
	numFields := rapid.IntRange(2, 6).Draw(t, label+"_numFields")

	for i := 0; i < numFields; i++ {
		fieldName := genFilterFieldName(t, fmt.Sprintf("%s_field_%d", label, i))
		valueType := rapid.IntRange(0, 2).Draw(t, fmt.Sprintf("%s_vtype_%d", label, i))

		switch valueType {
		case 0:
			// Scalar value
			m[fieldName] = genFilterScalarValue(t, fmt.Sprintf("%s_scalar_%d", label, i))
		case 1:
			// Nested map
			m[fieldName] = genFilterNestedData(t, fmt.Sprintf("%s_nested_%d", label, i), maxDepth-1)
		case 2:
			// Array of objects
			numItems := rapid.IntRange(1, 3).Draw(t, fmt.Sprintf("%s_arrLen_%d", label, i))
			items := make([]interface{}, numItems)
			for j := 0; j < numItems; j++ {
				items[j] = genFilterFlatMap(t, fmt.Sprintf("%s_arrItem_%d_%d", label, i, j))
			}
			m[fieldName] = items
		}
	}

	return m
}

// genFilterRestrictedFields generates a random subset of field names to restrict.
func genFilterRestrictedFields(t *rapid.T, label string) []string {
	numRestricted := rapid.IntRange(1, 5).Draw(t, label+"_numRestricted")
	restricted := make([]string, numRestricted)
	for i := 0; i < numRestricted; i++ {
		restricted[i] = genFilterFieldName(t, fmt.Sprintf("%s_restricted_%d", label, i))
	}
	return restricted
}

// --- Helper functions ---

// containsRestrictedField recursively checks if any restricted field name appears as a key
// in the data structure.
func containsRestrictedField(data interface{}, restricted map[string]bool) (string, bool) {
	switch v := data.(type) {
	case map[string]interface{}:
		for key, val := range v {
			if restricted[key] {
				return key, true
			}
			if found, ok := containsRestrictedField(val, restricted); ok {
				return found, true
			}
		}
	case []interface{}:
		for _, item := range v {
			if found, ok := containsRestrictedField(item, restricted); ok {
				return found, true
			}
		}
	case []map[string]interface{}:
		for _, item := range v {
			for key, val := range item {
				if restricted[key] {
					return key, true
				}
				if found, ok := containsRestrictedField(val, restricted); ok {
					return found, true
				}
			}
		}
	}
	return "", false
}

// containsNullValue recursively checks if any value in the data structure is nil/null.
func containsNullValue(data interface{}) bool {
	switch v := data.(type) {
	case map[string]interface{}:
		for _, val := range v {
			if val == nil {
				return true
			}
			if containsNullValue(val) {
				return true
			}
		}
	case []interface{}:
		for _, item := range v {
			if item == nil {
				return true
			}
			if containsNullValue(item) {
				return true
			}
		}
	}
	return false
}

// --- Property 14: Field Masking Invariant ---

// TestProperty14_FieldMaskingInvariant_NoRestrictedFieldInOutput verifies that
// for any JSON response and any set of restricted field names, the Field Filter output
// contains zero occurrences of any restricted field name as a key at any nesting level.
func TestProperty14_FieldMaskingInvariant_NoRestrictedFieldInOutput(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate random nested data structure
		depth := rapid.IntRange(1, 3).Draw(t, "depth")
		data := genFilterNestedData(t, "data", depth)

		// Generate random restricted fields
		restrictedFields := genFilterRestrictedFields(t, "restricted")

		// Apply field filter
		filter := usecase.NewFieldFilter()
		result := filter.Filter(data, restrictedFields)

		// Build restricted set for checking
		restrictedSet := make(map[string]bool)
		for _, f := range restrictedFields {
			restrictedSet[f] = true
		}

		// Property: output SHALL NOT contain any restricted field name as a key
		if found, exists := containsRestrictedField(result, restrictedSet); exists {
			t.Fatalf("restricted field %q found in output after filtering with restricted=%v",
				found, restrictedFields)
		}
	})
}

// TestProperty14_FieldMaskingInvariant_ValidJSON verifies that the Field Filter output
// is always valid JSON.
func TestProperty14_FieldMaskingInvariant_ValidJSON(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate random nested data structure
		depth := rapid.IntRange(1, 3).Draw(t, "depth")
		data := genFilterNestedData(t, "data", depth)

		// Generate random restricted fields
		restrictedFields := genFilterRestrictedFields(t, "restricted")

		// Apply field filter
		filter := usecase.NewFieldFilter()
		result := filter.Filter(data, restrictedFields)

		// Property: output SHALL be valid JSON
		jsonBytes, err := json.Marshal(result)
		if err != nil {
			t.Fatalf("filtered result is not valid JSON: %v", err)
		}

		// Verify it can be deserialized back
		var parsed interface{}
		if err := json.Unmarshal(jsonBytes, &parsed); err != nil {
			t.Fatalf("filtered JSON cannot be parsed back: %v", err)
		}
	})
}

// TestProperty14_FieldMaskingInvariant_NoNullPlaceholders verifies that the Field Filter
// does not leave null placeholders for removed fields.
func TestProperty14_FieldMaskingInvariant_NoNullPlaceholders(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate random nested data structure (no nil values in input)
		depth := rapid.IntRange(1, 3).Draw(t, "depth")
		data := genFilterNestedData(t, "data", depth)

		// Generate random restricted fields
		restrictedFields := genFilterRestrictedFields(t, "restricted")

		// Apply field filter
		filter := usecase.NewFieldFilter()
		result := filter.Filter(data, restrictedFields)

		// Property: output SHALL NOT contain null placeholders for removed fields
		if containsNullValue(result) {
			t.Fatalf("filtered result contains null values (null placeholders for removed fields)")
		}
	})
}

// TestProperty14_FieldMaskingInvariant_ArraysOfObjects verifies that restricted fields
// are removed from all objects within arrays at any nesting level.
func TestProperty14_FieldMaskingInvariant_ArraysOfObjects(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate data with arrays of objects
		numEntities := rapid.IntRange(1, 4).Draw(t, "numEntities")
		data := make(map[string]interface{})

		for i := 0; i < numEntities; i++ {
			entityName := genFilterFieldName(t, fmt.Sprintf("entity_%d", i))
			numRecords := rapid.IntRange(1, 5).Draw(t, fmt.Sprintf("numRecords_%d", i))
			records := make([]interface{}, numRecords)
			for j := 0; j < numRecords; j++ {
				records[j] = genFilterFlatMap(t, fmt.Sprintf("record_%d_%d", i, j))
			}
			data[entityName] = records
		}

		// Generate random restricted fields
		restrictedFields := genFilterRestrictedFields(t, "restricted")

		// Apply field filter
		filter := usecase.NewFieldFilter()
		result := filter.Filter(data, restrictedFields)

		// Build restricted set for checking
		restrictedSet := make(map[string]bool)
		for _, f := range restrictedFields {
			restrictedSet[f] = true
		}

		// Property: no restricted field appears in any object within any array
		if found, exists := containsRestrictedField(result, restrictedSet); exists {
			t.Fatalf("restricted field %q found in array objects after filtering", found)
		}

		// Property: result is valid JSON
		jsonBytes, err := json.Marshal(result)
		if err != nil {
			t.Fatalf("filtered result is not valid JSON: %v", err)
		}
		if len(jsonBytes) == 0 {
			t.Fatal("filtered result produced empty JSON")
		}
	})
}
