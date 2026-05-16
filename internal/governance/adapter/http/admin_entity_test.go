package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
)

// createEntityTestRouter sets up a gin router with the entity LOV endpoint
// and returns the router plus the mock schema repo for test manipulation.
func createEntityTestRouter() (*gin.Engine, *mockSchemaRepo) {
	gin.SetMode(gin.TestMode)

	tenantRepo := newMockAdminTenantRepo()
	schemaRepo := newMockSchemaRepo()
	serviceRepo := newMockAdminServiceRepo()
	cache := &mockCachePort{}

	tp := usecase.NewTenantPolicyManager(tenantRepo, schemaRepo, cache)
	sd := usecase.NewServiceDiscoveryManager(serviceRepo)
	sr := usecase.NewSchemaRegistry(schemaRepo)

	adminHandler := NewAdminHandler(tp, sd, sr, nil, serviceRepo, nil)

	router := gin.New()
	admin := router.Group("/admin")
	{
		admin.GET("/services/:serviceName/entities", adminHandler.HandleListServiceEntities)
	}

	return router, schemaRepo
}

func TestHandleListServiceEntities_ServiceNotFound(t *testing.T) {
	router, _ := createEntityTestRouter()

	// No schema versions exist for "unknown-service" → GetLatest returns nil, nil
	req := makeAdminRequest(http.MethodGet, "/admin/services/unknown-service/entities", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if env.Status != "fail" {
		t.Fatalf("expected status 'fail', got %q", env.Status)
	}

	var data map[string]string
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("failed to decode data: %v", err)
	}
	if data["service"] == "" {
		t.Error("expected non-empty 'service' error message in data")
	}
}

func TestHandleListServiceEntities_NoSchemaVersions(t *testing.T) {
	router, _ := createEntityTestRouter()

	// The mock returns nil for any service not in the versions map.
	// This simulates a service that exists but has no schema versions.
	req := makeAdminRequest(http.MethodGet, "/admin/services/empty-service/entities", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if env.Status != "fail" {
		t.Fatalf("expected status 'fail', got %q", env.Status)
	}

	var data map[string]string
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("failed to decode data: %v", err)
	}
	if data["service"] == "" {
		t.Error("expected non-empty 'service' error message in data")
	}
}

