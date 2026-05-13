package usecase

import (
	"fmt"

	"github.com/datahub-federation/datahub-federation/internal/federation/domain"
)

// DynamicTransformer resolves entity relationships and transforms bundle responses
// according to the specified transform mode (flatten or template).
type DynamicTransformer struct {
	relations      []domain.IntraRelation
	crossRelations []domain.CrossRelation
	warnings       []string
}

// NewDynamicTransformer creates a new DynamicTransformer with the given relation declarations.
func NewDynamicTransformer(relations []domain.IntraRelation, crossRelations []domain.CrossRelation) *DynamicTransformer {
	return &DynamicTransformer{
		relations:      relations,
		crossRelations: crossRelations,
	}
}

// Transform applies the specified transformation mode to the bundle response data.
//
// If mode is "flatten": returns data.Entities as-is (identity transformation).
// If mode is "template": recursively builds a nested structure based on the template.
//
// Returns the transformed data and a list of warnings encountered during transformation.
func (t *DynamicTransformer) Transform(
	mode domain.TransformMode,
	data *domain.BundleResponse,
	template *domain.ResponseTemplate,
) (interface{}, []string) {
	// Reset warnings for each transformation
	t.warnings = nil

	if data == nil {
		return nil, t.warnings
	}

	switch mode {
	case domain.TransformFlatten:
		return t.transformFlatten(data), t.warnings
	case domain.TransformTemplate:
		return t.transformTemplate(data, template), t.warnings
	default:
		t.addWarning("unknown transform mode %q, falling back to flatten", string(mode))
		return t.transformFlatten(data), t.warnings
	}
}

// transformFlatten returns the bundle entities as-is (identity transformation).
func (t *DynamicTransformer) transformFlatten(data *domain.BundleResponse) interface{} {
	return data.Entities
}

// transformTemplate recursively builds a nested structure based on the response template.
func (t *DynamicTransformer) transformTemplate(
	data *domain.BundleResponse,
	template *domain.ResponseTemplate,
) interface{} {
	if template == nil {
		t.addWarning("template is nil, falling back to flatten")
		return t.transformFlatten(data)
	}

	rootEntity := template.Root.Entity
	rootRecords, exists := data.Entities[rootEntity]
	if !exists || len(rootRecords) == 0 {
		t.addWarning("root entity %q not found in bundle response, omitting", rootEntity)
		return []map[string]interface{}{}
	}

	// Build the nested structure starting from root
	result := make([]map[string]interface{}, 0, len(rootRecords))
	for _, record := range rootRecords {
		nested := t.buildNestedRecord(record, template.Root.Children, data)
		result = append(result, nested)
	}

	return result
}

// buildNestedRecord creates a copy of the parent record and attaches nested children
// based on the template's children nodes and join keys.
func (t *DynamicTransformer) buildNestedRecord(
	parentRecord map[string]interface{},
	children []domain.TemplateNode,
	data *domain.BundleResponse,
) map[string]interface{} {
	// Copy the parent record
	result := copyRecord(parentRecord)

	for _, childNode := range children {
		childEntity := childNode.Entity
		childRecords, exists := data.Entities[childEntity]
		if !exists {
			t.addWarning("entity %q referenced in template not found in bundle response, omitting level", childEntity)
			continue
		}

		if len(childNode.JoinOn) == 0 {
			t.addWarning("no join keys specified for entity %q, omitting level", childEntity)
			continue
		}

		// Validate join keys exist in parent record
		if !t.validateJoinKeys(parentRecord, childNode.JoinOn, childEntity) {
			continue
		}

		// Find matching child records using join keys (supports composite keys)
		matchedChildren := t.findMatchingChildren(parentRecord, childRecords, childNode.JoinOn, childEntity)

		// Recursively nest children of matched records
		nestedChildren := make([]map[string]interface{}, 0, len(matchedChildren))
		for _, childRecord := range matchedChildren {
			nested := t.buildNestedRecord(childRecord, childNode.Children, data)
			nestedChildren = append(nestedChildren, nested)
		}

		// Handle dangling references: if parent has join field values but no children match
		if len(nestedChildren) == 0 && len(childRecords) > 0 {
			t.addWarning("dangling reference: parent record has join field values for entity %q but no matching children found", childEntity)
		}

		result[childEntity] = nestedChildren
	}

	return result
}

// validateJoinKeys checks that the parent record contains the required join key fields.
// Returns true if all parent fields exist, false otherwise (with a warning logged).
func (t *DynamicTransformer) validateJoinKeys(
	parentRecord map[string]interface{},
	joinKeys []domain.JoinKey,
	childEntity string,
) bool {
	for _, jk := range joinKeys {
		if _, exists := parentRecord[jk.ParentField]; !exists {
			t.addWarning("join key parent field %q not found in parent record for entity %q, omitting level", jk.ParentField, childEntity)
			return false
		}
	}
	return true
}

// findMatchingChildren finds child records that match the parent record based on join keys.
// Supports composite keys (multiple JoinOn fields must all match).
func (t *DynamicTransformer) findMatchingChildren(
	parentRecord map[string]interface{},
	childRecords []map[string]interface{},
	joinKeys []domain.JoinKey,
	childEntity string,
) []map[string]interface{} {
	var matched []map[string]interface{}

	for _, childRecord := range childRecords {
		if t.matchesAllJoinKeys(parentRecord, childRecord, joinKeys) {
			matched = append(matched, childRecord)
		}
	}

	return matched
}

