package property

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	handler "github.com/datahub-federation/datahub-federation/internal/governance/adapter/http"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
	"pgregory.net/rapid"
)

// **Validates: Requirements 1.6**
//
// Property 25: Invalid Schema Rejection with Descriptive Error
//
// For any sync request containing invalid or incomplete metadata (missing service name,
// missing service path, no entities, empty entity name, empty field name/type),
// the Governance Registry SHALL reject the request and return a descriptive error
// message specifying the missing or invalid fields.

// --- Mock implementations for sync handler property tests ---

type syncPropMockSchemaRepo struct{}

func (m *syncPropMockSchemaRepo) GetLatestVersion(_ context.Context, _ string) (*domain.SchemaVersion, error) {
	return nil, nil
}
func (m *syncPropMockSchemaRepo) GetCompatibilityMode(_ context.Context, _ string) (domain.CompatibilityMode, error) {
	return domain.CompatNone, nil
}
func (m *syncPropMockSchemaRepo) SaveVersion(_ context.Context, _ *domain.SchemaVersion) error {
	return nil
}
func (m *syncPropMockSchemaRepo) SetCompatibilityMode(_ context.Context, _ string, _ domain.CompatibilityMode) error {
	return nil
}
func (m *syncPropMockSchemaRepo) GetVersionHistory(_ context.Context, _ string, _ int) ([]domain.SchemaVersion, error) {
	return nil, nil
}
func (m *syncPropMockSchemaRepo) ListSchemaVersions(_ context.Context, _ string, _ domain.PaginationParams) ([]domain.SchemaVersionWithCompat, int, error) {
	return nil, 0, nil
}
func (m *syncPropMockSchemaRepo) DeleteOldVersions(_ context.Context, _ string, _ int) error {
	return nil
}

type syncPropMockServiceRepo struct{}

func (m *syncPropMockServiceRepo) UpsertService(_ context.Context, _, _, _ string, _ []string) error {
	return nil
}
func (m *syncPropMockServiceRepo) SetBaseURL(_ context.Context, _, _ string) error {
	return nil
}
func (m *syncPropMockServiceRepo) GetServiceByName(_ context.Context, _ string) (*domain.ServiceInfo, error) {
	return nil, nil
}
func (m *syncPropMockServiceRepo) GetServiceForEntity(_ context.Context, _ string) (*domain.ServiceInfo, error) {
	return nil, nil
}
func (m *syncPropMockServiceRepo) ListServices(_ context.Context) ([]domain.ServiceInfo, error) {
	return nil, nil
}

type syncPropMockTenantRepo struct{}

func (m *syncPropMockTenantRepo) ListTenants(_ context.Context) ([]domain.Tenant, error) {
	return nil, nil
}
func (m *syncPropMockTenantRepo) ListViews(_ context.Context, _ string) ([]domain.TenantView, error) {
	return nil, nil
}
func (m *syncPropMockTenantRepo) UpdateView(_ context.Context, _ *domain.TenantView) error {
	return nil
}
func (m *syncPropMockTenantRepo) CreateTenant(_ context.Context, _ *domain.Tenant) error {
	return nil
}
func (m *syncPropMockTenantRepo) GetTenant(_ context.Context, _ string) (*domain.Tenant, error) {
	return nil, nil
}
func (m *syncPropMockTenantRepo) GetTenantByName(_ context.Context, _ string) (*domain.Tenant, error) {
	return nil, nil
}
func (m *syncPropMockTenantRepo) UpdateTenant(_ context.Context, _ *domain.Tenant) error {
	return nil
}
func (m *syncPropMockTenantRepo) HasAuditLogs(_ context.Context, _ string) (bool, error) {
	return false, nil
}
func (m *syncPropMockTenantRepo) DeleteTenant(_ context.Context, _ string) error { return nil }
func (m *syncPropMockTenantRepo) CreateView(_ context.Context, _ *domain.TenantView) error {
	return nil
}
func (m *syncPropMockTenantRepo) GetView(_ context.Context, _, _ string) (*domain.TenantView, error) {
	return nil, nil
}
func (m *syncPropMockTenantRepo) GetViewByID(_ context.Context, _ string) (*domain.TenantView, error) {
	return nil, nil
}
func (m *syncPropMockTenantRepo) DeleteView(_ context.Context, _ string) error { return nil }
func (m *syncPropMockTenantRepo) ViewNameExists(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}
func (m *syncPropMockTenantRepo) ListAllViewsPaginated(_ context.Context, _ usecase.ViewListFilter, _ domain.PaginationParams) ([]usecase.ViewListItem, int, error) {
	return nil, 0, nil
}

