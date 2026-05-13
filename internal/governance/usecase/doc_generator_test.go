package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
)

// --- DocGenerator Tests ---

func TestDocGenerator_Generate_Success(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()

	// Setup view with a template referencing "Merchant" entity.
	tenantRepo.views["v1"] = &domain.TenantView{
		ID:       "v1",
		TenantID: "t1",
		Name:     "merchant-view",
		ResponseFormat: domain.TransformTemplate,
		ResponseTemplate: &domain.ResponseTemplate{
			Root: domain.TemplateNode{Entity: "Merchant"},
		},
		RestrictedFields: []string{"Merchant.secret_key"},
	}

	// Setup schema for "Merchant" entity.
	schemaRepo.versions["Merchant"] = &domain.SchemaVersion{
		ID:          "Merchant-v1",
		ServiceName: "Merchant",
		Version:     1,
		Schema: domain.SchemaMetadata{
			Entities: []domain.EntitySchema{
				{
					Name: "Merchant",
					Fields: []domain.FieldSchema{
						{Name: "merchant_id", Type: "string", IsID: true},
						{Name: "name", Type: "string"},
						{Name: "email", Type: "string"},
						{Name: "secret_key", Type: "string"},
					},
				},
			},
		},
	}

	dg := NewDocGenerator(schemaRepo, tenantRepo)

	spec, err := dg.Generate(context.Background(), "t1", "merchant-view")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if spec == nil {
		t.Fatal("expected non-nil spec")
	}

	// Verify Info section.
	if spec.Info.Title != "merchant-view" {
		t.Errorf("expected title 'merchant-view', got %q", spec.Info.Title)
	}
	if spec.OpenAPI != "3.0.3" {
		t.Errorf("expected OpenAPI version '3.0.3', got %q", spec.OpenAPI)
	}

	// Verify /data path exists.
	pathItem := spec.Paths.Find("/data")
	if pathItem == nil {
		t.Fatal("expected /data path to exist")
	}
	if pathItem.Get == nil {
		t.Fatal("expected GET operation on /data")
	}

	// Verify response schema.
	resp := pathItem.Get.Responses.Status(200)
	if resp == nil {
		t.Fatal("expected 200 response")
	}
	mediaType := resp.Value.Content["application/json"]
	if mediaType == nil {
		t.Fatal("expected application/json content type")
	}

	// Verify entity schema in response.
	responseSchema := mediaType.Schema.Value
	if responseSchema == nil {
		t.Fatal("expected response schema")
	}

	merchantArray := responseSchema.Properties["Merchant"]
	if merchantArray == nil {
		t.Fatal("expected Merchant property in response schema")
	}

	// Merchant should be an array type.
	if merchantArray.Value.Type == nil || (*merchantArray.Value.Type)[0] != "array" {
		t.Error("expected Merchant to be array type")
	}

	// Check items schema (the entity object).
	merchantSchema := merchantArray.Value.Items.Value
	if merchantSchema == nil {
		t.Fatal("expected Merchant items schema")
	}

	// Verify accessible fields are present.
	if merchantSchema.Properties["merchant_id"] == nil {
		t.Error("expected merchant_id field to be present")
	}
	if merchantSchema.Properties["name"] == nil {
		t.Error("expected name field to be present")
	}
	if merchantSchema.Properties["email"] == nil {
		t.Error("expected email field to be present")
	}

	// Verify restricted field is excluded.
	if merchantSchema.Properties["secret_key"] != nil {
		t.Error("expected secret_key field to be excluded (restricted)")
	}
}