// matchesAllJoinKeys checks if a child record matches the parent record on all join keys.
// For composite keys, ALL join key pairs must match.
func (t *DynamicTransformer) matchesAllJoinKeys(
	parentRecord map[string]interface{},
	childRecord map[string]interface{},
	joinKeys []domain.JoinKey,
) bool {
	for _, jk := range joinKeys {
		parentVal, parentExists := parentRecord[jk.ParentField]
		childVal, childExists := childRecord[jk.ChildField]

		if !parentExists || !childExists {
			return false
		}

		if !valuesEqual(parentVal, childVal) {
			return false
		}
	}
	return true
}

// ResolveIntraRelations resolves intra-service relationships in the bundle data.
// This enriches the bundle by ensuring related entities can be joined via their declared relations.
// Returns the resolved relations as join key mappings.
func (t *DynamicTransformer) ResolveIntraRelations(data *domain.BundleResponse) []domain.JoinKey {
	var resolvedKeys []domain.JoinKey

	for _, rel := range t.relations {
		sourceRecords, sourceExists := data.Entities[rel.SourceEntity]
		targetRecords, targetExists := data.Entities[rel.TargetEntity]

		if !sourceExists || !targetExists {
			t.addWarning("intra-relation: entity %q or %q not found in bundle", rel.SourceEntity, rel.TargetEntity)
			continue
		}

		// Verify that the relation fields exist in at least one record
		if len(sourceRecords) > 0 {
			if _, exists := sourceRecords[0][rel.SourceField]; !exists {
				t.addWarning("intra-relation: field %q not found in entity %q", rel.SourceField, rel.SourceEntity)
				continue
			}
		}
		if len(targetRecords) > 0 {
			if _, exists := targetRecords[0][rel.TargetField]; !exists {
				t.addWarning("intra-relation: field %q not found in entity %q", rel.TargetField, rel.TargetEntity)
				continue
			}
		}

		resolvedKeys = append(resolvedKeys, domain.JoinKey{
			ParentField: rel.SourceField,
			ChildField:  rel.TargetField,
		})
	}

	return resolvedKeys
}

// ResolveCrossRelations resolves cross-service relationships in the bundle data.
// Returns the resolved relations as join key mappings.
func (t *DynamicTransformer) ResolveCrossRelations(data *domain.BundleResponse) []domain.JoinKey {
	var resolvedKeys []domain.JoinKey

	for _, rel := range t.crossRelations {
		sourceRecords, sourceExists := data.Entities[rel.SourceEntity]
		targetRecords, targetExists := data.Entities[rel.TargetEntity]

		if !sourceExists || !targetExists {
			t.addWarning("cross-relation: entity %q or %q not found in bundle", rel.SourceEntity, rel.TargetEntity)
			continue
		}

		// Verify that the relation fields exist in at least one record
		if len(sourceRecords) > 0 {
			if _, exists := sourceRecords[0][rel.SourceField]; !exists {
				t.addWarning("cross-relation: field %q not found in entity %q", rel.SourceField, rel.SourceEntity)
				continue
			}
		}
		if len(targetRecords) > 0 {
			if _, exists := targetRecords[0][rel.TargetField]; !exists {
				t.addWarning("cross-relation: field %q not found in entity %q", rel.TargetField, rel.TargetEntity)
				continue
			}
		}

		resolvedKeys = append(resolvedKeys, domain.JoinKey{
			ParentField: rel.SourceField,
			ChildField:  rel.TargetField,
		})
	}

	return resolvedKeys
}

// Warnings returns the accumulated warnings from the last Transform call.
func (t *DynamicTransformer) Warnings() []string {
	return t.warnings
}

// addWarning appends a formatted warning message.
func (t *DynamicTransformer) addWarning(format string, args ...interface{}) {
	t.warnings = append(t.warnings, fmt.Sprintf(format, args...))
}

// copyRecord creates a shallow copy of a record map.
func copyRecord(record map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{}, len(record))
	for k, v := range record {
		result[k] = v
	}
	return result
}

// valuesEqual compares two interface{} values for equality.
// Handles common types: string, int, int64, float64, and falls back to fmt.Sprintf comparison.
func valuesEqual(a, b interface{}) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}

	// Fast path: direct comparison for same types
	switch av := a.(type) {
	case string:
		if bv, ok := b.(string); ok {
			return av == bv
		}
	case int:
		if bv, ok := b.(int); ok {
			return av == bv
		}
		// Handle int vs float64 (common in JSON)
		if bv, ok := b.(float64); ok {
			return float64(av) == bv
		}
	case int64:
		if bv, ok := b.(int64); ok {
			return av == bv
		}
		if bv, ok := b.(float64); ok {
			return float64(av) == bv
		}
	case float64:
		if bv, ok := b.(float64); ok {
			return av == bv
		}
		if bv, ok := b.(int); ok {
			return av == float64(bv)
		}
		if bv, ok := b.(int64); ok {
			return av == float64(bv)
		}
	case bool:
		if bv, ok := b.(bool); ok {
			return av == bv
		}
	}

	// Fallback: string representation comparison
	return fmt.Sprintf("%v", a) == fmt.Sprintf("%v", b)
}