// --- Helper to create the handler for property tests ---

func createPropSyncRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	sr := usecase.NewSchemaRegistry(&syncPropMockSchemaRepo{})
	sd := usecase.NewServiceDiscoveryManager(&syncPropMockServiceRepo{})
	vv := usecase.NewViewValidator(&syncPropMockTenantRepo{})
	h := handler.NewSyncHandler(sr, sd, vv)
	router := gin.New()
	router.POST("/sync", h.HandleSync)
	return router
}

// syncJSendFailEnvelope is a helper type for decoding JSend fail responses in property tests.
type syncJSendFailEnvelope struct {
	Status string          `json:"status"`
	Data   json.RawMessage `json:"data"`
}

// sendSyncRequest sends a POST request with the given body to the sync handler and returns the response.
func sendSyncRequest(router *gin.Engine, body interface{}) *httptest.ResponseRecorder {
	jsonBody, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/sync", bytes.NewReader(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	return rr
}

// --- Generators for invalid sync payloads ---

// genNonEmptyString generates a non-empty alphanumeric string.
func genNonEmptyString(t *rapid.T, label string) string {
	return rapid.StringMatching(`[a-z][a-z0-9_]{1,12}`).Draw(t, label)
}

// genValidField generates a valid field payload.
func genValidField(t *rapid.T, label string) map[string]interface{} {
	return map[string]interface{}{
		"name":  genNonEmptyString(t, label+"_name"),
		"type":  genNonEmptyString(t, label+"_type"),
		"is_id": rapid.Bool().Draw(t, label+"_isid"),
	}
}

// genValidEntity generates a valid entity payload with at least one field.
func genValidEntity(t *rapid.T, label string) map[string]interface{} {
	fieldCount := rapid.IntRange(1, 3).Draw(t, label+"_fieldCount")
	fields := make([]interface{}, fieldCount)
	for i := 0; i < fieldCount; i++ {
		fields[i] = genValidField(t, label+"_field")
	}
	return map[string]interface{}{
		"name":   genNonEmptyString(t, label+"_name"),
		"fields": fields,
	}
}

// genValidService generates a valid service payload.
func genValidService(t *rapid.T, label string) map[string]interface{} {
	entityCount := rapid.IntRange(1, 3).Draw(t, label+"_entityCount")
	entities := make([]interface{}, entityCount)
	for i := 0; i < entityCount; i++ {
		entities[i] = genValidEntity(t, label+"_entity")
	}
	return map[string]interface{}{
		"name":     genNonEmptyString(t, label+"_svcName"),
		"path":     "/" + genNonEmptyString(t, label+"_path"),
		"entities": entities,
	}
}

// --- Property 25 Tests ---

// TestProperty25_MissingServiceName verifies that for any sync request with a missing
// service name, the handler returns 400 with a descriptive error mentioning the missing name.
func TestProperty25_MissingServiceName(t *testing.T) {
	router := createPropSyncRouter()

	rapid.Check(t, func(t *rapid.T) {
		// Generate a valid service then blank out the name
		svc := genValidService(t, "svc")
		svc["name"] = ""

		payload := map[string]interface{}{
			"services": []interface{}{svc},
		}

		rr := sendSyncRequest(router, payload)

		// Must return 400
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400 for missing service name, got %d: %s", rr.Code, rr.Body.String())
		}

		// Must be a JSend fail response
		var env syncJSendFailEnvelope
		if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
			t.Fatalf("failed to decode error response: %v", err)
		}

		if env.Status != "fail" {
			t.Fatalf("expected JSend status 'fail', got %q", env.Status)
		}

		// Data must contain metadata key with descriptive error mentioning service name
		var data map[string]interface{}
		json.Unmarshal(env.Data, &data)

		metadata, ok := data["metadata"].(string)
		if !ok {
			t.Fatalf("expected 'metadata' key in fail data, got %v", data)
		}

		if !strings.Contains(metadata, "service name") {
			t.Fatalf("expected metadata to mention 'service name', got %q", metadata)
		}
	})
}

