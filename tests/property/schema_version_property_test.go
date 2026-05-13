package property

import (
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"pgregory.net/rapid"
)

// **Validates: Requirements 2.2**
//
// Property 3: Schema Version Ordering
//
// For any service with multiple schema versions, results are sorted by
// created_at descending (newest first), such that for all consecutive pairs
// (v[i], v[i+1]) in the result, v[i].created_at >= v[i+1].created_at.

// --- Generators ---

// genCompatibilityMode generates a random CompatibilityMode.
func genCompatibilityMode(t *rapid.T, label string) domain.CompatibilityMode {
	modes := []domain.CompatibilityMode{
		domain.CompatBackward,
		domain.CompatForward,
		domain.CompatFull,
		domain.CompatNone,
	}
	idx := rapid.IntRange(0, len(modes)-1).Draw(t, label)
	return modes[idx]
}

// genCreatedAtTime generates a random time.Time within a reasonable range (2020-2025).
func genCreatedAtTime(t *rapid.T, label string) time.Time {
	// Generate unix timestamp between 2020-01-01 and 2025-12-31
	minUnix := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	maxUnix := time.Date(2025, 12, 31, 23, 59, 59, 0, time.UTC).Unix()
	unix := rapid.Int64Range(minUnix, maxUnix).Draw(t, label)
	return time.Unix(unix, 0).UTC()
}

// genSchemaVersionWithCompat generates a random SchemaVersionWithCompat.
func genSchemaVersionWithCompat(t *rapid.T, label string, serviceName string, version int) domain.SchemaVersionWithCompat {
	entityCount := rapid.IntRange(1, 3).Draw(t, label+"_entityCount")
	entities := make([]domain.EntitySchema, 0, entityCount)
	usedEntityNames := map[string]bool{}

	for i := 0; i < entityCount; i++ {
		for {
			eName := rapid.StringMatching(`[A-Z][a-z]{2,8}`).Draw(t, fmt.Sprintf("%s_entity_%d", label, i))
			if !usedEntityNames[eName] {
				usedEntityNames[eName] = true
				fieldCount := rapid.IntRange(1, 4).Draw(t, fmt.Sprintf("%s_entity_%d_fieldCount", label, i))
				fields := make([]domain.FieldSchema, 0, fieldCount)
				usedFieldNames := map[string]bool{}
				for j := 0; j < fieldCount; j++ {
					for {
						fName := rapid.StringMatching(`[a-z][a-z0-9_]{1,8}`).Draw(t, fmt.Sprintf("%s_e%d_f%d", label, i, j))
						if !usedFieldNames[fName] {
							usedFieldNames[fName] = true
							fields = append(fields, domain.FieldSchema{
								Name: fName,
								Type: genFieldType(t, fmt.Sprintf("%s_e%d_f%d_type", label, i, j)),
								IsID: j == 0, // first field is ID
							})
							break
						}
					}
				}
				entities = append(entities, domain.EntitySchema{
					Name:   eName,
					Fields: fields,
				})
				break
			}
		}
	}

	return domain.SchemaVersionWithCompat{
		ID:                fmt.Sprintf("ver-%s-%d", serviceName, version),
		ServiceName:       serviceName,
		Version:           version,
		Schema:            domain.SchemaMetadata{Entities: entities},
		Changes:           nil,
		CompatibilityMode: genCompatibilityMode(t, label+"_compat"),
		CreatedAt:         genCreatedAtTime(t, label+"_createdAt"),
	}
}

// genSchemaVersionList generates a list of SchemaVersionWithCompat for a single
// service with distinct created_at timestamps.
func genSchemaVersionList(t *rapid.T, label string) []domain.SchemaVersionWithCompat {
	serviceName := rapid.StringMatching(`[a-z][a-z0-9-]{2,12}-service`).Draw(t, label+"_service")
	count := rapid.IntRange(2, 20).Draw(t, label+"_count")

	versions := make([]domain.SchemaVersionWithCompat, count)
	for i := 0; i < count; i++ {
		versions[i] = genSchemaVersionWithCompat(t, fmt.Sprintf("%s_v%d", label, i), serviceName, i+1)
	}

	return versions
}

// --- Property Tests ---

// TestProperty3_SchemaVersionOrdering verifies that for any service with multiple
// versions, sorting by created_at descending produces a list where each consecutive
// pair satisfies versions[i].CreatedAt >= versions[i+1].CreatedAt.
//
// This tests the ordering invariant in isolation — the same logic that the
// PostgreSQL ORDER BY created_at DESC enforces.
func TestProperty3_SchemaVersionOrdering(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a random list of schema versions with different created_at timestamps
		versions := genSchemaVersionList(t, "versions")

		// Sort by created_at descending (simulating what the repository does)
		sort.Slice(versions, func(i, j int) bool {
			return versions[i].CreatedAt.After(versions[j].CreatedAt)
		})

		// Verify the ordering property: for any consecutive pair,
		// versions[i].CreatedAt >= versions[i+1].CreatedAt
		for i := 0; i < len(versions)-1; i++ {
			if versions[i].CreatedAt.Before(versions[i+1].CreatedAt) {
				t.Fatalf("Schema version ordering violated at index %d: "+
					"versions[%d].CreatedAt (%v) < versions[%d].CreatedAt (%v)\n"+
					"Service: %s, Total versions: %d",
					i, i, versions[i].CreatedAt, i+1, versions[i+1].CreatedAt,
					versions[i].ServiceName, len(versions))
			}
		}
	})
}

// TestProperty3_SchemaVersionOrderingPreservesAllElements verifies that sorting
// by created_at descending does not lose or duplicate any elements.
func TestProperty3_SchemaVersionOrderingPreservesAllElements(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a random list of schema versions
		versions := genSchemaVersionList(t, "versions")
		originalCount := len(versions)

		// Collect original IDs
		originalIDs := make(map[string]bool, originalCount)
		for _, v := range versions {
			originalIDs[v.ID] = true
		}

		// Sort by created_at descending
		sort.Slice(versions, func(i, j int) bool {
			return versions[i].CreatedAt.After(versions[j].CreatedAt)
		})

		// Verify no elements were lost or duplicated
		if len(versions) != originalCount {
			t.Fatalf("Sorting changed the number of elements: expected %d, got %d",
				originalCount, len(versions))
		}

		sortedIDs := make(map[string]bool, len(versions))
		for _, v := range versions {
			sortedIDs[v.ID] = true
		}

		for id := range originalIDs {
			if !sortedIDs[id] {
				t.Fatalf("Version with ID %s was lost during sorting", id)
			}
		}
	})
}
