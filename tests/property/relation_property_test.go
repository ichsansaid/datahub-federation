package property

import (
	"testing"

	"github.com/datahub-federation/datahub-federation/pkg/datahub"
	"pgregory.net/rapid"
)

// **Validates: Requirements 11.4**
//
// Property 20: Relation Declaration Validation
//
// The Base Contract Library SHALL provide a relation declaration function that
// accepts two field references (entity name and JSON field name pairs) and
// registers an intra-service relationship between them. The function SHALL
// validate at invocation time (runtime startup) that both referenced entities
// are registered and both referenced fields exist, and SHALL return an error if
// validation fails.

// --- Test structs for relation property tests ---

// RelSourceEntity is a source entity with multiple fields for relation testing.
type RelSourceEntity struct {
	MerchantID string `json:"merchant_id" datahub:"id"`
	Name       string `json:"name" datahub:"field"`
	Email      string `json:"email" datahub:"field"`
}

// RelTargetEntity is a target entity with fields that can be related to.
type RelTargetEntity struct {
	MerchantID string `json:"merchant_id" datahub:"id"`
	ProductID  string `json:"product_id" datahub:"id"`
	Quantity   int    `json:"quantity" datahub:"field"`
}

// relEntityConfig describes a pre-defined entity for relation property testing.
type relEntityConfig struct {
	name     string
	instance interface{}
	fields   []string // valid JSON field names
}

// relTestEntities returns all pre-defined entity configurations for relation tests.
func relTestEntities() []relEntityConfig {
	return []relEntityConfig{
		{
			name:     "rel_source",
			instance: RelSourceEntity{},
			fields:   []string{"merchant_id", "name", "email"},
		},
		{
			name:     "rel_target",
			instance: RelTargetEntity{},
			fields:   []string{"merchant_id", "product_id", "quantity"},
		},
	}
}

// genValidEntityName generates a random valid entity name with a unique suffix.
func genValidEntityName(t *rapid.T, prefix string) string {
	suffix := rapid.StringMatching(`[a-z]{3,8}`).Draw(t, prefix+"_suffix")
	return prefix + "_" + suffix
}

// genInvalidEntityName generates a random entity name that is guaranteed to not
// be registered (uses a prefix that won't match any registered entity).
func genInvalidEntityName(t *rapid.T) string {
	return "unregistered_" + rapid.StringMatching(`[a-z]{4,10}`).Draw(t, "invalidEntity")
}

// genInvalidFieldName generates a random field name that is guaranteed to not
// exist in any of our test entities.
func genInvalidFieldName(t *rapid.T) string {
	return "nonexistent_" + rapid.StringMatching(`[a-z]{4,10}`).Draw(t, "invalidField")
}

// TestProperty20_RelateSucceedsForRegisteredEntitiesWithValidFields verifies that
// for any registered entities with valid fields, Relate() succeeds and the
// relation is stored.
func TestProperty20_RelateSucceedsForRegisteredEntitiesWithValidFields(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		entities := relTestEntities()

		// Pick random source and target entity configs
		srcIdx := rapid.IntRange(0, len(entities)-1).Draw(t, "srcIdx")
		tgtIdx := rapid.IntRange(0, len(entities)-1).Draw(t, "tgtIdx")
		srcConfig := entities[srcIdx]
		tgtConfig := entities[tgtIdx]

		// Pick random valid fields from each entity
		srcFieldIdx := rapid.IntRange(0, len(srcConfig.fields)-1).Draw(t, "srcFieldIdx")
		tgtFieldIdx := rapid.IntRange(0, len(tgtConfig.fields)-1).Draw(t, "tgtFieldIdx")
		srcField := srcConfig.fields[srcFieldIdx]
		tgtField := tgtConfig.fields[tgtFieldIdx]

		// Create a fresh registry and register entities with unique names
		registry := datahub.NewRegistry()
		srcName := genValidEntityName(t, srcConfig.name)
		tgtName := genValidEntityName(t, tgtConfig.name)

		err := registry.Register(srcName, srcConfig.instance)
		if err != nil {
			t.Fatalf("failed to register source entity %s: %v", srcName, err)
		}
		err = registry.Register(tgtName, tgtConfig.instance)
		if err != nil {
			t.Fatalf("failed to register target entity %s: %v", tgtName, err)
		}

		// Property: Relate() succeeds for registered entities with valid fields
		err = registry.Relate(srcName, srcField, tgtName, tgtField)
		if err != nil {
			t.Fatalf("Relate(%q, %q, %q, %q) returned unexpected error: %v",
				srcName, srcField, tgtName, tgtField, err)
		}
	})
}

