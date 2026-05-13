package property

import (
	"context"
	"fmt"
	"testing"

	feddomain "github.com/datahub-federation/datahub-federation/internal/federation/domain"
	fedusecase "github.com/datahub-federation/datahub-federation/internal/federation/usecase"
	"pgregory.net/rapid"
)

// **Validates: Requirements 14.1, 14.2, 14.3, 14.5**
//
// Property 22: Request Validation Before Fetch
//
// The Federation Engine SHALL perform all validation checks before making any
// requests to API Source endpoints. Specifically:
// 1. For any request with an entity not in the schema registry, validation SHALL return a 400 error
// 2. For any request with a field not in the entity's schema, validation SHALL return a 400 error
// 3. For any request with a restricted field, validation SHALL return a 403 error
// 4. All validation happens before any fetch (the validator doesn't make outbound calls)

// --- Mock SchemaRegistryClient for Property Tests ---

// trackingSchemaRegistryClient is a mock that records which entities were looked up.
// It allows us to verify that validation uses only the schema registry (local lookup)
// and does NOT make any outbound API Source calls.
type trackingSchemaRegistryClient struct {
	schemas      map[string]*feddomain.EntitySchema
	lookupCount  int
	lookedUpKeys []string
}

func newTrackingSchemaRegistry(schemas map[string]*feddomain.EntitySchema) *trackingSchemaRegistryClient {
	return &trackingSchemaRegistryClient{
		schemas:      schemas,
		lookupCount:  0,
		lookedUpKeys: nil,
	}
}

func (m *trackingSchemaRegistryClient) GetEntitySchema(_ context.Context, entityName string) (*feddomain.EntitySchema, error) {
	m.lookupCount++
	m.lookedUpKeys = append(m.lookedUpKeys, entityName)
	schema, ok := m.schemas[entityName]
	if !ok {
		return nil, fmt.Errorf("entity %q not found in schema registry", entityName)
	}
	return schema, nil
}

// --- Generators ---

// genValEntityName generates a valid entity name for validation property tests.
func genValEntityName(t *rapid.T, label string) string {
	return rapid.StringMatching(`[a-z][a-z0-9_]{2,10}`).Draw(t, label)
}

// genValFieldName generates a valid field name for validation property tests.
func genValFieldName(t *rapid.T, label string) string {
	return rapid.StringMatching(`[a-z][a-z0-9_]{2,10}`).Draw(t, label)
}

// genValInvalidName generates a name guaranteed to not be in a given set.
func genValInvalidName(t *rapid.T, validSet map[string]bool, label string) string {
	for {
		name := rapid.StringMatching(`[a-z][a-z0-9_]{2,10}`).Draw(t, label)
		if !validSet[name] {
			return name
		}
	}
}

// buildSchemaRegistry creates a schema registry with the given entities and their fields.
func buildSchemaRegistry(entities map[string][]string) map[string]*feddomain.EntitySchema {
	schemas := make(map[string]*feddomain.EntitySchema)
	for entityName, fields := range entities {
		fieldSchemas := make([]feddomain.FieldSchema, len(fields))
		for i, f := range fields {
			fieldSchemas[i] = feddomain.FieldSchema{
				Name: f,
				Type: "string",
				IsID: i == 0, // first field is ID
			}
		}
		schemas[entityName] = &feddomain.EntitySchema{
			Name:   entityName,
			Fields: fieldSchemas,
		}
	}
	return schemas
}

// --- Property 22.1: Unknown Entity Returns 400 ---

