package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
)

// --- ViewValidator Tests ---

func TestValidateAgainstSchema_NoInvalidViews(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.tenants["t1"] = &domain.Tenant{ID: "t1", Name: "acme", IsActive: true}
	tenantRepo.viewsByTen["t1"] = []domain.TenantView{
		{
			ID:             "v1",
			TenantID:       "t1",
			Name:           "merchant-view",
			IsValid:        true,
			ResponseFormat: domain.TransformTemplate,
			ResponseTemplate: &domain.ResponseTemplate{
				Root: domain.TemplateNode{Entity: "Merchant"},
			},
			RestrictedFields: []string{"Merchant.name"},
		},
	}
	tenantRepo.views["v1"] = &tenantRepo.viewsByTen["t1"][0]

	vv := NewViewValidator(tenantRepo)

	// New schema still has Merchant with "name" field.
	newSchema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{
				Name: "Merchant",
				Fields: []domain.FieldSchema{
					{Name: "merchant_id", Type: "string", IsID: true},
					{Name: "name", Type: "string"},
				},
			},
		},
	}

	invalidViews, err := vv.ValidateAgainstSchema(context.Background(), "merchant-service", newSchema)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(invalidViews) != 0 {
		t.Errorf("expected no invalid views, got %d", len(invalidViews))
	}
}

func TestValidateAgainstSchema_MissingEntity(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.tenants["t1"] = &domain.Tenant{ID: "t1", Name: "acme", IsActive: true}
	tenantRepo.viewsByTen["t1"] = []domain.TenantView{
		{
			ID:             "v1",
			TenantID:       "t1",
			Name:           "product-view",
			IsValid:        true,
			ResponseFormat: domain.TransformTemplate,
			ResponseTemplate: &domain.ResponseTemplate{
				Root: domain.TemplateNode{
					Entity: "Merchant",
					Children: []domain.TemplateNode{
						{Entity: "Product"},
					},
				},
			},
		},
	}
	tenantRepo.views["v1"] = &tenantRepo.viewsByTen["t1"][0]

	vv := NewViewValidator(tenantRepo)

	// New schema only has Merchant — Product entity was removed.
	newSchema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{
				Name: "Merchant",
				Fields: []domain.FieldSchema{
					{Name: "merchant_id", Type: "string", IsID: true},
					{Name: "name", Type: "string"},
				},
			},
		},
	}

	invalidViews, err := vv.ValidateAgainstSchema(context.Background(), "merchant-service", newSchema)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(invalidViews) != 1 {
		t.Fatalf("expected 1 invalid view, got %d", len(invalidViews))
	}

	iv := invalidViews[0]
	if iv.ViewID != "v1" {
		t.Errorf("expected view ID 'v1', got %q", iv.ViewID)
	}
	if iv.TenantID != "t1" {
		t.Errorf("expected tenant ID 't1', got %q", iv.TenantID)
	}
	if iv.ViewName != "product-view" {
		t.Errorf("expected view name 'product-view', got %q", iv.ViewName)
	}
	if len(iv.MissingEntities) != 1 || iv.MissingEntities[0] != "Product" {
		t.Errorf("expected missing entity 'Product', got %v", iv.MissingEntities)
	}
}

func TestValidateAgainstSchema_MissingField(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.tenants["t1"] = &domain.Tenant{ID: "t1", Name: "acme", IsActive: true}
	tenantRepo.viewsByTen["t1"] = []domain.TenantView{
		{
			ID:               "v1",
			TenantID:         "t1",
			Name:             "restricted-view",
			IsValid:          true,
			ResponseFormat:   domain.TransformFlatten,
			RestrictedFields: []string{"Merchant.secret_key", "Merchant.name"},
		},
	}
	tenantRepo.views["v1"] = &tenantRepo.viewsByTen["t1"][0]

	vv := NewViewValidator(tenantRepo)

	// New schema has Merchant but "secret_key" field was removed.
	newSchema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{
				Name: "Merchant",
				Fields: []domain.FieldSchema{
					{Name: "merchant_id", Type: "string", IsID: true},
					{Name: "name", Type: "string"},
				},
			},
		},
	}

	invalidViews, err := vv.ValidateAgainstSchema(context.Background(), "merchant-service", newSchema)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(invalidViews) != 1 {
		t.Fatalf("expected 1 invalid view, got %d", len(invalidViews))
	}

	iv := invalidViews[0]
	if len(iv.MissingFields) != 1 || iv.MissingFields[0] != "Merchant.secret_key" {
		t.Errorf("expected missing field 'Merchant.secret_key', got %v", iv.MissingFields)
	}
	if len(iv.MissingEntities) != 0 {
		t.Errorf("expected no missing entities, got %v", iv.MissingEntities)
	}
}

