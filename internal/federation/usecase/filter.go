package usecase

import "strings"

// FieldFilter removes restricted fields from response data at all levels of nesting.
// It supports both qualified ("entity.field") and unqualified ("field") restricted field names.
type FieldFilter struct{}

// NewFieldFilter creates a new FieldFilter instance.
func NewFieldFilter() *FieldFilter {
	return &FieldFilter{}
}

// Filter removes restricted fields from the response data at all levels of nesting.
// restrictedFields is a list of field names to remove (can be qualified "entity.field" or just "field").
// The function handles:
// - Top-level map fields
// - Nested maps within maps
// - Arrays of objects (removes field from each object in the array)
// - Deeply nested structures
//
// Returns the filtered data. If all fields are restricted, returns an empty map.
func (f *FieldFilter) Filter(data interface{}, restrictedFields []string) interface{} {
	if data == nil {
		return map[string]interface{}{}
	}

	if len(restrictedFields) == 0 {
		return data
	}

	// Build a set of restricted field names for O(1) lookup.
	// We store both the full qualified name and the unqualified (field-only) part.
	restricted := buildRestrictedSet(restrictedFields)

	result := f.filterValue(data, restricted)

	// Edge case: if the result is nil (shouldn't happen with our logic), return empty map
	if result == nil {
		return map[string]interface{}{}
	}

	return result
}

// restrictedSet holds both qualified and unqualified field names for efficient lookup.
type restrictedSet struct {
	// unqualified holds bare field names (e.g., "password", "ssn")
	unqualified map[string]struct{}
	// qualified holds entity-qualified field names (e.g., "user.password")
	qualified map[string]struct{}
}

// isRestricted checks if a field name is restricted.
// A field is restricted if it matches an unqualified name or a qualified name.
func (rs *restrictedSet) isRestricted(fieldName string) bool {
	if _, ok := rs.unqualified[fieldName]; ok {
		return true
	}
	if _, ok := rs.qualified[fieldName]; ok {
		return true
	}
	return false
}

// buildRestrictedSet parses restricted field names into a set for O(1) lookup.
// Supports both qualified ("entity.field") and unqualified ("field") names.
func buildRestrictedSet(restrictedFields []string) *restrictedSet {
	rs := &restrictedSet{
		unqualified: make(map[string]struct{}, len(restrictedFields)),
		qualified:   make(map[string]struct{}, len(restrictedFields)),
	}

	for _, field := range restrictedFields {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}

		if strings.Contains(field, ".") {
			// Qualified name: store the full qualified name and also extract the field part
			rs.qualified[field] = struct{}{}
			parts := strings.SplitN(field, ".", 2)
			if len(parts) == 2 && parts[1] != "" {
				rs.unqualified[parts[1]] = struct{}{}
			}
		} else {
			// Unqualified name: just the field name
			rs.unqualified[field] = struct{}{}
		}
	}

	return rs
}

// filterValue recursively filters restricted fields from any value type.
func (f *FieldFilter) filterValue(data interface{}, restricted *restrictedSet) interface{} {
	switch v := data.(type) {
	case map[string]interface{}:
		return f.filterMap(v, restricted)
	case []interface{}:
		return f.filterSlice(v, restricted)
	case []map[string]interface{}:
		return f.filterMapSlice(v, restricted)
	default:
		return data
	}
}

// filterMap removes restricted fields from a map and recursively filters nested values.
func (f *FieldFilter) filterMap(m map[string]interface{}, restricted *restrictedSet) map[string]interface{} {
	result := make(map[string]interface{}, len(m))

	for key, value := range m {
		if restricted.isRestricted(key) {
			continue
		}
		// Recursively filter nested values
		result[key] = f.filterValue(value, restricted)
	}

	return result
}

// filterSlice filters each element in a slice.
func (f *FieldFilter) filterSlice(s []interface{}, restricted *restrictedSet) []interface{} {
	result := make([]interface{}, 0, len(s))

	for _, item := range s {
		filtered := f.filterValue(item, restricted)
		result = append(result, filtered)
	}

	return result
}

// filterMapSlice filters each map in a slice of maps.
func (f *FieldFilter) filterMapSlice(s []map[string]interface{}, restricted *restrictedSet) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(s))

	for _, item := range s {
		filtered := f.filterMap(item, restricted)
		result = append(result, filtered)
	}

	return result
}
