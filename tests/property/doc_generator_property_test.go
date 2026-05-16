package property

import (
	"context"
	"fmt"
	"testing"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
	"pgregory.net/rapid"
)

// **Validates: Requirements 10.1, 10.3**
//
// Property 17: Tenant Documentation Field Filtering
//
// For any tenant view with restricted fields, the generated documentation SHALL NOT
// include any restricted field. Only accessible fields SHALL appear in the documentation.

// --- Mock DocGenerator TenantRepository ---

type docGenPropTenantRepository struct {
	tenants    map[string]*domain.Tenant
	views      map[string]*domain.TenantView
	viewsByTen map[string][]domain.TenantView
	auditLogs  map[string]bool
}

func newDocGenPropTenantRepository() *docGenPropTenantRepository {
	return &docGenPropTenantRepository{
		tenants:    make(map[string]*domain.Tenant),
		views:      make(map[string]*domain.TenantView),
		viewsByTen: make(map[string][]domain.TenantView),
		auditLogs:  make(map[string]bool),
	}
}

func (m *docGenPropTenantRepository) CreateTenant(_ context.Context, tenant *domain.Tenant) error {
	m.tenants[tenant.ID] = tenant
	return nil
}

func (m *docGenPropTenantRepository) GetTenant(_ context.Context, id string) (*domain.Tenant, error) {
	t, ok := m.tenants[id]
	if !ok {
		return nil, nil
	}
	return t, nil
}

func (m *docGenPropTenantRepository) GetTenantByName(_ context.Context, name string) (*domain.Tenant, error) {
	for _, t := range m.tenants {
		if t.Name == name {
			return t, nil
		}
	}
	return nil, nil
}

func (m *docGenPropTenantRepository) UpdateTenant(_ context.Context, tenant *domain.Tenant) error {
	m.tenants[tenant.ID] = tenant
	return nil
}

func (m *docGenPropTenantRepository) ListTenants(_ context.Context) ([]domain.Tenant, error) {
	var result []domain.Tenant
	for _, t := range m.tenants {
		result = append(result, *t)
	}
	return result, nil
}

func (m *docGenPropTenantRepository) HasAuditLogs(_ context.Context, tenantID string) (bool, error) {
	return m.auditLogs[tenantID], nil
}

func (m *docGenPropTenantRepository) DeleteTenant(_ context.Context, tenantID string) error {
	delete(m.tenants, tenantID)
	return nil
}

func (m *docGenPropTenantRepository) CreateView(_ context.Context, view *domain.TenantView) error {
	m.views[view.ID] = view
	m.viewsByTen[view.TenantID] = append(m.viewsByTen[view.TenantID], *view)
	return nil
}

func (m *docGenPropTenantRepository) GetView(_ context.Context, tenantID, viewName string) (*domain.TenantView, error) {
	for _, v := range m.views {
		if v.TenantID == tenantID && v.Name == viewName {
			return v, nil
		}
	}
	return nil, nil
}

func (m *docGenPropTenantRepository) GetViewByID(_ context.Context, viewID string) (*domain.TenantView, error) {
	v, ok := m.views[viewID]
	if !ok {
		return nil, nil
	}
	return v, nil
}

func (m *docGenPropTenantRepository) UpdateView(_ context.Context, view *domain.TenantView) error {
	m.views[view.ID] = view
	return nil
}

func (m *docGenPropTenantRepository) DeleteView(_ context.Context, viewID string) error {
	delete(m.views, viewID)
	return nil
}

func (m *docGenPropTenantRepository) ListViews(_ context.Context, tenantID string) ([]domain.TenantView, error) {
	return m.viewsByTen[tenantID], nil
}

func (m *docGenPropTenantRepository) ViewNameExists(_ context.Context, tenantID, viewName string) (bool, error) {
	for _, v := range m.views {
		if v.TenantID == tenantID && v.Name == viewName {
			return true, nil
		}
	}
	return false, nil
}

func (m *docGenPropTenantRepository) ListAllViewsPaginated(_ context.Context, _ usecase.ViewListFilter, _ domain.PaginationParams) ([]usecase.ViewListItem, int, error) {
	return nil, 0, nil
}