// TestProperty22_UnknownEntity_Returns400 verifies that for any request with an
// entity not in the schema registry, validation SHALL return a 400 error.
func TestProperty22_UnknownEntity_Returns400(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a set of known entities with fields.
		numEntities := rapid.IntRange(1, 5).Draw(t, "numEntities")
		knownEntities := make(map[string][]string)
		entitySet := make(map[string]bool)

		for i := 0; i < numEntities; i++ {
			for {
				name := genValEntityName(t, fmt.Sprintf("entity_%d", i))
				if !entitySet[name] {
					entitySet[name] = true
					numFields := rapid.IntRange(1, 4).Draw(t, fmt.Sprintf("numFields_%d", i))
					fields := make([]string, numFields)
					fieldSet := make(map[string]bool)
					for j := 0; j < numFields; j++ {
						for {
							f := genValFieldName(t, fmt.Sprintf("field_%d_%d", i, j))
							if !fieldSet[f] {
								fields[j] = f
								fieldSet[f] = true
								break
							}
						}
					}
					knownEntities[name] = fields
					break
				}
			}
		}

		// Generate at least one unknown entity name.
		numUnknown := rapid.IntRange(1, 3).Draw(t, "numUnknown")
		unknownEntities := make([]string, numUnknown)
		for i := 0; i < numUnknown; i++ {
			unknownEntities[i] = genValInvalidName(t, entitySet, fmt.Sprintf("unknown_%d", i))
		}

		// Build the request with a mix of known and unknown entities.
		requestedEntities := make([]string, 0, numUnknown)
		requestedEntities = append(requestedEntities, unknownEntities...)

		// Optionally include some known entities too.
		includeKnown := rapid.Bool().Draw(t, "includeKnown")
		if includeKnown {
			for name := range knownEntities {
				requestedEntities = append(requestedEntities, name)
				break // just add one known entity
			}
		}

		// Setup
		schemas := buildSchemaRegistry(knownEntities)
		registry := newTrackingSchemaRegistry(schemas)
		validator := fedusecase.NewRequestValidator(registry)

		viewConfig := &feddomain.ViewConfig{
			ID:               "view-prop22",
			TenantID:         "tenant-prop22",
			Name:             "test-view",
			RestrictedFields: []string{},
		}

		// Execute validation
		err := validator.Validate(
			context.Background(),
			viewConfig,
			requestedEntities,
			map[string][]string{},
		)

		// Property: MUST return an error with status 400.
		if err == nil {
			t.Fatalf("expected validation error for unknown entities %v, got nil", unknownEntities)
		}

		valErr, ok := err.(*fedusecase.ValidationError)
		if !ok {
			t.Fatalf("expected *fedusecase.ValidationError, got %T: %v", err, err)
		}

		if valErr.StatusCode != 400 {
			t.Fatalf("expected HTTP status 400 for unknown entity, got %d", valErr.StatusCode)
		}

		// Verify that each unknown entity is mentioned in the error details.
		for _, unknownEntity := range unknownEntities {
			found := false
			expectedDetail := fmt.Sprintf("unknown entity: %s", unknownEntity)
			for _, d := range valErr.Details {
				if d == expectedDetail {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("expected detail %q in error, got: %v", expectedDetail, valErr.Details)
			}
		}
	})
}

// --- Property 22.2: Unknown Field Returns 400 ---

// TestProperty22_UnknownField_Returns400 verifies that for any request with a
// field not in the entity's schema, validation SHALL return a 400 error.
func TestProperty22_UnknownField_Returns400(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a known entity with known fields.
		entityName := genValEntityName(t, "entityName")
		numFields := rapid.IntRange(1, 5).Draw(t, "numFields")
		knownFields := make([]string, numFields)
		fieldSet := make(map[string]bool)
		for i := 0; i < numFields; i++ {
			for {
				f := genValFieldName(t, fmt.Sprintf("field_%d", i))
				if !fieldSet[f] {
					knownFields[i] = f
					fieldSet[f] = true
					break
				}
			}
		}

		// Generate at least one unknown field name.
		numUnknownFields := rapid.IntRange(1, 3).Draw(t, "numUnknownFields")
		unknownFields := make([]string, numUnknownFields)
		for i := 0; i < numUnknownFields; i++ {
			unknownFields[i] = genValInvalidName(t, fieldSet, fmt.Sprintf("unknownField_%d", i))
		}

		// Build request: request the known entity with some unknown fields.
		requestedFields := make([]string, 0)
		// Optionally include some known fields.
		includeKnownFields := rapid.Bool().Draw(t, "includeKnownFields")
		if includeKnownFields && len(knownFields) > 0 {
			idx := rapid.IntRange(0, len(knownFields)-1).Draw(t, "knownFieldIdx")
			requestedFields = append(requestedFields, knownFields[idx])
		}
		requestedFields = append(requestedFields, unknownFields...)

		// Setup
		schemas := buildSchemaRegistry(map[string][]string{entityName: knownFields})
		registry := newTrackingSchemaRegistry(schemas)
		validator := fedusecase.NewRequestValidator(registry)

		viewConfig := &feddomain.ViewConfig{
			ID:               "view-prop22",
			TenantID:         "tenant-prop22",
			Name:             "test-view",
			RestrictedFields: []string{},
		}

		// Execute validation
		err := validator.Validate(
			context.Background(),
			viewConfig,
			[]string{entityName},
			map[string][]string{
				entityName: requestedFields,
			},
		)

		// Property: MUST return an error with status 400.
		if err == nil {
			t.Fatalf("expected validation error for unknown fields %v on entity %q, got nil",
				unknownFields, entityName)
		}

		valErr, ok := err.(*fedusecase.ValidationError)
		if !ok {
			t.Fatalf("expected *fedusecase.ValidationError, got %T: %v", err, err)
		}

		if valErr.StatusCode != 400 {
			t.Fatalf("expected HTTP status 400 for unknown field, got %d", valErr.StatusCode)
		}

		// Verify that each unknown field is mentioned in the error details.
		for _, unknownField := range unknownFields {
			found := false
			expectedDetail := fmt.Sprintf("unknown field: %s.%s", entityName, unknownField)
			for _, d := range valErr.Details {
				if d == expectedDetail {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("expected detail %q in error, got: %v", expectedDetail, valErr.Details)
			}
		}
	})
}

