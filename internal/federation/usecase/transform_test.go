package usecase

import (
	"encoding/json"
	"testing"

	"github.com/datahub-federation/datahub-federation/internal/federation/domain"
)

func TestTransform_FlattenMode_ReturnsEntitiesAsIs(t *testing.T) {
	transformer := NewDynamicTransformer(nil, nil)

	data := &domain.BundleResponse{
		Entities: map[string][]map[string]interface{}{
			"orders": {
				{"order_id": "o1", "customer_id": "c1", "amount": 100.0},
				{"order_id": "o2", "customer_id": "c2", "amount": 200.0},
			},
			"customers": {
				{"customer_id": "c1", "name": "Alice"},
				{"customer_id": "c2", "name": "Bob"},
			},
		},
	}

	result, warnings := transformer.Transform(domain.TransformFlatten, data, nil)

	if len(warnings) != 0 {
		t.Errorf("expected no warnings, got %v", warnings)
	}

	entities, ok := result.(map[string][]map[string]interface{})
	if !ok {
		t.Fatalf("expected map[string][]map[string]interface{}, got %T", result)
	}

	if len(entities["orders"]) != 2 {
		t.Errorf("expected 2 orders, got %d", len(entities["orders"]))
	}
	if len(entities["customers"]) != 2 {
		t.Errorf("expected 2 customers, got %d", len(entities["customers"]))
	}
}

func TestTransform_FlattenMode_NilData(t *testing.T) {
	transformer := NewDynamicTransformer(nil, nil)

	result, _ := transformer.Transform(domain.TransformFlatten, nil, nil)

	if result != nil {
		t.Errorf("expected nil result for nil data, got %v", result)
	}
}

func TestTransform_TemplateMode_SimpleNesting(t *testing.T) {
	relations := []domain.IntraRelation{
		{SourceEntity: "orders", SourceField: "customer_id", TargetEntity: "customers", TargetField: "customer_id"},
	}
	transformer := NewDynamicTransformer(relations, nil)

	data := &domain.BundleResponse{
		Entities: map[string][]map[string]interface{}{
			"customers": {
				{"customer_id": "c1", "name": "Alice"},
				{"customer_id": "c2", "name": "Bob"},
			},
			"orders": {
				{"order_id": "o1", "customer_id": "c1", "amount": 100.0},
				{"order_id": "o2", "customer_id": "c1", "amount": 150.0},
				{"order_id": "o3", "customer_id": "c2", "amount": 200.0},
			},
		},
	}

	template := &domain.ResponseTemplate{
		Root: domain.TemplateNode{
			Entity: "customers",
			Children: []domain.TemplateNode{
				{
					Entity: "orders",
					JoinOn: []domain.JoinKey{
						{ParentField: "customer_id", ChildField: "customer_id"},
					},
				},
			},
		},
	}

	result, warnings := transformer.Transform(domain.TransformTemplate, data, template)

	if len(warnings) != 0 {
		t.Errorf("expected no warnings, got %v", warnings)
	}

	records, ok := result.([]map[string]interface{})
	if !ok {
		t.Fatalf("expected []map[string]interface{}, got %T", result)
	}

	if len(records) != 2 {
		t.Fatalf("expected 2 root records, got %d", len(records))
	}

	// Alice should have 2 orders
	alice := records[0]
	aliceOrders, ok := alice["orders"].([]map[string]interface{})
	if !ok {
		t.Fatalf("expected orders to be []map[string]interface{}, got %T", alice["orders"])
	}
	if len(aliceOrders) != 2 {
		t.Errorf("expected Alice to have 2 orders, got %d", len(aliceOrders))
	}

	// Bob should have 1 order
	bob := records[1]
	bobOrders, ok := bob["orders"].([]map[string]interface{})
	if !ok {
		t.Fatalf("expected orders to be []map[string]interface{}, got %T", bob["orders"])
	}
	if len(bobOrders) != 1 {
		t.Errorf("expected Bob to have 1 order, got %d", len(bobOrders))
	}
}