// --- Mock DocGenerator SchemaRepository ---

type docGenPropSchemaRepository struct {
	versions map[string]*domain.SchemaVersion
}

func newDocGenPropSchemaRepository() *docGenPropSchemaRepository {
	return &docGenPropSchemaRepository{
		versions: make(map[string]*domain.SchemaVersion),
	}
}

func (m *docGenPropSchemaRepository) GetLatestVersion(_ context.Context, serviceName string) (*domain.SchemaVersion, error) {
	v, ok := m.versions[serviceName]
	if !ok {
		return nil, nil
	}
	return v, nil
}

func (m *docGenPropSchemaRepository) GetCompatibilityMode(_ context.Context, _ string) (domain.CompatibilityMode, error) {
	return domain.CompatNone, nil
}

func (m *docGenPropSchemaRepository) SaveVersion(_ context.Context, _ *domain.SchemaVersion) error {
	return nil
}

func (m *docGenPropSchemaRepository) SetCompatibilityMode(_ context.Context, _ string, _ domain.CompatibilityMode) error {
	return nil
}

func (m *docGenPropSchemaRepository) GetVersionHistory(_ context.Context, _ string, _ int) ([]domain.SchemaVersion, error) {
	return nil, nil
}

func (m *docGenPropSchemaRepository) ListSchemaVersions(_ context.Context, _ string, _ domain.PaginationParams) ([]domain.SchemaVersionWithCompat, int, error) {
	return nil, 0, nil
}

func (m *docGenPropSchemaRepository) DeleteOldVersions(_ context.Context, _ string, _ int) error {
	return nil
}

// --- Property 17: Tenant Documentation Field Filtering ---