// --- Property 22.3: Restricted Field Returns 403 ---

// TestProperty22_RestrictedField_Returns403 verifies that for any request with a
// restricted field, validation SHALL return a 403 error.
func TestProperty22_RestrictedField_Returns403(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a known entity with known fields.
		entityName := genValEntityName(t, "entityName")
		numFields := rapid.IntRange(2, 6).Draw(t, "numFields")
		knownFields := make([]string, numFields)
		fieldSet := make(map[string]bool)
		for i := 0; i < numFields; i++ {
			for {
				f := genValFieldName(t, fmt.Sprintf("field_%d", i))
				if !fieldSet[f] {
					knownFields[i] = f
					fieldSet[f] = true
					break
				}
			}
		}

		// Pick at least one field to be restricted.
		numRestricted := rapid.IntRange(1, numFields-1).Draw(t, "numRestricted")
		restrictedFields := make([]string, numRestricted)
		restrictedSet := make(map[string]bool)
		for i := 0; i < numRestricted; i++ {
			for {
				idx := rapid.IntRange(0, numFields-1).Draw(t, fmt.Sprintf("restrictedIdx_%d", i))
				qualifiedField := fmt.Sprintf("%s.%s", entityName, knownFields[idx])
				if !restrictedSet[qualifiedField] {
					restrictedFields[i] = qualifiedField
					restrictedSet[qualifiedField] = true
					break
				}
			}
		}

		// Build request: request the entity with at least one restricted field.
		// Pick one restricted field to include in the request.
		restrictedIdx := rapid.IntRange(0, numRestricted-1).Draw(t, "requestRestrictedIdx")
		// Extract just the field name from "entity.field" format.
		restrictedFieldName := knownFields[0] // fallback
		for i, f := range knownFields {
			qualifiedField := fmt.Sprintf("%s.%s", entityName, f)
			if qualifiedField == restrictedFields[restrictedIdx] {
				restrictedFieldName = knownFields[i]
				break
			}
		}

		requestedFields := []string{restrictedFieldName}

		// Setup
		schemas := buildSchemaRegistry(map[string][]string{entityName: knownFields})
		registry := newTrackingSchemaRegistry(schemas)
		validator := fedusecase.NewRequestValidator(registry)

		viewConfig := &feddomain.ViewConfig{
			ID:               "view-prop22",
			TenantID:         "tenant-prop22",
			Name:             "test-view",
			RestrictedFields: restrictedFields,
		}

		// Execute validation
		err := validator.Validate(
			context.Background(),
			viewConfig,
			[]string{entityName},
			map[string][]string{
				entityName: requestedFields,
			},
		)

		// Property: MUST return an error with status 403.
		if err == nil {
			t.Fatalf("expected validation error for restricted field %q, got nil",
				restrictedFields[restrictedIdx])
		}

		valErr, ok := err.(*fedusecase.ValidationError)
		if !ok {
			t.Fatalf("expected *fedusecase.ValidationError, got %T: %v", err, err)
		}

		if valErr.StatusCode != 403 {
			t.Fatalf("expected HTTP status 403 for restricted field, got %d", valErr.StatusCode)
		}

		// Verify that the restricted field is mentioned in the error details.
		found := false
		for _, d := range valErr.Details {
			expectedDetail := fmt.Sprintf("access denied for field: %s.%s", entityName, restrictedFieldName)
			if d == expectedDetail {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected detail about restricted field %q in error, got: %v",
				restrictedFieldName, valErr.Details)
		}
	})
}

