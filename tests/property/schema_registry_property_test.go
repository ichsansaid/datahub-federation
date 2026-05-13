package property

import (
	"context"
	"testing"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
	"pgregory.net/rapid"
)

// **Validates: Requirements 1.3, 7.7, 7.8**
//
// Property 2: Schema Sync Idempotence
//
// For any schema S submitted twice to the same service, the second submission
// SHALL return the same version ID without creating a new version.
//
// Property 4: Schema Diff Completeness
//
// For any two schemas S1 and S2, DiffSchemas(S1, S2) SHALL report every field
// that was added, removed, or had its type changed. Specifically:
// - Every field in S2 not in S1 should appear as "added"
// - Every field in S1 not in S2 should appear as "removed"
// - Every field present in both with different types should appear as "type_changed"

// --- Mock Repository for Property Tests ---

// propertyMockRepo is a mock SchemaRepository that tracks state for property tests.
type propertyMockRepo struct {
	versions       map[string]*domain.SchemaVersion // serviceName -> latest version
	compatModes    map[string]domain.CompatibilityMode
	savedVersions  []*domain.SchemaVersion
}

func newPropertyMockRepo() *propertyMockRepo {
	return &propertyMockRepo{
		versions:    make(map[string]*domain.SchemaVersion),
		compatModes: make(map[string]domain.CompatibilityMode),
	}
}

func (m *propertyMockRepo) GetLatestVersion(_ context.Context, serviceName string) (*domain.SchemaVersion, error) {
	return m.versions[serviceName], nil
}

func (m *propertyMockRepo) GetCompatibilityMode(_ context.Context, serviceName string) (domain.CompatibilityMode, error) {
	mode, ok := m.compatModes[serviceName]
	if !ok {
		return domain.CompatNone, nil
	}
	return mode, nil
}

func (m *propertyMockRepo) SaveVersion(_ context.Context, version *domain.SchemaVersion) error {
	m.versions[version.ServiceName] = version
	m.savedVersions = append(m.savedVersions, version)
	return nil
}

func (m *propertyMockRepo) SetCompatibilityMode(_ context.Context, serviceName string, mode domain.CompatibilityMode) error {
	m.compatModes[serviceName] = mode
	return nil
}

func (m *propertyMockRepo) GetVersionHistory(_ context.Context, _ string, _ int) ([]domain.SchemaVersion, error) {
	return nil, nil
}

func (m *propertyMockRepo) ListSchemaVersions(_ context.Context, _ string, _ domain.PaginationParams) ([]domain.SchemaVersionWithCompat, int, error) {
	return nil, 0, nil
}

func (m *propertyMockRepo) DeleteOldVersions(_ context.Context, _ string, _ int) error {
	return nil
}

// --- Generators for Schema Registry Property Tests ---

// genServiceName generates a valid service name.
func genServiceName(t *rapid.T, label string) string {
	return rapid.StringMatching(`[a-z][a-z0-9\-]{2,15}-service`).Draw(t, label)
}

// genSchemaMetadata generates a random SchemaMetadata with unique entity and field names.
func genSchemaMetadata(t *rapid.T, label string) domain.SchemaMetadata {
	entityCount := rapid.IntRange(1, 3).Draw(t, label+"_entityCount")
	entities := make([]domain.EntitySchema, 0, entityCount)
	usedEntityNames := map[string]bool{}

	for i := 0; i < entityCount; i++ {
		for {
			entity := genEntity(t, label+"_entity_"+string(rune('a'+i)))
			if !usedEntityNames[entity.Name] {
				usedEntityNames[entity.Name] = true
				entities = append(entities, entity)
				break
			}
		}
	}

	return domain.SchemaMetadata{Entities: entities}
}

