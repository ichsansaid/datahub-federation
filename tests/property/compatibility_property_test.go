package property

import (
	"testing"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"pgregory.net/rapid"
)

// **Validates: Requirements 1.4, 7.2, 7.3, 7.4, 7.5, 7.6**
//
// Property 3: Schema Compatibility Enforcement
//
// For any pair of schemas (old and new) and any compatibility mode:
// - BACKWARD mode SHALL reject if new schema removes fields or changes field types from old schema
// - FORWARD mode SHALL reject if new schema adds required (ID) fields
// - FULL mode SHALL reject if either BACKWARD or FORWARD rules are violated
// - NONE mode SHALL accept any schema change regardless of differences

// --- Generators ---

// genEntityName generates a valid entity name.
func genEntityName(t *rapid.T, label string) string {
	return rapid.StringMatching(`[a-z][a-z0-9_]{2,12}`).Draw(t, label)
}

// genFieldName generates a valid field name.
func genFieldName(t *rapid.T, label string) string {
	return rapid.StringMatching(`[a-z][a-z0-9_]{2,12}`).Draw(t, label)
}

// genFieldType generates a valid field type string.
func genFieldType(t *rapid.T, label string) string {
	types := []string{"string", "int", "float64", "bool", "int64", "uint", "time.Time"}
	idx := rapid.IntRange(0, len(types)-1).Draw(t, label)
	return types[idx]
}

// genDifferentFieldType generates a field type that differs from the given type.
func genDifferentFieldType(t *rapid.T, original string, label string) string {
	types := []string{"string", "int", "float64", "bool", "int64", "uint", "time.Time"}
	for {
		idx := rapid.IntRange(0, len(types)-1).Draw(t, label)
		if types[idx] != original {
			return types[idx]
		}
	}
}

// genFieldSchema generates a random FieldSchema.
func genFieldSchema(t *rapid.T, label string, isID bool) domain.FieldSchema {
	return domain.FieldSchema{
		Name: genFieldName(t, label+"_name"),
		Type: genFieldType(t, label+"_type"),
		IsID: isID,
	}
}

// genBaseEntity generates an entity with at least one ID field and some non-ID fields.
func genBaseEntity(t *rapid.T, label string) domain.EntitySchema {
	entityName := genEntityName(t, label+"_entity")

	// Generate 1 ID field
	idField := genFieldSchema(t, label+"_id", true)

	// Generate 1-4 non-ID fields with unique names
	nonIDCount := rapid.IntRange(1, 4).Draw(t, label+"_nonIDCount")
	fields := []domain.FieldSchema{idField}
	usedNames := map[string]bool{idField.Name: true}

	for i := 0; i < nonIDCount; i++ {
		for {
			f := genFieldSchema(t, label+"_field_"+string(rune('a'+i)), false)
			if !usedNames[f.Name] {
				usedNames[f.Name] = true
				fields = append(fields, f)
				break
			}
		}
	}

	return domain.EntitySchema{
		Name:   entityName,
		Fields: fields,
	}
}

// genSchemaWithEntities generates a SchemaMetadata with 1-3 entities.
func genSchemaWithEntities(t *rapid.T, label string) domain.SchemaMetadata {
	entityCount := rapid.IntRange(1, 3).Draw(t, label+"_entityCount")
	entities := make([]domain.EntitySchema, 0, entityCount)
	usedNames := map[string]bool{}

	for i := 0; i < entityCount; i++ {
		for {
			e := genBaseEntity(t, label+"_e"+string(rune('0'+i)))
			if !usedNames[e.Name] {
				usedNames[e.Name] = true
				entities = append(entities, e)
				break
			}
		}
	}

	return domain.SchemaMetadata{Entities: entities}
}

// --- Property Tests ---

