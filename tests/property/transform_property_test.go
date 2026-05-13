package property

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/datahub-federation/datahub-federation/internal/federation/domain"
	"github.com/datahub-federation/datahub-federation/internal/federation/usecase"
	"pgregory.net/rapid"
)

// **Validates: Requirements 4.1, 4.2, 4.3, 4.4, 5.1, 5.2, 5.3, 5.4, 5.5**
//
// Property 9: Intra-Service Relation Resolution
// Property 10: Cross-Service Relation Resolution
// Property 11: Flatten Transformation Identity
// Property 12: Template Transformation Correctness
// Property 13: Template Graceful Degradation

// --- Generators ---

// entityNames is a fixed pool of entity names for generating bundle responses.
var entityNames = []string{"orders", "customers", "products", "items", "invoices", "payments", "shipments", "reviews"}

// fieldNames is a fixed pool of field names for generating records.
var fieldNames = []string{"id", "name", "amount", "status", "ref_id", "code", "value", "count"}

// genTransformEntityName generates a random entity name from the pool.
func genTransformEntityName(t *rapid.T, label string) string {
	idx := rapid.IntRange(0, len(entityNames)-1).Draw(t, label)
	return entityNames[idx]
}

// genFieldValue generates a random field value (string or int).
func genFieldValue(t *rapid.T, label string) interface{} {
	useString := rapid.Bool().Draw(t, label+"_type")
	if useString {
		return rapid.StringMatching(`[a-z0-9]{1,8}`).Draw(t, label+"_str")
	}
	return rapid.IntRange(1, 1000).Draw(t, label+"_int")
}

// genRecord generates a random record with the given fields and optional fixed values.
func genRecord(t *rapid.T, fields []string, label string) map[string]interface{} {
	record := make(map[string]interface{})
	for i, f := range fields {
		record[f] = genFieldValue(t, fmt.Sprintf("%s_field_%d", label, i))
	}
	return record
}

// genBundleResponse generates a random BundleResponse with 1-4 entities, each with 1-5 records.
func genBundleResponse(t *rapid.T) *domain.BundleResponse {
	numEntities := rapid.IntRange(1, 4).Draw(t, "numEntities")
	entities := make(map[string][]map[string]interface{})

	usedNames := make(map[string]bool)
	for i := 0; i < numEntities; i++ {
		// Pick a unique entity name
		var name string
		for {
			name = genTransformEntityName(t, fmt.Sprintf("entity_%d", i))
			if !usedNames[name] {
				break
			}
			// If collision, just append index
			name = fmt.Sprintf("%s_%d", name, i)
			break
		}
		usedNames[name] = true

		numFields := rapid.IntRange(2, 4).Draw(t, fmt.Sprintf("numFields_%d", i))
		fields := make([]string, numFields)
		fields[0] = name[:len(name)] + "_id" // always have an ID field
		for j := 1; j < numFields; j++ {
			fields[j] = fieldNames[j%len(fieldNames)]
		}

		numRecords := rapid.IntRange(1, 5).Draw(t, fmt.Sprintf("numRecords_%d", i))
		records := make([]map[string]interface{}, numRecords)
		for r := 0; r < numRecords; r++ {
			records[r] = genRecord(t, fields, fmt.Sprintf("entity_%d_rec_%d", i, r))
		}
		entities[name] = records
	}

	return &domain.BundleResponse{Entities: entities}
}