// genEntity generates a random EntitySchema with unique field names.
func genEntity(t *rapid.T, label string) domain.EntitySchema {
	name := genEntityName(t, label+"_name")

	// Generate 1 ID field + 1-4 non-ID fields
	idField := domain.FieldSchema{
		Name: genFieldName(t, label+"_id_field"),
		Type: "string",
		IsID: true,
	}

	nonIDCount := rapid.IntRange(1, 4).Draw(t, label+"_fieldCount")
	fields := []domain.FieldSchema{idField}
	usedNames := map[string]bool{idField.Name: true}

	for i := 0; i < nonIDCount; i++ {
		for {
			f := domain.FieldSchema{
				Name: genFieldName(t, label+"_field_"+string(rune('a'+i))),
				Type: genFieldType(t, label+"_type_"+string(rune('a'+i))),
				IsID: false,
			}
			if !usedNames[f.Name] {
				usedNames[f.Name] = true
				fields = append(fields, f)
				break
			}
		}
	}

	return domain.EntitySchema{
		Name:   name,
		Fields: fields,
	}
}

// --- Property 2: Schema Sync Idempotence ---

// TestProperty2_SchemaSyncIdempotence verifies that for any schema S submitted
// twice to the same service, the second submission returns the same version ID
// without creating a new version.
func TestProperty2_SchemaSyncIdempotence(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a random service name and schema
		serviceName := genServiceName(t, "service")
		schema := genSchemaMetadata(t, "schema")

		// Create a fresh repository and registry
		repo := newPropertyMockRepo()
		registry := usecase.NewSchemaRegistry(repo)
		ctx := context.Background()

		// First submission — should create version 1
		result1, err := registry.Submit(ctx, serviceName, schema)
		if err != nil {
			t.Fatalf("first submission failed: %v", err)
		}

		// Second submission of the same schema — should return same version
		result2, err := registry.Submit(ctx, serviceName, schema)
		if err != nil {
			t.Fatalf("second submission failed: %v", err)
		}

		// Property: same version ID returned
		if result1.ID != result2.ID {
			t.Fatalf("idempotence violated: first submission returned ID %q, second returned %q",
				result1.ID, result2.ID)
		}

		// Property: same version number returned
		if result1.Version != result2.Version {
			t.Fatalf("idempotence violated: first submission returned version %d, second returned %d",
				result1.Version, result2.Version)
		}

		// Property: no new version was saved on the second submission
		// Only 1 save should have occurred (the first submission)
		if len(repo.savedVersions) != 1 {
			t.Fatalf("idempotence violated: expected 1 saved version, got %d",
				len(repo.savedVersions))
		}
	})
}

// TestProperty2_SchemaSyncIdempotence_ExistingService verifies idempotence when
// a service already has a previous version and the same schema is submitted again.
func TestProperty2_SchemaSyncIdempotence_ExistingService(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a random service name and schema
		serviceName := genServiceName(t, "service")
		schema := genSchemaMetadata(t, "schema")
		existingVersion := rapid.IntRange(1, 20).Draw(t, "existingVersion")

		// Pre-populate the repository with an existing version
		repo := newPropertyMockRepo()
		repo.versions[serviceName] = &domain.SchemaVersion{
			ID:          serviceName + "-v" + string(rune('0'+existingVersion)),
			ServiceName: serviceName,
			Version:     existingVersion,
			Schema:      schema,
		}

		registry := usecase.NewSchemaRegistry(repo)
		ctx := context.Background()

		// Submit the same schema again
		result, err := registry.Submit(ctx, serviceName, schema)
		if err != nil {
			t.Fatalf("submission failed: %v", err)
		}

		// Property: returns the existing version without creating a new one
		if result.Version != existingVersion {
			t.Fatalf("idempotence violated: expected version %d, got %d",
				existingVersion, result.Version)
		}

		// Property: no new version was saved
		if len(repo.savedVersions) != 0 {
			t.Fatalf("idempotence violated: expected 0 saved versions, got %d",
				len(repo.savedVersions))
		}
	})
}

// --- Property 4: Schema Diff Completeness ---