// TestProperty25_MissingServicePath verifies that for any sync request with a missing
// service path, the handler returns 400 with a descriptive error mentioning the missing path.
func TestProperty25_MissingServicePath(t *testing.T) {
	router := createPropSyncRouter()

	rapid.Check(t, func(t *rapid.T) {
		// Generate a valid service then blank out the path
		svc := genValidService(t, "svc")
		svc["path"] = ""

		payload := map[string]interface{}{
			"services": []interface{}{svc},
		}

		rr := sendSyncRequest(router, payload)

		// Must return 400
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400 for missing service path, got %d: %s", rr.Code, rr.Body.String())
		}

		// Must be a JSend fail response
		var env syncJSendFailEnvelope
		if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
			t.Fatalf("failed to decode error response: %v", err)
		}

		if env.Status != "fail" {
			t.Fatalf("expected JSend status 'fail', got %q", env.Status)
		}

		var data map[string]interface{}
		json.Unmarshal(env.Data, &data)

		metadata, ok := data["metadata"].(string)
		if !ok {
			t.Fatalf("expected 'metadata' key in fail data, got %v", data)
		}

		if !strings.Contains(metadata, "service path") {
			t.Fatalf("expected metadata to mention 'service path', got %q", metadata)
		}
	})
}

// TestProperty25_NoEntities verifies that for any sync request with no entities,
// the handler returns 400 with a descriptive error mentioning entities are required.
func TestProperty25_NoEntities(t *testing.T) {
	router := createPropSyncRouter()

	rapid.Check(t, func(t *rapid.T) {
		// Generate a valid service then remove all entities
		svc := genValidService(t, "svc")
		svc["entities"] = []interface{}{}

		payload := map[string]interface{}{
			"services": []interface{}{svc},
		}

		rr := sendSyncRequest(router, payload)

		// Must return 400
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400 for no entities, got %d: %s", rr.Code, rr.Body.String())
		}

		// Must be a JSend fail response
		var env syncJSendFailEnvelope
		if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
			t.Fatalf("failed to decode error response: %v", err)
		}

		if env.Status != "fail" {
			t.Fatalf("expected JSend status 'fail', got %q", env.Status)
		}

		var data map[string]interface{}
		json.Unmarshal(env.Data, &data)

		metadata, ok := data["metadata"].(string)
		if !ok {
			t.Fatalf("expected 'metadata' key in fail data, got %v", data)
		}

		if !strings.Contains(metadata, "entity") {
			t.Fatalf("expected metadata to mention 'entity', got %q", metadata)
		}
	})
}

// TestProperty25_EmptyEntityName verifies that for any sync request with an empty entity name,
// the handler returns 400 with a descriptive error mentioning the entity name.
func TestProperty25_EmptyEntityName(t *testing.T) {
	router := createPropSyncRouter()

	rapid.Check(t, func(t *rapid.T) {
		// Generate a valid entity then blank out the name
		entity := genValidEntity(t, "entity")
		entity["name"] = ""

		svc := genValidService(t, "svc")
		svc["entities"] = []interface{}{entity}

		payload := map[string]interface{}{
			"services": []interface{}{svc},
		}

		rr := sendSyncRequest(router, payload)

		// Must return 400
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400 for empty entity name, got %d: %s", rr.Code, rr.Body.String())
		}

		// Must be a JSend fail response
		var env syncJSendFailEnvelope
		if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
			t.Fatalf("failed to decode error response: %v", err)
		}

		if env.Status != "fail" {
			t.Fatalf("expected JSend status 'fail', got %q", env.Status)
		}

		var data map[string]interface{}
		json.Unmarshal(env.Data, &data)

		metadata, ok := data["metadata"].(string)
		if !ok {
			t.Fatalf("expected 'metadata' key in fail data, got %v", data)
		}

		if !strings.Contains(metadata, "entity name") {
			t.Fatalf("expected metadata to mention 'entity name', got %q", metadata)
		}
	})
}