// TestProperty17_DocGenerator_RestrictedFieldsExcluded verifies that for any view
// with restricted fields, the generated OpenAPI spec does NOT contain any restricted
// field, and all non-restricted fields ARE present in the generated spec.
func TestProperty17_DocGenerator_RestrictedFieldsExcluded(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a random entity name.
		entityName := genEntityName(t, "entityName")

		// Generate 3-8 unique field names for the entity.
		numFields := rapid.IntRange(3, 8).Draw(t, "numFields")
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

		// Randomly select a non-empty subset of fields to restrict (at least 1, at most numFields-1).
		// This ensures there are both restricted and accessible fields.
		numRestricted := rapid.IntRange(1, numFields-1).Draw(t, "numRestricted")

		// Shuffle indices to pick restricted fields randomly.
		indices := make([]int, numFields)
		for i := range indices {
			indices[i] = i
		}
		// Use rapid to select which fields are restricted.
		restrictedIndices := make(map[int]bool)
		for len(restrictedIndices) < numRestricted {
			idx := rapid.IntRange(0, numFields-1).Draw(t, fmt.Sprintf("restrictIdx_%d", len(restrictedIndices)))
			restrictedIndices[idx] = true
		}

		// Build restricted fields list (qualified: "entity.field").
		var restrictedFields []string
		restrictedFieldNames := make(map[string]bool)
		for idx := range restrictedIndices {
			qualifiedName := fmt.Sprintf("%s.%s", entityName, fields[idx])
			restrictedFields = append(restrictedFields, qualifiedName)
			restrictedFieldNames[fields[idx]] = true
		}

		// Build accessible fields (those NOT restricted).
		var accessibleFields []string
		for _, f := range fields {
			if !restrictedFieldNames[f] {
				accessibleFields = append(accessibleFields, f)
			}
		}

		// Setup mock repositories.
		tenantRepo := newDocGenPropTenantRepository()
		schemaRepo := newDocGenPropSchemaRepository()

		tenantID := "tenant-prop17"
		viewName := "prop17-view"

		tenantRepo.tenants[tenantID] = &domain.Tenant{ID: tenantID, Name: "prop17-tenant", IsActive: true}
		tenantRepo.views["v-prop17"] = &domain.TenantView{
			ID:       "v-prop17",
			TenantID: tenantID,
			Name:     viewName,
			ResponseFormat: domain.TransformTemplate,
			ResponseTemplate: &domain.ResponseTemplate{
				Root: domain.TemplateNode{Entity: entityName},
			},
			RestrictedFields: restrictedFields,
		}

		// Build schema fields.
		var schemaFields []domain.FieldSchema
		for _, f := range fields {
			schemaFields = append(schemaFields, domain.FieldSchema{Name: f, Type: "string"})
		}

		schemaRepo.versions[entityName] = &domain.SchemaVersion{
			ID:          fmt.Sprintf("%s-v1", entityName),
			ServiceName: entityName,
			Version:     1,
			Schema: domain.SchemaMetadata{
				Entities: []domain.EntitySchema{
					{Name: entityName, Fields: schemaFields},
				},
			},
		}

		// Generate the OpenAPI spec.
		dg := usecase.NewDocGenerator(schemaRepo, tenantRepo)
		spec, err := dg.Generate(context.Background(), tenantID, viewName)
		if err != nil {
			t.Fatalf("unexpected error generating doc: %v", err)
		}

		// Extract the entity schema from the generated spec.
		pathItem := spec.Paths.Find("/data")
		if pathItem == nil {
			t.Fatal("expected /data path in generated spec")
		}
		if pathItem.Get == nil {
			t.Fatal("expected GET operation on /data")
		}

		resp := pathItem.Get.Responses.Status(200)
		if resp == nil {
			t.Fatal("expected 200 response")
		}

		mediaType := resp.Value.Content["application/json"]
		if mediaType == nil {
			t.Fatal("expected application/json content type")
		}

		responseSchema := mediaType.Schema.Value
		if responseSchema == nil {
			t.Fatal("expected response schema")
		}

		entityArray := responseSchema.Properties[entityName]
		if entityArray == nil {
			t.Fatalf("expected entity %q in response schema properties", entityName)
		}

		entitySchema := entityArray.Value.Items.Value
		if entitySchema == nil {
			t.Fatalf("expected items schema for entity %q", entityName)
		}

		// Property assertion 1: NO restricted field should appear in the spec.
		for _, rf := range restrictedFields {
			// Extract just the field name (after the dot).
			fieldName := fields[0] // placeholder
			for _, f := range fields {
				if fmt.Sprintf("%s.%s", entityName, f) == rf {
					fieldName = f
					break
				}
			}
			if entitySchema.Properties[fieldName] != nil {
				t.Fatalf("restricted field %q MUST NOT appear in generated documentation, but it was found", rf)
			}
		}

		// Property assertion 2: ALL accessible fields MUST be present in the spec.
		for _, af := range accessibleFields {
			if entitySchema.Properties[af] == nil {
				t.Fatalf("accessible field %q MUST appear in generated documentation, but it was NOT found", af)
			}
		}

		// Property assertion 3: The number of fields in the spec equals the number of accessible fields.
		if len(entitySchema.Properties) != len(accessibleFields) {
			t.Fatalf("expected %d fields in spec (accessible only), got %d",
				len(accessibleFields), len(entitySchema.Properties))
		}
	})
}