func TestValidateAgainstSchema_MissingEntityAndField(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.tenants["t1"] = &domain.Tenant{ID: "t1", Name: "acme", IsActive: true}
	tenantRepo.viewsByTen["t1"] = []domain.TenantView{
		{
			ID:             "v1",
			TenantID:       "t1",
			Name:           "complex-view",
			IsValid:        true,
			ResponseFormat: domain.TransformTemplate,
			ResponseTemplate: &domain.ResponseTemplate{
				Root: domain.TemplateNode{
					Entity: "Merchant",
					Children: []domain.TemplateNode{
						{Entity: "RemovedEntity"},
					},
				},
			},
			RestrictedFields: []string{"Merchant.removed_field"},
		},
	}
	tenantRepo.views["v1"] = &tenantRepo.viewsByTen["t1"][0]

	vv := NewViewValidator(tenantRepo)

	newSchema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{
				Name: "Merchant",
				Fields: []domain.FieldSchema{
					{Name: "merchant_id", Type: "string", IsID: true},
					{Name: "name", Type: "string"},
				},
			},
		},
	}

	invalidViews, err := vv.ValidateAgainstSchema(context.Background(), "merchant-service", newSchema)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(invalidViews) != 1 {
		t.Fatalf("expected 1 invalid view, got %d", len(invalidViews))
	}

	iv := invalidViews[0]
	if len(iv.MissingEntities) != 1 || iv.MissingEntities[0] != "RemovedEntity" {
		t.Errorf("expected missing entity 'RemovedEntity', got %v", iv.MissingEntities)
	}
	if len(iv.MissingFields) != 1 || iv.MissingFields[0] != "Merchant.removed_field" {
		t.Errorf("expected missing field 'Merchant.removed_field', got %v", iv.MissingFields)
	}
}

func TestValidateAgainstSchema_FlagsViewAsInvalid(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.tenants["t1"] = &domain.Tenant{ID: "t1", Name: "acme", IsActive: true}
	view := domain.TenantView{
		ID:             "v1",
		TenantID:       "t1",
		Name:           "bad-view",
		IsValid:        true,
		ResponseFormat: domain.TransformTemplate,
		ResponseTemplate: &domain.ResponseTemplate{
			Root: domain.TemplateNode{Entity: "RemovedEntity"},
		},
	}
	tenantRepo.viewsByTen["t1"] = []domain.TenantView{view}
	tenantRepo.views["v1"] = &tenantRepo.viewsByTen["t1"][0]

	vv := NewViewValidator(tenantRepo)

	newSchema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{
				Name: "Merchant",
				Fields: []domain.FieldSchema{
					{Name: "merchant_id", Type: "string", IsID: true},
				},
			},
		},
	}

	_, err := vv.ValidateAgainstSchema(context.Background(), "merchant-service", newSchema)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Check that the view was flagged as invalid in the repository.
	updatedView := tenantRepo.views["v1"]
	if updatedView == nil {
		t.Fatal("expected view to still exist in repository")
	}
	if updatedView.IsValid {
		t.Error("expected view to be flagged as invalid (IsValid=false)")
	}
}