func TestTransform_TemplateMode_CompositeKeys(t *testing.T) {
	transformer := NewDynamicTransformer(nil, nil)

	data := &domain.BundleResponse{
		Entities: map[string][]map[string]interface{}{
			"enrollments": {
				{"student_id": "s1", "course_id": "c1", "semester": "2024-1"},
				{"student_id": "s1", "course_id": "c2", "semester": "2024-1"},
				{"student_id": "s2", "course_id": "c1", "semester": "2024-1"},
			},
			"grades": {
				{"student_id": "s1", "course_id": "c1", "grade": "A"},
				{"student_id": "s1", "course_id": "c2", "grade": "B"},
				{"student_id": "s2", "course_id": "c1", "grade": "C"},
			},
		},
	}

	template := &domain.ResponseTemplate{
		Root: domain.TemplateNode{
			Entity: "enrollments",
			Children: []domain.TemplateNode{
				{
					Entity: "grades",
					JoinOn: []domain.JoinKey{
						{ParentField: "student_id", ChildField: "student_id"},
						{ParentField: "course_id", ChildField: "course_id"},
					},
				},
			},
		},
	}

	result, warnings := transformer.Transform(domain.TransformTemplate, data, template)

	if len(warnings) != 0 {
		t.Errorf("expected no warnings, got %v", warnings)
	}

	records, ok := result.([]map[string]interface{})
	if !ok {
		t.Fatalf("expected []map[string]interface{}, got %T", result)
	}

	if len(records) != 3 {
		t.Fatalf("expected 3 enrollment records, got %d", len(records))
	}

	// Each enrollment should have exactly 1 matching grade (composite key match)
	for i, record := range records {
		grades, ok := record["grades"].([]map[string]interface{})
		if !ok {
			t.Fatalf("record %d: expected grades to be []map[string]interface{}, got %T", i, record["grades"])
		}
		if len(grades) != 1 {
			t.Errorf("record %d: expected 1 grade (composite key match), got %d", i, len(grades))
		}
	}
}

func TestTransform_TemplateMode_DeepNesting(t *testing.T) {
	transformer := NewDynamicTransformer(nil, nil)

	data := &domain.BundleResponse{
		Entities: map[string][]map[string]interface{}{
			"companies": {
				{"company_id": "comp1", "name": "Acme"},
			},
			"departments": {
				{"dept_id": "d1", "company_id": "comp1", "name": "Engineering"},
				{"dept_id": "d2", "company_id": "comp1", "name": "Sales"},
			},
			"employees": {
				{"emp_id": "e1", "dept_id": "d1", "name": "Alice"},
				{"emp_id": "e2", "dept_id": "d1", "name": "Bob"},
				{"emp_id": "e3", "dept_id": "d2", "name": "Charlie"},
			},
		},
	}

	template := &domain.ResponseTemplate{
		Root: domain.TemplateNode{
			Entity: "companies",
			Children: []domain.TemplateNode{
				{
					Entity: "departments",
					JoinOn: []domain.JoinKey{
						{ParentField: "company_id", ChildField: "company_id"},
					},
					Children: []domain.TemplateNode{
						{
							Entity: "employees",
							JoinOn: []domain.JoinKey{
								{ParentField: "dept_id", ChildField: "dept_id"},
							},
						},
					},
				},
			},
		},
	}

	result, warnings := transformer.Transform(domain.TransformTemplate, data, template)

	if len(warnings) != 0 {
		t.Errorf("expected no warnings, got %v", warnings)
	}

	records, ok := result.([]map[string]interface{})
	if !ok {
		t.Fatalf("expected []map[string]interface{}, got %T", result)
	}

	if len(records) != 1 {
		t.Fatalf("expected 1 company, got %d", len(records))
	}

	company := records[0]
	departments, ok := company["departments"].([]map[string]interface{})
	if !ok {
		t.Fatalf("expected departments to be []map[string]interface{}, got %T", company["departments"])
	}
	if len(departments) != 2 {
		t.Fatalf("expected 2 departments, got %d", len(departments))
	}

	// Engineering department should have 2 employees
	eng := departments[0]
	engEmployees, ok := eng["employees"].([]map[string]interface{})
	if !ok {
		t.Fatalf("expected employees to be []map[string]interface{}, got %T", eng["employees"])
	}
	if len(engEmployees) != 2 {
		t.Errorf("expected Engineering to have 2 employees, got %d", len(engEmployees))
	}

	// Sales department should have 1 employee
	sales := departments[1]
	salesEmployees, ok := sales["employees"].([]map[string]interface{})
	if !ok {
		t.Fatalf("expected employees to be []map[string]interface{}, got %T", sales["employees"])
	}
	if len(salesEmployees) != 1 {
		t.Errorf("expected Sales to have 1 employee, got %d", len(salesEmployees))
	}
}