// TestProperty25_EmptyFieldNameOrType verifies that for any sync request with an empty
// field name or type, the handler returns 400 with a descriptive error.
func TestProperty25_EmptyFieldNameOrType(t *testing.T) {
	router := createPropSyncRouter()

	rapid.Check(t, func(t *rapid.T) {
		// Decide whether to blank out field name or field type
		blankName := rapid.Bool().Draw(t, "blankName")

		field := genValidField(t, "field")
		if blankName {
			field["name"] = ""
		} else {
			field["type"] = ""
		}

		entity := map[string]interface{}{
			"name":   genNonEmptyString(t, "entityName"),
			"fields": []interface{}{field},
		}

		svc := genValidService(t, "svc")
		svc["entities"] = []interface{}{entity}

		payload := map[string]interface{}{
			"services": []interface{}{svc},
		}

		rr := sendSyncRequest(router, payload)

		// Must return 400
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400 for empty field name/type, got %d: %s", rr.Code, rr.Body.String())
		}

		// Must be a JSend fail response
		var env syncJSendFailEnvelope
		if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
			t.Fatalf("failed to decode error response: %v", err)
		}

		if env.Status != "fail" {
			t.Fatalf("expected JSend status 'fail', got %q", env.Status)
		}

		var data map[string]interface{}
		json.Unmarshal(env.Data, &data)

		metadata, ok := data["metadata"].(string)
		if !ok {
			t.Fatalf("expected 'metadata' key in fail data, got %v", data)
		}

		if blankName && !strings.Contains(metadata, "field name") {
			t.Fatalf("expected metadata to mention 'field name', got %q", metadata)
		}
		if !blankName && !strings.Contains(metadata, "field type") {
			t.Fatalf("expected metadata to mention 'field type', got %q", metadata)
		}
	})
}

// TestProperty25_ErrorResponseAlwaysDescriptive verifies that for any randomly generated
// invalid sync request (with one or more required fields omitted), the handler always
// returns 400 with a JSend fail response containing descriptive metadata.
func TestProperty25_ErrorResponseAlwaysDescriptive(t *testing.T) {
	router := createPropSyncRouter()

	rapid.Check(t, func(t *rapid.T) {
		// Generate a valid service and then randomly invalidate it
		svc := genValidService(t, "svc")

		// Choose which field(s) to invalidate (at least one)
		invalidationType := rapid.IntRange(0, 4).Draw(t, "invalidationType")
		switch invalidationType {
		case 0:
			// Missing service name
			svc["name"] = ""
		case 1:
			// Missing service path
			svc["path"] = ""
		case 2:
			// No entities
			svc["entities"] = []interface{}{}
		case 3:
			// Empty entity name
			entity := genValidEntity(t, "entity")
			entity["name"] = ""
			svc["entities"] = []interface{}{entity}
		case 4:
			// Empty field name or type
			blankName := rapid.Bool().Draw(t, "blankFieldName")
			field := genValidField(t, "field")
			if blankName {
				field["name"] = ""
			} else {
				field["type"] = ""
			}
			entity := map[string]interface{}{
				"name":   genNonEmptyString(t, "entityName"),
				"fields": []interface{}{field},
			}
			svc["entities"] = []interface{}{entity}
		}

		payload := map[string]interface{}{
			"services": []interface{}{svc},
		}

		rr := sendSyncRequest(router, payload)

		// Must return 400
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400 for invalid payload (type=%d), got %d: %s",
				invalidationType, rr.Code, rr.Body.String())
		}

		// Must be a JSend fail response with descriptive metadata
		var env syncJSendFailEnvelope
		if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
			t.Fatalf("failed to decode error response: %v", err)
		}

		if env.Status != "fail" {
			t.Fatalf("expected JSend status 'fail', got %q", env.Status)
		}

		var data map[string]interface{}
		json.Unmarshal(env.Data, &data)

		metadata, ok := data["metadata"].(string)
		if !ok {
			t.Fatalf("expected 'metadata' key in fail data, got %v", data)
		}

		// Metadata must be non-empty (descriptive about what's missing)
		if metadata == "" {
			t.Fatalf("expected non-empty metadata describing what's invalid for invalidationType=%d", invalidationType)
		}
	})
}