// TestProperty4_DiffCompleteness_AddedFields verifies that every field in S2
// not in S1 appears as "added" in the diff.
func TestProperty4_DiffCompleteness_AddedFields(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a base schema
		baseSchema := genSchemaMetadata(t, "base")

		// Pick an entity and add new fields to it
		entityIdx := rapid.IntRange(0, len(baseSchema.Entities)-1).Draw(t, "entityIdx")
		entity := baseSchema.Entities[entityIdx]

		// Collect existing field names
		existingNames := map[string]bool{}
		for _, f := range entity.Fields {
			existingNames[f.Name] = true
		}

		// Generate 1-3 new fields with unique names
		addCount := rapid.IntRange(1, 3).Draw(t, "addCount")
		addedFields := make([]domain.FieldSchema, 0, addCount)
		for i := 0; i < addCount; i++ {
			for {
				f := domain.FieldSchema{
					Name: genFieldName(t, "added_"+string(rune('a'+i))),
					Type: genFieldType(t, "added_type_"+string(rune('a'+i))),
					IsID: false,
				}
				if !existingNames[f.Name] {
					existingNames[f.Name] = true
					addedFields = append(addedFields, f)
					break
				}
			}
		}

		// Create new schema with added fields
		newSchema := domain.SchemaMetadata{
			Entities: make([]domain.EntitySchema, len(baseSchema.Entities)),
		}
		copy(newSchema.Entities, baseSchema.Entities)

		newFields := make([]domain.FieldSchema, len(entity.Fields), len(entity.Fields)+addCount)
		copy(newFields, entity.Fields)
		newFields = append(newFields, addedFields...)
		newSchema.Entities[entityIdx] = domain.EntitySchema{
			Name:   entity.Name,
			Fields: newFields,
		}

		// Compute diff
		changes := domain.DiffSchemas(baseSchema, newSchema)

		// Property: every added field must appear as "added" in the diff
		for _, added := range addedFields {
			found := false
			for _, c := range changes {
				if c.Type == "added" && c.Entity == entity.Name && c.Field == added.Name {
					found = true
					// Also verify the new type is reported correctly
					if c.NewValue != added.Type {
						t.Fatalf("added field %s.%s: expected NewValue %q, got %q",
							entity.Name, added.Name, added.Type, c.NewValue)
					}
					break
				}
			}
			if !found {
				t.Fatalf("diff completeness violated: field %s.%s was added but not reported in diff.\nChanges: %+v",
					entity.Name, added.Name, changes)
			}
		}
	})
}

// TestProperty4_DiffCompleteness_RemovedFields verifies that every field in S1
// not in S2 appears as "removed" in the diff.
func TestProperty4_DiffCompleteness_RemovedFields(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a base schema with entities that have enough fields to remove
		baseSchema := genSchemaMetadata(t, "base")

		// Find an entity with at least 2 non-ID fields so we can remove some
		var targetEntityIdx int
		var removableFields []domain.FieldSchema
		found := false
		for i, e := range baseSchema.Entities {
			for _, f := range e.Fields {
				if !f.IsID {
					removableFields = append(removableFields, f)
				}
			}
			if len(removableFields) >= 1 {
				targetEntityIdx = i
				found = true
				break
			}
			removableFields = nil
		}
		if !found {
			return // skip if no suitable entity
		}

		entity := baseSchema.Entities[targetEntityIdx]

		// Remove 1 or more non-ID fields
		removeCount := rapid.IntRange(1, len(removableFields)).Draw(t, "removeCount")
		fieldsToRemove := removableFields[:removeCount]
		removeSet := map[string]bool{}
		for _, f := range fieldsToRemove {
			removeSet[f.Name] = true
		}

		// Create new schema without the removed fields
		newSchema := domain.SchemaMetadata{
			Entities: make([]domain.EntitySchema, len(baseSchema.Entities)),
		}
		copy(newSchema.Entities, baseSchema.Entities)

		newFields := make([]domain.FieldSchema, 0, len(entity.Fields))
		for _, f := range entity.Fields {
			if !removeSet[f.Name] {
				newFields = append(newFields, f)
			}
		}
		newSchema.Entities[targetEntityIdx] = domain.EntitySchema{
			Name:   entity.Name,
			Fields: newFields,
		}

		// Compute diff
		changes := domain.DiffSchemas(baseSchema, newSchema)

		// Property: every removed field must appear as "removed" in the diff
		for _, removed := range fieldsToRemove {
			found := false
			for _, c := range changes {
				if c.Type == "removed" && c.Entity == entity.Name && c.Field == removed.Name {
					found = true
					// Also verify the old type is reported correctly
					if c.OldValue != removed.Type {
						t.Fatalf("removed field %s.%s: expected OldValue %q, got %q",
							entity.Name, removed.Name, removed.Type, c.OldValue)
					}
					break
				}
			}
			if !found {
				t.Fatalf("diff completeness violated: field %s.%s was removed but not reported in diff.\nChanges: %+v",
					entity.Name, removed.Name, changes)
			}
		}
	})
}

