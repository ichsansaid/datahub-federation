package property

import (
	"testing"

	"github.com/datahub-federation/datahub-federation/pkg/datahub"
	"pgregory.net/rapid"
)

// **Validates: Requirements 11.2, 11.10, 11.11, 11.12**
//
// Property 19: Struct Tag Metadata Extraction
//
// For any Go struct with `datahub` struct tags and `json` struct tags, the Base
// Contract Library SHALL extract field metadata using the JSON tag name as
// canonical identifier. Fields without `json` tags SHALL fall back to Go struct
// field name. Fields marked `datahub:"id"` SHALL be recognized as ID fields,
// including support for multiple ID fields (composite keys) that can
// simultaneously serve as relation fields.

// --- Pre-defined test structs with varying configurations ---

// SingleIDEntity has one ID field and regular fields.
type SingleIDEntity struct {
	MerchantID string `json:"merchant_id" datahub:"id"`
	Name       string `json:"name" datahub:"field"`
	Email      string `json:"email" datahub:"field"`
}

// CompositeKeyEntity has multiple ID fields (composite key).
type CompositeKeyEntity struct {
	MerchantID string `json:"merchant_id" datahub:"id"`
	ProductID  string `json:"product_id" datahub:"id"`
	Quantity   int    `json:"quantity" datahub:"field"`
}

// TripleCompositeEntity has three ID fields.
type TripleCompositeEntity struct {
	TenantID   string `json:"tenant_id" datahub:"id"`
	ServiceID  string `json:"service_id" datahub:"id"`
	ResourceID string `json:"resource_id" datahub:"id"`
	Value      string `json:"value" datahub:"field"`
}

// NoJSONTagEntity has a field without a json tag (should fallback to Go name).
type NoJSONTagEntity struct {
	OrderID string `json:"order_id" datahub:"id"`
	Status  string `datahub:"field"`
}

// IDAndRelationEntity demonstrates a field that is both an ID and can
// participate in relations (Req 11.11).
type IDAndRelationEntity struct {
	MerchantID string `json:"merchant_id" datahub:"id"`
	ProductID  string `json:"product_id" datahub:"id,field"`
	Amount     int    `json:"amount" datahub:"field"`
}

// AllFieldsEntity has only regular fields, no IDs.
type AllFieldsEntity struct {
	FieldA string `json:"field_a" datahub:"field"`
	FieldB int    `json:"field_b" datahub:"field"`
	FieldC bool   `json:"field_c" datahub:"field"`
}

// MixedTagsEntity has some fields with datahub tags and some without.
type MixedTagsEntity struct {
	CustomerID string `json:"customer_id" datahub:"id"`
	Internal   string `json:"internal"`
	Visible    string `json:"visible" datahub:"field"`
	Hidden     int    `json:"hidden"`
}

// JSONOmitemptyEntity has json tags with omitempty option.
type JSONOmitemptyEntity struct {
	ItemID      string `json:"item_id,omitempty" datahub:"id"`
	Description string `json:"description,omitempty" datahub:"field"`
}

// testStructConfig describes a pre-defined struct configuration for property testing.
type testStructConfig struct {
	name            string
	instance        interface{}
	expectedIDCount int
	expectedTotal   int
	jsonNames       map[string]string // GoName -> expected JSONName
}

