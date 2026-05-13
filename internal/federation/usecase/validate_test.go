package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/datahub-federation/datahub-federation/internal/federation/domain"
)

// mockSchemaRegistryClient is a test double for SchemaRegistryClient.
type mockSchemaRegistryClient struct {
	schemas map[string]*domain.EntitySchema
}

func (m *mockSchemaRegistryClient) GetEntitySchema(ctx context.Context, entityName string) (*domain.EntitySchema, error) {
	schema, ok := m.schemas[entityName]
	if !ok {
		return nil, errors.New("entity not found")
	}
	return schema, nil
}

func newMockRegistry(schemas map[string]*domain.EntitySchema) *mockSchemaRegistryClient {
	return &mockSchemaRegistryClient{schemas: schemas}
}

func defaultSchemas() map[string]*domain.EntitySchema {
	return map[string]*domain.EntitySchema{
		"merchant": {
			Name: "merchant",
			Fields: []domain.FieldSchema{
				{Name: "merchant_id", Type: "string", IsID: true},
				{Name: "name", Type: "string"},
				{Name: "email", Type: "string"},
				{Name: "secret_key", Type: "string"},
			},
		},
		"order": {
			Name: "order",
			Fields: []domain.FieldSchema{
				{Name: "order_id", Type: "string", IsID: true},
				{Name: "merchant_id", Type: "string"},
				{Name: "amount", Type: "float64"},
				{Name: "status", Type: "string"},
			},
		},
	}
}

func TestRequestValidator_Validate_Success(t *testing.T) {
	registry := newMockRegistry(defaultSchemas())
	validator := NewRequestValidator(registry)

	viewConfig := &domain.ViewConfig{
		ID:               "view-1",
		TenantID:         "tenant-1",
		Name:             "default",
		RestrictedFields: []string{},
	}

	err := validator.Validate(
		context.Background(),
		viewConfig,
		[]string{"merchant", "order"},
		map[string][]string{
			"merchant": {"merchant_id", "name"},
			"order":    {"order_id", "amount"},
		},
	)

	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
}

func TestRequestValidator_Validate_UnknownEntity(t *testing.T) {
	registry := newMockRegistry(defaultSchemas())
	validator := NewRequestValidator(registry)

	viewConfig := &domain.ViewConfig{
		ID:               "view-1",
		TenantID:         "tenant-1",
		Name:             "default",
		RestrictedFields: []string{},
	}

	err := validator.Validate(
		context.Background(),
		viewConfig,
		[]string{"merchant", "nonexistent_entity"},
		map[string][]string{
			"merchant": {"merchant_id"},
		},
	)

	if err == nil {
		t.Fatal("expected error, got nil")
	}

	valErr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	if valErr.StatusCode != 400 {
		t.Errorf("expected status 400, got %d", valErr.StatusCode)
	}

	found := false
	for _, d := range valErr.Details {
		if d == "unknown entity: nonexistent_entity" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected detail about unknown entity, got: %v", valErr.Details)
	}
}

func TestRequestValidator_Validate_UnknownField(t *testing.T) {
	registry := newMockRegistry(defaultSchemas())
	validator := NewRequestValidator(registry)

	viewConfig := &domain.ViewConfig{
		ID:               "view-1",
		TenantID:         "tenant-1",
		Name:             "default",
		RestrictedFields: []string{},
	}

	err := validator.Validate(
		context.Background(),
		viewConfig,
		[]string{"merchant"},
		map[string][]string{
			"merchant": {"merchant_id", "nonexistent_field"},
		},
	)

	if err == nil {
		t.Fatal("expected error, got nil")
	}

	valErr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	if valErr.StatusCode != 400 {
		t.Errorf("expected status 400, got %d", valErr.StatusCode)
	}

	found := false
	for _, d := range valErr.Details {
		if d == "unknown field: merchant.nonexistent_field" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected detail about unknown field, got: %v", valErr.Details)
	}
}

func TestRequestValidator_Validate_RestrictedFieldQualified(t *testing.T) {
	registry := newMockRegistry(defaultSchemas())
	validator := NewRequestValidator(registry)

	viewConfig := &domain.ViewConfig{
		ID:               "view-1",
		TenantID:         "tenant-1",
		Name:             "default",
		RestrictedFields: []string{"merchant.secret_key"},
	}

	err := validator.Validate(
		context.Background(),
		viewConfig,
		[]string{"merchant"},
		map[string][]string{
			"merchant": {"merchant_id", "secret_key"},
		},
	)

	if err == nil {
		t.Fatal("expected error, got nil")
	}

	valErr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	if valErr.StatusCode != 403 {
		t.Errorf("expected status 403, got %d", valErr.StatusCode)
	}

	found := false
	for _, d := range valErr.Details {
		if d == "access denied for field: merchant.secret_key" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected detail about restricted field, got: %v", valErr.Details)
	}
}