// genBundleWithRelatedEntities generates a bundle with a parent and child entity
// that share a join field with matching values.
func genBundleWithRelatedEntities(t *rapid.T) (*domain.BundleResponse, string, string, string, string) {
	parentEntity := "parent_entity"
	childEntity := "child_entity"
	joinField := "join_id"

	numParents := rapid.IntRange(1, 4).Draw(t, "numParents")
	numChildrenPerParent := rapid.IntRange(0, 3).Draw(t, "numChildrenPerParent")

	parentRecords := make([]map[string]interface{}, numParents)
	var childRecords []map[string]interface{}

	for i := 0; i < numParents; i++ {
		joinVal := fmt.Sprintf("jv_%d", i)
		parentRecords[i] = map[string]interface{}{
			joinField:              joinVal,
			"parent_id":           fmt.Sprintf("p_%d", i),
			"parent_extra_field":  genFieldValue(t, fmt.Sprintf("parent_extra_%d", i)),
		}

		for j := 0; j < numChildrenPerParent; j++ {
			childRecords = append(childRecords, map[string]interface{}{
				joinField:             joinVal,
				"child_id":           fmt.Sprintf("c_%d_%d", i, j),
				"child_extra_field":  genFieldValue(t, fmt.Sprintf("child_extra_%d_%d", i, j)),
			})
		}
	}

	// Add some orphan children (dangling references)
	numOrphans := rapid.IntRange(0, 2).Draw(t, "numOrphans")
	for i := 0; i < numOrphans; i++ {
		childRecords = append(childRecords, map[string]interface{}{
			joinField:             fmt.Sprintf("orphan_%d", i),
			"child_id":           fmt.Sprintf("orphan_c_%d", i),
			"child_extra_field":  "orphan_val",
		})
	}

	bundle := &domain.BundleResponse{
		Entities: map[string][]map[string]interface{}{
			parentEntity: parentRecords,
			childEntity:  childRecords,
		},
	}

	return bundle, parentEntity, childEntity, joinField, joinField
}

// --- Property 9: Intra-Service Relation Resolution ---

// TestProperty9_IntraServiceRelationResolution verifies that for any bundle response
// containing entities with declared intra-service relations, the Dynamic Transformer
// correctly resolves join keys. Entities with dangling references remain in output.
func TestProperty9_IntraServiceRelationResolution(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		bundle, parentEntity, childEntity, parentField, childField := genBundleWithRelatedEntities(t)

		relations := []domain.IntraRelation{
			{
				SourceEntity: parentEntity,
				SourceField:  parentField,
				TargetEntity: childEntity,
				TargetField:  childField,
			},
		}

		transformer := usecase.NewDynamicTransformer(relations, nil)
		resolvedKeys := transformer.ResolveIntraRelations(bundle)

		// Property: relation is resolved when both entities and fields exist
		if len(resolvedKeys) != 1 {
			t.Fatalf("expected 1 resolved intra-relation key, got %d", len(resolvedKeys))
		}

		if resolvedKeys[0].ParentField != parentField || resolvedKeys[0].ChildField != childField {
			t.Fatalf("resolved key mismatch: got parent=%q child=%q, want parent=%q child=%q",
				resolvedKeys[0].ParentField, resolvedKeys[0].ChildField, parentField, childField)
		}

		// Property: template transformation with the relation correctly nests children
		template := &domain.ResponseTemplate{
			Root: domain.TemplateNode{
				Entity: parentEntity,
				Children: []domain.TemplateNode{
					{
						Entity: childEntity,
						JoinOn: []domain.JoinKey{
							{ParentField: parentField, ChildField: childField},
						},
					},
				},
			},
		}

		result, _ := transformer.Transform(domain.TransformTemplate, bundle, template)
		records, ok := result.([]map[string]interface{})
		if !ok {
			t.Fatalf("expected []map[string]interface{}, got %T", result)
		}

		// All parent records should be present
		if len(records) != len(bundle.Entities[parentEntity]) {
			t.Fatalf("expected %d parent records, got %d", len(bundle.Entities[parentEntity]), len(records))
		}

		// For each parent, verify children match on join field
		for _, parentRec := range records {
			children, ok := parentRec[childEntity].([]map[string]interface{})
			if !ok {
				t.Fatalf("expected children to be []map[string]interface{}, got %T", parentRec[childEntity])
			}
			parentJoinVal := parentRec[parentField]
			for _, child := range children {
				if child[childField] != parentJoinVal {
					t.Fatalf("child join field %q=%v does not match parent %q=%v",
						childField, child[childField], parentField, parentJoinVal)
				}
			}
		}
	})
}

// --- Property 10: Cross-Service Relation Resolution ---

