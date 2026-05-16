package property

import (
	"context"
	"fmt"
	"testing"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
	"pgregory.net/rapid"
)

// **Validates: Requirements 7.11, 7.12**
//
// Property 5: View Impact Detection
//
// When a schema change removes an entity or field, ALL views that reference that
// entity or field SHALL be detected and flagged as invalid.

// --- Mock ViewValidator TenantRepository ---

type viewValPropTenantRepository struct {
	tenants    map[string]*domain.Tenant
	views      map[string]*domain.TenantView
	viewsByTen map[string][]domain.TenantView
	auditLogs  map[string]bool
}

func newViewValPropTenantRepository() *viewValPropTenantRepository {
	return &viewValPropTenantRepository{
		tenants:    make(map[string]*domain.Tenant),
		views:      make(map[string]*domain.TenantView),
		viewsByTen: make(map[string][]domain.TenantView),
		auditLogs:  make(map[string]bool),
	}
}

func (m *viewValPropTenantRepository) CreateTenant(_ context.Context, tenant *domain.Tenant) error {
	m.tenants[tenant.ID] = tenant
	return nil
}

func (m *viewValPropTenantRepository) GetTenant(_ context.Context, id string) (*domain.Tenant, error) {
	t, ok := m.tenants[id]
	if !ok {
		return nil, nil
	}
	return t, nil
}

func (m *viewValPropTenantRepository) GetTenantByName(_ context.Context, name string) (*domain.Tenant, error) {
	for _, t := range m.tenants {
		if t.Name == name {
			return t, nil
		}
	}
	return nil, nil
}

func (m *viewValPropTenantRepository) UpdateTenant(_ context.Context, tenant *domain.Tenant) error {
	m.tenants[tenant.ID] = tenant
	return nil
}

func (m *viewValPropTenantRepository) ListTenants(_ context.Context) ([]domain.Tenant, error) {
	var result []domain.Tenant
	for _, t := range m.tenants {
		result = append(result, *t)
	}
	return result, nil
}

func (m *viewValPropTenantRepository) HasAuditLogs(_ context.Context, tenantID string) (bool, error) {
	return m.auditLogs[tenantID], nil
}

func (m *viewValPropTenantRepository) DeleteTenant(_ context.Context, tenantID string) error {
	delete(m.tenants, tenantID)
	return nil
}

func (m *viewValPropTenantRepository) CreateView(_ context.Context, view *domain.TenantView) error {
	m.views[view.ID] = view
	m.viewsByTen[view.TenantID] = append(m.viewsByTen[view.TenantID], *view)
	return nil
}

func (m *viewValPropTenantRepository) GetView(_ context.Context, tenantID, viewName string) (*domain.TenantView, error) {
	for _, v := range m.views {
		if v.TenantID == tenantID && v.Name == viewName {
			return v, nil
		}
	}
	return nil, nil
}

func (m *viewValPropTenantRepository) GetViewByID(_ context.Context, viewID string) (*domain.TenantView, error) {
	v, ok := m.views[viewID]
	if !ok {
		return nil, nil
	}
	return v, nil
}

func (m *viewValPropTenantRepository) UpdateView(_ context.Context, view *domain.TenantView) error {
	m.views[view.ID] = view
	// Also update in viewsByTen slice
	for i, v := range m.viewsByTen[view.TenantID] {
		if v.ID == view.ID {
			m.viewsByTen[view.TenantID][i] = *view
			break
		}
	}
	return nil
}

func (m *viewValPropTenantRepository) DeleteView(_ context.Context, viewID string) error {
	delete(m.views, viewID)
	return nil
}

func (m *viewValPropTenantRepository) ListViews(_ context.Context, tenantID string) ([]domain.TenantView, error) {
	return m.viewsByTen[tenantID], nil
}

func (m *viewValPropTenantRepository) ViewNameExists(_ context.Context, tenantID, viewName string) (bool, error) {
	for _, v := range m.views {
		if v.TenantID == tenantID && v.Name == viewName {
			return true, nil
		}
	}
	return false, nil
}

func (m *viewValPropTenantRepository) ListAllViewsPaginated(_ context.Context, _ usecase.ViewListFilter, _ domain.PaginationParams) ([]usecase.ViewListItem, int, error) {
	return nil, 0, nil
}

// --- Generators ---
// Uses genEntityName and genFieldName from compatibility_property_test.go

// --- Property 5: View Impact Detection - Entity Removal ---