// TestProperty17_DocGenerator_AllFieldsAccessibleWhenNoRestrictions verifies that
// when a view has NO restricted fields, ALL entity fields appear in the documentation.
func TestProperty17_DocGenerator_AllFieldsAccessibleWhenNoRestrictions(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a random entity name.
		entityName := genEntityName(t, "entityName")

		// Generate 2-6 unique field names.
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

		// Setup mock repositories with NO restricted fields.
		tenantRepo := newDocGenPropTenantRepository()
		schemaRepo := newDocGenPropSchemaRepository()

		tenantID := "tenant-prop17-norestrict"
		viewName := "prop17-norestrict-view"

		tenantRepo.tenants[tenantID] = &domain.Tenant{ID: tenantID, Name: "prop17-norestrict", IsActive: true}
		tenantRepo.views["v-prop17-nr"] = &domain.TenantView{
			ID:       "v-prop17-nr",
			TenantID: tenantID,
			Name:     viewName,
			ResponseFormat: domain.TransformTemplate,
			ResponseTemplate: &domain.ResponseTemplate{
				Root: domain.TemplateNode{Entity: entityName},
			},
			RestrictedFields: nil, // No restrictions.
		}

		// Build schema fields.
		var schemaFields []domain.FieldSchema
		for _, f := range fields {
			schemaFields = append(schemaFields, domain.FieldSchema{Name: f, Type: "string"})
		}

		schemaRepo.versions[entityName] = &domain.SchemaVersion{
			ID:          fmt.Sprintf("%s-v1", entityName),
			ServiceName: entityName,
			Version:     1,
			Schema: domain.SchemaMetadata{
				Entities: []domain.EntitySchema{
					{Name: entityName, Fields: schemaFields},
				},
			},
		}

		// Generate the OpenAPI spec.
		dg := usecase.NewDocGenerator(schemaRepo, tenantRepo)
		spec, err := dg.Generate(context.Background(), tenantID, viewName)
		if err != nil {
			t.Fatalf("unexpected error generating doc: %v", err)
		}

		// Extract the entity schema.
		pathItem := spec.Paths.Find("/data")
		resp := pathItem.Get.Responses.Status(200)
		mediaType := resp.Value.Content["application/json"]
		responseSchema := mediaType.Schema.Value

		entityArray := responseSchema.Properties[entityName]
		if entityArray == nil {
			t.Fatalf("expected entity %q in response schema", entityName)
		}

		entitySchema := entityArray.Value.Items.Value
		if entitySchema == nil {
			t.Fatalf("expected items schema for entity %q", entityName)
		}

		// Property: ALL fields must be present when there are no restrictions.
		for _, f := range fields {
			if entitySchema.Properties[f] == nil {
				t.Fatalf("field %q MUST appear in documentation when no restrictions are set, but was NOT found", f)
			}
		}

		// Verify count matches.
		if len(entitySchema.Properties) != numFields {
			t.Fatalf("expected %d fields in spec, got %d", numFields, len(entitySchema.Properties))
		}
	})
}