// TestProperty10_CrossServiceRelationResolution verifies that for any set of responses
// from multiple API Sources with declared cross-service relations, the Dynamic Transformer
// correctly resolves join keys across services.
func TestProperty10_CrossServiceRelationResolution(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		bundle, parentEntity, childEntity, parentField, childField := genBundleWithRelatedEntities(t)

		crossRelations := []domain.CrossRelation{
			{
				SourceServiceName: "service-a",
				SourceEntity:      parentEntity,
				SourceField:       parentField,
				TargetServiceName: "service-b",
				TargetEntity:      childEntity,
				TargetField:       childField,
			},
		}

		transformer := usecase.NewDynamicTransformer(nil, crossRelations)
		resolvedKeys := transformer.ResolveCrossRelations(bundle)

		// Property: cross-service relation is resolved when both entities and fields exist
		if len(resolvedKeys) != 1 {
			t.Fatalf("expected 1 resolved cross-relation key, got %d", len(resolvedKeys))
		}

		if resolvedKeys[0].ParentField != parentField || resolvedKeys[0].ChildField != childField {
			t.Fatalf("resolved key mismatch: got parent=%q child=%q, want parent=%q child=%q",
				resolvedKeys[0].ParentField, resolvedKeys[0].ChildField, parentField, childField)
		}

		// Property: template transformation with cross-service relation correctly nests
		template := &domain.ResponseTemplate{
			Root: domain.TemplateNode{
				Entity: parentEntity,
				Children: []domain.TemplateNode{
					{
						Entity: childEntity,
						JoinOn: []domain.JoinKey{
							{ParentField: parentField, ChildField: childField},
						},
					},
				},
			},
		}

		result, _ := transformer.Transform(domain.TransformTemplate, bundle, template)
		records, ok := result.([]map[string]interface{})
		if !ok {
			t.Fatalf("expected []map[string]interface{}, got %T", result)
		}

		// All parent records should be present
		if len(records) != len(bundle.Entities[parentEntity]) {
			t.Fatalf("expected %d parent records, got %d", len(bundle.Entities[parentEntity]), len(records))
		}

		// For each parent, verify children match on join field
		for _, parentRec := range records {
			children, ok := parentRec[childEntity].([]map[string]interface{})
			if !ok {
				t.Fatalf("expected children to be []map[string]interface{}, got %T", parentRec[childEntity])
			}
			parentJoinVal := parentRec[parentField]
			for _, child := range children {
				if child[childField] != parentJoinVal {
					t.Fatalf("child join field %q=%v does not match parent %q=%v",
						childField, child[childField], parentField, parentJoinVal)
				}
			}
		}
	})
}

// --- Property 11: Flatten Transformation Identity ---

// TestProperty11_FlattenTransformationIdentity verifies that for any bundle response,
// flatten mode returns the data unchanged (identity transformation).
func TestProperty11_FlattenTransformationIdentity(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		bundle := genBundleResponse(t)

		transformer := usecase.NewDynamicTransformer(nil, nil)
		result, warnings := transformer.Transform(domain.TransformFlatten, bundle, nil)

		// Property: flatten mode produces no warnings
		if len(warnings) != 0 {
			t.Fatalf("expected no warnings for flatten mode, got %v", warnings)
		}

		// Property: result is identical to input entities
		entities, ok := result.(map[string][]map[string]interface{})
		if !ok {
			t.Fatalf("expected map[string][]map[string]interface{}, got %T", result)
		}

		// Same number of entity types
		if len(entities) != len(bundle.Entities) {
			t.Fatalf("expected %d entity types, got %d", len(bundle.Entities), len(entities))
		}

		// Each entity type has same number of records
		for entityName, expectedRecords := range bundle.Entities {
			actualRecords, exists := entities[entityName]
			if !exists {
				t.Fatalf("entity %q missing from flatten result", entityName)
			}
			if len(actualRecords) != len(expectedRecords) {
				t.Fatalf("entity %q: expected %d records, got %d", entityName, len(expectedRecords), len(actualRecords))
			}

			// Each record has same fields and values
			for i, expectedRec := range expectedRecords {
				actualRec := actualRecords[i]
				for field, expectedVal := range expectedRec {
					actualVal, exists := actualRec[field]
					if !exists {
						t.Fatalf("entity %q record %d: field %q missing", entityName, i, field)
					}
					if fmt.Sprintf("%v", actualVal) != fmt.Sprintf("%v", expectedVal) {
						t.Fatalf("entity %q record %d field %q: expected %v, got %v",
							entityName, i, field, expectedVal, actualVal)
					}
				}
			}
		}

		// Property: result is valid JSON
		jsonBytes, err := json.Marshal(result)
		if err != nil {
			t.Fatalf("flatten result is not valid JSON: %v", err)
		}
		if len(jsonBytes) == 0 {
			t.Fatal("flatten result produced empty JSON")
		}
	})
}