// TestProperty5_ViewImpactDetection_EntityRemoval verifies that when a schema
// change removes an entity, ALL views that reference that entity (via
// ResponseTemplate) SHALL be detected and flagged as invalid.
func TestProperty5_ViewImpactDetection_EntityRemoval(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a set of entities for the "original" schema.
		numEntities := rapid.IntRange(2, 5).Draw(t, "numEntities")
		entities := make([]string, numEntities)
		entitySet := make(map[string]bool)
		for i := 0; i < numEntities; i++ {
			for {
				name := genEntityName(t, fmt.Sprintf("entity_%d", i))
				if !entitySet[name] {
					entities[i] = name
					entitySet[name] = true
					break
				}
			}
		}

		// Generate fields for each entity.
		entityFields := make(map[string][]string)
		for _, e := range entities {
			numFields := rapid.IntRange(1, 4).Draw(t, fmt.Sprintf("numFields_%s", e))
			fields := make([]string, numFields)
			fieldSet := make(map[string]bool)
			for j := 0; j < numFields; j++ {
				for {
					f := genFieldName(t, fmt.Sprintf("field_%s_%d", e, j))
					if !fieldSet[f] {
						fields[j] = f
						fieldSet[f] = true
						break
					}
				}
			}
			entityFields[e] = fields
		}

		// Pick one entity to remove from the schema.
		removedIdx := rapid.IntRange(0, numEntities-1).Draw(t, "removedIdx")
		removedEntity := entities[removedIdx]

		// Build the new schema WITHOUT the removed entity.
		var newSchemaEntities []domain.EntitySchema
		for _, e := range entities {
			if e == removedEntity {
				continue
			}
			var fields []domain.FieldSchema
			for _, f := range entityFields[e] {
				fields = append(fields, domain.FieldSchema{Name: f, Type: "string"})
			}
			newSchemaEntities = append(newSchemaEntities, domain.EntitySchema{
				Name:   e,
				Fields: fields,
			})
		}
		newSchema := domain.SchemaMetadata{Entities: newSchemaEntities}

		// Create a view that references the removed entity in its ResponseTemplate.
		tenantRepo := newViewValPropTenantRepository()
		tenantID := "tenant-prop5"
		tenantRepo.tenants[tenantID] = &domain.Tenant{ID: tenantID, Name: "prop5-tenant", IsActive: true}

		viewID := "view-references-removed"
		view := domain.TenantView{
			ID:             viewID,
			TenantID:       tenantID,
			Name:           "affected-view",
			IsValid:        true,
			ResponseFormat: domain.TransformTemplate,
			ResponseTemplate: &domain.ResponseTemplate{
				Root: domain.TemplateNode{
					Entity: removedEntity,
				},
			},
		}
		tenantRepo.viewsByTen[tenantID] = []domain.TenantView{view}
		tenantRepo.views[viewID] = &tenantRepo.viewsByTen[tenantID][0]

		// Validate
		vv := usecase.NewViewValidator(tenantRepo)
		invalidViews, err := vv.ValidateAgainstSchema(context.Background(), "test-service", newSchema)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Property: the view referencing the removed entity MUST be detected as invalid.
		if len(invalidViews) != 1 {
			t.Fatalf("expected 1 invalid view when entity %q is removed, got %d", removedEntity, len(invalidViews))
		}
		if invalidViews[0].ViewID != viewID {
			t.Fatalf("expected invalid view ID %q, got %q", viewID, invalidViews[0].ViewID)
		}

		// The removed entity should be in MissingEntities.
		found := false
		for _, me := range invalidViews[0].MissingEntities {
			if me == removedEntity {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected removed entity %q in MissingEntities, got %v", removedEntity, invalidViews[0].MissingEntities)
		}

		// The view should be flagged as invalid in the repository.
		updatedView := tenantRepo.views[viewID]
		if updatedView.IsValid {
			t.Fatalf("expected view to be flagged as invalid (IsValid=false) after entity %q removal", removedEntity)
		}
	})
}

// --- Property 5: View Impact Detection - Field Removal ---