func TestDocGenerator_Generate_ExcludesRestrictedFields(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()

	tenantRepo.views["v1"] = &domain.TenantView{
		ID:       "v1",
		TenantID: "t1",
		Name:     "restricted-view",
		ResponseFormat: domain.TransformTemplate,
		ResponseTemplate: &domain.ResponseTemplate{
			Root: domain.TemplateNode{Entity: "User"},
		},
		RestrictedFields: []string{"User.password", "User.ssn"},
	}

	schemaRepo.versions["User"] = &domain.SchemaVersion{
		ID:          "User-v1",
		ServiceName: "User",
		Version:     1,
		Schema: domain.SchemaMetadata{
			Entities: []domain.EntitySchema{
				{
					Name: "User",
					Fields: []domain.FieldSchema{
						{Name: "user_id", Type: "string", IsID: true},
						{Name: "username", Type: "string"},
						{Name: "password", Type: "string"},
						{Name: "ssn", Type: "string"},
						{Name: "email", Type: "string"},
					},
				},
			},
		},
	}

	dg := NewDocGenerator(schemaRepo, tenantRepo)

	spec, err := dg.Generate(context.Background(), "t1", "restricted-view")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	pathItem := spec.Paths.Find("/data")
	mediaType := pathItem.Get.Responses.Status(200).Value.Content["application/json"]
	userArray := mediaType.Schema.Value.Properties["User"]
	userSchema := userArray.Value.Items.Value

	// Accessible fields should be present.
	if userSchema.Properties["user_id"] == nil {
		t.Error("expected user_id to be present")
	}
	if userSchema.Properties["username"] == nil {
		t.Error("expected username to be present")
	}
	if userSchema.Properties["email"] == nil {
		t.Error("expected email to be present")
	}

	// Restricted fields should be excluded.
	if userSchema.Properties["password"] != nil {
		t.Error("expected password to be excluded")
	}
	if userSchema.Properties["ssn"] != nil {
		t.Error("expected ssn to be excluded")
	}
}

func TestDocGenerator_Generate_TypeMapping(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()

	tenantRepo.views["v1"] = &domain.TenantView{
		ID:       "v1",
		TenantID: "t1",
		Name:     "types-view",
		ResponseFormat: domain.TransformTemplate,
		ResponseTemplate: &domain.ResponseTemplate{
			Root: domain.TemplateNode{Entity: "Product"},
		},
	}

	schemaRepo.versions["Product"] = &domain.SchemaVersion{
		ID:          "Product-v1",
		ServiceName: "Product",
		Version:     1,
		Schema: domain.SchemaMetadata{
			Entities: []domain.EntitySchema{
				{
					Name: "Product",
					Fields: []domain.FieldSchema{
						{Name: "product_id", Type: "string", IsID: true},
						{Name: "quantity", Type: "int"},
						{Name: "price", Type: "float64"},
						{Name: "is_active", Type: "bool"},
						{Name: "count", Type: "int32"},
						{Name: "rating", Type: "float32"},
					},
				},
			},
		},
	}

	dg := NewDocGenerator(schemaRepo, tenantRepo)

	spec, err := dg.Generate(context.Background(), "t1", "types-view")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	pathItem := spec.Paths.Find("/data")
	mediaType := pathItem.Get.Responses.Status(200).Value.Content["application/json"]
	productArray := mediaType.Schema.Value.Properties["Product"]
	productSchema := productArray.Value.Items.Value

	// Verify type mappings.
	tests := []struct {
		field        string
		expectedType string
	}{
		{"product_id", "string"},
		{"quantity", "integer"},
		{"price", "number"},
		{"is_active", "boolean"},
		{"count", "integer"},
		{"rating", "number"},
	}

	for _, tc := range tests {
		fieldSchema := productSchema.Properties[tc.field]
		if fieldSchema == nil {
			t.Errorf("expected field %q to be present", tc.field)
			continue
		}
		actualType := (*fieldSchema.Value.Type)[0]
		if actualType != tc.expectedType {
			t.Errorf("field %q: expected type %q, got %q", tc.field, tc.expectedType, actualType)
		}
	}
}