// --- Property 12: Template Transformation Correctness ---

// TestProperty12_TemplateTransformationCorrectness verifies that for any bundle response
// with a valid template, template mode produces a nested structure where each child record
// matches its parent via the specified join keys.
func TestProperty12_TemplateTransformationCorrectness(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		bundle, parentEntity, childEntity, parentField, childField := genBundleWithRelatedEntities(t)

		template := &domain.ResponseTemplate{
			Root: domain.TemplateNode{
				Entity: parentEntity,
				Children: []domain.TemplateNode{
					{
						Entity: childEntity,
						JoinOn: []domain.JoinKey{
							{ParentField: parentField, ChildField: childField},
						},
					},
				},
			},
		}

		transformer := usecase.NewDynamicTransformer(nil, nil)
		result, _ := transformer.Transform(domain.TransformTemplate, bundle, template)

		records, ok := result.([]map[string]interface{})
		if !ok {
			t.Fatalf("expected []map[string]interface{}, got %T", result)
		}

		// Property: root entity is at the top level with correct count
		if len(records) != len(bundle.Entities[parentEntity]) {
			t.Fatalf("expected %d root records, got %d", len(bundle.Entities[parentEntity]), len(records))
		}

		// Property: each child record matches its parent via join keys
		allChildRecords := bundle.Entities[childEntity]
		for _, parentRec := range records {
			parentJoinVal := parentRec[parentField]
			children, ok := parentRec[childEntity].([]map[string]interface{})
			if !ok {
				t.Fatalf("expected children to be []map[string]interface{}, got %T", parentRec[childEntity])
			}

			// All children must match the parent's join value
			for _, child := range children {
				if fmt.Sprintf("%v", child[childField]) != fmt.Sprintf("%v", parentJoinVal) {
					t.Fatalf("child %v does not match parent join value %v on field %q",
						child[childField], parentJoinVal, childField)
				}
			}

			// Count expected children from the original bundle
			expectedCount := 0
			for _, cr := range allChildRecords {
				if fmt.Sprintf("%v", cr[childField]) == fmt.Sprintf("%v", parentJoinVal) {
					expectedCount++
				}
			}
			if len(children) != expectedCount {
				t.Fatalf("parent with %v=%v: expected %d children, got %d",
					parentField, parentJoinVal, expectedCount, len(children))
			}
		}

		// Property: result is valid JSON
		jsonBytes, err := json.Marshal(result)
		if err != nil {
			t.Fatalf("template result is not valid JSON: %v", err)
		}
		if len(jsonBytes) == 0 {
			t.Fatal("template result produced empty JSON")
		}
	})
}