func TestValidateAgainstSchema_MultipleTenants(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.tenants["t1"] = &domain.Tenant{ID: "t1", Name: "acme", IsActive: true}
	tenantRepo.tenants["t2"] = &domain.Tenant{ID: "t2", Name: "beta", IsActive: true}

	tenantRepo.viewsByTen["t1"] = []domain.TenantView{
		{
			ID:             "v1",
			TenantID:       "t1",
			Name:           "view-a",
			IsValid:        true,
			ResponseFormat: domain.TransformTemplate,
			ResponseTemplate: &domain.ResponseTemplate{
				Root: domain.TemplateNode{Entity: "RemovedEntity"},
			},
		},
	}
	tenantRepo.views["v1"] = &tenantRepo.viewsByTen["t1"][0]

	tenantRepo.viewsByTen["t2"] = []domain.TenantView{
		{
			ID:               "v2",
			TenantID:         "t2",
			Name:             "view-b",
			IsValid:          true,
			ResponseFormat:   domain.TransformFlatten,
			RestrictedFields: []string{"Merchant.removed_field"},
		},
	}
	tenantRepo.views["v2"] = &tenantRepo.viewsByTen["t2"][0]

	vv := NewViewValidator(tenantRepo)

	newSchema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{
				Name: "Merchant",
				Fields: []domain.FieldSchema{
					{Name: "merchant_id", Type: "string", IsID: true},
					{Name: "name", Type: "string"},
				},
			},
		},
	}

	invalidViews, err := vv.ValidateAgainstSchema(context.Background(), "merchant-service", newSchema)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(invalidViews) != 2 {
		t.Fatalf("expected 2 invalid views, got %d", len(invalidViews))
	}
}

func TestValidateAgainstSchema_ViewWithNoReferences_NotFlagged(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.tenants["t1"] = &domain.Tenant{ID: "t1", Name: "acme", IsActive: true}
	tenantRepo.viewsByTen["t1"] = []domain.TenantView{
		{
			ID:             "v1",
			TenantID:       "t1",
			Name:           "empty-view",
			IsValid:        true,
			ResponseFormat: domain.TransformFlatten,
		},
	}
	tenantRepo.views["v1"] = &tenantRepo.viewsByTen["t1"][0]

	vv := NewViewValidator(tenantRepo)

	newSchema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{
				Name:   "Merchant",
				Fields: []domain.FieldSchema{{Name: "merchant_id", Type: "string", IsID: true}},
			},
		},
	}

	invalidViews, err := vv.ValidateAgainstSchema(context.Background(), "merchant-service", newSchema)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(invalidViews) != 0 {
		t.Errorf("expected no invalid views, got %d", len(invalidViews))
	}
}

func TestValidateAgainstSchema_EmptyServiceName_ReturnsError(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	vv := NewViewValidator(tenantRepo)

	_, err := vv.ValidateAgainstSchema(context.Background(), "", domain.SchemaMetadata{})
	if err == nil {
		t.Fatal("expected error for empty service name, got nil")
	}
}

