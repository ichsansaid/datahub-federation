package generators

import (
	"fmt"

	"pgregory.net/rapid"
)

// BundleResponseConfig holds generated bundle response data.
type BundleResponseConfig struct {
	Entities map[string][]map[string]interface{}
}

// GenFieldValue generates a random field value (string, int, or float64).
func GenFieldValue(t *rapid.T, label string) interface{} {
	valueType := rapid.IntRange(0, 2).Draw(t, label+"_valType")
	switch valueType {
	case 0:
		return rapid.StringMatching(`[a-z0-9]{1,10}`).Draw(t, label+"_str")
	case 1:
		return rapid.IntRange(1, 10000).Draw(t, label+"_int")
	default:
		return rapid.Float64Range(0.01, 9999.99).Draw(t, label+"_float")
	}
}

// GenRecord generates a random record (map[string]interface{}) with the given field names.
func GenRecord(t *rapid.T, fields []string, label string) map[string]interface{} {
	record := make(map[string]interface{}, len(fields))
	for i, f := range fields {
		record[f] = GenFieldValue(t, fmt.Sprintf("%s_f%d", label, i))
	}
	return record
}

// GenBundleResponse generates a random BundleResponseConfig with 1-4 entities,
// each having 1-5 records with 2-5 fields.
func GenBundleResponse(t *rapid.T) BundleResponseConfig {
	numEntities := rapid.IntRange(1, 4).Draw(t, "numEntities")
	entities := make(map[string][]map[string]interface{}, numEntities)
	usedNames := map[string]bool{}

	for i := 0; i < numEntities; i++ {
		// Generate unique entity name
		var name string
		for {
			name = GenEntityName(t, fmt.Sprintf("bundle_entity_%d", i))
			if !usedNames[name] {
				usedNames[name] = true
				break
			}
		}

		// Generate field names for this entity
		numFields := rapid.IntRange(2, 5).Draw(t, fmt.Sprintf("numFields_%d", i))
		fieldNames := make([]string, numFields)
		fieldNames[0] = name + "_id" // always have an ID-like field
		usedFieldNames := map[string]bool{fieldNames[0]: true}
		for j := 1; j < numFields; j++ {
			for {
				fn := GenFieldName(t, fmt.Sprintf("bundle_field_%d_%d", i, j))
				if !usedFieldNames[fn] {
					usedFieldNames[fn] = true
					fieldNames[j] = fn
					break
				}
			}
		}

		// Generate records
		numRecords := rapid.IntRange(1, 5).Draw(t, fmt.Sprintf("numRecords_%d", i))
		records := make([]map[string]interface{}, numRecords)
		for r := 0; r < numRecords; r++ {
			records[r] = GenRecord(t, fieldNames, fmt.Sprintf("bundle_rec_%d_%d", i, r))
		}
		entities[name] = records
	}

	return BundleResponseConfig{Entities: entities}
}

// GenBundleWithRelation generates a bundle with parent/child entities sharing a
// join field with matching values. Returns the bundle config, parent entity name,
// child entity name, and the join field name.
func GenBundleWithRelation(t *rapid.T) (bundle BundleResponseConfig, parentEntity, childEntity, joinField string) {
	parentEntity = "parent_" + rapid.StringMatching(`[a-z]{3,6}`).Draw(t, "parentName")
	childEntity = "child_" + rapid.StringMatching(`[a-z]{3,6}`).Draw(t, "childName")
	joinField = rapid.StringMatching(`[a-z]{2,6}`).Draw(t, "joinFieldBase") + "_id"

	numParents := rapid.IntRange(1, 5).Draw(t, "numParents")
	numChildrenPerParent := rapid.IntRange(0, 4).Draw(t, "numChildrenPerParent")

	parentRecords := make([]map[string]interface{}, numParents)
	var childRecords []map[string]interface{}

	for i := 0; i < numParents; i++ {
		joinVal := fmt.Sprintf("jv_%d", i)
		parentRecords[i] = map[string]interface{}{
			joinField:    joinVal,
			"parent_id":  fmt.Sprintf("p_%d", i),
			"extra_data": GenFieldValue(t, fmt.Sprintf("parent_extra_%d", i)),
		}

		for j := 0; j < numChildrenPerParent; j++ {
			childRecords = append(childRecords, map[string]interface{}{
				joinField:    joinVal,
				"child_id":   fmt.Sprintf("c_%d_%d", i, j),
				"child_data": GenFieldValue(t, fmt.Sprintf("child_data_%d_%d", i, j)),
			})
		}
	}

	// Optionally add orphan children (dangling references)
	numOrphans := rapid.IntRange(0, 3).Draw(t, "numOrphans")
	for i := 0; i < numOrphans; i++ {
		childRecords = append(childRecords, map[string]interface{}{
			joinField:    fmt.Sprintf("orphan_%d", i),
			"child_id":   fmt.Sprintf("orphan_c_%d", i),
			"child_data": "orphan_value",
		})
	}

	bundle = BundleResponseConfig{
		Entities: map[string][]map[string]interface{}{
			parentEntity: parentRecords,
			childEntity:  childRecords,
		},
	}

	return bundle, parentEntity, childEntity, joinField
}

