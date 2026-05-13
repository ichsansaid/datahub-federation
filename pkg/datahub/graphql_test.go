package datahub

import (
	"testing"

	"github.com/graphql-go/graphql"
)

// --- Test structs for GraphQL type generation ---

type GQLSimpleEntity struct {
	MerchantID string `json:"merchant_id" datahub:"id"`
	Name       string `json:"name" datahub:"field"`
	Email      string `json:"email" datahub:"field"`
}

type GQLCompositeKeyEntity struct {
	MerchantID string `json:"merchant_id" datahub:"id"`
	ProductID  string `json:"product_id" datahub:"id"`
	Quantity   int    `json:"quantity" datahub:"field"`
}

type GQLTypeMappingEntity struct {
	ItemID   string  `json:"item_id" datahub:"id"`
	Count    int     `json:"count" datahub:"field"`
	Count8   int8    `json:"count8" datahub:"field"`
	Count16  int16   `json:"count16" datahub:"field"`
	Count32  int32   `json:"count32" datahub:"field"`
	Count64  int64   `json:"count64" datahub:"field"`
	Price    float64 `json:"price" datahub:"field"`
	PriceF32 float32 `json:"price_f32" datahub:"field"`
	Active   bool    `json:"active" datahub:"field"`
	Label    string  `json:"label" datahub:"field"`
}

type GQLLineItem struct {
	LineItemID string  `json:"line_item_id" datahub:"id"`
	ProductID  string  `json:"product_id" datahub:"field"`
	Amount     float64 `json:"amount" datahub:"field"`
}

type GQLOrderBundle struct {
	OrderID   string        `json:"order_id" datahub:"id"`
	Status    string        `json:"status" datahub:"field"`
	LineItems []GQLLineItem `json:"line_items"`
}

// --- Tests ---

func TestBuildGraphQLType_SimpleEntity(t *testing.T) {
	r := NewRegistry()
	err := r.Register("merchant", GQLSimpleEntity{})
	if err != nil {
		t.Fatalf("failed to register entity: %v", err)
	}

	obj, err := r.BuildGraphQLType("merchant")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if obj.Name() != "merchant" {
		t.Errorf("expected type name 'merchant', got %q", obj.Name())
	}

	fields := obj.Fields()
	if len(fields) != 3 {
		t.Fatalf("expected 3 fields, got %d", len(fields))
	}

	// Check merchant_id field
	merchantIDField, ok := fields["merchant_id"]
	if !ok {
		t.Fatal("expected 'merchant_id' field in GraphQL type")
	}
	if merchantIDField.Type != graphql.String {
		t.Errorf("expected merchant_id to be String, got %v", merchantIDField.Type)
	}

	// Check name field
	nameField, ok := fields["name"]
	if !ok {
		t.Fatal("expected 'name' field in GraphQL type")
	}
	if nameField.Type != graphql.String {
		t.Errorf("expected name to be String, got %v", nameField.Type)
	}

	// Check email field
	emailField, ok := fields["email"]
	if !ok {
		t.Fatal("expected 'email' field in GraphQL type")
	}
	if emailField.Type != graphql.String {
		t.Errorf("expected email to be String, got %v", emailField.Type)
	}
}

func TestBuildGraphQLType_CompositeKey(t *testing.T) {
	r := NewRegistry()
	err := r.Register("merchant_product", GQLCompositeKeyEntity{})
	if err != nil {
		t.Fatalf("failed to register entity: %v", err)
	}

	obj, err := r.BuildGraphQLType("merchant_product")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	fields := obj.Fields()
	if len(fields) != 3 {
		t.Fatalf("expected 3 fields, got %d", len(fields))
	}

	// Both ID fields should be present
	if _, ok := fields["merchant_id"]; !ok {
		t.Error("expected 'merchant_id' field")
	}
	if _, ok := fields["product_id"]; !ok {
		t.Error("expected 'product_id' field")
	}
	if _, ok := fields["quantity"]; !ok {
		t.Error("expected 'quantity' field")
	}

	// quantity should be Int
	quantityField := fields["quantity"]
	if quantityField.Type != graphql.Int {
		t.Errorf("expected quantity to be Int, got %v", quantityField.Type)
	}
}

