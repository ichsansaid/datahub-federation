package property

import (
	"sort"
	"testing"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/datahub-federation/datahub-federation/tests/property/generators"
	"pgregory.net/rapid"
)

// **Validates: Requirements 1.2**
//
// Property 1: Entity Extraction Completeness
//
// For any service with valid schema metadata, the entity extraction logic
// SHALL include every entity from the schema metadata, and each entity SHALL
// contain its complete list of fields with (name, type, is_id) for each field.

// extractEntities replicates the handler's entity extraction logic from
// internal/governance/adapter/http/admin.go HandleListServiceEntities.
// It converts domain entities to the response format used by the handler.
type extractedEntity struct {
	Name   string
	Fields []extractedField
}

type extractedField struct {
	Name string
	Type string
	IsID bool
}

func extractEntities(schema domain.SchemaMetadata) []extractedEntity {
	entities := make([]extractedEntity, 0, len(schema.Entities))
	for _, e := range schema.Entities {
		fields := make([]extractedField, 0, len(e.Fields))
		for _, f := range e.Fields {
			fields = append(fields, extractedField{
				Name: f.Name,
				Type: f.Type,
				IsID: f.IsID,
			})
		}
		entities = append(entities, extractedEntity{
			Name:   e.Name,
			Fields: fields,
		})
	}

	// Sort entities alphabetically by name (same as handler)
	sort.Slice(entities, func(i, j int) bool { return entities[i].Name < entities[j].Name })

	return entities
}

// TestProperty1_EntityExtractionCompleteness verifies that for any generated
// SchemaMetadata with entities, the extraction logic produces a response that
// includes every entity with its complete list of fields (name, type, is_id).
func TestProperty1_EntityExtractionCompleteness(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a random schema metadata with 1-4 entities
		schemaConfig := generators.GenSchemaMetadata(t, "schema")
		schema := schemaConfig.ToDomain()

		// Apply the same extraction logic as the handler
		extracted := extractEntities(schema)

		// Property: number of extracted entities equals number of input entities
		if len(extracted) != len(schema.Entities) {
			t.Fatalf("entity count mismatch: schema has %d entities, extracted %d",
				len(schema.Entities), len(extracted))
		}

		// Build a lookup of extracted entities by name for verification
		extractedByName := make(map[string]extractedEntity)
		for _, e := range extracted {
			extractedByName[e.Name] = e
		}

		// Property: every entity from the schema appears in the extracted result
		for _, domainEntity := range schema.Entities {
			extractedEntity, exists := extractedByName[domainEntity.Name]
			if !exists {
				t.Fatalf("entity %q from schema not found in extracted result.\nSchema entities: %+v\nExtracted: %+v",
					domainEntity.Name, schema.Entities, extracted)
			}

			// Property: field count matches
			if len(extractedEntity.Fields) != len(domainEntity.Fields) {
				t.Fatalf("entity %q: field count mismatch: domain has %d fields, extracted has %d",
					domainEntity.Name, len(domainEntity.Fields), len(extractedEntity.Fields))
			}

			// Build a lookup of extracted fields by name
			extractedFieldsByName := make(map[string]extractedField)
			for _, f := range extractedEntity.Fields {
				extractedFieldsByName[f.Name] = f
			}

			// Property: every field from the domain entity appears with correct name, type, and is_id
			for _, domainField := range domainEntity.Fields {
				extractedField, fieldExists := extractedFieldsByName[domainField.Name]
				if !fieldExists {
					t.Fatalf("entity %q: field %q not found in extracted result.\nDomain fields: %+v\nExtracted fields: %+v",
						domainEntity.Name, domainField.Name, domainEntity.Fields, extractedEntity.Fields)
				}

				// Verify field name
				if extractedField.Name != domainField.Name {
					t.Fatalf("entity %q: field name mismatch: expected %q, got %q",
						domainEntity.Name, domainField.Name, extractedField.Name)
				}

				// Verify field type
				if extractedField.Type != domainField.Type {
					t.Fatalf("entity %q, field %q: type mismatch: expected %q, got %q",
						domainEntity.Name, domainField.Name, domainField.Type, extractedField.Type)
				}

				// Verify is_id flag
				if extractedField.IsID != domainField.IsID {
					t.Fatalf("entity %q, field %q: is_id mismatch: expected %v, got %v",
						domainEntity.Name, domainField.Name, domainField.IsID, extractedField.IsID)
				}
			}
		}
	})
}

// **Validates: Requirements 1.3**
//
// Property 2: Latest Version Extraction
//
// For any service with multiple schema versions, the entity extraction logic
// SHALL return entities exclusively from the schema version with the highest
// version number, ignoring all previous versions.

// selectLatestVersion replicates the "latest version" selection logic from
// internal/governance/adapter/postgres/schema_repo.go GetLatestVersion.
// It selects the schema version with the highest version number (ORDER BY version DESC LIMIT 1).
func selectLatestVersion(versions []domain.SchemaVersion) *domain.SchemaVersion {
	if len(versions) == 0 {
		return nil
	}
	latest := &versions[0]
	for i := 1; i < len(versions); i++ {
		if versions[i].Version > latest.Version {
			latest = &versions[i]
		}
	}
	return latest
}

