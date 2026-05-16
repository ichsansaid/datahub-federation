package property

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	handler "github.com/datahub-federation/datahub-federation/internal/governance/adapter/http"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
	"github.com/datahub-federation/datahub-federation/pkg/datahub"
	"pgregory.net/rapid"
)

// **Validates: Requirements 1.1, 11.7**
//
// Property 1: Schema Sync Round-Trip
//
// For any set of registered entities with datahub struct tags, the Sync function
// SHALL successfully send the schema to the Governance Registry, and the stored
// schema SHALL contain all registered entities with their correct field metadata.

// --- In-memory mock repositories for property tests ---

// roundTripSchemaRepo is an in-memory schema repository that captures stored versions.
type roundTripSchemaRepo struct {
	versions map[string]*domain.SchemaVersion
}

func newRoundTripSchemaRepo() *roundTripSchemaRepo {
	return &roundTripSchemaRepo{
		versions: make(map[string]*domain.SchemaVersion),
	}
}

func (m *roundTripSchemaRepo) GetLatestVersion(_ context.Context, serviceName string) (*domain.SchemaVersion, error) {
	return m.versions[serviceName], nil
}

func (m *roundTripSchemaRepo) GetCompatibilityMode(_ context.Context, _ string) (domain.CompatibilityMode, error) {
	return domain.CompatNone, nil
}

func (m *roundTripSchemaRepo) SaveVersion(_ context.Context, version *domain.SchemaVersion) error {
	m.versions[version.ServiceName] = version
	return nil
}

func (m *roundTripSchemaRepo) SetCompatibilityMode(_ context.Context, _ string, _ domain.CompatibilityMode) error {
	return nil
}

func (m *roundTripSchemaRepo) GetVersionHistory(_ context.Context, _ string, _ int) ([]domain.SchemaVersion, error) {
	return nil, nil
}

func (m *roundTripSchemaRepo) ListSchemaVersions(_ context.Context, _ string, _ domain.PaginationParams) ([]domain.SchemaVersionWithCompat, int, error) {
	return nil, 0, nil
}

func (m *roundTripSchemaRepo) DeleteOldVersions(_ context.Context, _ string, _ int) error {
	return nil
}

// roundTripServiceRepo is an in-memory service repository.
type roundTripServiceRepo struct {
	services map[string]*domain.ServiceInfo
}

func newRoundTripServiceRepo() *roundTripServiceRepo {
	return &roundTripServiceRepo{
		services: make(map[string]*domain.ServiceInfo),
	}
}

func (m *roundTripServiceRepo) UpsertService(_ context.Context, name, path, rootPath string, entities []string) error {
	m.services[name] = &domain.ServiceInfo{
		Name:     name,
		Path:     path,
		RootPath: rootPath,
		Entities: entities,
	}
	return nil
}

func (m *roundTripServiceRepo) SetBaseURL(_ context.Context, _, _ string) error { return nil }
func (m *roundTripServiceRepo) GetServiceByName(_ context.Context, _ string) (*domain.ServiceInfo, error) {
	return nil, nil
}
func (m *roundTripServiceRepo) GetServiceForEntity(_ context.Context, _ string) (*domain.ServiceInfo, error) {
	return nil, nil
}
func (m *roundTripServiceRepo) ListServices(_ context.Context) ([]domain.ServiceInfo, error) {
	return nil, nil
}

// roundTripTenantRepo is a minimal tenant repository for property tests.
type roundTripTenantRepo struct{}

