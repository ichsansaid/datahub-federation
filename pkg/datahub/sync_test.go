package datahub

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// Test entities for sync tests
type SyncTestMerchant struct {
	MerchantID string `json:"merchant_id" datahub:"id"`
	Name       string `json:"name" datahub:"field"`
}

type SyncTestOrder struct {
	OrderID    string `json:"order_id" datahub:"id"`
	MerchantID string `json:"merchant_id" datahub:"field"`
	Amount     int    `json:"amount" datahub:"field"`
}

// writeJSendSuccess is a test helper that writes a JSend success response wrapping the given data.
func writeJSendSuccess(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "success",
		"data":   data,
	})
}

func TestSync_Success(t *testing.T) {
	// Setup mock Governance Registry
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/sync" {
			t.Errorf("expected /sync path, got %s", r.URL.Path)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("expected application/json content type, got %s", r.Header.Get("Content-Type"))
		}

		// Read and validate request body
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("failed to read request body: %v", err)
		}

		var req syncRequest
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatalf("failed to unmarshal request: %v", err)
		}

		if req.RootPath != "/api/v1" {
			t.Errorf("expected root_path /api/v1, got %s", req.RootPath)
		}
		if len(req.Services) != 1 {
			t.Fatalf("expected 1 service, got %d", len(req.Services))
		}
		if req.Services[0].Name != "merchant-service" {
			t.Errorf("expected service name merchant-service, got %s", req.Services[0].Name)
		}

		// Return success response
		writeJSendSuccess(w, syncResponse{
			SchemaVersionID: "v1-abc123",
			Services: []syncServiceStatusResult{
				{Name: "merchant-service", SchemaVersionID: "v1-abc123", Status: "created"},
			},
		})
	}))
	defer server.Close()

	// Setup registry with entities
	reg := NewRegistry()
	if err := reg.Register("merchant", SyncTestMerchant{}); err != nil {
		t.Fatalf("failed to register merchant: %v", err)
	}
	if err := reg.Register("order", SyncTestOrder{}); err != nil {
		t.Fatalf("failed to register order: %v", err)
	}
	if err := reg.Relate("order", "merchant_id", "merchant", "merchant_id"); err != nil {
		t.Fatalf("failed to relate: %v", err)
	}

	config := SyncConfig{
		GovernanceURL: server.URL,
		RootPath:      "/api/v1",
		Services: []ServiceConfig{
			{
				Name:     "merchant-service",
				Path:     "/merchants",
				Entities: []string{"merchant", "order"},
			},
		},
		MaxRetries:   3,
		RetryBackoff: 10 * time.Millisecond,
	}

	result, err := reg.Sync(config)
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}

	if result.SchemaVersionID != "v1-abc123" {
		t.Errorf("expected schema version v1-abc123, got %s", result.SchemaVersionID)
	}
	if len(result.Services) != 1 {
		t.Fatalf("expected 1 service status, got %d", len(result.Services))
	}
	if result.Services[0].Name != "merchant-service" {
		t.Errorf("expected service name merchant-service, got %s", result.Services[0].Name)
	}
	if result.Services[0].Status != "created" {
		t.Errorf("expected status created, got %s", result.Services[0].Status)
	}
}

func TestSync_MultipleServices(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req syncRequest
		json.Unmarshal(body, &req)

		if len(req.Services) != 2 {
			t.Errorf("expected 2 services, got %d", len(req.Services))
		}

		resp := syncResponse{
			SchemaVersionID: "v2-def456",
			Services: []syncServiceStatusResult{
				{Name: "merchant-service", SchemaVersionID: "v2-def456", Status: "updated"},
				{Name: "order-service", SchemaVersionID: "v2-def456", Status: "created"},
			},
		}
		writeJSendSuccess(w, resp)
	}))
	defer server.Close()

	reg := NewRegistry()
	reg.Register("merchant", SyncTestMerchant{})
	reg.Register("order", SyncTestOrder{})
	reg.Relate("order", "merchant_id", "merchant", "merchant_id")

	config := SyncConfig{
		GovernanceURL: server.URL,
		RootPath:      "",
		Services: []ServiceConfig{
			{Name: "merchant-service", Path: "/merchants", Entities: []string{"merchant"}},
			{Name: "order-service", Path: "/orders", Entities: []string{"order"}},
		},
		MaxRetries:   3,
		RetryBackoff: 10 * time.Millisecond,
	}

	result, err := reg.Sync(config)
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}

	if len(result.Services) != 2 {
		t.Fatalf("expected 2 service statuses, got %d", len(result.Services))
	}
	if result.Services[0].Status != "updated" {
		t.Errorf("expected first service status updated, got %s", result.Services[0].Status)
	}
	if result.Services[1].Status != "created" {
		t.Errorf("expected second service status created, got %s", result.Services[1].Status)
	}
}