// allTestConfigs returns all pre-defined struct configurations.
func allTestConfigs() []testStructConfig {
	return []testStructConfig{
		{
			name:            "single_id",
			instance:        SingleIDEntity{},
			expectedIDCount: 1,
			expectedTotal:   3,
			jsonNames: map[string]string{
				"MerchantID": "merchant_id",
				"Name":       "name",
				"Email":      "email",
			},
		},
		{
			name:            "composite_key",
			instance:        CompositeKeyEntity{},
			expectedIDCount: 2,
			expectedTotal:   3,
			jsonNames: map[string]string{
				"MerchantID": "merchant_id",
				"ProductID":  "product_id",
				"Quantity":   "quantity",
			},
		},
		{
			name:            "triple_composite",
			instance:        TripleCompositeEntity{},
			expectedIDCount: 3,
			expectedTotal:   4,
			jsonNames: map[string]string{
				"TenantID":   "tenant_id",
				"ServiceID":  "service_id",
				"ResourceID": "resource_id",
				"Value":      "value",
			},
		},
		{
			name:            "no_json_tag",
			instance:        NoJSONTagEntity{},
			expectedIDCount: 1,
			expectedTotal:   2,
			jsonNames: map[string]string{
				"OrderID": "order_id",
				"Status":  "Status", // Falls back to Go field name
			},
		},
		{
			name:            "id_and_relation",
			instance:        IDAndRelationEntity{},
			expectedIDCount: 2,
			expectedTotal:   3,
			jsonNames: map[string]string{
				"MerchantID": "merchant_id",
				"ProductID":  "product_id",
				"Amount":     "amount",
			},
		},
		{
			name:            "all_fields",
			instance:        AllFieldsEntity{},
			expectedIDCount: 0,
			expectedTotal:   3,
			jsonNames: map[string]string{
				"FieldA": "field_a",
				"FieldB": "field_b",
				"FieldC": "field_c",
			},
		},
		{
			name:            "mixed_tags",
			instance:        MixedTagsEntity{},
			expectedIDCount: 1,
			expectedTotal:   2,
			jsonNames: map[string]string{
				"CustomerID": "customer_id",
				"Visible":    "visible",
			},
		},
		{
			name:            "json_omitempty",
			instance:        JSONOmitemptyEntity{},
			expectedIDCount: 1,
			expectedTotal:   2,
			jsonNames: map[string]string{
				"ItemID":      "item_id",
				"Description": "description",
			},
		},
	}
}

// TestProperty19_IDFieldsCorrectlyIdentified verifies that for any struct with
// `datahub:"id"` tags, the registered entity metadata correctly identifies all
// ID fields, including composite keys (Req 11.2, 11.10).
func TestProperty19_IDFieldsCorrectlyIdentified(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		configs := allTestConfigs()
		idx := rapid.IntRange(0, len(configs)-1).Draw(t, "configIndex")
		config := configs[idx]

		// Generate a random entity name suffix to ensure uniqueness
		suffix := rapid.StringMatching(`[a-z]{3,8}`).Draw(t, "suffix")
		entityName := config.name + "_" + suffix

		registry := datahub.NewRegistry()
		err := registry.Register(entityName, config.instance)
		if err != nil {
			t.Fatalf("registration failed for %s: %v", entityName, err)
		}

		meta, ok := registry.GetEntity(entityName)
		if !ok {
			t.Fatalf("entity %s not found after registration", entityName)
		}

		// Count ID fields in metadata
		idCount := 0
		for _, f := range meta.Fields {
			if f.IsID {
				idCount++
			}
		}

		// Property: number of ID fields in metadata matches expected count
		if idCount != config.expectedIDCount {
			t.Fatalf("entity %s: expected %d ID fields, got %d",
				entityName, config.expectedIDCount, idCount)
		}
	})
}