func TestTransform_TemplateMode_DanglingReference(t *testing.T) {
	transformer := NewDynamicTransformer(nil, nil)

	data := &domain.BundleResponse{
		Entities: map[string][]map[string]interface{}{
			"orders": {
				{"order_id": "o1", "customer_id": "c1"},
				{"order_id": "o2", "customer_id": "c_nonexistent"},
			},
			"customers": {
				{"customer_id": "c1", "name": "Alice"},
			},
		},
	}

	template := &domain.ResponseTemplate{
		Root: domain.TemplateNode{
			Entity: "orders",
			Children: []domain.TemplateNode{
				{
					Entity: "customers",
					JoinOn: []domain.JoinKey{
						{ParentField: "customer_id", ChildField: "customer_id"},
					},
				},
			},
		},
	}

	result, warnings := transformer.Transform(domain.TransformTemplate, data, template)

	records, ok := result.([]map[string]interface{})
	if !ok {
		t.Fatalf("expected []map[string]interface{}, got %T", result)
	}

	// Both orders should be in the result
	if len(records) != 2 {
		t.Fatalf("expected 2 orders, got %d", len(records))
	}

	// Order o2 has a dangling reference - should have empty customers and a warning
	o2 := records[1]
	o2Customers, ok := o2["customers"].([]map[string]interface{})
	if !ok {
		t.Fatalf("expected customers to be []map[string]interface{}, got %T", o2["customers"])
	}
	if len(o2Customers) != 0 {
		t.Errorf("expected 0 customers for dangling reference, got %d", len(o2Customers))
	}

	// Should have a dangling reference warning
	if len(warnings) == 0 {
		t.Error("expected a dangling reference warning")
	}

	foundDanglingWarning := false
	for _, w := range warnings {
		if containsSubstring(w, "dangling reference") {
			foundDanglingWarning = true
			break
		}
	}
	if !foundDanglingWarning {
		t.Errorf("expected dangling reference warning, got warnings: %v", warnings)
	}
}

func TestTransform_TemplateMode_MissingEntityInTemplate(t *testing.T) {
	transformer := NewDynamicTransformer(nil, nil)

	data := &domain.BundleResponse{
		Entities: map[string][]map[string]interface{}{
			"orders": {
				{"order_id": "o1", "customer_id": "c1"},
			},
		},
	}

	template := &domain.ResponseTemplate{
		Root: domain.TemplateNode{
			Entity: "orders",
			Children: []domain.TemplateNode{
				{
					Entity: "nonexistent_entity",
					JoinOn: []domain.JoinKey{
						{ParentField: "customer_id", ChildField: "customer_id"},
					},
				},
			},
		},
	}

	result, warnings := transformer.Transform(domain.TransformTemplate, data, template)

	records, ok := result.([]map[string]interface{})
	if !ok {
		t.Fatalf("expected []map[string]interface{}, got %T", result)
	}

	// Orders should still be present
	if len(records) != 1 {
		t.Fatalf("expected 1 order, got %d", len(records))
	}

	// The missing entity level should be omitted (no key in the record)
	if _, exists := records[0]["nonexistent_entity"]; exists {
		t.Error("expected missing entity level to be omitted from output")
	}

	// Should have a warning about missing entity
	if len(warnings) == 0 {
		t.Error("expected a warning about missing entity")
	}
}