func TestBuildGraphQLType_TypeMapping(t *testing.T) {
	r := NewRegistry()
	err := r.Register("type_test", GQLTypeMappingEntity{})
	if err != nil {
		t.Fatalf("failed to register entity: %v", err)
	}

	obj, err := r.BuildGraphQLType("type_test")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	fields := obj.Fields()

	tests := []struct {
		fieldName    string
		expectedType graphql.Output
	}{
		{"item_id", graphql.String},
		{"count", graphql.Int},
		{"count8", graphql.Int},
		{"count16", graphql.Int},
		{"count32", graphql.Int},
		{"count64", graphql.Int},
		{"price", graphql.Float},
		{"price_f32", graphql.Float},
		{"active", graphql.Boolean},
		{"label", graphql.String},
	}

	for _, tc := range tests {
		t.Run(tc.fieldName, func(t *testing.T) {
			field, ok := fields[tc.fieldName]
			if !ok {
				t.Fatalf("field %q not found in GraphQL type", tc.fieldName)
			}
			if field.Type != tc.expectedType {
				t.Errorf("expected %v for field %q, got %v", tc.expectedType, tc.fieldName, field.Type)
			}
		})
	}
}

func TestBuildGraphQLType_BundleFieldDetection(t *testing.T) {
	r := NewRegistry()

	// Register the child entity first
	err := r.Register("line_item", GQLLineItem{})
	if err != nil {
		t.Fatalf("failed to register line_item: %v", err)
	}

	// Register the bundle entity
	err = r.Register("order_bundle", GQLOrderBundle{})
	if err != nil {
		t.Fatalf("failed to register order_bundle: %v", err)
	}

	obj, err := r.BuildGraphQLType("order_bundle")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	fields := obj.Fields()

	// Should have order_id, status, and line_items
	if _, ok := fields["order_id"]; !ok {
		t.Error("expected 'order_id' field")
	}
	if _, ok := fields["status"]; !ok {
		t.Error("expected 'status' field")
	}

	lineItemsField, ok := fields["line_items"]
	if !ok {
		t.Fatal("expected 'line_items' field (bundle field)")
	}

	// line_items should be a List type
	listType, isList := lineItemsField.Type.(*graphql.List)
	if !isList {
		t.Fatalf("expected line_items to be a List type, got %T", lineItemsField.Type)
	}

	// The element type should be a graphql.Object named "line_item"
	elemObj, isObj := listType.OfType.(*graphql.Object)
	if !isObj {
		t.Fatalf("expected list element to be *graphql.Object, got %T", listType.OfType)
	}
	if elemObj.Name() != "line_item" {
		t.Errorf("expected list element type name 'line_item', got %q", elemObj.Name())
	}

	// Verify the nested object has the correct fields
	elemFields := elemObj.Fields()
	if _, ok := elemFields["line_item_id"]; !ok {
		t.Error("expected 'line_item_id' in nested line_item type")
	}
	if _, ok := elemFields["product_id"]; !ok {
		t.Error("expected 'product_id' in nested line_item type")
	}
	if _, ok := elemFields["amount"]; !ok {
		t.Error("expected 'amount' in nested line_item type")
	}
}

func TestBuildGraphQLType_UnregisteredEntity(t *testing.T) {
	r := NewRegistry()

	_, err := r.BuildGraphQLType("nonexistent")
	if err == nil {
		t.Fatal("expected error for unregistered entity")
	}
}

func TestBuildGraphQLType_DefaultRegistry(t *testing.T) {
	ResetRegistry()
	defer ResetRegistry()

	err := Register("gql_merchant", GQLSimpleEntity{})
	if err != nil {
		t.Fatalf("failed to register: %v", err)
	}

	obj, err := BuildGraphQLType("gql_merchant")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if obj.Name() != "gql_merchant" {
		t.Errorf("expected type name 'gql_merchant', got %q", obj.Name())
	}
}

func TestBuildGraphQLType_SliceOfUnregisteredEntity(t *testing.T) {
	// When a slice field's element type is NOT a registered entity,
	// it should not appear as a bundle field
	type UnregisteredChild struct {
		ChildID string `json:"child_id" datahub:"id"`
	}
	type ParentWithUnregisteredSlice struct {
		ParentID string             `json:"parent_id" datahub:"id"`
		Children []UnregisteredChild `json:"children"`
	}

	r := NewRegistry()
	// Only register the parent, NOT the child
	err := r.Register("parent_entity", ParentWithUnregisteredSlice{})
	if err != nil {
		t.Fatalf("failed to register: %v", err)
	}

	obj, err := r.BuildGraphQLType("parent_entity")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	fields := obj.Fields()

	// Should only have parent_id (the datahub-tagged field)
	if _, ok := fields["parent_id"]; !ok {
		t.Error("expected 'parent_id' field")
	}

	// children should NOT be present since UnregisteredChild is not registered
	if _, ok := fields["children"]; ok {
		t.Error("did not expect 'children' field since child entity is not registered")
	}
}