// --- Property 22.4: Validation Does Not Make Outbound Calls ---

// TestProperty22_ValidationNoOutboundCalls verifies that the validator only uses
// the schema registry (local lookup) and does NOT make any outbound API Source calls.
// The validator's only external dependency is SchemaRegistryClient — it never calls
// API Source endpoints directly.
func TestProperty22_ValidationNoOutboundCalls(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate known entities with fields.
		numEntities := rapid.IntRange(1, 4).Draw(t, "numEntities")
		knownEntities := make(map[string][]string)
		entitySet := make(map[string]bool)
		allEntityNames := make([]string, 0, numEntities)

		for i := 0; i < numEntities; i++ {
			for {
				name := genValEntityName(t, fmt.Sprintf("entity_%d", i))
				if !entitySet[name] {
					entitySet[name] = true
					numFields := rapid.IntRange(1, 4).Draw(t, fmt.Sprintf("numFields_%d", i))
					fields := make([]string, numFields)
					fieldSet := make(map[string]bool)
					for j := 0; j < numFields; j++ {
						for {
							f := genValFieldName(t, fmt.Sprintf("field_%d_%d", i, j))
							if !fieldSet[f] {
								fields[j] = f
								fieldSet[f] = true
								break
							}
						}
					}
					knownEntities[name] = fields
					allEntityNames = append(allEntityNames, name)
					break
				}
			}
		}

		// Decide what kind of invalid request to generate.
		requestType := rapid.IntRange(0, 2).Draw(t, "requestType")

		var requestedEntities []string
		requestedFields := make(map[string][]string)
		var restrictedFields []string

		switch requestType {
		case 0:
			// Unknown entity
			unknownEntity := genValInvalidName(t, entitySet, "unknownEntity")
			requestedEntities = []string{unknownEntity}
		case 1:
			// Unknown field on a known entity
			entityIdx := rapid.IntRange(0, len(allEntityNames)-1).Draw(t, "entityIdx")
			entity := allEntityNames[entityIdx]
			fieldSet := make(map[string]bool)
			for _, f := range knownEntities[entity] {
				fieldSet[f] = true
			}
			unknownField := genValInvalidName(t, fieldSet, "unknownField")
			requestedEntities = []string{entity}
			requestedFields[entity] = []string{unknownField}
		case 2:
			// Restricted field
			entityIdx := rapid.IntRange(0, len(allEntityNames)-1).Draw(t, "entityIdx")
			entity := allEntityNames[entityIdx]
			fields := knownEntities[entity]
			fieldIdx := rapid.IntRange(0, len(fields)-1).Draw(t, "fieldIdx")
			restrictedField := fmt.Sprintf("%s.%s", entity, fields[fieldIdx])
			restrictedFields = []string{restrictedField}
			requestedEntities = []string{entity}
			requestedFields[entity] = []string{fields[fieldIdx]}
		}

		// Setup with tracking registry
		schemas := buildSchemaRegistry(knownEntities)
		registry := newTrackingSchemaRegistry(schemas)
		validator := fedusecase.NewRequestValidator(registry)

		viewConfig := &feddomain.ViewConfig{
			ID:               "view-prop22",
			TenantID:         "tenant-prop22",
			Name:             "test-view",
			RestrictedFields: restrictedFields,
		}

		// Execute validation
		err := validator.Validate(
			context.Background(),
			viewConfig,
			requestedEntities,
			requestedFields,
		)

		// Property: validation MUST return an error (since we always generate invalid requests).
		if err == nil {
			t.Fatalf("expected validation error for invalid request (type=%d), got nil", requestType)
		}

		valErr, ok := err.(*fedusecase.ValidationError)
		if !ok {
			t.Fatalf("expected *fedusecase.ValidationError, got %T: %v", err, err)
		}

		// Property: the error status must be 400 or 403 (never anything else).
		if valErr.StatusCode != 400 && valErr.StatusCode != 403 {
			t.Fatalf("expected HTTP status 400 or 403, got %d", valErr.StatusCode)
		}

		// Property: the validator only interacts with the SchemaRegistryClient.
		// It does NOT make any outbound API Source calls.
		// The tracking registry only counts GetEntitySchema calls — these are
		// local schema lookups, NOT outbound API Source fetches.
		// The validator's Validate method should only call GetEntitySchema for
		// the requested entities (at most once per entity).
		if registry.lookupCount > len(requestedEntities) {
			t.Fatalf("validator made %d schema lookups for %d requested entities — "+
				"should not exceed number of requested entities",
				registry.lookupCount, len(requestedEntities))
		}

		// Verify that only requested entities were looked up.
		requestedSet := make(map[string]bool)
		for _, e := range requestedEntities {
			requestedSet[e] = true
		}
		for _, key := range registry.lookedUpKeys {
			if !requestedSet[key] {
				t.Fatalf("validator looked up entity %q which was not in the request — "+
					"validator should only look up requested entities", key)
			}
		}
	})
}