func TestDocGenerator_Generate_ExampleValues(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()

	tenantRepo.views["v1"] = &domain.TenantView{
		ID:       "v1",
		TenantID: "t1",
		Name:     "example-view",
		ResponseFormat: domain.TransformTemplate,
		ResponseTemplate: &domain.ResponseTemplate{
			Root: domain.TemplateNode{Entity: "Item"},
		},
	}

	schemaRepo.versions["Item"] = &domain.SchemaVersion{
		ID:          "Item-v1",
		ServiceName: "Item",
		Version:     1,
		Schema: domain.SchemaMetadata{
			Entities: []domain.EntitySchema{
				{
					Name: "Item",
					Fields: []domain.FieldSchema{
						{Name: "name", Type: "string"},
						{Name: "count", Type: "int"},
						{Name: "price", Type: "float64"},
						{Name: "active", Type: "bool"},
					},
				},
			},
		},
	}

	dg := NewDocGenerator(schemaRepo, tenantRepo)

	spec, err := dg.Generate(context.Background(), "t1", "example-view")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	pathItem := spec.Paths.Find("/data")
	mediaType := pathItem.Get.Responses.Status(200).Value.Content["application/json"]
	itemArray := mediaType.Schema.Value.Properties["Item"]
	itemSchema := itemArray.Value.Items.Value

	// Verify example values.
	if itemSchema.Properties["name"].Value.Example != "example_value" {
		t.Errorf("expected string example 'example_value', got %v", itemSchema.Properties["name"].Value.Example)
	}
	if itemSchema.Properties["count"].Value.Example != 0 {
		t.Errorf("expected integer example 0, got %v", itemSchema.Properties["count"].Value.Example)
	}
	if itemSchema.Properties["price"].Value.Example != 0.0 {
		t.Errorf("expected number example 0.0, got %v", itemSchema.Properties["price"].Value.Example)
	}
	if itemSchema.Properties["active"].Value.Example != true {
		t.Errorf("expected boolean example true, got %v", itemSchema.Properties["active"].Value.Example)
	}
}

func TestDocGenerator_Generate_FieldDescriptions(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()

	tenantRepo.views["v1"] = &domain.TenantView{
		ID:       "v1",
		TenantID: "t1",
		Name:     "desc-view",
		ResponseFormat: domain.TransformTemplate,
		ResponseTemplate: &domain.ResponseTemplate{
			Root: domain.TemplateNode{Entity: "Order"},
		},
	}

	schemaRepo.versions["Order"] = &domain.SchemaVersion{
		ID:          "Order-v1",
		ServiceName: "Order",
		Version:     1,
		Schema: domain.SchemaMetadata{
			Entities: []domain.EntitySchema{
				{
					Name: "Order",
					Fields: []domain.FieldSchema{
						{Name: "order_id", Type: "string", IsID: true},
						{Name: "total_amount", Type: "float64"},
					},
				},
			},
		},
	}

	dg := NewDocGenerator(schemaRepo, tenantRepo)

	spec, err := dg.Generate(context.Background(), "t1", "desc-view")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	pathItem := spec.Paths.Find("/data")
	mediaType := pathItem.Get.Responses.Status(200).Value.Content["application/json"]
	orderArray := mediaType.Schema.Value.Properties["Order"]
	orderSchema := orderArray.Value.Items.Value

	// Verify field descriptions use field name.
	if orderSchema.Properties["order_id"].Value.Description != "order_id" {
		t.Errorf("expected description 'order_id', got %q", orderSchema.Properties["order_id"].Value.Description)
	}
	if orderSchema.Properties["total_amount"].Value.Description != "total_amount" {
		t.Errorf("expected description 'total_amount', got %q", orderSchema.Properties["total_amount"].Value.Description)
	}
}