// GenBundleWithCompositeRelation generates a bundle with parent/child entities
// sharing composite (multi-field) join keys. Returns the bundle, entity names,
// and the join field names.
func GenBundleWithCompositeRelation(t *rapid.T) (bundle BundleResponseConfig, parentEntity, childEntity string, joinFields []string) {
	parentEntity = "comp_parent_" + rapid.StringMatching(`[a-z]{2,4}`).Draw(t, "compParentName")
	childEntity = "comp_child_" + rapid.StringMatching(`[a-z]{2,4}`).Draw(t, "compChildName")

	numKeys := rapid.IntRange(2, 3).Draw(t, "numCompositeKeys")
	joinFields = make([]string, numKeys)
	for i := 0; i < numKeys; i++ {
		joinFields[i] = fmt.Sprintf("key_%c", 'a'+i)
	}

	numParents := rapid.IntRange(1, 4).Draw(t, "compNumParents")
	numChildrenPerParent := rapid.IntRange(0, 3).Draw(t, "compNumChildren")

	parentRecords := make([]map[string]interface{}, numParents)
	var childRecords []map[string]interface{}

	for i := 0; i < numParents; i++ {
		parentRec := map[string]interface{}{
			"parent_id": fmt.Sprintf("p_%d", i),
			"data":      GenFieldValue(t, fmt.Sprintf("comp_parent_data_%d", i)),
		}
		for k, jf := range joinFields {
			parentRec[jf] = fmt.Sprintf("%s_%d_%d", jf, i, k)
		}
		parentRecords[i] = parentRec

		for j := 0; j < numChildrenPerParent; j++ {
			childRec := map[string]interface{}{
				"child_id":   fmt.Sprintf("c_%d_%d", i, j),
				"child_data": GenFieldValue(t, fmt.Sprintf("comp_child_data_%d_%d", i, j)),
			}
			// Match all join fields to parent
			for k, jf := range joinFields {
				childRec[jf] = fmt.Sprintf("%s_%d_%d", jf, i, k)
			}
			childRecords = append(childRecords, childRec)
		}
	}

	// Add partial-match children (match some keys but not all)
	numPartial := rapid.IntRange(0, 2).Draw(t, "numPartialMatch")
	for i := 0; i < numPartial; i++ {
		childRec := map[string]interface{}{
			"child_id":   fmt.Sprintf("partial_%d", i),
			"child_data": "partial_match",
		}
		// Match first key to first parent, but mismatch others
		childRec[joinFields[0]] = fmt.Sprintf("%s_%d_%d", joinFields[0], 0, 0)
		for k := 1; k < len(joinFields); k++ {
			childRec[joinFields[k]] = fmt.Sprintf("mismatch_%d_%d", i, k)
		}
		childRecords = append(childRecords, childRec)
	}

	bundle = BundleResponseConfig{
		Entities: map[string][]map[string]interface{}{
			parentEntity: parentRecords,
			childEntity:  childRecords,
		},
	}

	return bundle, parentEntity, childEntity, joinFields
}

// GenEmptyBundle generates a BundleResponseConfig with no entities.
func GenEmptyBundle() BundleResponseConfig {
	return BundleResponseConfig{
		Entities: make(map[string][]map[string]interface{}),
	}
}

// GenBundleWithEmptyEntities generates a bundle where entities exist but have
// zero records.
func GenBundleWithEmptyEntities(t *rapid.T) BundleResponseConfig {
	numEntities := rapid.IntRange(1, 3).Draw(t, "numEmptyEntities")
	entities := make(map[string][]map[string]interface{}, numEntities)

	for i := 0; i < numEntities; i++ {
		name := GenEntityName(t, fmt.Sprintf("empty_entity_%d", i))
		entities[name] = []map[string]interface{}{}
	}

	return BundleResponseConfig{Entities: entities}
}