// --- Property 22.5: Valid Request Passes Validation ---

// TestProperty22_ValidRequest_PassesValidation verifies that for any request with
// only known entities, known fields, and no restricted fields, validation SHALL pass.
func TestProperty22_ValidRequest_PassesValidation(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate known entities with fields.
		numEntities := rapid.IntRange(1, 4).Draw(t, "numEntities")
		knownEntities := make(map[string][]string)
		entitySet := make(map[string]bool)
		allEntityNames := make([]string, 0, numEntities)

		for i := 0; i < numEntities; i++ {
			for {
				name := genValEntityName(t, fmt.Sprintf("entity_%d", i))
				if !entitySet[name] {
					entitySet[name] = true
					numFields := rapid.IntRange(1, 4).Draw(t, fmt.Sprintf("numFields_%d", i))
					fields := make([]string, numFields)
					fieldSet := make(map[string]bool)
					for j := 0; j < numFields; j++ {
						for {
							f := genValFieldName(t, fmt.Sprintf("field_%d_%d", i, j))
							if !fieldSet[f] {
								fields[j] = f
								fieldSet[f] = true
								break
							}
						}
					}
					knownEntities[name] = fields
					allEntityNames = append(allEntityNames, name)
					break
				}
			}
		}

		// Build a valid request: pick some known entities and their known fields.
		numRequested := rapid.IntRange(1, numEntities).Draw(t, "numRequested")
		requestedEntities := allEntityNames[:numRequested]
		requestedFields := make(map[string][]string)

		for _, entity := range requestedEntities {
			fields := knownEntities[entity]
			numRequestedFields := rapid.IntRange(0, len(fields)).Draw(t, fmt.Sprintf("numReqFields_%s", entity))
			if numRequestedFields > 0 {
				requestedFields[entity] = fields[:numRequestedFields]
			}
		}

		// No restricted fields — all fields are accessible.
		schemas := buildSchemaRegistry(knownEntities)
		registry := newTrackingSchemaRegistry(schemas)
		validator := fedusecase.NewRequestValidator(registry)

		viewConfig := &feddomain.ViewConfig{
			ID:               "view-prop22",
			TenantID:         "tenant-prop22",
			Name:             "test-view",
			RestrictedFields: []string{},
		}

		// Execute validation
		err := validator.Validate(
			context.Background(),
			viewConfig,
			requestedEntities,
			requestedFields,
		)

		// Property: valid requests MUST pass validation without error.
		if err != nil {
			t.Fatalf("expected no error for valid request with entities %v, got: %v",
				requestedEntities, err)
		}
	})
}
