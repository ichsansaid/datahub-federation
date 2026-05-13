package generators

import (
	"fmt"

	"pgregory.net/rapid"
)

// EntitySchemaConfig holds generated entity schema configuration.
type EntitySchemaConfig struct {
	Name   string
	Fields []FieldConfig
}

// FieldConfig holds generated field configuration.
type FieldConfig struct {
	Name string
	Type string
	IsID bool
}

// validGoTypes is the pool of Go type strings used for field generation.
var validGoTypes = []string{"string", "int", "float64", "bool", "int64", "uint", "time.Time"}

// GenEntityName generates a random valid entity name (snake_case, 3-15 chars).
func GenEntityName(t *rapid.T, label string) string {
	return rapid.StringMatching(`[a-z][a-z0-9_]{2,14}`).Draw(t, label)
}

// GenFieldName generates a random valid field name (snake_case, 2-12 chars).
func GenFieldName(t *rapid.T, label string) string {
	return rapid.StringMatching(`[a-z][a-z0-9_]{1,11}`).Draw(t, label)
}

// GenIDFieldName generates a field name following the _id convention.
func GenIDFieldName(t *rapid.T, label string) string {
	prefix := rapid.StringMatching(`[a-z][a-z0-9]{1,8}`).Draw(t, label+"_prefix")
	return prefix + "_id"
}

// GenFieldType generates a random Go type string from the valid types pool.
func GenFieldType(t *rapid.T, label string) string {
	idx := rapid.IntRange(0, len(validGoTypes)-1).Draw(t, label)
	return validGoTypes[idx]
}

// GenDifferentFieldType generates a field type that differs from the given type.
func GenDifferentFieldType(t *rapid.T, original string, label string) string {
	for {
		idx := rapid.IntRange(0, len(validGoTypes)-1).Draw(t, label)
		if validGoTypes[idx] != original {
			return validGoTypes[idx]
		}
	}
}

// GenEntitySchema generates a random EntitySchemaConfig with 1 ID field + N non-ID fields.
// The ID field follows the _id naming convention. Non-ID fields have unique names.
func GenEntitySchema(t *rapid.T, label string) EntitySchemaConfig {
	name := GenEntityName(t, label+"_name")

	// Generate 1 ID field
	idField := FieldConfig{
		Name: GenIDFieldName(t, label+"_id"),
		Type: GenFieldType(t, label+"_id_type"),
		IsID: true,
	}

	// Generate 1-5 non-ID fields with unique names
	nonIDCount := rapid.IntRange(1, 5).Draw(t, label+"_fieldCount")
	fields := []FieldConfig{idField}
	usedNames := map[string]bool{idField.Name: true}

	for i := 0; i < nonIDCount; i++ {
		for {
			fieldName := GenFieldName(t, fmt.Sprintf("%s_field_%d", label, i))
			if !usedNames[fieldName] {
				usedNames[fieldName] = true
				fields = append(fields, FieldConfig{
					Name: fieldName,
					Type: GenFieldType(t, fmt.Sprintf("%s_field_%d_type", label, i)),
					IsID: false,
				})
				break
			}
		}
	}

	return EntitySchemaConfig{
		Name:   name,
		Fields: fields,
	}
}

// GenEntitySchemaWithCompositeKey generates an EntitySchemaConfig with 2-3 ID fields
// (composite key) plus N non-ID fields.
func GenEntitySchemaWithCompositeKey(t *rapid.T, label string) EntitySchemaConfig {
	name := GenEntityName(t, label+"_name")

	// Generate 2-3 ID fields
	idCount := rapid.IntRange(2, 3).Draw(t, label+"_idCount")
	fields := make([]FieldConfig, 0, idCount+3)
	usedNames := map[string]bool{}

	for i := 0; i < idCount; i++ {
		for {
			idName := GenIDFieldName(t, fmt.Sprintf("%s_id_%d", label, i))
			if !usedNames[idName] {
				usedNames[idName] = true
				fields = append(fields, FieldConfig{
					Name: idName,
					Type: GenFieldType(t, fmt.Sprintf("%s_id_%d_type", label, i)),
					IsID: true,
				})
				break
			}
		}
	}

	// Generate 1-4 non-ID fields
	nonIDCount := rapid.IntRange(1, 4).Draw(t, label+"_nonIDCount")
	for i := 0; i < nonIDCount; i++ {
		for {
			fieldName := GenFieldName(t, fmt.Sprintf("%s_comp_field_%d", label, i))
			if !usedNames[fieldName] {
				usedNames[fieldName] = true
				fields = append(fields, FieldConfig{
					Name: fieldName,
					Type: GenFieldType(t, fmt.Sprintf("%s_comp_field_%d_type", label, i)),
					IsID: false,
				})
				break
			}
		}
	}

	return EntitySchemaConfig{
		Name:   name,
		Fields: fields,
	}
}

// IDFields returns only the ID fields from an EntitySchemaConfig.
func (e EntitySchemaConfig) IDFields() []FieldConfig {
	var ids []FieldConfig
	for _, f := range e.Fields {
		if f.IsID {
			ids = append(ids, f)
		}
	}
	return ids
}

// NonIDFields returns only the non-ID fields from an EntitySchemaConfig.
func (e EntitySchemaConfig) NonIDFields() []FieldConfig {
	var nonIDs []FieldConfig
	for _, f := range e.Fields {
		if !f.IsID {
			nonIDs = append(nonIDs, f)
		}
	}
	return nonIDs
}

// FieldNames returns all field names from an EntitySchemaConfig.
func (e EntitySchemaConfig) FieldNames() []string {
	names := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		names[i] = f.Name
	}
	return names
}
