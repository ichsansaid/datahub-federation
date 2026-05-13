package property

import (
	"testing"

	"github.com/datahub-federation/datahub-federation/pkg/datahub"
	"github.com/graphql-go/graphql"
	"pgregory.net/rapid"
)

// **Validates: Requirements 11.5, 11.6**
//
// Property 21: BuildGraphQLType Correctness
//
// For any registered entity with datahub-tagged fields, BuildGraphQLType() SHALL
// produce a graphql.Object where every tagged field in the struct has a
// corresponding GraphQL field with the correct type. Slice fields of registered
// entities SHALL be represented as GraphQL List types.

// --- Pre-defined test structs for GraphQL property testing ---

// GQLPropStringEntity has only string fields.
type GQLPropStringEntity struct {
	AccountID string `json:"account_id" datahub:"id"`
	Name      string `json:"name" datahub:"field"`
	Label     string `json:"label" datahub:"field"`
}

// GQLPropIntEntity has integer fields of various sizes.
type GQLPropIntEntity struct {
	RecordID string `json:"record_id" datahub:"id"`
	Count    int    `json:"count" datahub:"field"`
	Small    int8   `json:"small" datahub:"field"`
	Medium   int16  `json:"medium" datahub:"field"`
	Large    int32  `json:"large" datahub:"field"`
	Huge     int64  `json:"huge" datahub:"field"`
}

// GQLPropFloatEntity has float fields.
type GQLPropFloatEntity struct {
	MetricID string  `json:"metric_id" datahub:"id"`
	Value32  float32 `json:"value32" datahub:"field"`
	Value64  float64 `json:"value64" datahub:"field"`
}

// GQLPropBoolEntity has a boolean field.
type GQLPropBoolEntity struct {
	FlagID string `json:"flag_id" datahub:"id"`
	Active bool   `json:"active" datahub:"field"`
}

// GQLPropMixedEntity has a mix of all scalar types.
type GQLPropMixedEntity struct {
	ItemID      string  `json:"item_id" datahub:"id"`
	Title       string  `json:"title" datahub:"field"`
	Quantity    int     `json:"quantity" datahub:"field"`
	Price       float64 `json:"price" datahub:"field"`
	IsAvailable bool    `json:"is_available" datahub:"field"`
}

// GQLPropChildEntity is a child entity used in bundle tests.
type GQLPropChildEntity struct {
	ChildID string `json:"child_id" datahub:"id"`
	Value   string `json:"value" datahub:"field"`
	Score   int    `json:"score" datahub:"field"`
}

// GQLPropBundleEntity has a slice of a registered entity (bundle field).
type GQLPropBundleEntity struct {
	ParentID string               `json:"parent_id" datahub:"id"`
	Name     string               `json:"name" datahub:"field"`
	Children []GQLPropChildEntity `json:"children"`
}

// GQLPropSecondChildEntity is another child entity for multi-bundle tests.
type GQLPropSecondChildEntity struct {
	SecondID string  `json:"second_id" datahub:"id"`
	Amount   float64 `json:"amount" datahub:"field"`
}

// GQLPropMultiBundleEntity has multiple bundle fields.
type GQLPropMultiBundleEntity struct {
	OwnerID  string                     `json:"owner_id" datahub:"id"`
	Primary  []GQLPropChildEntity       `json:"primary"`
	Secondary []GQLPropSecondChildEntity `json:"secondary"`
}

// gqlTestConfig describes a struct configuration for GraphQL property testing.
type gqlTestConfig struct {
	name              string
	instance          interface{}
	datahubFieldCount int                    // number of datahub-tagged fields
	bundleFieldCount  int                    // number of bundle (slice of registered entity) fields
	fieldTypes        map[string]graphql.Output // jsonName -> expected GraphQL type
	bundleFields      map[string]string        // jsonName -> expected element entity name
}