func (m *roundTripTenantRepo) ListTenants(_ context.Context) ([]domain.Tenant, error) {
	return nil, nil
}
func (m *roundTripTenantRepo) ListViews(_ context.Context, _ string) ([]domain.TenantView, error) {
	return nil, nil
}
func (m *roundTripTenantRepo) UpdateView(_ context.Context, _ *domain.TenantView) error { return nil }
func (m *roundTripTenantRepo) CreateTenant(_ context.Context, _ *domain.Tenant) error  { return nil }
func (m *roundTripTenantRepo) GetTenant(_ context.Context, _ string) (*domain.Tenant, error) {
	return nil, nil
}
func (m *roundTripTenantRepo) GetTenantByName(_ context.Context, _ string) (*domain.Tenant, error) {
	return nil, nil
}
func (m *roundTripTenantRepo) UpdateTenant(_ context.Context, _ *domain.Tenant) error { return nil }
func (m *roundTripTenantRepo) HasAuditLogs(_ context.Context, _ string) (bool, error) {
	return false, nil
}
func (m *roundTripTenantRepo) DeleteTenant(_ context.Context, _ string) error { return nil }
func (m *roundTripTenantRepo) CreateView(_ context.Context, _ *domain.TenantView) error {
	return nil
}
func (m *roundTripTenantRepo) GetView(_ context.Context, _, _ string) (*domain.TenantView, error) {
	return nil, nil
}
func (m *roundTripTenantRepo) GetViewByID(_ context.Context, _ string) (*domain.TenantView, error) {
	return nil, nil
}
func (m *roundTripTenantRepo) DeleteView(_ context.Context, _ string) error { return nil }
func (m *roundTripTenantRepo) ViewNameExists(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}
func (m *roundTripTenantRepo) ListAllViewsPaginated(_ context.Context, _ usecase.ViewListFilter, _ domain.PaginationParams) ([]usecase.ViewListItem, int, error) {
	return nil, 0, nil
}

// --- Test environment for round-trip property tests ---

type roundTripEnv struct {
	server      *httptest.Server
	schemaRepo  *roundTripSchemaRepo
	serviceRepo *roundTripServiceRepo
}

func setupRoundTripEnv() *roundTripEnv {
	schemaRepo := newRoundTripSchemaRepo()
	serviceRepo := newRoundTripServiceRepo()
	tenantRepo := &roundTripTenantRepo{}

	sr := usecase.NewSchemaRegistry(schemaRepo)
	sd := usecase.NewServiceDiscoveryManager(serviceRepo)
	vv := usecase.NewViewValidator(tenantRepo)

	syncHandler := handler.NewSyncHandler(sr, sd, vv)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/sync", syncHandler.HandleSync)

	server := httptest.NewServer(router)

	return &roundTripEnv{
		server:      server,
		schemaRepo:  schemaRepo,
		serviceRepo: serviceRepo,
	}
}

func (env *roundTripEnv) close() {
	env.server.Close()
}

// --- Generators for entity configurations ---

// entityConfig represents a generated entity configuration for property testing.
type entityConfig struct {
	Name   string
	Fields []fieldConfig
}

// fieldConfig represents a generated field configuration.
type fieldConfig struct {
	JSONName string
	GoType   string
	IsID     bool
}

// genRoundTripServiceName generates a valid service name for round-trip tests.
func genRoundTripServiceName(t *rapid.T) string {
	return rapid.StringMatching(`[a-z][a-z0-9]{2,10}-svc`).Draw(t, "serviceName")
}

// genRoundTripServicePath generates a valid service path.
func genRoundTripServicePath(t *rapid.T) string {
	return "/" + rapid.StringMatching(`[a-z][a-z0-9]{2,10}`).Draw(t, "servicePath")
}

// genRoundTripEntityConfigs generates 1-4 entity configurations with unique names.
// Each entity has at least one ID field (following the _id naming convention)
// and 1-4 non-ID fields.
func genRoundTripEntityConfigs(t *rapid.T) []entityConfig {
	count := rapid.IntRange(1, 4).Draw(t, "entityCount")
	configs := make([]entityConfig, 0, count)
	usedNames := make(map[string]bool)

	for i := 0; i < count; i++ {
		for {
			cfg := genSingleEntityConfig(t, i)
			if !usedNames[cfg.Name] {
				usedNames[cfg.Name] = true
				configs = append(configs, cfg)
				break
			}
		}
	}

	return configs
}