// TestProperty3_BackwardRejectsFieldRemoval verifies that BACKWARD mode rejects
// any schema change that removes a field from an existing entity.
func TestProperty3_BackwardRejectsFieldRemoval(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a base schema with at least one entity that has multiple fields
		oldSchema := genSchemaWithEntities(t, "old")

		// Find an entity with at least 2 fields (1 ID + 1 non-ID) to remove from
		var targetEntityIdx int
		found := false
		for i, e := range oldSchema.Entities {
			if len(e.Fields) >= 2 {
				targetEntityIdx = i
				found = true
				break
			}
		}
		if !found {
			return // skip if no suitable entity
		}

		// Create new schema by removing one non-ID field from the target entity
		newSchema := domain.SchemaMetadata{
			Entities: make([]domain.EntitySchema, len(oldSchema.Entities)),
		}
		copy(newSchema.Entities, oldSchema.Entities)

		targetEntity := oldSchema.Entities[targetEntityIdx]
		// Find a non-ID field to remove
		removeIdx := -1
		for i, f := range targetEntity.Fields {
			if !f.IsID {
				removeIdx = i
				break
			}
		}
		if removeIdx == -1 {
			return // skip if no non-ID field to remove
		}

		// Remove the field
		newFields := make([]domain.FieldSchema, 0, len(targetEntity.Fields)-1)
		for i, f := range targetEntity.Fields {
			if i != removeIdx {
				newFields = append(newFields, f)
			}
		}
		newSchema.Entities[targetEntityIdx] = domain.EntitySchema{
			Name:   targetEntity.Name,
			Fields: newFields,
		}

		// Property: BACKWARD mode must reject field removal
		_, err := domain.CheckCompatibility(domain.CompatBackward, oldSchema, newSchema)
		if err == nil {
			t.Fatalf("BACKWARD mode should reject field removal, but accepted.\nOld: %+v\nNew: %+v",
				oldSchema, newSchema)
		}
	})
}

// TestProperty3_BackwardRejectsTypeChange verifies that BACKWARD mode rejects
// any schema change that changes a field's type.
func TestProperty3_BackwardRejectsTypeChange(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a base schema
		oldSchema := genSchemaWithEntities(t, "old")

		// Pick an entity and a field to change type
		entityIdx := rapid.IntRange(0, len(oldSchema.Entities)-1).Draw(t, "entityIdx")
		entity := oldSchema.Entities[entityIdx]
		if len(entity.Fields) == 0 {
			return
		}
		fieldIdx := rapid.IntRange(0, len(entity.Fields)-1).Draw(t, "fieldIdx")
		originalField := entity.Fields[fieldIdx]

		// Generate a different type
		newType := genDifferentFieldType(t, originalField.Type, "newType")

		// Create new schema with the type change
		newSchema := domain.SchemaMetadata{
			Entities: make([]domain.EntitySchema, len(oldSchema.Entities)),
		}
		copy(newSchema.Entities, oldSchema.Entities)

		newFields := make([]domain.FieldSchema, len(entity.Fields))
		copy(newFields, entity.Fields)
		newFields[fieldIdx] = domain.FieldSchema{
			Name: originalField.Name,
			Type: newType,
			IsID: originalField.IsID,
		}
		newSchema.Entities[entityIdx] = domain.EntitySchema{
			Name:   entity.Name,
			Fields: newFields,
		}

		// Property: BACKWARD mode must reject type changes
		_, err := domain.CheckCompatibility(domain.CompatBackward, oldSchema, newSchema)
		if err == nil {
			t.Fatalf("BACKWARD mode should reject type change (%s -> %s), but accepted.\nOld: %+v\nNew: %+v",
				originalField.Type, newType, oldSchema, newSchema)
		}
	})
}

// TestProperty3_BackwardAllowsNonIDFieldAddition verifies that BACKWARD mode
// accepts schema changes that only add non-ID fields.
func TestProperty3_BackwardAllowsNonIDFieldAddition(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a base schema
		oldSchema := genSchemaWithEntities(t, "old")

		// Pick an entity to add a field to
		entityIdx := rapid.IntRange(0, len(oldSchema.Entities)-1).Draw(t, "entityIdx")
		entity := oldSchema.Entities[entityIdx]

		// Generate a new non-ID field with a unique name
		usedNames := map[string]bool{}
		for _, f := range entity.Fields {
			usedNames[f.Name] = true
		}

		var newField domain.FieldSchema
		for {
			newField = genFieldSchema(t, "newField", false)
			if !usedNames[newField.Name] {
				break
			}
		}

		// Create new schema with the added field
		newSchema := domain.SchemaMetadata{
			Entities: make([]domain.EntitySchema, len(oldSchema.Entities)),
		}
		copy(newSchema.Entities, oldSchema.Entities)

		newFields := make([]domain.FieldSchema, len(entity.Fields)+1)
		copy(newFields, entity.Fields)
		newFields[len(entity.Fields)] = newField
		newSchema.Entities[entityIdx] = domain.EntitySchema{
			Name:   entity.Name,
			Fields: newFields,
		}

		// Property: BACKWARD mode must accept non-ID field additions
		_, err := domain.CheckCompatibility(domain.CompatBackward, oldSchema, newSchema)
		if err != nil {
			t.Fatalf("BACKWARD mode should accept non-ID field addition, but rejected: %v\nOld: %+v\nNew: %+v",
				err, oldSchema, newSchema)
		}
	})
}