// TestProperty4_DiffCompleteness_TypeChangedFields verifies that every field
// present in both S1 and S2 with different types appears as "type_changed".
func TestProperty4_DiffCompleteness_TypeChangedFields(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a base schema
		baseSchema := genSchemaMetadata(t, "base")

		// Pick an entity and change the type of one or more fields
		entityIdx := rapid.IntRange(0, len(baseSchema.Entities)-1).Draw(t, "entityIdx")
		entity := baseSchema.Entities[entityIdx]

		if len(entity.Fields) == 0 {
			return
		}

		// Select 1 or more fields to change type
		changeCount := rapid.IntRange(1, len(entity.Fields)).Draw(t, "changeCount")

		// Build new fields with type changes
		newFields := make([]domain.FieldSchema, len(entity.Fields))
		copy(newFields, entity.Fields)

		type typeChange struct {
			fieldName string
			oldType   string
			newType   string
		}
		var expectedChanges []typeChange

		// Change the first `changeCount` fields
		for i := 0; i < changeCount; i++ {
			originalField := entity.Fields[i]
			newType := genDifferentFieldType(t, originalField.Type, "newType_"+string(rune('a'+i)))
			newFields[i] = domain.FieldSchema{
				Name: originalField.Name,
				Type: newType,
				IsID: originalField.IsID,
			}
			expectedChanges = append(expectedChanges, typeChange{
				fieldName: originalField.Name,
				oldType:   originalField.Type,
				newType:   newType,
			})
		}

		// Create new schema with type changes
		newSchema := domain.SchemaMetadata{
			Entities: make([]domain.EntitySchema, len(baseSchema.Entities)),
		}
		copy(newSchema.Entities, baseSchema.Entities)
		newSchema.Entities[entityIdx] = domain.EntitySchema{
			Name:   entity.Name,
			Fields: newFields,
		}

		// Compute diff
		changes := domain.DiffSchemas(baseSchema, newSchema)

		// Property: every type-changed field must appear as "type_changed" in the diff
		for _, expected := range expectedChanges {
			found := false
			for _, c := range changes {
				if c.Type == "type_changed" && c.Entity == entity.Name && c.Field == expected.fieldName {
					found = true
					if c.OldValue != expected.oldType {
						t.Fatalf("type_changed field %s.%s: expected OldValue %q, got %q",
							entity.Name, expected.fieldName, expected.oldType, c.OldValue)
					}
					if c.NewValue != expected.newType {
						t.Fatalf("type_changed field %s.%s: expected NewValue %q, got %q",
							entity.Name, expected.fieldName, expected.newType, c.NewValue)
					}
					break
				}
			}
			if !found {
				t.Fatalf("diff completeness violated: field %s.%s had type changed (%s -> %s) but not reported.\nChanges: %+v",
					entity.Name, expected.fieldName, expected.oldType, expected.newType, changes)
			}
		}
	})
}