func TestTransform_TemplateMode_MissingRootEntity(t *testing.T) {
	transformer := NewDynamicTransformer(nil, nil)

	data := &domain.BundleResponse{
		Entities: map[string][]map[string]interface{}{
			"orders": {
				{"order_id": "o1"},
			},
		},
	}

	template := &domain.ResponseTemplate{
		Root: domain.TemplateNode{
			Entity: "nonexistent_root",
		},
	}

	result, warnings := transformer.Transform(domain.TransformTemplate, data, template)

	records, ok := result.([]map[string]interface{})
	if !ok {
		t.Fatalf("expected []map[string]interface{}, got %T", result)
	}

	if len(records) != 0 {
		t.Errorf("expected empty result for missing root entity, got %d records", len(records))
	}

	if len(warnings) == 0 {
		t.Error("expected a warning about missing root entity")
	}
}

func TestTransform_TemplateMode_NilTemplate(t *testing.T) {
	transformer := NewDynamicTransformer(nil, nil)

	data := &domain.BundleResponse{
		Entities: map[string][]map[string]interface{}{
			"orders": {
				{"order_id": "o1"},
			},
		},
	}

	result, warnings := transformer.Transform(domain.TransformTemplate, data, nil)

	// Should fall back to flatten with a warning
	entities, ok := result.(map[string][]map[string]interface{})
	if !ok {
		t.Fatalf("expected map[string][]map[string]interface{} (flatten fallback), got %T", result)
	}

	if len(entities["orders"]) != 1 {
		t.Errorf("expected 1 order in flatten fallback, got %d", len(entities["orders"]))
	}

	if len(warnings) == 0 {
		t.Error("expected a warning about nil template")
	}
}

func TestTransform_TemplateMode_MissingJoinField(t *testing.T) {
	transformer := NewDynamicTransformer(nil, nil)

	data := &domain.BundleResponse{
		Entities: map[string][]map[string]interface{}{
			"orders": {
				{"order_id": "o1", "amount": 100.0},
			},
			"items": {
				{"item_id": "i1", "order_id": "o1"},
			},
		},
	}

	template := &domain.ResponseTemplate{
		Root: domain.TemplateNode{
			Entity: "orders",
			Children: []domain.TemplateNode{
				{
					Entity: "items",
					JoinOn: []domain.JoinKey{
						{ParentField: "nonexistent_field", ChildField: "order_id"},
					},
				},
			},
		},
	}

	result, warnings := transformer.Transform(domain.TransformTemplate, data, template)

	records, ok := result.([]map[string]interface{})
	if !ok {
		t.Fatalf("expected []map[string]interface{}, got %T", result)
	}

	if len(records) != 1 {
		t.Fatalf("expected 1 order, got %d", len(records))
	}

	// Items level should be omitted due to missing join field
	if _, exists := records[0]["items"]; exists {
		t.Error("expected items level to be omitted when join field is missing")
	}

	if len(warnings) == 0 {
		t.Error("expected a warning about missing join field")
	}
}

func TestTransform_ProducesValidJSON(t *testing.T) {
	transformer := NewDynamicTransformer(nil, nil)

	data := &domain.BundleResponse{
		Entities: map[string][]map[string]interface{}{
			"customers": {
				{"customer_id": "c1", "name": "Alice", "active": true},
			},
			"orders": {
				{"order_id": "o1", "customer_id": "c1", "amount": 99.99},
			},
		},
	}

	template := &domain.ResponseTemplate{
		Root: domain.TemplateNode{
			Entity: "customers",
			Children: []domain.TemplateNode{
				{
					Entity: "orders",
					JoinOn: []domain.JoinKey{
						{ParentField: "customer_id", ChildField: "customer_id"},
					},
				},
			},
		},
	}

	// Test flatten mode produces valid JSON
	flatResult, _ := transformer.Transform(domain.TransformFlatten, data, nil)
	flatJSON, err := json.Marshal(flatResult)
	if err != nil {
		t.Errorf("flatten result is not valid JSON: %v", err)
	}
	if len(flatJSON) == 0 {
		t.Error("flatten result produced empty JSON")
	}

	// Test template mode produces valid JSON
	templateResult, _ := transformer.Transform(domain.TransformTemplate, data, template)
	templateJSON, err := json.Marshal(templateResult)
	if err != nil {
		t.Errorf("template result is not valid JSON: %v", err)
	}
	if len(templateJSON) == 0 {
		t.Error("template result produced empty JSON")
	}
}