// TestProperty20_RelateFailsForUnregisteredEntity verifies that for any
// unregistered entity name, Relate() returns an error.
func TestProperty20_RelateFailsForUnregisteredEntity(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		entities := relTestEntities()

		// Register one valid entity
		registry := datahub.NewRegistry()
		validConfig := entities[0]
		validName := genValidEntityName(t, validConfig.name)
		err := registry.Register(validName, validConfig.instance)
		if err != nil {
			t.Fatalf("failed to register entity: %v", err)
		}

		// Generate an unregistered entity name
		invalidName := genInvalidEntityName(t)

		// Pick a valid field from the registered entity
		fieldIdx := rapid.IntRange(0, len(validConfig.fields)-1).Draw(t, "fieldIdx")
		validField := validConfig.fields[fieldIdx]

		// Test with unregistered source entity
		useAsSource := rapid.Bool().Draw(t, "useAsSource")

		if useAsSource {
			// Property: Relate() returns error when source entity is not registered
			err = registry.Relate(invalidName, validField, validName, validField)
			if err == nil {
				t.Fatalf("Relate(%q, %q, %q, %q) should have returned error for unregistered source entity",
					invalidName, validField, validName, validField)
			}
		} else {
			// Property: Relate() returns error when target entity is not registered
			err = registry.Relate(validName, validField, invalidName, validField)
			if err == nil {
				t.Fatalf("Relate(%q, %q, %q, %q) should have returned error for unregistered target entity",
					validName, validField, invalidName, validField)
			}
		}
	})
}

// TestProperty20_RelateFailsForNonexistentField verifies that for any
// nonexistent field name, Relate() returns an error.
func TestProperty20_RelateFailsForNonexistentField(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		entities := relTestEntities()

		// Register two valid entities
		registry := datahub.NewRegistry()
		srcConfig := entities[0]
		tgtConfig := entities[1]
		srcName := genValidEntityName(t, srcConfig.name)
		tgtName := genValidEntityName(t, tgtConfig.name)

		err := registry.Register(srcName, srcConfig.instance)
		if err != nil {
			t.Fatalf("failed to register source entity: %v", err)
		}
		err = registry.Register(tgtName, tgtConfig.instance)
		if err != nil {
			t.Fatalf("failed to register target entity: %v", err)
		}

		// Generate a nonexistent field name
		invalidField := genInvalidFieldName(t)

		// Pick valid fields for the other side
		srcFieldIdx := rapid.IntRange(0, len(srcConfig.fields)-1).Draw(t, "srcFieldIdx")
		tgtFieldIdx := rapid.IntRange(0, len(tgtConfig.fields)-1).Draw(t, "tgtFieldIdx")
		validSrcField := srcConfig.fields[srcFieldIdx]
		validTgtField := tgtConfig.fields[tgtFieldIdx]

		// Test with nonexistent field on source or target side
		useAsSourceField := rapid.Bool().Draw(t, "useAsSourceField")

		if useAsSourceField {
			// Property: Relate() returns error when source field does not exist
			err = registry.Relate(srcName, invalidField, tgtName, validTgtField)
			if err == nil {
				t.Fatalf("Relate(%q, %q, %q, %q) should have returned error for nonexistent source field",
					srcName, invalidField, tgtName, validTgtField)
			}
		} else {
			// Property: Relate() returns error when target field does not exist
			err = registry.Relate(srcName, validSrcField, tgtName, invalidField)
			if err == nil {
				t.Fatalf("Relate(%q, %q, %q, %q) should have returned error for nonexistent target field",
					srcName, validSrcField, tgtName, invalidField)
			}
		}
	})
}