// TestProperty4_DiffCompleteness_NoSpuriousChanges verifies that DiffSchemas
// does not report changes for fields that are identical between S1 and S2.
func TestProperty4_DiffCompleteness_NoSpuriousChanges(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a schema and diff it against itself
		schema := genSchemaMetadata(t, "schema")

		// Diff identical schemas should produce no changes
		changes := domain.DiffSchemas(schema, schema)

		// Property: no changes reported for identical schemas
		if len(changes) != 0 {
			t.Fatalf("diff completeness violated: identical schemas produced %d changes: %+v",
				len(changes), changes)
		}
	})
}

// TestProperty4_DiffCompleteness_AllChangesAccountedFor verifies that for any
// two schemas, the diff contains exactly the set of added, removed, and
// type_changed fields — no more, no less.
func TestProperty4_DiffCompleteness_AllChangesAccountedFor(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate two independent schemas that share some entity names
		schema1 := genSchemaMetadata(t, "s1")
		schema2 := genSchemaMetadata(t, "s2")

		changes := domain.DiffSchemas(schema1, schema2)

		// Build expected changes manually
		oldEntities := make(map[string]domain.EntitySchema)
		for _, e := range schema1.Entities {
			oldEntities[e.Name] = e
		}
		newEntities := make(map[string]domain.EntitySchema)
		for _, e := range schema2.Entities {
			newEntities[e.Name] = e
		}

		expectedAdded := 0
		expectedRemoved := 0
		expectedTypeChanged := 0

		// Check entities in old schema
		for name, oldEntity := range oldEntities {
			newEntity, exists := newEntities[name]
			if !exists {
				// All fields removed
				expectedRemoved += len(oldEntity.Fields)
				continue
			}

			oldFields := make(map[string]domain.FieldSchema)
			for _, f := range oldEntity.Fields {
				oldFields[f.Name] = f
			}
			newFields := make(map[string]domain.FieldSchema)
			for _, f := range newEntity.Fields {
				newFields[f.Name] = f
			}

			for fieldName := range oldFields {
				if _, exists := newFields[fieldName]; !exists {
					expectedRemoved++
				}
			}
			for fieldName := range newFields {
				if _, exists := oldFields[fieldName]; !exists {
					expectedAdded++
				}
			}
			for fieldName, newField := range newFields {
				if oldField, exists := oldFields[fieldName]; exists {
					if oldField.Type != newField.Type {
						expectedTypeChanged++
					}
				}
			}
		}

		// Check entities only in new schema
		for name, newEntity := range newEntities {
			if _, exists := oldEntities[name]; !exists {
				expectedAdded += len(newEntity.Fields)
			}
		}

		// Count actual changes by type
		actualAdded := 0
		actualRemoved := 0
		actualTypeChanged := 0
		for _, c := range changes {
			switch c.Type {
			case "added":
				actualAdded++
			case "removed":
				actualRemoved++
			case "type_changed":
				actualTypeChanged++
			}
		}

		// Property: counts must match exactly
		if actualAdded != expectedAdded {
			t.Fatalf("diff completeness violated: expected %d added, got %d.\nS1: %+v\nS2: %+v\nChanges: %+v",
				expectedAdded, actualAdded, schema1, schema2, changes)
		}
		if actualRemoved != expectedRemoved {
			t.Fatalf("diff completeness violated: expected %d removed, got %d.\nS1: %+v\nS2: %+v\nChanges: %+v",
				expectedRemoved, actualRemoved, schema1, schema2, changes)
		}
		if actualTypeChanged != expectedTypeChanged {
			t.Fatalf("diff completeness violated: expected %d type_changed, got %d.\nS1: %+v\nS2: %+v\nChanges: %+v",
				expectedTypeChanged, actualTypeChanged, schema1, schema2, changes)
		}
	})
}