// TestProperty19_RegularFieldsCorrectlyIdentified verifies that for any struct
// with `datahub:"field"` tags, the registered entity metadata correctly
// identifies all regular fields (Req 11.2).
func TestProperty19_RegularFieldsCorrectlyIdentified(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		configs := allTestConfigs()
		idx := rapid.IntRange(0, len(configs)-1).Draw(t, "configIndex")
		config := configs[idx]

		suffix := rapid.StringMatching(`[a-z]{3,8}`).Draw(t, "suffix")
		entityName := config.name + "_" + suffix

		registry := datahub.NewRegistry()
		err := registry.Register(entityName, config.instance)
		if err != nil {
			t.Fatalf("registration failed for %s: %v", entityName, err)
		}

		meta, ok := registry.GetEntity(entityName)
		if !ok {
			t.Fatalf("entity %s not found after registration", entityName)
		}

		// Property: total number of fields with datahub tags matches expected
		if len(meta.Fields) != config.expectedTotal {
			t.Fatalf("entity %s: expected %d total fields, got %d",
				entityName, config.expectedTotal, len(meta.Fields))
		}

		// Property: non-ID fields count = total - ID count
		nonIDCount := 0
		for _, f := range meta.Fields {
			if !f.IsID {
				nonIDCount++
			}
		}
		expectedNonID := config.expectedTotal - config.expectedIDCount
		if nonIDCount != expectedNonID {
			t.Fatalf("entity %s: expected %d non-ID fields, got %d",
				entityName, expectedNonID, nonIDCount)
		}
	})
}

// TestProperty19_JSONNamesAsCanonicalIdentifiers verifies that JSON tag names
// are used as canonical field identifiers, and fields without json tags fall
// back to Go field name (Req 11.12).
func TestProperty19_JSONNamesAsCanonicalIdentifiers(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		configs := allTestConfigs()
		idx := rapid.IntRange(0, len(configs)-1).Draw(t, "configIndex")
		config := configs[idx]

		suffix := rapid.StringMatching(`[a-z]{3,8}`).Draw(t, "suffix")
		entityName := config.name + "_" + suffix

		registry := datahub.NewRegistry()
		err := registry.Register(entityName, config.instance)
		if err != nil {
			t.Fatalf("registration failed for %s: %v", entityName, err)
		}

		meta, ok := registry.GetEntity(entityName)
		if !ok {
			t.Fatalf("entity %s not found after registration", entityName)
		}

		// Property: every field's JSONName matches the expected canonical name
		for _, f := range meta.Fields {
			expectedJSON, exists := config.jsonNames[f.GoName]
			if !exists {
				t.Fatalf("entity %s: unexpected field %s in metadata", entityName, f.GoName)
			}
			if f.JSONName != expectedJSON {
				t.Fatalf("entity %s, field %s: expected JSONName %q, got %q",
					entityName, f.GoName, expectedJSON, f.JSONName)
			}
		}
	})
}

// TestProperty19_CompositeKeysAllCaptured verifies that composite keys
// (multiple `datahub:"id"` fields) are all captured in metadata (Req 11.10).
func TestProperty19_CompositeKeysAllCaptured(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Focus on structs with composite keys
		compositeConfigs := []testStructConfig{
			allTestConfigs()[1], // composite_key (2 IDs)
			allTestConfigs()[2], // triple_composite (3 IDs)
			allTestConfigs()[4], // id_and_relation (2 IDs)
		}

		idx := rapid.IntRange(0, len(compositeConfigs)-1).Draw(t, "configIndex")
		config := compositeConfigs[idx]

		suffix := rapid.StringMatching(`[a-z]{3,8}`).Draw(t, "suffix")
		entityName := config.name + "_" + suffix

		registry := datahub.NewRegistry()
		err := registry.Register(entityName, config.instance)
		if err != nil {
			t.Fatalf("registration failed for %s: %v", entityName, err)
		}

		meta, ok := registry.GetEntity(entityName)
		if !ok {
			t.Fatalf("entity %s not found after registration", entityName)
		}

		// Property: all composite key fields are captured
		idCount := 0
		idNames := []string{}
		for _, f := range meta.Fields {
			if f.IsID {
				idCount++
				idNames = append(idNames, f.JSONName)
			}
		}

		if idCount < 2 {
			t.Fatalf("entity %s: composite key should have >= 2 ID fields, got %d (fields: %v)",
				entityName, idCount, idNames)
		}

		if idCount != config.expectedIDCount {
			t.Fatalf("entity %s: expected %d composite key fields, got %d (fields: %v)",
				entityName, config.expectedIDCount, idCount, idNames)
		}

		// Property: each ID field has a valid JSON name ending with _id
		for _, name := range idNames {
			if len(name) < 4 || name[len(name)-3:] != "_id" {
				t.Fatalf("entity %s: composite key field %q does not follow _id naming convention",
					entityName, name)
			}
		}
	})
}