// TestProperty3_ForwardRejectsAddedIDField verifies that FORWARD mode rejects
// any schema change that adds a field marked as ID.
func TestProperty3_ForwardRejectsAddedIDField(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a base schema
		oldSchema := genSchemaWithEntities(t, "old")

		// Pick an entity to add an ID field to
		entityIdx := rapid.IntRange(0, len(oldSchema.Entities)-1).Draw(t, "entityIdx")
		entity := oldSchema.Entities[entityIdx]

		// Generate a new ID field with a unique name
		usedNames := map[string]bool{}
		for _, f := range entity.Fields {
			usedNames[f.Name] = true
		}

		var newIDField domain.FieldSchema
		for {
			newIDField = genFieldSchema(t, "newIDField", true)
			if !usedNames[newIDField.Name] {
				break
			}
		}

		// Create new schema with the added ID field
		newSchema := domain.SchemaMetadata{
			Entities: make([]domain.EntitySchema, len(oldSchema.Entities)),
		}
		copy(newSchema.Entities, oldSchema.Entities)

		newFields := make([]domain.FieldSchema, len(entity.Fields)+1)
		copy(newFields, entity.Fields)
		newFields[len(entity.Fields)] = newIDField
		newSchema.Entities[entityIdx] = domain.EntitySchema{
			Name:   entity.Name,
			Fields: newFields,
		}

		// Property: FORWARD mode must reject added ID fields
		_, err := domain.CheckCompatibility(domain.CompatForward, oldSchema, newSchema)
		if err == nil {
			t.Fatalf("FORWARD mode should reject adding ID field, but accepted.\nOld: %+v\nNew: %+v",
				oldSchema, newSchema)
		}
	})
}

// TestProperty3_ForwardAllowsNonIDAdditionAndRemoval verifies that FORWARD mode
// accepts schema changes that only add non-ID fields or remove fields.
func TestProperty3_ForwardAllowsNonIDAdditionAndRemoval(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a base schema
		oldSchema := genSchemaWithEntities(t, "old")

		// Choose whether to add a non-ID field or remove a field
		action := rapid.IntRange(0, 1).Draw(t, "action")

		var newSchema domain.SchemaMetadata

		switch action {
		case 0:
			// Add a non-ID field
			entityIdx := rapid.IntRange(0, len(oldSchema.Entities)-1).Draw(t, "entityIdx")
			entity := oldSchema.Entities[entityIdx]

			usedNames := map[string]bool{}
			for _, f := range entity.Fields {
				usedNames[f.Name] = true
			}

			var newField domain.FieldSchema
			for {
				newField = genFieldSchema(t, "newField", false)
				if !usedNames[newField.Name] {
					break
				}
			}

			newSchema = domain.SchemaMetadata{
				Entities: make([]domain.EntitySchema, len(oldSchema.Entities)),
			}
			copy(newSchema.Entities, oldSchema.Entities)

			newFields := make([]domain.FieldSchema, len(entity.Fields)+1)
			copy(newFields, entity.Fields)
			newFields[len(entity.Fields)] = newField
			newSchema.Entities[entityIdx] = domain.EntitySchema{
				Name:   entity.Name,
				Fields: newFields,
			}

		case 1:
			// Remove a non-ID field (FORWARD allows removals)
			// Find an entity with a removable non-ID field
			var targetEntityIdx int
			found := false
			for i, e := range oldSchema.Entities {
				for _, f := range e.Fields {
					if !f.IsID {
						targetEntityIdx = i
						found = true
						break
					}
				}
				if found {
					break
				}
			}
			if !found {
				return // skip if no non-ID field to remove
			}

			entity := oldSchema.Entities[targetEntityIdx]
			removeIdx := -1
			for i, f := range entity.Fields {
				if !f.IsID {
					removeIdx = i
					break
				}
			}

			newSchema = domain.SchemaMetadata{
				Entities: make([]domain.EntitySchema, len(oldSchema.Entities)),
			}
			copy(newSchema.Entities, oldSchema.Entities)

			newFields := make([]domain.FieldSchema, 0, len(entity.Fields)-1)
			for i, f := range entity.Fields {
				if i != removeIdx {
					newFields = append(newFields, f)
				}
			}
			newSchema.Entities[targetEntityIdx] = domain.EntitySchema{
				Name:   entity.Name,
				Fields: newFields,
			}
		}

		// Property: FORWARD mode must accept non-ID additions and field removals
		_, err := domain.CheckCompatibility(domain.CompatForward, oldSchema, newSchema)
		if err != nil {
			t.Fatalf("FORWARD mode should accept non-ID addition or field removal, but rejected: %v\nOld: %+v\nNew: %+v",
				err, oldSchema, newSchema)
		}
	})
}