func TestDocGenerator_Generate_MultipleEntities(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()

	tenantRepo.views["v1"] = &domain.TenantView{
		ID:       "v1",
		TenantID: "t1",
		Name:     "multi-view",
		ResponseFormat: domain.TransformTemplate,
		ResponseTemplate: &domain.ResponseTemplate{
			Root: domain.TemplateNode{
				Entity: "Merchant",
				Children: []domain.TemplateNode{
					{Entity: "Product"},
				},
			},
		},
	}

	schemaRepo.versions["Merchant"] = &domain.SchemaVersion{
		ID:          "Merchant-v1",
		ServiceName: "Merchant",
		Version:     1,
		Schema: domain.SchemaMetadata{
			Entities: []domain.EntitySchema{
				{
					Name: "Merchant",
					Fields: []domain.FieldSchema{
						{Name: "merchant_id", Type: "string", IsID: true},
						{Name: "name", Type: "string"},
					},
				},
			},
		},
	}

	schemaRepo.versions["Product"] = &domain.SchemaVersion{
		ID:          "Product-v1",
		ServiceName: "Product",
		Version:     1,
		Schema: domain.SchemaMetadata{
			Entities: []domain.EntitySchema{
				{
					Name: "Product",
					Fields: []domain.FieldSchema{
						{Name: "product_id", Type: "string", IsID: true},
						{Name: "title", Type: "string"},
						{Name: "price", Type: "float64"},
					},
				},
			},
		},
	}

	dg := NewDocGenerator(schemaRepo, tenantRepo)

	spec, err := dg.Generate(context.Background(), "t1", "multi-view")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	pathItem := spec.Paths.Find("/data")
	mediaType := pathItem.Get.Responses.Status(200).Value.Content["application/json"]
	responseSchema := mediaType.Schema.Value

	// Both entities should be present.
	if responseSchema.Properties["Merchant"] == nil {
		t.Error("expected Merchant in response schema")
	}
	if responseSchema.Properties["Product"] == nil {
		t.Error("expected Product in response schema")
	}
}

func TestDocGenerator_Generate_EmptyTenantID_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	dg := NewDocGenerator(schemaRepo, tenantRepo)

	_, err := dg.Generate(context.Background(), "", "view-name")
	if err == nil {
		t.Fatal("expected error for empty tenant ID")
	}
}

func TestDocGenerator_Generate_EmptyViewName_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	dg := NewDocGenerator(schemaRepo, tenantRepo)

	_, err := dg.Generate(context.Background(), "t1", "")
	if err == nil {
		t.Fatal("expected error for empty view name")
	}
}

func TestDocGenerator_Generate_ViewNotFound_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()
	dg := NewDocGenerator(schemaRepo, tenantRepo)

	_, err := dg.Generate(context.Background(), "t1", "nonexistent-view")
	if err == nil {
		t.Fatal("expected error for nonexistent view")
	}
}