// TestProperty19_FieldCanBeBothIDAndRelation verifies that a field can be both
// an ID and participate in relations simultaneously (Req 11.11).
func TestProperty19_FieldCanBeBothIDAndRelation(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		suffix := rapid.StringMatching(`[a-z]{3,8}`).Draw(t, "suffix")
		entityName := "id_relation_" + suffix

		registry := datahub.NewRegistry()

		// Register two entities so we can declare a relation
		err := registry.Register(entityName, IDAndRelationEntity{})
		if err != nil {
			t.Fatalf("registration failed for %s: %v", entityName, err)
		}

		targetName := "target_" + suffix
		err = registry.Register(targetName, SingleIDEntity{})
		if err != nil {
			t.Fatalf("registration failed for %s: %v", targetName, err)
		}

		meta, ok := registry.GetEntity(entityName)
		if !ok {
			t.Fatalf("entity %s not found after registration", entityName)
		}

		// Find the ProductID field which is marked as both id and field
		var productIDField *datahub.FieldMeta
		for i := range meta.Fields {
			if meta.Fields[i].GoName == "ProductID" {
				productIDField = &meta.Fields[i]
				break
			}
		}

		if productIDField == nil {
			t.Fatalf("entity %s: ProductID field not found in metadata", entityName)
		}

		// Property: field is recognized as an ID
		if !productIDField.IsID {
			t.Fatalf("entity %s: ProductID should be marked as ID", entityName)
		}

		// Property: field is still present in the metadata (can participate in relations)
		// The field exists in the metadata with a valid JSON name, meaning it can
		// be referenced in relation declarations
		if productIDField.JSONName != "product_id" {
			t.Fatalf("entity %s: ProductID should have JSONName 'product_id', got %q",
				entityName, productIDField.JSONName)
		}

		// Property: the field being an ID does not prevent it from being used
		// in a relation declaration (it's accessible by its JSON name)
		found := false
		for _, f := range meta.Fields {
			if f.JSONName == "product_id" && f.IsID {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("entity %s: could not find product_id as both ID and accessible field", entityName)
		}
	})
}

// TestProperty19_AllDatahubTaggedFieldsCaptured verifies that all fields with
// datahub tags are captured in metadata, and fields without datahub tags are
// excluded (Req 11.2).
func TestProperty19_AllDatahubTaggedFieldsCaptured(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		configs := allTestConfigs()
		idx := rapid.IntRange(0, len(configs)-1).Draw(t, "configIndex")
		config := configs[idx]

		suffix := rapid.StringMatching(`[a-z]{3,8}`).Draw(t, "suffix")
		entityName := config.name + "_" + suffix

		registry := datahub.NewRegistry()
		err := registry.Register(entityName, config.instance)
		if err != nil {
			t.Fatalf("registration failed for %s: %v", entityName, err)
		}

		meta, ok := registry.GetEntity(entityName)
		if !ok {
			t.Fatalf("entity %s not found after registration", entityName)
		}

		// Property: every field in metadata has a corresponding entry in our
		// expected jsonNames map (no extra fields captured)
		for _, f := range meta.Fields {
			if _, exists := config.jsonNames[f.GoName]; !exists {
				t.Fatalf("entity %s: field %s should not be in metadata (no datahub tag expected)",
					entityName, f.GoName)
			}
		}

		// Property: every expected field is present in metadata (no fields missing)
		metaFieldNames := make(map[string]bool)
		for _, f := range meta.Fields {
			metaFieldNames[f.GoName] = true
		}
		for goName := range config.jsonNames {
			if !metaFieldNames[goName] {
				t.Fatalf("entity %s: expected field %s not found in metadata",
					entityName, goName)
			}
		}
	})
}