// TestProperty3_FullEnforcesBothRules verifies that FULL mode enforces both
// BACKWARD and FORWARD compatibility rules simultaneously.
func TestProperty3_FullEnforcesBothRules(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a base schema
		oldSchema := genSchemaWithEntities(t, "old")

		// Choose a violation type: backward (removal/type change) or forward (add ID)
		violationType := rapid.IntRange(0, 2).Draw(t, "violationType")

		var newSchema domain.SchemaMetadata

		switch violationType {
		case 0:
			// Backward violation: remove a field
			var targetEntityIdx int
			found := false
			for i, e := range oldSchema.Entities {
				for _, f := range e.Fields {
					if !f.IsID {
						targetEntityIdx = i
						found = true
						break
					}
				}
				if found {
					break
				}
			}
			if !found {
				return
			}

			entity := oldSchema.Entities[targetEntityIdx]
			removeIdx := -1
			for i, f := range entity.Fields {
				if !f.IsID {
					removeIdx = i
					break
				}
			}

			newSchema = domain.SchemaMetadata{
				Entities: make([]domain.EntitySchema, len(oldSchema.Entities)),
			}
			copy(newSchema.Entities, oldSchema.Entities)

			newFields := make([]domain.FieldSchema, 0, len(entity.Fields)-1)
			for i, f := range entity.Fields {
				if i != removeIdx {
					newFields = append(newFields, f)
				}
			}
			newSchema.Entities[targetEntityIdx] = domain.EntitySchema{
				Name:   entity.Name,
				Fields: newFields,
			}

		case 1:
			// Backward violation: type change
			entityIdx := rapid.IntRange(0, len(oldSchema.Entities)-1).Draw(t, "entityIdx")
			entity := oldSchema.Entities[entityIdx]
			if len(entity.Fields) == 0 {
				return
			}
			fieldIdx := rapid.IntRange(0, len(entity.Fields)-1).Draw(t, "fieldIdx")
			originalField := entity.Fields[fieldIdx]
			newType := genDifferentFieldType(t, originalField.Type, "newType")

			newSchema = domain.SchemaMetadata{
				Entities: make([]domain.EntitySchema, len(oldSchema.Entities)),
			}
			copy(newSchema.Entities, oldSchema.Entities)

			newFields := make([]domain.FieldSchema, len(entity.Fields))
			copy(newFields, entity.Fields)
			newFields[fieldIdx] = domain.FieldSchema{
				Name: originalField.Name,
				Type: newType,
				IsID: originalField.IsID,
			}
			newSchema.Entities[entityIdx] = domain.EntitySchema{
				Name:   entity.Name,
				Fields: newFields,
			}

		case 2:
			// Forward violation: add ID field
			entityIdx := rapid.IntRange(0, len(oldSchema.Entities)-1).Draw(t, "entityIdx")
			entity := oldSchema.Entities[entityIdx]

			usedNames := map[string]bool{}
			for _, f := range entity.Fields {
				usedNames[f.Name] = true
			}

			var newIDField domain.FieldSchema
			for {
				newIDField = genFieldSchema(t, "newIDField", true)
				if !usedNames[newIDField.Name] {
					break
				}
			}

			newSchema = domain.SchemaMetadata{
				Entities: make([]domain.EntitySchema, len(oldSchema.Entities)),
			}
			copy(newSchema.Entities, oldSchema.Entities)

			newFields := make([]domain.FieldSchema, len(entity.Fields)+1)
			copy(newFields, entity.Fields)
			newFields[len(entity.Fields)] = newIDField
			newSchema.Entities[entityIdx] = domain.EntitySchema{
				Name:   entity.Name,
				Fields: newFields,
			}
		}

		// Property: FULL mode must reject any backward or forward violation
		_, err := domain.CheckCompatibility(domain.CompatFull, oldSchema, newSchema)
		if err == nil {
			t.Fatalf("FULL mode should reject violation (type %d), but accepted.\nOld: %+v\nNew: %+v",
				violationType, oldSchema, newSchema)
		}
	})
}

// TestProperty3_NoneAcceptsAnyChange verifies that NONE mode accepts any
// schema change without returning an error.
func TestProperty3_NoneAcceptsAnyChange(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate two completely independent schemas
		oldSchema := genSchemaWithEntities(t, "old")
		newSchema := genSchemaWithEntities(t, "new")

		// Property: NONE mode must always accept any change
		_, err := domain.CheckCompatibility(domain.CompatNone, oldSchema, newSchema)
		if err != nil {
			t.Fatalf("NONE mode should accept any schema change, but rejected: %v\nOld: %+v\nNew: %+v",
				err, oldSchema, newSchema)
		}
	})
}