func TestHandleListServiceEntities_SchemaRegistryError(t *testing.T) {
	router, schemaRepo := createEntityTestRouter()

	// Simulate an internal error from the schema registry
	schemaRepo.getLatestErr = fmt.Errorf("database connection failed")

	req := makeAdminRequest(http.MethodGet, "/admin/services/merchant-service/entities", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if env.Status != "error" {
		t.Fatalf("expected status 'error', got %q", env.Status)
	}
	if env.Message == "" {
		t.Error("expected non-empty error message")
	}
}

func TestHandleListServiceEntities_Success_MultipleEntities(t *testing.T) {
	router, schemaRepo := createEntityTestRouter()

	// Set up a schema version with multiple entities
	schemaRepo.versions["merchant-service"] = &domain.SchemaVersion{
		ID:          "sv-1",
		ServiceName: "merchant-service",
		Version:     3,
		Schema: domain.SchemaMetadata{
			Entities: []domain.EntitySchema{
				{
					Name: "Product",
					Fields: []domain.FieldSchema{
						{Name: "product_id", Type: "string", IsID: true},
						{Name: "name", Type: "string", IsID: false},
						{Name: "price", Type: "float64", IsID: false},
					},
				},
				{
					Name: "Merchant",
					Fields: []domain.FieldSchema{
						{Name: "merchant_id", Type: "string", IsID: true},
						{Name: "name", Type: "string", IsID: false},
						{Name: "email", Type: "string", IsID: false},
						{Name: "created_at", Type: "time.Time", IsID: false},
					},
				},
				{
					Name: "Category",
					Fields: []domain.FieldSchema{
						{Name: "category_id", Type: "string", IsID: true},
						{Name: "label", Type: "string", IsID: false},
					},
				},
			},
		},
	}

	req := makeAdminRequest(http.MethodGet, "/admin/services/merchant-service/entities", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if env.Status != "success" {
		t.Fatalf("expected status 'success', got %q", env.Status)
	}

	var data struct {
		Entities []struct {
			Name   string `json:"name"`
			Fields []struct {
				Name string `json:"name"`
				Type string `json:"type"`
				IsID bool   `json:"is_id"`
			} `json:"fields"`
		} `json:"entities"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("failed to decode data: %v", err)
	}

	// Verify we got all 3 entities
	if len(data.Entities) != 3 {
		t.Fatalf("expected 3 entities, got %d", len(data.Entities))
	}

	// Verify entities are sorted alphabetically by name
	expectedOrder := []string{"Category", "Merchant", "Product"}
	for i, expected := range expectedOrder {
		if data.Entities[i].Name != expected {
			t.Errorf("expected entity[%d] to be %q, got %q", i, expected, data.Entities[i].Name)
		}
	}

	// Verify Merchant entity has correct fields
	var merchantEntity *struct {
		Name   string `json:"name"`
		Fields []struct {
			Name string `json:"name"`
			Type string `json:"type"`
			IsID bool   `json:"is_id"`
		} `json:"fields"`
	}
	for i := range data.Entities {
		if data.Entities[i].Name == "Merchant" {
			merchantEntity = &data.Entities[i]
			break
		}
	}
	if merchantEntity == nil {
		t.Fatal("expected to find 'Merchant' entity")
	}
	if len(merchantEntity.Fields) != 4 {
		t.Fatalf("expected 4 fields for Merchant, got %d", len(merchantEntity.Fields))
	}

	// Verify field details for Merchant
	expectedFields := map[string]struct {
		Type string
		IsID bool
	}{
		"merchant_id": {Type: "string", IsID: true},
		"name":        {Type: "string", IsID: false},
		"email":       {Type: "string", IsID: false},
		"created_at":  {Type: "time.Time", IsID: false},
	}
	for _, f := range merchantEntity.Fields {
		expected, ok := expectedFields[f.Name]
		if !ok {
			t.Errorf("unexpected field %q in Merchant entity", f.Name)
			continue
		}
		if f.Type != expected.Type {
			t.Errorf("field %q: expected type %q, got %q", f.Name, expected.Type, f.Type)
		}
		if f.IsID != expected.IsID {
			t.Errorf("field %q: expected is_id=%v, got %v", f.Name, expected.IsID, f.IsID)
		}
	}

	// Verify Category entity has correct field count
	var categoryEntity *struct {
		Name   string `json:"name"`
		Fields []struct {
			Name string `json:"name"`
			Type string `json:"type"`
			IsID bool   `json:"is_id"`
		} `json:"fields"`
	}
	for i := range data.Entities {
		if data.Entities[i].Name == "Category" {
			categoryEntity = &data.Entities[i]
			break
		}
	}
	if categoryEntity == nil {
		t.Fatal("expected to find 'Category' entity")
	}
	if len(categoryEntity.Fields) != 2 {
		t.Fatalf("expected 2 fields for Category, got %d", len(categoryEntity.Fields))
	}
}

func TestHandleListServiceEntities_Success_EmptyEntities(t *testing.T) {
	router, schemaRepo := createEntityTestRouter()

	// Schema version exists but has no entities
	schemaRepo.versions["empty-schema-service"] = &domain.SchemaVersion{
		ID:          "sv-empty",
		ServiceName: "empty-schema-service",
		Version:     1,
		Schema: domain.SchemaMetadata{
			Entities: []domain.EntitySchema{},
		},
	}

	req := makeAdminRequest(http.MethodGet, "/admin/services/empty-schema-service/entities", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var env jsendEnvelope
	if err := json.NewDecoder(rr.Body).Decode(&env); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if env.Status != "success" {
		t.Fatalf("expected status 'success', got %q", env.Status)
	}

	var data struct {
		Entities []json.RawMessage `json:"entities"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("failed to decode data: %v", err)
	}

	if len(data.Entities) != 0 {
		t.Fatalf("expected 0 entities, got %d", len(data.Entities))
	}
}