func TestTransform_CrossServiceRelations(t *testing.T) {
	crossRelations := []domain.CrossRelation{
		{
			SourceServiceName: "order-service",
			SourceEntity:      "orders",
			SourceField:       "product_id",
			TargetServiceName: "product-service",
			TargetEntity:      "products",
			TargetField:       "product_id",
		},
	}
	transformer := NewDynamicTransformer(nil, crossRelations)

	data := &domain.BundleResponse{
		Entities: map[string][]map[string]interface{}{
			"orders": {
				{"order_id": "o1", "product_id": "p1"},
				{"order_id": "o2", "product_id": "p2"},
			},
			"products": {
				{"product_id": "p1", "name": "Widget"},
				{"product_id": "p2", "name": "Gadget"},
			},
		},
	}

	template := &domain.ResponseTemplate{
		Root: domain.TemplateNode{
			Entity: "orders",
			Children: []domain.TemplateNode{
				{
					Entity: "products",
					JoinOn: []domain.JoinKey{
						{ParentField: "product_id", ChildField: "product_id"},
					},
				},
			},
		},
	}

	result, warnings := transformer.Transform(domain.TransformTemplate, data, template)

	if len(warnings) != 0 {
		t.Errorf("expected no warnings, got %v", warnings)
	}

	records, ok := result.([]map[string]interface{})
	if !ok {
		t.Fatalf("expected []map[string]interface{}, got %T", result)
	}

	if len(records) != 2 {
		t.Fatalf("expected 2 orders, got %d", len(records))
	}

	// Each order should have exactly 1 matching product
	for i, record := range records {
		products, ok := record["products"].([]map[string]interface{})
		if !ok {
			t.Fatalf("record %d: expected products to be []map[string]interface{}, got %T", i, record["products"])
		}
		if len(products) != 1 {
			t.Errorf("record %d: expected 1 product, got %d", i, len(products))
		}
	}
}

func TestResolveIntraRelations(t *testing.T) {
	relations := []domain.IntraRelation{
		{SourceEntity: "orders", SourceField: "customer_id", TargetEntity: "customers", TargetField: "customer_id"},
		{SourceEntity: "orders", SourceField: "product_id", TargetEntity: "products", TargetField: "product_id"},
	}
	transformer := NewDynamicTransformer(relations, nil)

	data := &domain.BundleResponse{
		Entities: map[string][]map[string]interface{}{
			"orders":    {{"order_id": "o1", "customer_id": "c1", "product_id": "p1"}},
			"customers": {{"customer_id": "c1", "name": "Alice"}},
			"products":  {{"product_id": "p1", "name": "Widget"}},
		},
	}

	resolvedKeys := transformer.ResolveIntraRelations(data)

	if len(resolvedKeys) != 2 {
		t.Errorf("expected 2 resolved join keys, got %d", len(resolvedKeys))
	}
}