func TestValidateAgainstSchema_ListTenantsError_Propagates(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.listTenantsErr = errors.New("db connection failed")
	vv := NewViewValidator(tenantRepo)

	_, err := vv.ValidateAgainstSchema(context.Background(), "svc", domain.SchemaMetadata{})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestValidateAgainstSchema_ListViewsError_Propagates(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.tenants["t1"] = &domain.Tenant{ID: "t1", Name: "acme", IsActive: true}
	tenantRepo.listViewsErr = errors.New("db read failed")
	vv := NewViewValidator(tenantRepo)

	_, err := vv.ValidateAgainstSchema(context.Background(), "svc", domain.SchemaMetadata{
		Entities: []domain.EntitySchema{{Name: "E", Fields: nil}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestValidateAgainstSchema_UpdateViewError_Propagates(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.tenants["t1"] = &domain.Tenant{ID: "t1", Name: "acme", IsActive: true}
	tenantRepo.viewsByTen["t1"] = []domain.TenantView{
		{
			ID:             "v1",
			TenantID:       "t1",
			Name:           "bad-view",
			IsValid:        true,
			ResponseFormat: domain.TransformTemplate,
			ResponseTemplate: &domain.ResponseTemplate{
				Root: domain.TemplateNode{Entity: "Missing"},
			},
		},
	}
	tenantRepo.views["v1"] = &tenantRepo.viewsByTen["t1"][0]
	tenantRepo.updateViewErr = errors.New("db write failed")
	vv := NewViewValidator(tenantRepo)

	_, err := vv.ValidateAgainstSchema(context.Background(), "svc", domain.SchemaMetadata{
		Entities: []domain.EntitySchema{{Name: "Other", Fields: nil}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- GetInvalidViews Tests ---

func TestGetInvalidViews_ReturnsOnlyInvalid(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.tenants["t1"] = &domain.Tenant{ID: "t1", Name: "acme", IsActive: true}
	tenantRepo.viewsByTen["t1"] = []domain.TenantView{
		{ID: "v1", TenantID: "t1", Name: "valid-view", IsValid: true},
		{ID: "v2", TenantID: "t1", Name: "invalid-view", IsValid: false},
		{ID: "v3", TenantID: "t1", Name: "another-invalid", IsValid: false},
	}

	vv := NewViewValidator(tenantRepo)

	invalidViews, err := vv.GetInvalidViews(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(invalidViews) != 2 {
		t.Fatalf("expected 2 invalid views, got %d", len(invalidViews))
	}

	for _, iv := range invalidViews {
		if iv.ViewName != "invalid-view" && iv.ViewName != "another-invalid" {
			t.Errorf("unexpected invalid view: %q", iv.ViewName)
		}
	}
}

func TestGetInvalidViews_NoInvalidViews(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.tenants["t1"] = &domain.Tenant{ID: "t1", Name: "acme", IsActive: true}
	tenantRepo.viewsByTen["t1"] = []domain.TenantView{
		{ID: "v1", TenantID: "t1", Name: "valid-view", IsValid: true},
	}

	vv := NewViewValidator(tenantRepo)

	invalidViews, err := vv.GetInvalidViews(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(invalidViews) != 0 {
		t.Errorf("expected no invalid views, got %d", len(invalidViews))
	}
}

func TestGetInvalidViews_MultipleTenants(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.tenants["t1"] = &domain.Tenant{ID: "t1", Name: "acme", IsActive: true}
	tenantRepo.tenants["t2"] = &domain.Tenant{ID: "t2", Name: "beta", IsActive: true}
	tenantRepo.viewsByTen["t1"] = []domain.TenantView{
		{ID: "v1", TenantID: "t1", Name: "invalid-1", IsValid: false},
	}
	tenantRepo.viewsByTen["t2"] = []domain.TenantView{
		{ID: "v2", TenantID: "t2", Name: "valid-1", IsValid: true},
		{ID: "v3", TenantID: "t2", Name: "invalid-2", IsValid: false},
	}

	vv := NewViewValidator(tenantRepo)

	invalidViews, err := vv.GetInvalidViews(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(invalidViews) != 2 {
		t.Fatalf("expected 2 invalid views, got %d", len(invalidViews))
	}
}

func TestGetInvalidViews_ListTenantsError_Propagates(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.listTenantsErr = errors.New("db error")
	vv := NewViewValidator(tenantRepo)

	_, err := vv.GetInvalidViews(context.Background())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestGetInvalidViews_ListViewsError_Propagates(t *testing.T) {
	tenantRepo := newMockTenantRepository()
	tenantRepo.tenants["t1"] = &domain.Tenant{ID: "t1", Name: "acme", IsActive: true}
	tenantRepo.listViewsErr = errors.New("db error")
	vv := NewViewValidator(tenantRepo)

	_, err := vv.GetInvalidViews(context.Background())
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// --- buildEntityFieldMap Tests ---

func TestBuildEntityFieldMap(t *testing.T) {
	schema := domain.SchemaMetadata{
		Entities: []domain.EntitySchema{
			{
				Name: "Merchant",
				Fields: []domain.FieldSchema{
					{Name: "merchant_id", Type: "string", IsID: true},
					{Name: "name", Type: "string"},
					{Name: "email", Type: "string"},
				},
			},
			{
				Name: "Product",
				Fields: []domain.FieldSchema{
					{Name: "product_id", Type: "string", IsID: true},
					{Name: "title", Type: "string"},
				},
			},
		},
	}

	result := buildEntityFieldMap(schema)

	if len(result) != 2 {
		t.Fatalf("expected 2 entities, got %d", len(result))
	}

	merchantFields := result["Merchant"]
	if merchantFields == nil {
		t.Fatal("expected Merchant fields, got nil")
	}
	if !merchantFields["merchant_id"] || !merchantFields["name"] || !merchantFields["email"] {
		t.Errorf("expected all Merchant fields to be present, got %v", merchantFields)
	}

	productFields := result["Product"]
	if productFields == nil {
		t.Fatal("expected Product fields, got nil")
	}
	if !productFields["product_id"] || !productFields["title"] {
		t.Errorf("expected all Product fields to be present, got %v", productFields)
	}
}

func TestBuildEntityFieldMap_EmptySchema(t *testing.T) {
	schema := domain.SchemaMetadata{}
	result := buildEntityFieldMap(schema)
	if len(result) != 0 {
		t.Errorf("expected empty map, got %v", result)
	}
}

// --- validateViewAgainstSchema Tests ---

func TestValidateViewAgainstSchema_ValidView(t *testing.T) {
	entityFields := map[string]map[string]bool{
		"Merchant": {"merchant_id": true, "name": true},
	}

	view := &domain.TenantView{
		ID:             "v1",
		TenantID:       "t1",
		Name:           "valid",
		ResponseFormat: domain.TransformTemplate,
		ResponseTemplate: &domain.ResponseTemplate{
			Root: domain.TemplateNode{Entity: "Merchant"},
		},
		RestrictedFields: []string{"Merchant.name"},
	}

	result := validateViewAgainstSchema(view, entityFields)
	if result != nil {
		t.Errorf("expected nil (valid view), got %+v", result)
	}
}

func TestValidateViewAgainstSchema_MissingEntityInTemplate(t *testing.T) {
	entityFields := map[string]map[string]bool{
		"Merchant": {"merchant_id": true, "name": true},
	}

	view := &domain.TenantView{
		ID:             "v1",
		TenantID:       "t1",
		Name:           "bad",
		ResponseFormat: domain.TransformTemplate,
		ResponseTemplate: &domain.ResponseTemplate{
			Root: domain.TemplateNode{
				Entity:   "Merchant",
				Children: []domain.TemplateNode{{Entity: "NonExistent"}},
			},
		},
	}

	result := validateViewAgainstSchema(view, entityFields)
	if result == nil {
		t.Fatal("expected invalid view, got nil")
	}
	if len(result.MissingEntities) != 1 || result.MissingEntities[0] != "NonExistent" {
		t.Errorf("expected missing entity 'NonExistent', got %v", result.MissingEntities)
	}
}

func TestValidateViewAgainstSchema_MissingFieldInRestricted(t *testing.T) {
	entityFields := map[string]map[string]bool{
		"Merchant": {"merchant_id": true, "name": true},
	}

	view := &domain.TenantView{
		ID:               "v1",
		TenantID:         "t1",
		Name:             "bad",
		ResponseFormat:   domain.TransformFlatten,
		RestrictedFields: []string{"Merchant.secret"},
	}

	result := validateViewAgainstSchema(view, entityFields)
	if result == nil {
		t.Fatal("expected invalid view, got nil")
	}
	if len(result.MissingFields) != 1 || result.MissingFields[0] != "Merchant.secret" {
		t.Errorf("expected missing field 'Merchant.secret', got %v", result.MissingFields)
	}
}

func TestValidateViewAgainstSchema_MissingEntitySkipsFieldCheck(t *testing.T) {
	entityFields := map[string]map[string]bool{
		"Merchant": {"merchant_id": true, "name": true},
	}

	// View references "Order.status" but Order entity doesn't exist.
	// The entity should be flagged as missing, but the field should NOT be separately flagged.
	view := &domain.TenantView{
		ID:               "v1",
		TenantID:         "t1",
		Name:             "bad",
		ResponseFormat:   domain.TransformFlatten,
		RestrictedFields: []string{"Order.status"},
	}

	result := validateViewAgainstSchema(view, entityFields)
	if result == nil {
		t.Fatal("expected invalid view, got nil")
	}
	if len(result.MissingEntities) != 1 || result.MissingEntities[0] != "Order" {
		t.Errorf("expected missing entity 'Order', got %v", result.MissingEntities)
	}
	if len(result.MissingFields) != 0 {
		t.Errorf("expected no missing fields (entity already flagged), got %v", result.MissingFields)
	}
}