func TestRequestValidator_Validate_RestrictedFieldUnqualified(t *testing.T) {
	registry := newMockRegistry(defaultSchemas())
	validator := NewRequestValidator(registry)

	viewConfig := &domain.ViewConfig{
		ID:               "view-1",
		TenantID:         "tenant-1",
		Name:             "default",
		RestrictedFields: []string{"secret_key"},
	}

	err := validator.Validate(
		context.Background(),
		viewConfig,
		[]string{"merchant"},
		map[string][]string{
			"merchant": {"merchant_id", "secret_key"},
		},
	)

	if err == nil {
		t.Fatal("expected error, got nil")
	}

	valErr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	if valErr.StatusCode != 403 {
		t.Errorf("expected status 403, got %d", valErr.StatusCode)
	}
}

func TestRequestValidator_Validate_CollectsAllErrors(t *testing.T) {
	registry := newMockRegistry(defaultSchemas())
	validator := NewRequestValidator(registry)

	viewConfig := &domain.ViewConfig{
		ID:               "view-1",
		TenantID:         "tenant-1",
		Name:             "default",
		RestrictedFields: []string{},
	}

	// Request with multiple unknown entities and fields
	err := validator.Validate(
		context.Background(),
		viewConfig,
		[]string{"unknown1", "unknown2", "merchant"},
		map[string][]string{
			"merchant": {"merchant_id", "bad_field"},
		},
	)

	if err == nil {
		t.Fatal("expected error, got nil")
	}

	valErr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	if valErr.StatusCode != 400 {
		t.Errorf("expected status 400, got %d", valErr.StatusCode)
	}

	// Should collect all unknown entities and fields
	if len(valErr.Details) < 3 {
		t.Errorf("expected at least 3 details (2 unknown entities + 1 unknown field), got %d: %v", len(valErr.Details), valErr.Details)
	}
}

func TestRequestValidator_Validate_400TakesPrecedenceOver403(t *testing.T) {
	registry := newMockRegistry(defaultSchemas())
	validator := NewRequestValidator(registry)

	viewConfig := &domain.ViewConfig{
		ID:               "view-1",
		TenantID:         "tenant-1",
		Name:             "default",
		RestrictedFields: []string{"merchant.secret_key"},
	}

	// Request with both unknown entity AND restricted field
	err := validator.Validate(
		context.Background(),
		viewConfig,
		[]string{"unknown_entity", "merchant"},
		map[string][]string{
			"merchant": {"secret_key"},
		},
	)

	if err == nil {
		t.Fatal("expected error, got nil")
	}

	valErr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	// 400 should take precedence over 403
	if valErr.StatusCode != 400 {
		t.Errorf("expected status 400 (takes precedence over 403), got %d", valErr.StatusCode)
	}
}

func TestRequestValidator_Validate_EmptyRequest(t *testing.T) {
	registry := newMockRegistry(defaultSchemas())
	validator := NewRequestValidator(registry)

	viewConfig := &domain.ViewConfig{
		ID:               "view-1",
		TenantID:         "tenant-1",
		Name:             "default",
		RestrictedFields: []string{},
	}

	err := validator.Validate(
		context.Background(),
		viewConfig,
		[]string{},
		map[string][]string{},
	)

	if err != nil {
		t.Fatalf("expected no error for empty request, got: %v", err)
	}
}

func TestRequestValidator_Validate_NoFieldsRequested(t *testing.T) {
	registry := newMockRegistry(defaultSchemas())
	validator := NewRequestValidator(registry)

	viewConfig := &domain.ViewConfig{
		ID:               "view-1",
		TenantID:         "tenant-1",
		Name:             "default",
		RestrictedFields: []string{},
	}

	// Request entities but no specific fields
	err := validator.Validate(
		context.Background(),
		viewConfig,
		[]string{"merchant", "order"},
		map[string][]string{},
	)

	if err != nil {
		t.Fatalf("expected no error when no fields requested, got: %v", err)
	}
}

// --- ValidateGraphQLQuery tests ---