func TestSync_ExponentialBackoffRetry(t *testing.T) {
	var attempts int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := atomic.AddInt32(&attempts, 1)
		if count <= 2 {
			// Fail the first 2 attempts
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte("service unavailable"))
			return
		}
		// Succeed on 3rd attempt
		resp := syncResponse{
			SchemaVersionID: "v1-retry",
			Services: []syncServiceStatusResult{
				{Name: "test-service", SchemaVersionID: "v1-retry", Status: "created"},
			},
		}
		writeJSendSuccess(w, resp)
	}))
	defer server.Close()

	reg := NewRegistry()
	reg.Register("merchant", SyncTestMerchant{})

	config := SyncConfig{
		GovernanceURL: server.URL,
		Services: []ServiceConfig{
			{Name: "test-service", Path: "/test", Entities: []string{"merchant"}},
		},
		MaxRetries:   3,
		RetryBackoff: 10 * time.Millisecond, // Short backoff for tests
	}

	result, err := reg.Sync(config)
	if err != nil {
		t.Fatalf("Sync should have succeeded after retries: %v", err)
	}

	if atomic.LoadInt32(&attempts) != 3 {
		t.Errorf("expected 3 attempts, got %d", atomic.LoadInt32(&attempts))
	}
	if result.SchemaVersionID != "v1-retry" {
		t.Errorf("expected schema version v1-retry, got %s", result.SchemaVersionID)
	}
}

func TestSync_AllRetriesExhausted(t *testing.T) {
	var attempts int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attempts, 1)
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte("service unavailable"))
	}))
	defer server.Close()

	reg := NewRegistry()
	reg.Register("merchant", SyncTestMerchant{})

	config := SyncConfig{
		GovernanceURL: server.URL,
		Services: []ServiceConfig{
			{Name: "test-service", Path: "/test", Entities: []string{"merchant"}},
		},
		MaxRetries:   2,
		RetryBackoff: 10 * time.Millisecond,
	}

	_, err := reg.Sync(config)
	if err == nil {
		t.Fatal("expected error after all retries exhausted")
	}

	// 1 initial attempt + 2 retries = 3 total attempts
	if atomic.LoadInt32(&attempts) != 3 {
		t.Errorf("expected 3 total attempts (1 initial + 2 retries), got %d", atomic.LoadInt32(&attempts))
	}
}

func TestSync_EmptyGovernanceURL(t *testing.T) {
	reg := NewRegistry()
	config := SyncConfig{
		GovernanceURL: "",
		Services: []ServiceConfig{
			{Name: "test", Path: "/test", Entities: []string{"merchant"}},
		},
	}

	_, err := reg.Sync(config)
	if err == nil {
		t.Fatal("expected error for empty GovernanceURL")
	}
}

func TestSync_NoServices(t *testing.T) {
	reg := NewRegistry()
	config := SyncConfig{
		GovernanceURL: "http://localhost:8080",
		Services:      []ServiceConfig{},
	}

	_, err := reg.Sync(config)
	if err == nil {
		t.Fatal("expected error for empty services list")
	}
}