// TestProperty2_LatestVersionExtraction verifies that for any service with
// multiple schema versions, the entity extraction logic uses entities exclusively
// from the version with the highest version number.
func TestProperty2_LatestVersionExtraction(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate multiple schema versions for the same service
		serviceName := "test-service"
		versionConfigs := generators.SchemaVersionGen(t, serviceName)

		// Convert to domain schema versions
		domainVersions := make([]domain.SchemaVersion, len(versionConfigs))
		for i, vc := range versionConfigs {
			domainVersions[i] = vc.ToDomainVersion()
		}

		// Apply the latest version selection logic (same as GetLatestVersion: ORDER BY version DESC LIMIT 1)
		latestVersion := selectLatestVersion(domainVersions)
		if latestVersion == nil {
			t.Fatal("selectLatestVersion returned nil for non-empty versions slice")
		}

		// Determine the expected highest version number
		maxVersion := domainVersions[0].Version
		for _, v := range domainVersions[1:] {
			if v.Version > maxVersion {
				maxVersion = v.Version
			}
		}

		// Property: the selected version must have the highest version number
		if latestVersion.Version != maxVersion {
			t.Fatalf("latest version selection incorrect: selected version %d, but max version is %d.\nVersions: %v",
				latestVersion.Version, maxVersion, versionNumbers(domainVersions))
		}

		// Extract entities from the selected latest version (same logic as handler)
		extracted := extractEntities(latestVersion.Schema)

		// Property: extracted entities must match exactly the entities from the highest version
		if len(extracted) != len(latestVersion.Schema.Entities) {
			t.Fatalf("entity count mismatch: latest version has %d entities, extracted %d",
				len(latestVersion.Schema.Entities), len(extracted))
		}

		// Build lookup of entities from the latest version
		latestEntityNames := make(map[string]bool)
		for _, e := range latestVersion.Schema.Entities {
			latestEntityNames[e.Name] = true
		}

		// Property: every extracted entity name must exist in the latest version's entities
		for _, e := range extracted {
			if !latestEntityNames[e.Name] {
				t.Fatalf("extracted entity %q not found in latest version (v%d) entities.\nLatest entities: %v\nExtracted: %v",
					e.Name, latestVersion.Version, domainEntityNames(latestVersion.Schema.Entities), extractedEntityNames(extracted))
			}
		}

		// Property: entities from non-latest versions must NOT appear (unless they happen to share a name)
		// We verify this by checking that the extracted set is exactly the latest version's set
		extractedNameSet := make(map[string]bool)
		for _, e := range extracted {
			extractedNameSet[e.Name] = true
		}
		for name := range latestEntityNames {
			if !extractedNameSet[name] {
				t.Fatalf("entity %q from latest version (v%d) missing in extracted result",
					name, latestVersion.Version)
			}
		}
	})
}

// versionNumbers extracts version numbers from a slice of SchemaVersions for error reporting.
func versionNumbers(versions []domain.SchemaVersion) []int {
	nums := make([]int, len(versions))
	for i, v := range versions {
		nums[i] = v.Version
	}
	return nums
}

// domainEntityNames extracts entity names from a slice of EntitySchema for error reporting.
func domainEntityNames(entities []domain.EntitySchema) []string {
	names := make([]string, len(entities))
	for i, e := range entities {
		names[i] = e.Name
	}
	return names
}

// extractedNames extracts entity names from a slice of extractedEntity for error reporting.
func extractedEntityNames(entities []extractedEntity) []string {
	names := make([]string, len(entities))
	for i, e := range entities {
		names[i] = e.Name
	}
	return names
}

// **Validates: Requirements 2.9**
//
// Property 5: Entity Names Sorted Alphabetically
//
// For any list of entities returned, they are ordered alphabetically by name.

// TestProperty5_EntityNamesSortedAlphabetically verifies that for any generated
// SchemaMetadata, after extraction (which includes sorting), the entities are
// in alphabetical order by name.
func TestProperty5_EntityNamesSortedAlphabetically(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a random schema metadata with 1-4 entities (unique names)
		schemaConfig := generators.GenSchemaMetadata(t, "schema")
		schema := schemaConfig.ToDomain()

		// Apply the same extraction logic as the handler (includes alphabetical sort)
		extracted := extractEntities(schema)

		// Property: extracted entities must be sorted alphabetically by name
		for i := 1; i < len(extracted); i++ {
			if extracted[i-1].Name >= extracted[i].Name {
				t.Fatalf("entities not sorted alphabetically: entity[%d].Name=%q >= entity[%d].Name=%q.\nFull list: %v",
					i-1, extracted[i-1].Name, i, extracted[i].Name, extractedEntityNames(extracted))
			}
		}
	})
}