// TestProperty20_RelateStoresRelationRetrievableByGetRelations verifies that
// after a successful Relate(), GetRelations() contains the declared relation.
func TestProperty20_RelateStoresRelationRetrievableByGetRelations(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		entities := relTestEntities()

		// Pick random source and target entity configs
		srcIdx := rapid.IntRange(0, len(entities)-1).Draw(t, "srcIdx")
		tgtIdx := rapid.IntRange(0, len(entities)-1).Draw(t, "tgtIdx")
		srcConfig := entities[srcIdx]
		tgtConfig := entities[tgtIdx]

		// Pick random valid fields
		srcFieldIdx := rapid.IntRange(0, len(srcConfig.fields)-1).Draw(t, "srcFieldIdx")
		tgtFieldIdx := rapid.IntRange(0, len(tgtConfig.fields)-1).Draw(t, "tgtFieldIdx")
		srcField := srcConfig.fields[srcFieldIdx]
		tgtField := tgtConfig.fields[tgtFieldIdx]

		// Create a fresh registry and register entities
		registry := datahub.NewRegistry()
		srcName := genValidEntityName(t, srcConfig.name)
		tgtName := genValidEntityName(t, tgtConfig.name)

		err := registry.Register(srcName, srcConfig.instance)
		if err != nil {
			t.Fatalf("failed to register source entity: %v", err)
		}
		err = registry.Register(tgtName, tgtConfig.instance)
		if err != nil {
			t.Fatalf("failed to register target entity: %v", err)
		}

		// Declare the relation
		err = registry.Relate(srcName, srcField, tgtName, tgtField)
		if err != nil {
			t.Fatalf("Relate() returned unexpected error: %v", err)
		}

		// Property: GetRelations() contains the declared relation
		relations := registry.GetRelations()
		found := false
		for _, rel := range relations {
			if rel.SourceEntity == srcName &&
				rel.SourceField == srcField &&
				rel.TargetEntity == tgtName &&
				rel.TargetField == tgtField {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("GetRelations() does not contain the declared relation: "+
				"source=%q.%q -> target=%q.%q, got %v",
				srcName, srcField, tgtName, tgtField, relations)
		}
	})
}

// TestProperty20_RelateValidatesAtInvocationTime verifies that Relate()
// validates at invocation time (not deferred). This means errors are returned
// immediately when Relate() is called, not at some later point.
func TestProperty20_RelateValidatesAtInvocationTime(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		entities := relTestEntities()

		registry := datahub.NewRegistry()
		validConfig := entities[0]
		validName := genValidEntityName(t, validConfig.name)
		err := registry.Register(validName, validConfig.instance)
		if err != nil {
			t.Fatalf("failed to register entity: %v", err)
		}

		// Generate invalid inputs
		invalidEntity := genInvalidEntityName(t)
		invalidField := genInvalidFieldName(t)
		validFieldIdx := rapid.IntRange(0, len(validConfig.fields)-1).Draw(t, "fieldIdx")
		validField := validConfig.fields[validFieldIdx]

		// Choose which type of invalid input to test
		testCase := rapid.IntRange(0, 2).Draw(t, "testCase")

		var relErr error
		switch testCase {
		case 0:
			// Invalid source entity - error should be returned immediately
			relErr = registry.Relate(invalidEntity, validField, validName, validField)
		case 1:
			// Invalid target entity - error should be returned immediately
			relErr = registry.Relate(validName, validField, invalidEntity, validField)
		case 2:
			// Invalid field - error should be returned immediately
			relErr = registry.Relate(validName, invalidField, validName, validField)
		}

		// Property: validation happens at invocation time - error is returned
		// immediately from the Relate() call, not deferred to a later point
		if relErr == nil {
			t.Fatalf("Relate() should have returned an error immediately at invocation time "+
				"for testCase=%d", testCase)
		}

		// Property: the error is a non-empty descriptive message
		if relErr.Error() == "" {
			t.Fatalf("Relate() returned an empty error message for testCase=%d", testCase)
		}

		// Property: no relation was stored (validation prevented storage)
		relations := registry.GetRelations()
		if len(relations) != 0 {
			t.Fatalf("expected 0 relations after failed Relate(), got %d", len(relations))
		}
	})
}