func TestSync_PayloadStructure(t *testing.T) {
	var receivedPayload syncRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &receivedPayload)

		resp := syncResponse{
			SchemaVersionID: "v1",
			Services: []syncServiceStatusResult{
				{Name: "merchant-service", SchemaVersionID: "v1", Status: "created"},
			},
		}
		writeJSendSuccess(w, resp)
	}))
	defer server.Close()

	reg := NewRegistry()
	reg.Register("merchant", SyncTestMerchant{})
	reg.Register("order", SyncTestOrder{})
	reg.Relate("order", "merchant_id", "merchant", "merchant_id")

	config := SyncConfig{
		GovernanceURL: server.URL,
		RootPath:      "/api/v1",
		Services: []ServiceConfig{
			{Name: "merchant-service", Path: "/merchants", Entities: []string{"merchant", "order"}},
		},
		MaxRetries:   1,
		RetryBackoff: 10 * time.Millisecond,
	}

	_, err := reg.Sync(config)
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}

	// Validate payload structure
	if receivedPayload.RootPath != "/api/v1" {
		t.Errorf("expected root_path /api/v1, got %s", receivedPayload.RootPath)
	}

	if len(receivedPayload.Services) != 1 {
		t.Fatalf("expected 1 service, got %d", len(receivedPayload.Services))
	}

	svc := receivedPayload.Services[0]
	if svc.Name != "merchant-service" {
		t.Errorf("expected service name merchant-service, got %s", svc.Name)
	}
	if svc.Path != "/merchants" {
		t.Errorf("expected service path /merchants, got %s", svc.Path)
	}

	// Validate entities
	if len(svc.Entities) != 2 {
		t.Fatalf("expected 2 entities, got %d", len(svc.Entities))
	}

	// Find merchant entity
	var merchantEntity *syncEntityPayload
	for i := range svc.Entities {
		if svc.Entities[i].Name == "merchant" {
			merchantEntity = &svc.Entities[i]
			break
		}
	}
	if merchantEntity == nil {
		t.Fatal("merchant entity not found in payload")
	}
	if len(merchantEntity.Fields) != 2 {
		t.Fatalf("expected 2 fields for merchant, got %d", len(merchantEntity.Fields))
	}

	// Validate merchant_id field
	var idField *syncFieldPayload
	for i := range merchantEntity.Fields {
		if merchantEntity.Fields[i].Name == "merchant_id" {
			idField = &merchantEntity.Fields[i]
			break
		}
	}
	if idField == nil {
		t.Fatal("merchant_id field not found")
	}
	if !idField.IsID {
		t.Error("expected merchant_id to be marked as ID")
	}
	if idField.Type != "string" {
		t.Errorf("expected type string, got %s", idField.Type)
	}

	// Validate relations
	if len(svc.Relations) != 1 {
		t.Fatalf("expected 1 relation, got %d", len(svc.Relations))
	}
	rel := svc.Relations[0]
	if rel.SourceEntity != "order" {
		t.Errorf("expected source entity order, got %s", rel.SourceEntity)
	}
	if rel.SourceField != "merchant_id" {
		t.Errorf("expected source field merchant_id, got %s", rel.SourceField)
	}
	if rel.TargetEntity != "merchant" {
		t.Errorf("expected target entity merchant, got %s", rel.TargetEntity)
	}
	if rel.TargetField != "merchant_id" {
		t.Errorf("expected target field merchant_id, got %s", rel.TargetField)
	}
}

func TestSync_RelationsFilteredPerService(t *testing.T) {
	var receivedPayload syncRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &receivedPayload)

		resp := syncResponse{
			SchemaVersionID: "v1",
			Services: []syncServiceStatusResult{
				{Name: "merchant-svc", SchemaVersionID: "v1", Status: "created"},
				{Name: "order-svc", SchemaVersionID: "v1", Status: "created"},
			},
		}
		writeJSendSuccess(w, resp)
	}))
	defer server.Close()

	reg := NewRegistry()
	reg.Register("merchant", SyncTestMerchant{})
	reg.Register("order", SyncTestOrder{})
	// This relation references both order and merchant
	reg.Relate("order", "merchant_id", "merchant", "merchant_id")

	config := SyncConfig{
		GovernanceURL: server.URL,
		Services: []ServiceConfig{
			// merchant-svc only has merchant - relation should NOT be included
			{Name: "merchant-svc", Path: "/merchants", Entities: []string{"merchant"}},
			// order-svc only has order - relation should NOT be included
			{Name: "order-svc", Path: "/orders", Entities: []string{"order"}},
		},
		MaxRetries:   1,
		RetryBackoff: 10 * time.Millisecond,
	}

	_, err := reg.Sync(config)
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}

	// Relations should only be included when BOTH source and target entities are in the same service
	for _, svc := range receivedPayload.Services {
		if len(svc.Relations) != 0 {
			t.Errorf("service %s should have 0 relations (entities split across services), got %d",
				svc.Name, len(svc.Relations))
		}
	}
}

func TestSync_DefaultRetryConfig(t *testing.T) {
	var attempts int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := atomic.AddInt32(&attempts, 1)
		if count <= 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		resp := syncResponse{
			SchemaVersionID: "v1",
			Services: []syncServiceStatusResult{
				{Name: "test", SchemaVersionID: "v1", Status: "created"},
			},
		}
		writeJSendSuccess(w, resp)
	}))
	defer server.Close()

	reg := NewRegistry()
	reg.Register("merchant", SyncTestMerchant{})

	// Use zero values to test defaults (MaxRetries=0 -> defaults to 3, RetryBackoff=0 -> defaults to 1s)
	// We override RetryBackoff to keep tests fast
	config := SyncConfig{
		GovernanceURL: server.URL,
		Services: []ServiceConfig{
			{Name: "test", Path: "/test", Entities: []string{"merchant"}},
		},
		MaxRetries:   0, // should default to 3
		RetryBackoff: 10 * time.Millisecond,
	}

	result, err := reg.Sync(config)
	if err != nil {
		t.Fatalf("Sync should succeed with default retries: %v", err)
	}

	// Default MaxRetries=3, so 1 initial + 3 retries = 4 total attempts
	if atomic.LoadInt32(&attempts) != 4 {
		t.Errorf("expected 4 attempts with default MaxRetries=3, got %d", atomic.LoadInt32(&attempts))
	}
	if result.SchemaVersionID != "v1" {
		t.Errorf("expected schema version v1, got %s", result.SchemaVersionID)
	}
}