func TestResolveIntraRelations_MissingEntity(t *testing.T) {
	relations := []domain.IntraRelation{
		{SourceEntity: "orders", SourceField: "customer_id", TargetEntity: "missing_entity", TargetField: "customer_id"},
	}
	transformer := NewDynamicTransformer(relations, nil)

	data := &domain.BundleResponse{
		Entities: map[string][]map[string]interface{}{
			"orders": {{"order_id": "o1", "customer_id": "c1"}},
		},
	}

	resolvedKeys := transformer.ResolveIntraRelations(data)

	if len(resolvedKeys) != 0 {
		t.Errorf("expected 0 resolved keys for missing entity, got %d", len(resolvedKeys))
	}

	warnings := transformer.Warnings()
	if len(warnings) == 0 {
		t.Error("expected a warning about missing entity")
	}
}

func TestResolveCrossRelations(t *testing.T) {
	crossRelations := []domain.CrossRelation{
		{
			SourceServiceName: "svc-a",
			SourceEntity:      "orders",
			SourceField:       "product_id",
			TargetServiceName: "svc-b",
			TargetEntity:      "products",
			TargetField:       "product_id",
		},
	}
	transformer := NewDynamicTransformer(nil, crossRelations)

	data := &domain.BundleResponse{
		Entities: map[string][]map[string]interface{}{
			"orders":   {{"order_id": "o1", "product_id": "p1"}},
			"products": {{"product_id": "p1", "name": "Widget"}},
		},
	}

	resolvedKeys := transformer.ResolveCrossRelations(data)

	if len(resolvedKeys) != 1 {
		t.Errorf("expected 1 resolved cross-relation key, got %d", len(resolvedKeys))
	}
}

func TestResolveCrossRelations_MissingEntity(t *testing.T) {
	crossRelations := []domain.CrossRelation{
		{
			SourceServiceName: "svc-a",
			SourceEntity:      "orders",
			SourceField:       "product_id",
			TargetServiceName: "svc-b",
			TargetEntity:      "missing_products",
			TargetField:       "product_id",
		},
	}
	transformer := NewDynamicTransformer(nil, crossRelations)

	data := &domain.BundleResponse{
		Entities: map[string][]map[string]interface{}{
			"orders": {{"order_id": "o1", "product_id": "p1"}},
		},
	}

	resolvedKeys := transformer.ResolveCrossRelations(data)

	if len(resolvedKeys) != 0 {
		t.Errorf("expected 0 resolved keys for missing entity, got %d", len(resolvedKeys))
	}

	warnings := transformer.Warnings()
	if len(warnings) == 0 {
		t.Error("expected a warning about missing entity")
	}
}

func TestValuesEqual(t *testing.T) {
	tests := []struct {
		name     string
		a, b     interface{}
		expected bool
	}{
		{"string equal", "hello", "hello", true},
		{"string not equal", "hello", "world", false},
		{"int equal", 42, 42, true},
		{"int not equal", 42, 43, false},
		{"float64 equal", 3.14, 3.14, true},
		{"int vs float64", 42, 42.0, true},
		{"float64 vs int", 42.0, 42, true},
		{"bool equal", true, true, true},
		{"bool not equal", true, false, false},
		{"nil nil", nil, nil, true},
		{"nil vs value", nil, "hello", false},
		{"value vs nil", "hello", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := valuesEqual(tt.a, tt.b)
			if result != tt.expected {
				t.Errorf("valuesEqual(%v, %v) = %v, want %v", tt.a, tt.b, result, tt.expected)
			}
		})
	}
}

func TestTransform_UnknownMode(t *testing.T) {
	transformer := NewDynamicTransformer(nil, nil)

	data := &domain.BundleResponse{
		Entities: map[string][]map[string]interface{}{
			"orders": {{"order_id": "o1"}},
		},
	}

	result, warnings := transformer.Transform("unknown_mode", data, nil)

	// Should fall back to flatten
	entities, ok := result.(map[string][]map[string]interface{})
	if !ok {
		t.Fatalf("expected flatten fallback, got %T", result)
	}
	if len(entities["orders"]) != 1 {
		t.Errorf("expected 1 order in flatten fallback, got %d", len(entities["orders"]))
	}

	if len(warnings) == 0 {
		t.Error("expected a warning about unknown mode")
	}
}

// containsSubstring checks if s contains substr.
func containsSubstring(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