func TestDocGenerator_Generate_GetViewError_Propagates(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.getViewErr = errors.New("db connection failed")
	schemaRepo := newMockSchemaRepoForTenant()
	dg := NewDocGenerator(schemaRepo, tenantRepo)

	_, err := dg.Generate(context.Background(), "t1", "some-view")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestDocGenerator_Generate_AllFieldsRestricted_NoEntityInSpec(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()

	tenantRepo.views["v1"] = &domain.TenantView{
		ID:       "v1",
		TenantID: "t1",
		Name:     "all-restricted",
		ResponseFormat: domain.TransformTemplate,
		ResponseTemplate: &domain.ResponseTemplate{
			Root: domain.TemplateNode{Entity: "Secret"},
		},
		RestrictedFields: []string{"Secret.field_a", "Secret.field_b"},
	}

	schemaRepo.versions["Secret"] = &domain.SchemaVersion{
		ID:          "Secret-v1",
		ServiceName: "Secret",
		Version:     1,
		Schema: domain.SchemaMetadata{
			Entities: []domain.EntitySchema{
				{
					Name: "Secret",
					Fields: []domain.FieldSchema{
						{Name: "field_a", Type: "string"},
						{Name: "field_b", Type: "string"},
					},
				},
			},
		},
	}

	dg := NewDocGenerator(schemaRepo, tenantRepo)

	spec, err := dg.Generate(context.Background(), "t1", "all-restricted")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// The spec should still be valid but with no entity properties in the response.
	pathItem := spec.Paths.Find("/data")
	mediaType := pathItem.Get.Responses.Status(200).Value.Content["application/json"]
	responseSchema := mediaType.Schema.Value

	// Secret entity should not appear since all fields are restricted.
	if responseSchema.Properties["Secret"] != nil {
		t.Error("expected Secret entity to be excluded when all fields are restricted")
	}
}

func TestDocGenerator_Generate_NoTemplate_EmptySpec(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	schemaRepo := newMockSchemaRepoForTenant()

	// View with no ResponseTemplate (flatten mode, no entity references).
	tenantRepo.views["v1"] = &domain.TenantView{
		ID:             "v1",
		TenantID:       "t1",
		Name:           "flat-view",
		ResponseFormat: domain.TransformFlatten,
	}

	dg := NewDocGenerator(schemaRepo, tenantRepo)

	spec, err := dg.Generate(context.Background(), "t1", "flat-view")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Spec should be valid but with empty response properties.
	if spec.Info.Title != "flat-view" {
		t.Errorf("expected title 'flat-view', got %q", spec.Info.Title)
	}

	pathItem := spec.Paths.Find("/data")
	if pathItem == nil {
		t.Fatal("expected /data path")
	}
}

// --- Helper function tests ---

func TestMapGoTypeToOpenAPI(t *testing.T) {
	tests := []struct {
		goType   string
		expected string
	}{
		{"string", "string"},
		{"int", "integer"},
		{"int8", "integer"},
		{"int16", "integer"},
		{"int32", "integer"},
		{"int64", "integer"},
		{"uint", "integer"},
		{"uint8", "integer"},
		{"uint16", "integer"},
		{"uint32", "integer"},
		{"uint64", "integer"},
		{"float32", "number"},
		{"float64", "number"},
		{"bool", "boolean"},
		{"unknown", "string"},
		{"", "string"},
	}

	for _, tc := range tests {
		result := mapGoTypeToOpenAPI(tc.goType)
		if result != tc.expected {
			t.Errorf("mapGoTypeToOpenAPI(%q) = %q, want %q", tc.goType, result, tc.expected)
		}
	}
}

func TestExampleValueForType(t *testing.T) {
	tests := []struct {
		openAPIType string
		expected    interface{}
	}{
		{"string", "example_value"},
		{"integer", 0},
		{"number", 0.0},
		{"boolean", true},
		{"unknown", "example_value"},
	}

	for _, tc := range tests {
		result := exampleValueForType(tc.openAPIType)
		if result != tc.expected {
			t.Errorf("exampleValueForType(%q) = %v, want %v", tc.openAPIType, result, tc.expected)
		}
	}
}

func TestDeduplicateStrings(t *testing.T) {
	tests := []struct {
		input    []string
		expected []string
	}{
		{[]string{"a", "b", "c"}, []string{"a", "b", "c"}},
		{[]string{"a", "a", "b"}, []string{"a", "b"}},
		{[]string{"x", "y", "x", "z", "y"}, []string{"x", "y", "z"}},
		{nil, nil},
		{[]string{}, nil},
	}

	for _, tc := range tests {
		result := deduplicateStrings(tc.input)
		if len(result) != len(tc.expected) {
			t.Errorf("deduplicateStrings(%v) = %v, want %v", tc.input, result, tc.expected)
			continue
		}
		for i := range result {
			if result[i] != tc.expected[i] {
				t.Errorf("deduplicateStrings(%v)[%d] = %q, want %q", tc.input, i, result[i], tc.expected[i])
			}
		}
	}
}