// gqlTestConfigs returns all pre-defined struct configurations for GraphQL tests.
func gqlTestConfigs() []gqlTestConfig {
	return []gqlTestConfig{
		{
			name:              "string_entity",
			instance:          GQLPropStringEntity{},
			datahubFieldCount: 3,
			bundleFieldCount:  0,
			fieldTypes: map[string]graphql.Output{
				"account_id": graphql.String,
				"name":       graphql.String,
				"label":      graphql.String,
			},
			bundleFields: map[string]string{},
		},
		{
			name:              "int_entity",
			instance:          GQLPropIntEntity{},
			datahubFieldCount: 6,
			bundleFieldCount:  0,
			fieldTypes: map[string]graphql.Output{
				"record_id": graphql.String,
				"count":     graphql.Int,
				"small":     graphql.Int,
				"medium":    graphql.Int,
				"large":     graphql.Int,
				"huge":      graphql.Int,
			},
			bundleFields: map[string]string{},
		},
		{
			name:              "float_entity",
			instance:          GQLPropFloatEntity{},
			datahubFieldCount: 3,
			bundleFieldCount:  0,
			fieldTypes: map[string]graphql.Output{
				"metric_id": graphql.String,
				"value32":   graphql.Float,
				"value64":   graphql.Float,
			},
			bundleFields: map[string]string{},
		},
		{
			name:              "bool_entity",
			instance:          GQLPropBoolEntity{},
			datahubFieldCount: 2,
			bundleFieldCount:  0,
			fieldTypes: map[string]graphql.Output{
				"flag_id": graphql.String,
				"active":  graphql.Boolean,
			},
			bundleFields: map[string]string{},
		},
		{
			name:              "mixed_entity",
			instance:          GQLPropMixedEntity{},
			datahubFieldCount: 5,
			bundleFieldCount:  0,
			fieldTypes: map[string]graphql.Output{
				"item_id":      graphql.String,
				"title":        graphql.String,
				"quantity":     graphql.Int,
				"price":        graphql.Float,
				"is_available": graphql.Boolean,
			},
			bundleFields: map[string]string{},
		},
		{
			name:              "bundle_entity",
			instance:          GQLPropBundleEntity{},
			datahubFieldCount: 2,
			bundleFieldCount:  1,
			fieldTypes: map[string]graphql.Output{
				"parent_id": graphql.String,
				"name":      graphql.String,
			},
			bundleFields: map[string]string{
				"children": "gql_prop_child",
			},
		},
		{
			name:              "multi_bundle_entity",
			instance:          GQLPropMultiBundleEntity{},
			datahubFieldCount: 1,
			bundleFieldCount:  2,
			fieldTypes: map[string]graphql.Output{
				"owner_id": graphql.String,
			},
			bundleFields: map[string]string{
				"primary":   "gql_prop_child",
				"secondary": "gql_prop_second_child",
			},
		},
	}
}

// setupBundleRegistry creates a registry with child entities registered so
// bundle detection works correctly.
func setupBundleRegistry() *datahub.Registry {
	r := datahub.NewRegistry()
	// Register child entities that are referenced by bundle fields
	_ = r.Register("gql_prop_child", GQLPropChildEntity{})
	_ = r.Register("gql_prop_second_child", GQLPropSecondChildEntity{})
	return r
}

// TestProperty21_BuildGraphQLTypeReturnsNonNilObject verifies that for any
// registered entity, BuildGraphQLType returns a non-nil graphql.Object with
// the entity name (Req 11.5).
func TestProperty21_BuildGraphQLTypeReturnsNonNilObject(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		configs := gqlTestConfigs()
		idx := rapid.IntRange(0, len(configs)-1).Draw(t, "configIndex")
		config := configs[idx]

		suffix := rapid.StringMatching(`[a-z]{3,8}`).Draw(t, "suffix")
		entityName := config.name + "_" + suffix

		registry := setupBundleRegistry()
		err := registry.Register(entityName, config.instance)
		if err != nil {
			t.Fatalf("registration failed for %s: %v", entityName, err)
		}

		obj, err := registry.BuildGraphQLType(entityName)
		if err != nil {
			t.Fatalf("BuildGraphQLType failed for %s: %v", entityName, err)
		}

		// Property: BuildGraphQLType returns a non-nil graphql.Object
		if obj == nil {
			t.Fatalf("BuildGraphQLType returned nil for registered entity %s", entityName)
		}

		// Property: The object name matches the entity name
		if obj.Name() != entityName {
			t.Fatalf("expected GraphQL type name %q, got %q", entityName, obj.Name())
		}
	})
}

// TestProperty21_FieldCountMatchesDatahubPlusBundleFields verifies that the
// number of fields in the GraphQL type matches the number of datahub-tagged
// fields plus bundle fields (Req 11.5, 11.6).
func TestProperty21_FieldCountMatchesDatahubPlusBundleFields(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		configs := gqlTestConfigs()
		idx := rapid.IntRange(0, len(configs)-1).Draw(t, "configIndex")
		config := configs[idx]

		suffix := rapid.StringMatching(`[a-z]{3,8}`).Draw(t, "suffix")
		entityName := config.name + "_" + suffix

		registry := setupBundleRegistry()
		err := registry.Register(entityName, config.instance)
		if err != nil {
			t.Fatalf("registration failed for %s: %v", entityName, err)
		}

		obj, err := registry.BuildGraphQLType(entityName)
		if err != nil {
			t.Fatalf("BuildGraphQLType failed for %s: %v", entityName, err)
		}

		fields := obj.Fields()
		expectedCount := config.datahubFieldCount + config.bundleFieldCount

		// Property: field count = datahub-tagged fields + bundle fields
		if len(fields) != expectedCount {
			t.Fatalf("entity %s: expected %d fields (datahub:%d + bundle:%d), got %d",
				entityName, expectedCount, config.datahubFieldCount, config.bundleFieldCount, len(fields))
		}
	})
}