// TestProperty5_ViewImpactDetection_FieldRemoval verifies that when a schema
// change removes a field from an entity (but the entity still exists), ALL views
// that reference that field (via RestrictedFields) SHALL be detected as invalid.
func TestProperty5_ViewImpactDetection_FieldRemoval(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate an entity with multiple fields.
		entityName := genEntityName(t, "entityName")
		numFields := rapid.IntRange(2, 6).Draw(t, "numFields")
		fields := make([]string, numFields)
		fieldSet := make(map[string]bool)
		for i := 0; i < numFields; i++ {
			for {
				f := genFieldName(t, fmt.Sprintf("field_%d", i))
				if !fieldSet[f] {
					fields[i] = f
					fieldSet[f] = true
					break
				}
			}
		}

		// Pick one field to remove.
		removedIdx := rapid.IntRange(0, numFields-1).Draw(t, "removedFieldIdx")
		removedField := fields[removedIdx]

		// Build the new schema with the entity but WITHOUT the removed field.
		var schemaFields []domain.FieldSchema
		for _, f := range fields {
			if f == removedField {
				continue
			}
			schemaFields = append(schemaFields, domain.FieldSchema{Name: f, Type: "string"})
		}
		newSchema := domain.SchemaMetadata{
			Entities: []domain.EntitySchema{
				{Name: entityName, Fields: schemaFields},
			},
		}

		// Create a view that references the removed field via RestrictedFields.
		tenantRepo := newViewValPropTenantRepository()
		tenantID := "tenant-prop5-field"
		tenantRepo.tenants[tenantID] = &domain.Tenant{ID: tenantID, Name: "prop5-field-tenant", IsActive: true}

		viewID := "view-references-removed-field"
		restrictedField := fmt.Sprintf("%s.%s", entityName, removedField)
		view := domain.TenantView{
			ID:               viewID,
			TenantID:         tenantID,
			Name:             "field-affected-view",
			IsValid:          true,
			ResponseFormat:   domain.TransformFlatten,
			RestrictedFields: []string{restrictedField},
		}
		tenantRepo.viewsByTen[tenantID] = []domain.TenantView{view}
		tenantRepo.views[viewID] = &tenantRepo.viewsByTen[tenantID][0]

		// Validate
		vv := usecase.NewViewValidator(tenantRepo)
		invalidViews, err := vv.ValidateAgainstSchema(context.Background(), "test-service", newSchema)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Property: the view referencing the removed field MUST be detected as invalid.
		if len(invalidViews) != 1 {
			t.Fatalf("expected 1 invalid view when field %q is removed from %q, got %d",
				removedField, entityName, len(invalidViews))
		}
		if invalidViews[0].ViewID != viewID {
			t.Fatalf("expected invalid view ID %q, got %q", viewID, invalidViews[0].ViewID)
		}

		// The removed field should be in MissingFields.
		expectedMissing := fmt.Sprintf("%s.%s", entityName, removedField)
		found := false
		for _, mf := range invalidViews[0].MissingFields {
			if mf == expectedMissing {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected missing field %q in MissingFields, got %v", expectedMissing, invalidViews[0].MissingFields)
		}

		// The view should be flagged as invalid in the repository.
		updatedView := tenantRepo.views[viewID]
		if updatedView.IsValid {
			t.Fatalf("expected view to be flagged as invalid (IsValid=false) after field %q removal", removedField)
		}
	})
}

// --- Property 5: View Impact Detection - Unaffected Views Not Flagged ---

// TestProperty5_ViewImpactDetection_UnaffectedViewsNotFlagged verifies that views
// that do NOT reference removed entities or fields are NOT flagged as invalid.
func TestProperty5_ViewImpactDetection_UnaffectedViewsNotFlagged(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate two distinct entities.
		entityA := genEntityName(t, "entityA")
		entityB := genEntityName(t, "entityB")
		// Ensure they are different.
		if entityA == entityB {
			entityB = entityB + "X"
		}

		// Generate fields for entityA (which will remain in schema).
		numFieldsA := rapid.IntRange(1, 4).Draw(t, "numFieldsA")
		fieldsA := make([]string, numFieldsA)
		fieldSetA := make(map[string]bool)
		for i := 0; i < numFieldsA; i++ {
			for {
				f := genFieldName(t, fmt.Sprintf("fieldA_%d", i))
				if !fieldSetA[f] {
					fieldsA[i] = f
					fieldSetA[f] = true
					break
				}
			}
		}

		// Build schema that contains entityA but NOT entityB.
		var schemaFields []domain.FieldSchema
		for _, f := range fieldsA {
			schemaFields = append(schemaFields, domain.FieldSchema{Name: f, Type: "string"})
		}
		newSchema := domain.SchemaMetadata{
			Entities: []domain.EntitySchema{
				{Name: entityA, Fields: schemaFields},
			},
		}

		// Create a view that ONLY references entityA (which still exists).
		tenantRepo := newViewValPropTenantRepository()
		tenantID := "tenant-prop5-unaffected"
		tenantRepo.tenants[tenantID] = &domain.Tenant{ID: tenantID, Name: "prop5-unaffected", IsActive: true}

		// Pick a field from entityA for the restricted fields.
		pickedField := fieldsA[rapid.IntRange(0, numFieldsA-1).Draw(t, "pickedFieldIdx")]

		viewID := "view-unaffected"
		view := domain.TenantView{
			ID:             viewID,
			TenantID:       tenantID,
			Name:           "safe-view",
			IsValid:        true,
			ResponseFormat: domain.TransformTemplate,
			ResponseTemplate: &domain.ResponseTemplate{
				Root: domain.TemplateNode{Entity: entityA},
			},
			RestrictedFields: []string{fmt.Sprintf("%s.%s", entityA, pickedField)},
		}
		tenantRepo.viewsByTen[tenantID] = []domain.TenantView{view}
		tenantRepo.views[viewID] = &tenantRepo.viewsByTen[tenantID][0]

		// Validate
		vv := usecase.NewViewValidator(tenantRepo)
		invalidViews, err := vv.ValidateAgainstSchema(context.Background(), "test-service", newSchema)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Property: the view that only references existing entities/fields MUST NOT be flagged.
		if len(invalidViews) != 0 {
			t.Fatalf("expected 0 invalid views for unaffected view, got %d: %+v", len(invalidViews), invalidViews)
		}

		// The view should remain valid.
		updatedView := tenantRepo.views[viewID]
		if !updatedView.IsValid {
			t.Fatalf("expected view to remain valid (IsValid=true) when it only references existing entities/fields")
		}
	})
}