func TestSync_PackageLevelFunction(t *testing.T) {
	// Reset the default registry
	ResetRegistry()
	defer ResetRegistry()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := syncResponse{
			SchemaVersionID: "v1-pkg",
			Services: []syncServiceStatusResult{
				{Name: "pkg-service", SchemaVersionID: "v1-pkg", Status: "created"},
			},
		}
		writeJSendSuccess(w, resp)
	}))
	defer server.Close()

	// Register using package-level functions
	Register("merchant", SyncTestMerchant{})

	config := SyncConfig{
		GovernanceURL: server.URL,
		Services: []ServiceConfig{
			{Name: "pkg-service", Path: "/pkg", Entities: []string{"merchant"}},
		},
		MaxRetries:   1,
		RetryBackoff: 10 * time.Millisecond,
	}

	result, err := Sync(config)
	if err != nil {
		t.Fatalf("package-level Sync failed: %v", err)
	}
	if result.SchemaVersionID != "v1-pkg" {
		t.Errorf("expected v1-pkg, got %s", result.SchemaVersionID)
	}
}

func TestSync_UnregisteredEntitySkipped(t *testing.T) {
	var receivedPayload syncRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &receivedPayload)

		resp := syncResponse{
			SchemaVersionID: "v1",
			Services: []syncServiceStatusResult{
				{Name: "test", SchemaVersionID: "v1", Status: "created"},
			},
		}
		writeJSendSuccess(w, resp)
	}))
	defer server.Close()

	reg := NewRegistry()
	reg.Register("merchant", SyncTestMerchant{})

	config := SyncConfig{
		GovernanceURL: server.URL,
		Services: []ServiceConfig{
			// "nonexistent" entity is not registered - should be skipped
			{Name: "test", Path: "/test", Entities: []string{"merchant", "nonexistent"}},
		},
		MaxRetries:   1,
		RetryBackoff: 10 * time.Millisecond,
	}

	_, err := reg.Sync(config)
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}

	// Only the registered entity should be in the payload
	if len(receivedPayload.Services[0].Entities) != 1 {
		t.Errorf("expected 1 entity (unregistered skipped), got %d", len(receivedPayload.Services[0].Entities))
	}
	if receivedPayload.Services[0].Entities[0].Name != "merchant" {
		t.Errorf("expected merchant entity, got %s", receivedPayload.Services[0].Entities[0].Name)
	}
}

func TestSync_NetworkError_RetriesExhausted(t *testing.T) {
	// Use an invalid URL to simulate network error
	reg := NewRegistry()
	reg.Register("merchant", SyncTestMerchant{})

	config := SyncConfig{
		GovernanceURL: "http://127.0.0.1:1", // Port 1 should be unreachable
		Services: []ServiceConfig{
			{Name: "test", Path: "/test", Entities: []string{"merchant"}},
		},
		MaxRetries:   1,
		RetryBackoff: 10 * time.Millisecond,
	}

	_, err := reg.Sync(config)
	if err == nil {
		t.Fatal("expected error for unreachable server")
	}
}

func TestSync_NoRootPath(t *testing.T) {
	var receivedPayload syncRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		json.Unmarshal(body, &receivedPayload)

		resp := syncResponse{
			SchemaVersionID: "v1",
			Services: []syncServiceStatusResult{
				{Name: "test", SchemaVersionID: "v1", Status: "unchanged"},
			},
		}
		writeJSendSuccess(w, resp)
	}))
	defer server.Close()

	reg := NewRegistry()
	reg.Register("merchant", SyncTestMerchant{})

	config := SyncConfig{
		GovernanceURL: server.URL,
		RootPath:      "", // No root path
		Services: []ServiceConfig{
			{Name: "test", Path: "/test", Entities: []string{"merchant"}},
		},
		MaxRetries:   1,
		RetryBackoff: 10 * time.Millisecond,
	}

	_, err := reg.Sync(config)
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}

	// root_path should be omitted from JSON when empty
	rawJSON, _ := json.Marshal(receivedPayload)
	var rawMap map[string]interface{}
	json.Unmarshal(rawJSON, &rawMap)

	if _, exists := rawMap["root_path"]; exists {
		// The field exists but should be empty string (omitempty will omit it)
		if receivedPayload.RootPath != "" {
			t.Errorf("expected empty root_path, got %s", receivedPayload.RootPath)
		}
	}
}
