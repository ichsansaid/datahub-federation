package generators

import (
	"fmt"
	"time"

	govdomain "github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"pgregory.net/rapid"
)

// SchemaMetadataConfig wraps governance domain SchemaMetadata for generator use.
type SchemaMetadataConfig struct {
	Entities []EntitySchemaConfig
}

// ToDomain converts SchemaMetadataConfig to the governance domain SchemaMetadata.
func (s SchemaMetadataConfig) ToDomain() govdomain.SchemaMetadata {
	entities := make([]govdomain.EntitySchema, len(s.Entities))
	for i, e := range s.Entities {
		fields := make([]govdomain.FieldSchema, len(e.Fields))
		for j, f := range e.Fields {
			fields[j] = govdomain.FieldSchema{
				Name: f.Name,
				Type: f.Type,
				IsID: f.IsID,
			}
		}
		entities[i] = govdomain.EntitySchema{
			Name:   e.Name,
			Fields: fields,
		}
	}
	return govdomain.SchemaMetadata{Entities: entities}
}

// GenSchemaMetadata generates a random SchemaMetadataConfig with 1-4 entities,
// each having unique names.
func GenSchemaMetadata(t *rapid.T, label string) SchemaMetadataConfig {
	entityCount := rapid.IntRange(1, 4).Draw(t, label+"_entityCount")
	entities := make([]EntitySchemaConfig, 0, entityCount)
	usedNames := map[string]bool{}

	for i := 0; i < entityCount; i++ {
		for {
			entity := GenEntitySchema(t, fmt.Sprintf("%s_entity_%d", label, i))
			if !usedNames[entity.Name] {
				usedNames[entity.Name] = true
				entities = append(entities, entity)
				break
			}
		}
	}

	return SchemaMetadataConfig{Entities: entities}
}

// GenSchemaMetadataWithCompositeKeys generates a SchemaMetadataConfig where at least
// one entity has a composite key.
func GenSchemaMetadataWithCompositeKeys(t *rapid.T, label string) SchemaMetadataConfig {
	entityCount := rapid.IntRange(1, 3).Draw(t, label+"_entityCount")
	entities := make([]EntitySchemaConfig, 0, entityCount)
	usedNames := map[string]bool{}

	// First entity always has composite key
	for {
		entity := GenEntitySchemaWithCompositeKey(t, label+"_composite")
		if !usedNames[entity.Name] {
			usedNames[entity.Name] = true
			entities = append(entities, entity)
			break
		}
	}

	// Remaining entities are normal
	for i := 1; i < entityCount; i++ {
		for {
			entity := GenEntitySchema(t, fmt.Sprintf("%s_entity_%d", label, i))
			if !usedNames[entity.Name] {
				usedNames[entity.Name] = true
				entities = append(entities, entity)
				break
			}
		}
	}

	return SchemaMetadataConfig{Entities: entities}
}

// GenSchemaPairWithAddition generates two schemas where the second has an added
// non-ID field to one of the entities. Returns (old, new) schemas.
func GenSchemaPairWithAddition(t *rapid.T) (old, new SchemaMetadataConfig) {
	old = GenSchemaMetadata(t, "old")

	// Deep copy old to new
	new = deepCopySchema(old)

	// Pick a random entity to add a field to
	entityIdx := rapid.IntRange(0, len(new.Entities)-1).Draw(t, "addEntityIdx")

	// Generate a new field with a unique name
	usedNames := map[string]bool{}
	for _, f := range new.Entities[entityIdx].Fields {
		usedNames[f.Name] = true
	}

	var newField FieldConfig
	for {
		newField = FieldConfig{
			Name: GenFieldName(t, "added_field"),
			Type: GenFieldType(t, "added_field_type"),
			IsID: false,
		}
		if !usedNames[newField.Name] {
			break
		}
	}

	new.Entities[entityIdx].Fields = append(new.Entities[entityIdx].Fields, newField)
	return old, new
}

// GenSchemaPairWithRemoval generates two schemas where the second has a removed
// non-ID field from one of the entities. Returns (old, new) schemas.
func GenSchemaPairWithRemoval(t *rapid.T) (old, new SchemaMetadataConfig) {
	old = GenSchemaMetadata(t, "old")

	// Deep copy old to new
	new = deepCopySchema(old)

	// Find an entity with at least one non-ID field to remove
	var entityIdx int
	var removeIdx int
	found := false

	for i, e := range new.Entities {
		for j, f := range e.Fields {
			if !f.IsID {
				entityIdx = i
				removeIdx = j
				found = true
				break
			}
		}
		if found {
			break
		}
	}

	if !found {
		// If no non-ID field found, add one to old and then remove it in new
		old.Entities[0].Fields = append(old.Entities[0].Fields, FieldConfig{
			Name: "removable_field",
			Type: "string",
			IsID: false,
		})
		new = deepCopySchema(old)
		entityIdx = 0
		removeIdx = len(new.Entities[0].Fields) - 1
	}

	// Remove the field from new
	fields := new.Entities[entityIdx].Fields
	new.Entities[entityIdx].Fields = append(fields[:removeIdx], fields[removeIdx+1:]...)

	return old, new
}