// TestProperty12_TemplateCompositeKeyCorrectness verifies template transformation
// with composite (multi-field) join keys.
func TestProperty12_TemplateCompositeKeyCorrectness(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate composite key data
		numParents := rapid.IntRange(1, 4).Draw(t, "numParents")
		joinField1 := "key_a"
		joinField2 := "key_b"

		parentRecords := make([]map[string]interface{}, numParents)
		var childRecords []map[string]interface{}

		for i := 0; i < numParents; i++ {
			keyA := fmt.Sprintf("a_%d", i)
			keyB := fmt.Sprintf("b_%d", i)
			parentRecords[i] = map[string]interface{}{
				joinField1: keyA,
				joinField2: keyB,
				"data":     fmt.Sprintf("parent_%d", i),
			}

			numChildren := rapid.IntRange(0, 3).Draw(t, fmt.Sprintf("numChildren_%d", i))
			for j := 0; j < numChildren; j++ {
				childRecords = append(childRecords, map[string]interface{}{
					joinField1: keyA,
					joinField2: keyB,
					"child_data": fmt.Sprintf("child_%d_%d", i, j),
				})
			}
		}

		// Add records that match only one key (should NOT be joined)
		numPartialMatches := rapid.IntRange(0, 2).Draw(t, "numPartialMatches")
		for i := 0; i < numPartialMatches; i++ {
			childRecords = append(childRecords, map[string]interface{}{
				joinField1: "a_0",                          // matches first parent's key_a
				joinField2: fmt.Sprintf("mismatch_%d", i), // but NOT key_b
				"child_data": "partial_match",
			})
		}

		bundle := &domain.BundleResponse{
			Entities: map[string][]map[string]interface{}{
				"parents":  parentRecords,
				"children": childRecords,
			},
		}

		template := &domain.ResponseTemplate{
			Root: domain.TemplateNode{
				Entity: "parents",
				Children: []domain.TemplateNode{
					{
						Entity: "children",
						JoinOn: []domain.JoinKey{
							{ParentField: joinField1, ChildField: joinField1},
							{ParentField: joinField2, ChildField: joinField2},
						},
					},
				},
			},
		}

		transformer := usecase.NewDynamicTransformer(nil, nil)
		result, _ := transformer.Transform(domain.TransformTemplate, bundle, template)

		records, ok := result.([]map[string]interface{})
		if !ok {
			t.Fatalf("expected []map[string]interface{}, got %T", result)
		}

		// Property: composite key matching requires ALL fields to match
		for _, parentRec := range records {
			parentKeyA := parentRec[joinField1]
			parentKeyB := parentRec[joinField2]
			children, ok := parentRec["children"].([]map[string]interface{})
			if !ok {
				t.Fatalf("expected children to be []map[string]interface{}, got %T", parentRec["children"])
			}

			for _, child := range children {
				if fmt.Sprintf("%v", child[joinField1]) != fmt.Sprintf("%v", parentKeyA) ||
					fmt.Sprintf("%v", child[joinField2]) != fmt.Sprintf("%v", parentKeyB) {
					t.Fatalf("composite key mismatch: parent(%v,%v) child(%v,%v)",
						parentKeyA, parentKeyB, child[joinField1], child[joinField2])
				}
			}
		}
	})
}

// --- Property 13: Template Graceful Degradation ---

// TestProperty13_TemplateGracefulDegradation_MissingEntity verifies that when a template
// references an entity not present in the bundle, the transformer omits that level
// and logs a warning (does not crash or return error).
func TestProperty13_TemplateGracefulDegradation_MissingEntity(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a bundle with only one entity
		entityName := "existing_entity"
		numRecords := rapid.IntRange(1, 5).Draw(t, "numRecords")
		records := make([]map[string]interface{}, numRecords)
		for i := 0; i < numRecords; i++ {
			records[i] = map[string]interface{}{
				"id":   fmt.Sprintf("rec_%d", i),
				"data": genFieldValue(t, fmt.Sprintf("data_%d", i)),
			}
		}

		bundle := &domain.BundleResponse{
			Entities: map[string][]map[string]interface{}{
				entityName: records,
			},
		}

		// Template references a non-existent entity as child
		missingEntity := "missing_" + rapid.StringMatching(`[a-z]{3,8}`).Draw(t, "missingEntity")
		template := &domain.ResponseTemplate{
			Root: domain.TemplateNode{
				Entity: entityName,
				Children: []domain.TemplateNode{
					{
						Entity: missingEntity,
						JoinOn: []domain.JoinKey{
							{ParentField: "id", ChildField: "ref_id"},
						},
					},
				},
			},
		}

		transformer := usecase.NewDynamicTransformer(nil, nil)
		result, warnings := transformer.Transform(domain.TransformTemplate, bundle, template)

		// Property: does not crash, returns valid result
		resultRecords, ok := result.([]map[string]interface{})
		if !ok {
			t.Fatalf("expected []map[string]interface{}, got %T", result)
		}

		// Property: all existing entity records are preserved
		if len(resultRecords) != numRecords {
			t.Fatalf("expected %d records, got %d", numRecords, len(resultRecords))
		}

		// Property: missing entity level is omitted from output
		for i, rec := range resultRecords {
			if _, exists := rec[missingEntity]; exists {
				t.Fatalf("record %d: missing entity %q should be omitted from output", i, missingEntity)
			}
		}

		// Property: a warning is logged about the missing entity
		if len(warnings) == 0 {
			t.Fatal("expected a warning about missing entity, got none")
		}

		// Property: result is valid JSON
		jsonBytes, err := json.Marshal(result)
		if err != nil {
			t.Fatalf("result is not valid JSON: %v", err)
		}
		if len(jsonBytes) == 0 {
			t.Fatal("result produced empty JSON")
		}
	})
}