// genSingleEntityConfig generates a single entity configuration.
func genSingleEntityConfig(t *rapid.T, idx int) entityConfig {
	// Generate entity name (capitalized, like Go struct names)
	baseName := rapid.StringMatching(`[A-Z][a-z]{2,8}`).Draw(t, "entityName_"+string(rune('a'+idx)))

	// Generate ID field: must end with _id per convention
	idFieldName := rapid.StringMatching(`[a-z][a-z0-9]{1,6}_id`).Draw(t, "idField_"+string(rune('a'+idx)))

	fields := []fieldConfig{
		{
			JSONName: idFieldName,
			GoType:   "string",
			IsID:     true,
		},
	}

	// Generate 1-4 non-ID fields with unique names
	nonIDCount := rapid.IntRange(1, 4).Draw(t, "nonIDCount_"+string(rune('a'+idx)))
	usedFieldNames := map[string]bool{idFieldName: true}

	goTypes := []string{"string", "int", "float64", "bool", "int64"}

	for j := 0; j < nonIDCount; j++ {
		for {
			fieldName := rapid.StringMatching(`[a-z][a-z0-9_]{2,10}`).Draw(t, "field_"+string(rune('a'+idx))+"_"+string(rune('a'+j)))
			// Ensure non-ID fields don't end with _id
			if usedFieldNames[fieldName] || len(fieldName) >= 3 && fieldName[len(fieldName)-3:] == "_id" {
				continue
			}
			usedFieldNames[fieldName] = true

			typeIdx := rapid.IntRange(0, len(goTypes)-1).Draw(t, "type_"+string(rune('a'+idx))+"_"+string(rune('a'+j)))
			fields = append(fields, fieldConfig{
				JSONName: fieldName,
				GoType:   goTypes[typeIdx],
				IsID:     false,
			})
			break
		}
	}

	return entityConfig{
		Name:   baseName,
		Fields: fields,
	}
}

// --- Property 1: Schema Sync Round-Trip ---

// TestProperty1_SchemaSyncRoundTrip verifies that for any set of registered entities
// with datahub struct tags, the Sync function successfully sends the schema to the
// Governance Registry, and the stored schema contains all registered entities with
// their correct field metadata.
func TestProperty1_SchemaSyncRoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Setup a fresh environment for each test iteration
		env := setupRoundTripEnv()
		defer env.close()

		// Reset the default registry
		datahub.ResetRegistry()

		// Generate random entity configurations
		entityConfigs := genRoundTripEntityConfigs(t)
		serviceName := genRoundTripServiceName(t)
		servicePath := genRoundTripServicePath(t)

		// Register entities using the datahub library
		// We use a programmatic approach since we can't dynamically create structs with tags.
		// Instead, we directly register using the Registry's internal mechanism by creating
		// a custom registry and calling Sync with a pre-built payload.
		//
		// However, to truly test the round-trip from pkg/datahub → Sync() → Governance,
		// we need to use the actual Sync function. Since we can't create dynamic structs
		// with tags at runtime, we'll use the Registry directly to register entities
		// with the generated metadata, then call Sync.

		registry := datahub.NewRegistry()
		entityNames := make([]string, 0, len(entityConfigs))

		for _, cfg := range entityConfigs {
			entityNames = append(entityNames, cfg.Name)
			// We register entities by building FieldMeta directly
			// This simulates what Register() does after parsing struct tags
			registerEntityDirectly(registry, cfg)
		}

		// Sync using the registry's Sync method
		result, err := registry.Sync(datahub.SyncConfig{
			GovernanceURL: env.server.URL,
			MaxRetries:    1,
			RetryBackoff:  1, // minimal backoff
			Services: []datahub.ServiceConfig{
				{
					Name:     serviceName,
					Path:     servicePath,
					Entities: entityNames,
				},
			},
		})
		if err != nil {
			t.Fatalf("sync failed: %v", err)
		}

		// Property: Sync returns a non-empty schema version ID
		if result.SchemaVersionID == "" {
			t.Fatal("expected non-empty schema version ID from sync")
		}

		// Property: Schema was stored in the repository
		storedVersion := env.schemaRepo.versions[serviceName]
		if storedVersion == nil {
			t.Fatal("expected schema version to be stored in repository")
		}

		// Property: All registered entities are present in stored schema
		storedEntityMap := make(map[string]domain.EntitySchema)
		for _, e := range storedVersion.Schema.Entities {
			storedEntityMap[e.Name] = e
		}

		for _, cfg := range entityConfigs {
			storedEntity, ok := storedEntityMap[cfg.Name]
			if !ok {
				t.Fatalf("entity %q was registered but not found in stored schema. Stored entities: %v",
					cfg.Name, storedEntityNames(storedVersion.Schema.Entities))
			}

			// Property: All fields are present with correct metadata
			storedFieldMap := make(map[string]domain.FieldSchema)
			for _, f := range storedEntity.Fields {
				storedFieldMap[f.Name] = f
			}

			for _, fieldCfg := range cfg.Fields {
				storedField, ok := storedFieldMap[fieldCfg.JSONName]
				if !ok {
					t.Fatalf("entity %q field %q was registered but not found in stored schema. Stored fields: %v",
						cfg.Name, fieldCfg.JSONName, storedFieldNames(storedEntity.Fields))
				}

				// Verify field type
				if storedField.Type != fieldCfg.GoType {
					t.Fatalf("entity %q field %q: expected type %q, got %q",
						cfg.Name, fieldCfg.JSONName, fieldCfg.GoType, storedField.Type)
				}

				// Verify IsID marker
				if storedField.IsID != fieldCfg.IsID {
					t.Fatalf("entity %q field %q: expected IsID=%v, got %v",
						cfg.Name, fieldCfg.JSONName, fieldCfg.IsID, storedField.IsID)
				}
			}

			// Property: No extra fields in stored schema that weren't registered
			if len(storedEntity.Fields) != len(cfg.Fields) {
				t.Fatalf("entity %q: expected %d fields, got %d. Expected: %v, Got: %v",
					cfg.Name, len(cfg.Fields), len(storedEntity.Fields),
					fieldConfigNames(cfg.Fields), storedFieldNames(storedEntity.Fields))
			}
		}

		// Property: No extra entities in stored schema that weren't registered
		if len(storedVersion.Schema.Entities) != len(entityConfigs) {
			t.Fatalf("expected %d entities in stored schema, got %d",
				len(entityConfigs), len(storedVersion.Schema.Entities))
		}

		// Property: Service was registered in service discovery
		svc := env.serviceRepo.services[serviceName]
		if svc == nil {
			t.Fatalf("service %q was not registered in service discovery", serviceName)
		}
		if svc.Path != servicePath {
			t.Fatalf("service path: expected %q, got %q", servicePath, svc.Path)
		}
	})
}