// TestProperty21_FieldNamesUseJSONNames verifies that each field in the GraphQL
// type uses the JSON name as the field name (Req 11.5).
func TestProperty21_FieldNamesUseJSONNames(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		configs := gqlTestConfigs()
		idx := rapid.IntRange(0, len(configs)-1).Draw(t, "configIndex")
		config := configs[idx]

		suffix := rapid.StringMatching(`[a-z]{3,8}`).Draw(t, "suffix")
		entityName := config.name + "_" + suffix

		registry := setupBundleRegistry()
		err := registry.Register(entityName, config.instance)
		if err != nil {
			t.Fatalf("registration failed for %s: %v", entityName, err)
		}

		obj, err := registry.BuildGraphQLType(entityName)
		if err != nil {
			t.Fatalf("BuildGraphQLType failed for %s: %v", entityName, err)
		}

		fields := obj.Fields()

		// Property: every expected datahub field is present with its JSON name
		for jsonName := range config.fieldTypes {
			if _, ok := fields[jsonName]; !ok {
				t.Fatalf("entity %s: expected field %q not found in GraphQL type", entityName, jsonName)
			}
		}

		// Property: every expected bundle field is present with its JSON name
		for jsonName := range config.bundleFields {
			if _, ok := fields[jsonName]; !ok {
				t.Fatalf("entity %s: expected bundle field %q not found in GraphQL type", entityName, jsonName)
			}
		}
	})
}

// TestProperty21_GoTypeToGraphQLTypeMapping verifies that Go type → GraphQL type
// mapping is correct: string→String, int→Int, float→Float, bool→Boolean (Req 11.5).
func TestProperty21_GoTypeToGraphQLTypeMapping(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		configs := gqlTestConfigs()
		idx := rapid.IntRange(0, len(configs)-1).Draw(t, "configIndex")
		config := configs[idx]

		suffix := rapid.StringMatching(`[a-z]{3,8}`).Draw(t, "suffix")
		entityName := config.name + "_" + suffix

		registry := setupBundleRegistry()
		err := registry.Register(entityName, config.instance)
		if err != nil {
			t.Fatalf("registration failed for %s: %v", entityName, err)
		}

		obj, err := registry.BuildGraphQLType(entityName)
		if err != nil {
			t.Fatalf("BuildGraphQLType failed for %s: %v", entityName, err)
		}

		fields := obj.Fields()

		// Property: each datahub field has the correct GraphQL scalar type
		for jsonName, expectedType := range config.fieldTypes {
			field, ok := fields[jsonName]
			if !ok {
				t.Fatalf("entity %s: field %q not found", entityName, jsonName)
			}
			if field.Type != expectedType {
				t.Fatalf("entity %s, field %q: expected GraphQL type %v, got %v",
					entityName, jsonName, expectedType, field.Type)
			}
		}
	})
}

// TestProperty21_BundleFieldsAreListTypes verifies that bundle fields (slice of
// registered entity) are represented as GraphQL List types (Req 11.6).
func TestProperty21_BundleFieldsAreListTypes(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Only test configs that have bundle fields
		bundleConfigs := []gqlTestConfig{}
		for _, c := range gqlTestConfigs() {
			if c.bundleFieldCount > 0 {
				bundleConfigs = append(bundleConfigs, c)
			}
		}

		idx := rapid.IntRange(0, len(bundleConfigs)-1).Draw(t, "configIndex")
		config := bundleConfigs[idx]

		suffix := rapid.StringMatching(`[a-z]{3,8}`).Draw(t, "suffix")
		entityName := config.name + "_" + suffix

		registry := setupBundleRegistry()
		err := registry.Register(entityName, config.instance)
		if err != nil {
			t.Fatalf("registration failed for %s: %v", entityName, err)
		}

		obj, err := registry.BuildGraphQLType(entityName)
		if err != nil {
			t.Fatalf("BuildGraphQLType failed for %s: %v", entityName, err)
		}

		fields := obj.Fields()

		// Property: each bundle field is a List type wrapping the correct entity object
		for jsonName, expectedEntityName := range config.bundleFields {
			field, ok := fields[jsonName]
			if !ok {
				t.Fatalf("entity %s: bundle field %q not found in GraphQL type", entityName, jsonName)
			}

			// Must be a List type
			listType, isList := field.Type.(*graphql.List)
			if !isList {
				t.Fatalf("entity %s, field %q: expected List type, got %T",
					entityName, jsonName, field.Type)
			}

			// The element type must be a graphql.Object with the correct name
			elemObj, isObj := listType.OfType.(*graphql.Object)
			if !isObj {
				t.Fatalf("entity %s, field %q: expected List element to be *graphql.Object, got %T",
					entityName, jsonName, listType.OfType)
			}

			if elemObj.Name() != expectedEntityName {
				t.Fatalf("entity %s, field %q: expected List element type name %q, got %q",
					entityName, jsonName, expectedEntityName, elemObj.Name())
			}
		}
	})
}