func TestRequestValidator_ValidateGraphQLQuery_ValidQuery(t *testing.T) {
	validator := NewRequestValidator(nil)

	tests := []struct {
		name  string
		query string
	}{
		{"shorthand query", `{ merchant { merchant_id name } }`},
		{"named query", `query GetMerchant { merchant { merchant_id name } }`},
		{"query with variables", `query GetOrder($id: ID!) { order(id: $id) { order_id amount } }`},
		{"mutation", `mutation CreateOrder { createOrder(input: {amount: 100}) { order_id } }`},
		{"subscription", `subscription OnOrder { orderCreated { order_id } }`},
		{"fragment", `fragment MerchantFields on Merchant { merchant_id name }`},
		{"nested query", `{ merchant { orders { order_id items { item_id } } } }`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validator.ValidateGraphQLQuery(tt.query)
			if err != nil {
				t.Errorf("expected no error for valid query %q, got: %v", tt.query, err)
			}
		})
	}
}

func TestRequestValidator_ValidateGraphQLQuery_EmptyQuery(t *testing.T) {
	validator := NewRequestValidator(nil)

	err := validator.ValidateGraphQLQuery("")
	if err == nil {
		t.Fatal("expected error for empty query, got nil")
	}

	valErr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	if valErr.StatusCode != 400 {
		t.Errorf("expected status 400, got %d", valErr.StatusCode)
	}
}

func TestRequestValidator_ValidateGraphQLQuery_UnbalancedBraces(t *testing.T) {
	validator := NewRequestValidator(nil)

	tests := []struct {
		name  string
		query string
	}{
		{"missing closing brace", `{ merchant { name }`},
		{"extra closing brace", `{ merchant { name } } }`},
		{"only opening brace", `{`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validator.ValidateGraphQLQuery(tt.query)
			if err == nil {
				t.Errorf("expected error for unbalanced braces in %q, got nil", tt.query)
			}

			valErr, ok := err.(*ValidationError)
			if !ok {
				t.Fatalf("expected *ValidationError, got %T", err)
			}

			if valErr.StatusCode != 400 {
				t.Errorf("expected status 400, got %d", valErr.StatusCode)
			}
		})
	}
}

func TestRequestValidator_ValidateGraphQLQuery_UnbalancedParentheses(t *testing.T) {
	validator := NewRequestValidator(nil)

	err := validator.ValidateGraphQLQuery(`query GetOrder($id: ID! { order(id: $id) { order_id } }`)
	if err == nil {
		t.Fatal("expected error for unbalanced parentheses, got nil")
	}

	valErr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	if valErr.StatusCode != 400 {
		t.Errorf("expected status 400, got %d", valErr.StatusCode)
	}
}

func TestRequestValidator_ValidateGraphQLQuery_NoSelectionSet(t *testing.T) {
	validator := NewRequestValidator(nil)

	err := validator.ValidateGraphQLQuery(`query GetMerchant`)
	if err == nil {
		t.Fatal("expected error for query without selection set, got nil")
	}

	valErr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	if valErr.StatusCode != 400 {
		t.Errorf("expected status 400, got %d", valErr.StatusCode)
	}
}

func TestRequestValidator_ValidateGraphQLQuery_InvalidPrefix(t *testing.T) {
	validator := NewRequestValidator(nil)

	err := validator.ValidateGraphQLQuery(`SELECT * FROM merchants { id }`)
	if err == nil {
		t.Fatal("expected error for invalid prefix, got nil")
	}

	valErr, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	if valErr.StatusCode != 400 {
		t.Errorf("expected status 400, got %d", valErr.StatusCode)
	}
}

func TestRequestValidator_ValidateGraphQLQuery_StringsIgnored(t *testing.T) {
	validator := NewRequestValidator(nil)

	// Braces inside strings should not affect balance
	query := `query { merchant(filter: "name contains {test}") { merchant_id } }`
	err := validator.ValidateGraphQLQuery(query)
	if err != nil {
		t.Errorf("expected no error (braces in strings should be ignored), got: %v", err)
	}
}

func TestValidationError_Error(t *testing.T) {
	tests := []struct {
		name     string
		err      *ValidationError
		expected string
	}{
		{
			name: "with details",
			err: &ValidationError{
				StatusCode: 400,
				Message:    "Request validation failed",
				Details:    []string{"unknown entity: foo", "unknown field: bar.baz"},
			},
			expected: "Request validation failed: unknown entity: foo; unknown field: bar.baz",
		},
		{
			name: "without details",
			err: &ValidationError{
				StatusCode: 400,
				Message:    "Invalid request",
				Details:    []string{},
			},
			expected: "Invalid request",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err.Error(); got != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, got)
			}
		})
	}
}