// --- Helper functions ---

// registerEntityDirectly registers an entity in the registry using pre-built metadata.
// This bypasses struct tag parsing to allow dynamic entity generation in property tests.
func registerEntityDirectly(registry *datahub.Registry, cfg entityConfig) {
	// Build a dynamic struct-like registration by using a struct with the right fields.
	// Since we can't create dynamic structs with tags at runtime in Go,
	// we use a workaround: register a placeholder struct and then manipulate
	// the registry's internal state.
	//
	// Actually, the cleanest approach is to use the exported Register function
	// with a real struct. But since we need dynamic fields, we'll use a different
	// approach: directly build the sync payload.
	//
	// The Registry.Sync method calls buildSyncPayload which reads from r.entities.
	// We need to populate r.entities with our generated metadata.
	//
	// We'll use RegisterWithMeta if available, or use the internal mechanism.
	// Looking at the Registry, we can use Register with a struct that has the right tags.
	//
	// For property testing, the most practical approach is to directly set entity metadata
	// using the exported RegisterEntityMeta function if it exists, or we create a helper.
	//
	// Since the Registry stores EntityMeta internally, and we need to test the full
	// round-trip through Sync, let's use RegisterEntityMeta.

	// Use the RegisterEntityMeta helper we'll add
	meta := datahub.EntityMeta{
		Name:   cfg.Name,
		Fields: make([]datahub.FieldMeta, 0, len(cfg.Fields)),
	}
	for _, f := range cfg.Fields {
		meta.Fields = append(meta.Fields, datahub.FieldMeta{
			GoName:   capitalizeFirst(f.JSONName),
			JSONName: f.JSONName,
			GoType:   f.GoType,
			IsID:     f.IsID,
		})
	}
	registry.RegisterMeta(meta)
}

// capitalizeFirst capitalizes the first character of a string.
func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}
	return string(s[0]-32) + s[1:]
}

// storedEntityNames extracts entity names from a slice of EntitySchema.
func storedEntityNames(entities []domain.EntitySchema) []string {
	names := make([]string, len(entities))
	for i, e := range entities {
		names[i] = e.Name
	}
	return names
}

// storedFieldNames extracts field names from a slice of FieldSchema.
func storedFieldNames(fields []domain.FieldSchema) []string {
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = f.Name
	}
	return names
}

// fieldConfigNames extracts field names from a slice of fieldConfig.
func fieldConfigNames(fields []fieldConfig) []string {
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = f.JSONName
	}
	return names
}

// Ensure json import is used
var _ = json.Marshal