// TestProperty17_DocGenerator_DocumentationOnlyShowsViewAccessibleFields verifies that
// the documentation only shows fields accessible to the specific view, even when
// multiple views exist with different restrictions on the same entity.
func TestProperty17_DocGenerator_DocumentationOnlyShowsViewAccessibleFields(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate a random entity name.
		entityName := genEntityName(t, "entityName")

		// Generate 4-8 unique field names.
		numFields := rapid.IntRange(4, 8).Draw(t, "numFields")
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

		// Create two different restriction sets for two views.
		numRestricted1 := rapid.IntRange(1, numFields-1).Draw(t, "numRestricted1")
		numRestricted2 := rapid.IntRange(1, numFields-1).Draw(t, "numRestricted2")

		restrictedSet1 := make(map[int]bool)
		for len(restrictedSet1) < numRestricted1 {
			idx := rapid.IntRange(0, numFields-1).Draw(t, fmt.Sprintf("r1Idx_%d", len(restrictedSet1)))
			restrictedSet1[idx] = true
		}

		restrictedSet2 := make(map[int]bool)
		for len(restrictedSet2) < numRestricted2 {
			idx := rapid.IntRange(0, numFields-1).Draw(t, fmt.Sprintf("r2Idx_%d", len(restrictedSet2)))
			restrictedSet2[idx] = true
		}

		// Build restricted fields for view 1.
		var restrictedFields1 []string
		accessible1 := make(map[string]bool)
		for i, f := range fields {
			if restrictedSet1[i] {
				restrictedFields1 = append(restrictedFields1, fmt.Sprintf("%s.%s", entityName, f))
			} else {
				accessible1[f] = true
			}
		}

		// Build restricted fields for view 2.
		var restrictedFields2 []string
		accessible2 := make(map[string]bool)
		for i, f := range fields {
			if restrictedSet2[i] {
				restrictedFields2 = append(restrictedFields2, fmt.Sprintf("%s.%s", entityName, f))
			} else {
				accessible2[f] = true
			}
		}

		// Setup mock repositories.
		tenantRepo := newDocGenPropTenantRepository()
		schemaRepo := newDocGenPropSchemaRepository()

		tenantID := "tenant-prop17-multi"
		tenantRepo.tenants[tenantID] = &domain.Tenant{ID: tenantID, Name: "prop17-multi", IsActive: true}

		tenantRepo.views["v1-prop17"] = &domain.TenantView{
			ID:       "v1-prop17",
			TenantID: tenantID,
			Name:     "view-1",
			ResponseFormat: domain.TransformTemplate,
			ResponseTemplate: &domain.ResponseTemplate{
				Root: domain.TemplateNode{Entity: entityName},
			},
			RestrictedFields: restrictedFields1,
		}

		tenantRepo.views["v2-prop17"] = &domain.TenantView{
			ID:       "v2-prop17",
			TenantID: tenantID,
			Name:     "view-2",
			ResponseFormat: domain.TransformTemplate,
			ResponseTemplate: &domain.ResponseTemplate{
				Root: domain.TemplateNode{Entity: entityName},
			},
			RestrictedFields: restrictedFields2,
		}

		// Build schema fields.
		var schemaFields []domain.FieldSchema
		for _, f := range fields {
			schemaFields = append(schemaFields, domain.FieldSchema{Name: f, Type: "string"})
		}

		schemaRepo.versions[entityName] = &domain.SchemaVersion{
			ID:          fmt.Sprintf("%s-v1", entityName),
			ServiceName: entityName,
			Version:     1,
			Schema: domain.SchemaMetadata{
				Entities: []domain.EntitySchema{
					{Name: entityName, Fields: schemaFields},
				},
			},
		}

		dg := usecase.NewDocGenerator(schemaRepo, tenantRepo)

		// Generate spec for view-1 and verify it only shows view-1's accessible fields.
		spec1, err := dg.Generate(context.Background(), tenantID, "view-1")
		if err != nil {
			t.Fatalf("unexpected error generating doc for view-1: %v", err)
		}

		pathItem1 := spec1.Paths.Find("/data")
		resp1 := pathItem1.Get.Responses.Status(200)
		mediaType1 := resp1.Value.Content["application/json"]
		entityArray1 := mediaType1.Schema.Value.Properties[entityName]
		if entityArray1 == nil {
			t.Fatalf("expected entity %q in view-1 spec", entityName)
		}
		entitySchema1 := entityArray1.Value.Items.Value

		// Verify view-1 only shows its accessible fields.
		for f := range accessible1 {
			if entitySchema1.Properties[f] == nil {
				t.Fatalf("view-1: accessible field %q MUST appear but was NOT found", f)
			}
		}
		for i, f := range fields {
			if restrictedSet1[i] {
				if entitySchema1.Properties[f] != nil {
					t.Fatalf("view-1: restricted field %q MUST NOT appear but was found", f)
				}
			}
		}

		// Generate spec for view-2 and verify it only shows view-2's accessible fields.
		spec2, err := dg.Generate(context.Background(), tenantID, "view-2")
		if err != nil {
			t.Fatalf("unexpected error generating doc for view-2: %v", err)
		}

		pathItem2 := spec2.Paths.Find("/data")
		resp2 := pathItem2.Get.Responses.Status(200)
		mediaType2 := resp2.Value.Content["application/json"]
		entityArray2 := mediaType2.Schema.Value.Properties[entityName]
		if entityArray2 == nil {
			t.Fatalf("expected entity %q in view-2 spec", entityName)
		}
		entitySchema2 := entityArray2.Value.Items.Value

		// Verify view-2 only shows its accessible fields.
		for f := range accessible2 {
			if entitySchema2.Properties[f] == nil {
				t.Fatalf("view-2: accessible field %q MUST appear but was NOT found", f)
			}
		}
		for i, f := range fields {
			if restrictedSet2[i] {
				if entitySchema2.Properties[f] != nil {
					t.Fatalf("view-2: restricted field %q MUST NOT appear but was found", f)
				}
			}
		}
	})
}