// TestProperty13_TemplateGracefulDegradation_MissingJoinField verifies that when a template
// references a join field not present in the parent records, the transformer omits that level
// and logs a warning.
func TestProperty13_TemplateGracefulDegradation_MissingJoinField(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		parentEntity := "parents"
		childEntity := "children"

		numParents := rapid.IntRange(1, 4).Draw(t, "numParents")
		parentRecords := make([]map[string]interface{}, numParents)
		for i := 0; i < numParents; i++ {
			parentRecords[i] = map[string]interface{}{
				"parent_id": fmt.Sprintf("p_%d", i),
				"name":      genFieldValue(t, fmt.Sprintf("name_%d", i)),
			}
		}

		childRecords := []map[string]interface{}{
			{"child_id": "c1", "ref_id": "p_0"},
		}

		bundle := &domain.BundleResponse{
			Entities: map[string][]map[string]interface{}{
				parentEntity: parentRecords,
				childEntity:  childRecords,
			},
		}

		// Template uses a join field that doesn't exist in parent records
		missingField := "nonexistent_" + rapid.StringMatching(`[a-z]{3,6}`).Draw(t, "missingField")
		template := &domain.ResponseTemplate{
			Root: domain.TemplateNode{
				Entity: parentEntity,
				Children: []domain.TemplateNode{
					{
						Entity: childEntity,
						JoinOn: []domain.JoinKey{
							{ParentField: missingField, ChildField: "ref_id"},
						},
					},
				},
			},
		}

		transformer := usecase.NewDynamicTransformer(nil, nil)
		result, warnings := transformer.Transform(domain.TransformTemplate, bundle, template)

		// Property: does not crash, returns valid result
		resultRecords, ok := result.([]map[string]interface{})
		if !ok {
			t.Fatalf("expected []map[string]interface{}, got %T", result)
		}

		// Property: parent records are preserved
		if len(resultRecords) != numParents {
			t.Fatalf("expected %d parent records, got %d", numParents, len(resultRecords))
		}

		// Property: child level is omitted when join field is missing
		for i, rec := range resultRecords {
			if _, exists := rec[childEntity]; exists {
				t.Fatalf("record %d: child entity should be omitted when join field is missing", i)
			}
		}

		// Property: a warning is logged about the missing join field
		if len(warnings) == 0 {
			t.Fatal("expected a warning about missing join field, got none")
		}

		// Property: result is valid JSON
		jsonBytes, err := json.Marshal(result)
		if err != nil {
			t.Fatalf("result is not valid JSON: %v", err)
		}
		if len(jsonBytes) == 0 {
			t.Fatal("result produced empty JSON")
		}
	})
}

// TestProperty13_TemplateGracefulDegradation_MissingRootEntity verifies that when a template
// references a root entity not present in the bundle, the transformer returns an empty result
// and logs a warning.
func TestProperty13_TemplateGracefulDegradation_MissingRootEntity(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a bundle with some entities
		bundle := genBundleResponse(t)

		// Template references a root entity that doesn't exist in the bundle
		missingRoot := "nonexistent_root_" + rapid.StringMatching(`[a-z]{3,8}`).Draw(t, "missingRoot")
		template := &domain.ResponseTemplate{
			Root: domain.TemplateNode{
				Entity: missingRoot,
			},
		}

		transformer := usecase.NewDynamicTransformer(nil, nil)
		result, warnings := transformer.Transform(domain.TransformTemplate, bundle, template)

		// Property: does not crash, returns valid result
		resultRecords, ok := result.([]map[string]interface{})
		if !ok {
			t.Fatalf("expected []map[string]interface{}, got %T", result)
		}

		// Property: result is empty when root entity is missing
		if len(resultRecords) != 0 {
			t.Fatalf("expected empty result for missing root entity, got %d records", len(resultRecords))
		}

		// Property: a warning is logged
		if len(warnings) == 0 {
			t.Fatal("expected a warning about missing root entity, got none")
		}

		// Property: result is valid JSON
		jsonBytes, err := json.Marshal(result)
		if err != nil {
			t.Fatalf("result is not valid JSON: %v", err)
		}
		if len(jsonBytes) == 0 {
			t.Fatal("result produced empty JSON")
		}
	})
}