// GenSchemaPairWithTypeChange generates two schemas where the second has a type
// change on one field. Returns (old, new) schemas.
func GenSchemaPairWithTypeChange(t *rapid.T) (old, new SchemaMetadataConfig) {
	old = GenSchemaMetadata(t, "old")

	// Deep copy old to new
	new = deepCopySchema(old)

	// Pick a random entity and field to change type
	entityIdx := rapid.IntRange(0, len(new.Entities)-1).Draw(t, "typeChangeEntityIdx")
	entity := new.Entities[entityIdx]
	if len(entity.Fields) == 0 {
		// Shouldn't happen with our generators, but be safe
		return old, new
	}
	fieldIdx := rapid.IntRange(0, len(entity.Fields)-1).Draw(t, "typeChangeFieldIdx")

	originalType := entity.Fields[fieldIdx].Type
	newType := GenDifferentFieldType(t, originalType, "changedType")

	new.Entities[entityIdx].Fields[fieldIdx].Type = newType

	return old, new
}

// GenSchemaPairWithIDAddition generates two schemas where the second has an added
// ID field (required field). Returns (old, new) schemas.
func GenSchemaPairWithIDAddition(t *rapid.T) (old, new SchemaMetadataConfig) {
	old = GenSchemaMetadata(t, "old")

	// Deep copy old to new
	new = deepCopySchema(old)

	// Pick a random entity to add an ID field to
	entityIdx := rapid.IntRange(0, len(new.Entities)-1).Draw(t, "idAddEntityIdx")

	// Generate a new ID field with a unique name
	usedNames := map[string]bool{}
	for _, f := range new.Entities[entityIdx].Fields {
		usedNames[f.Name] = true
	}

	var newIDField FieldConfig
	for {
		newIDField = FieldConfig{
			Name: GenIDFieldName(t, "added_id"),
			Type: GenFieldType(t, "added_id_type"),
			IsID: true,
		}
		if !usedNames[newIDField.Name] {
			break
		}
	}

	new.Entities[entityIdx].Fields = append(new.Entities[entityIdx].Fields, newIDField)
	return old, new
}

// deepCopySchema creates a deep copy of a SchemaMetadataConfig.
func deepCopySchema(src SchemaMetadataConfig) SchemaMetadataConfig {
	entities := make([]EntitySchemaConfig, len(src.Entities))
	for i, e := range src.Entities {
		fields := make([]FieldConfig, len(e.Fields))
		copy(fields, e.Fields)
		entities[i] = EntitySchemaConfig{
			Name:   e.Name,
			Fields: fields,
		}
	}
	return SchemaMetadataConfig{Entities: entities}
}

// SchemaVersionConfig wraps a generated schema version for testing.
type SchemaVersionConfig struct {
	ID          string
	ServiceName string
	Version     int
	Schema      SchemaMetadataConfig
}

// ToDomainVersion converts SchemaVersionConfig to the governance domain SchemaVersion.
func (s SchemaVersionConfig) ToDomainVersion() govdomain.SchemaVersion {
	return govdomain.SchemaVersion{
		ID:          s.ID,
		ServiceName: s.ServiceName,
		Version:     s.Version,
		Schema:      s.Schema.ToDomain(),
		CreatedAt:   time.Now(),
	}
}

// SchemaVersionGen generates a slice of 2-5 SchemaVersionConfigs for the same service,
// each with a distinct version number and distinct schema metadata.
// The versions are returned in random order (not sorted).
func SchemaVersionGen(t *rapid.T, serviceName string) []SchemaVersionConfig {
	count := rapid.IntRange(2, 5).Draw(t, "versionCount")

	// Generate distinct version numbers
	versionSet := map[int]bool{}
	versions := make([]int, 0, count)
	for len(versions) < count {
		v := rapid.IntRange(1, 100).Draw(t, fmt.Sprintf("version_%d", len(versions)))
		if !versionSet[v] {
			versionSet[v] = true
			versions = append(versions, v)
		}
	}

	configs := make([]SchemaVersionConfig, count)
	for i := 0; i < count; i++ {
		schema := GenSchemaMetadata(t, fmt.Sprintf("sv_%d_schema", i))
		configs[i] = SchemaVersionConfig{
			ID:          fmt.Sprintf("sv-%s-%d", serviceName, versions[i]),
			ServiceName: serviceName,
			Version:     versions[i],
			Schema:      schema,
		}
	}

	return configs
}
