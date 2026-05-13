package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/federation/domain"
)

// --- Mock implementations ---

// mockServiceDiscovery implements ServiceDiscoveryClient for testing.
type mockServiceDiscovery struct {
	services map[string]*ServiceInfo // entity -> ServiceInfo
	urls     map[string]string       // serviceName -> fullURL
	errMap   map[string]error        // entity or serviceName -> error
}

func newMockServiceDiscovery() *mockServiceDiscovery {
	return &mockServiceDiscovery{
		services: make(map[string]*ServiceInfo),
		urls:     make(map[string]string),
		errMap:   make(map[string]error),
	}
}

func (m *mockServiceDiscovery) GetServiceForEntity(ctx context.Context, entityName string) (*ServiceInfo, error) {
	if err, ok := m.errMap[entityName]; ok {
		return nil, err
	}
	svc, ok := m.services[entityName]
	if !ok {
		return nil, nil
	}
	return svc, nil
}

func (m *mockServiceDiscovery) ResolveFullURL(ctx context.Context, serviceName string) (string, error) {
	if err, ok := m.errMap[serviceName]; ok {
		return "", err
	}
	url, ok := m.urls[serviceName]
	if !ok {
		return "", errors.New("service not found")
	}
	return url, nil
}

// mockWorkerPool implements WorkerPool for testing.
type mockWorkerPool struct {
	results map[string]domain.FetchResult // serviceName -> result
}

func newMockWorkerPool() *mockWorkerPool {
	return &mockWorkerPool{
		results: make(map[string]domain.FetchResult),
	}
}

func (m *mockWorkerPool) Dispatch(ctx context.Context, tasks []domain.FetchTask) []domain.FetchResult {
	var results []domain.FetchResult
	for _, task := range tasks {
		if result, ok := m.results[task.ServiceName]; ok {
			results = append(results, result)
		} else {
			results = append(results, domain.FetchResult{
				ServiceName: task.ServiceName,
				Error:       errors.New("no mock result configured"),
				Duration:    1 * time.Millisecond,
			})
		}
	}
	return results
}

// --- Tests ---

func TestRequestOrchestrator_Process_EmptyEntities(t *testing.T) {
	sd := newMockServiceDiscovery()
	wp := newMockWorkerPool()
	orchestrator := NewRequestOrchestrator(sd, wp)

	viewConfig := &domain.ViewConfig{
		ID:       "view-1",
		TenantID: "tenant-1",
		Name:     "default",
	}

	result, err := orchestrator.Process(context.Background(), viewConfig, []string{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.StatusCode != 200 {
		t.Errorf("expected status 200, got %d", result.StatusCode)
	}
	if result.Data == nil {
		t.Fatal("expected non-nil Data")
	}
	if len(result.Data.Entities) != 0 {
		t.Errorf("expected empty entities, got %d", len(result.Data.Entities))
	}
}

func TestRequestOrchestrator_Process_SingleService(t *testing.T) {
	sd := newMockServiceDiscovery()
	sd.services["merchant"] = &ServiceInfo{
		Name:     "merchant-service",
		Entities: []string{"merchant"},
	}
	sd.urls["merchant-service"] = "https://api.example.com/api/v1/merchants"

	wp := newMockWorkerPool()
	wp.results["merchant-service"] = domain.FetchResult{
		ServiceName: "merchant-service",
		Data: map[string]interface{}{
			"merchant": []interface{}{
				map[string]interface{}{"merchant_id": "m1", "name": "Store A"},
				map[string]interface{}{"merchant_id": "m2", "name": "Store B"},
			},
		},
		Duration: 5 * time.Millisecond,
	}

	orchestrator := NewRequestOrchestrator(sd, wp)
	viewConfig := &domain.ViewConfig{
		ID:       "view-1",
		TenantID: "tenant-1",
		Name:     "default",
	}

	result, err := orchestrator.Process(context.Background(), viewConfig, []string{"merchant"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.StatusCode != 200 {
		t.Errorf("expected status 200, got %d", result.StatusCode)
	}
	if len(result.Errors) != 0 {
		t.Errorf("expected no errors, got %d", len(result.Errors))
	}
	merchants, ok := result.Data.Entities["merchant"]
	if !ok {
		t.Fatal("expected 'merchant' entity in result")
	}
	if len(merchants) != 2 {
		t.Errorf("expected 2 merchant records, got %d", len(merchants))
	}
}

func TestRequestOrchestrator_Process_MultipleServices(t *testing.T) {
	sd := newMockServiceDiscovery()
	sd.services["merchant"] = &ServiceInfo{
		Name:     "merchant-service",
		Entities: []string{"merchant"},
	}
	sd.services["order"] = &ServiceInfo{
		Name:     "order-service",
		Entities: []string{"order"},
	}
	sd.urls["merchant-service"] = "https://api.example.com/merchants"
	sd.urls["order-service"] = "https://api.example.com/orders"

	wp := newMockWorkerPool()
	wp.results["merchant-service"] = domain.FetchResult{
		ServiceName: "merchant-service",
		Data: map[string]interface{}{
			"merchant": []interface{}{
				map[string]interface{}{"merchant_id": "m1", "name": "Store A"},
			},
		},
		Duration: 3 * time.Millisecond,
	}
	wp.results["order-service"] = domain.FetchResult{
		ServiceName: "order-service",
		Data: map[string]interface{}{
			"order": []interface{}{
				map[string]interface{}{"order_id": "o1", "merchant_id": "m1", "total": 100.0},
			},
		},
		Duration: 4 * time.Millisecond,
	}

	orchestrator := NewRequestOrchestrator(sd, wp)
	viewConfig := &domain.ViewConfig{
		ID:       "view-1",
		TenantID: "tenant-1",
		Name:     "default",
	}

	result, err := orchestrator.Process(context.Background(), viewConfig, []string{"merchant", "order"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.StatusCode != 200 {
		t.Errorf("expected status 200, got %d", result.StatusCode)
	}
	if len(result.Errors) != 0 {
		t.Errorf("expected no errors, got %d", len(result.Errors))
	}
	if _, ok := result.Data.Entities["merchant"]; !ok {
		t.Error("expected 'merchant' entity in result")
	}
	if _, ok := result.Data.Entities["order"]; !ok {
		t.Error("expected 'order' entity in result")
	}
}

func TestRequestOrchestrator_Process_EntitiesGroupedByService(t *testing.T) {
	// Two entities served by the same service should result in one fetch task
	sd := newMockServiceDiscovery()
	svcInfo := &ServiceInfo{
		Name:     "commerce-service",
		Entities: []string{"merchant", "product"},
	}
	sd.services["merchant"] = svcInfo
	sd.services["product"] = svcInfo
	sd.urls["commerce-service"] = "https://api.example.com/commerce"

	wp := newMockWorkerPool()
	wp.results["commerce-service"] = domain.FetchResult{
		ServiceName: "commerce-service",
		Data: map[string]interface{}{
			"merchant": []interface{}{
				map[string]interface{}{"merchant_id": "m1", "name": "Store A"},
			},
			"product": []interface{}{
				map[string]interface{}{"product_id": "p1", "name": "Widget"},
			},
		},
		Duration: 5 * time.Millisecond,
	}

	orchestrator := NewRequestOrchestrator(sd, wp)
	viewConfig := &domain.ViewConfig{
		ID:       "view-1",
		TenantID: "tenant-1",
		Name:     "default",
	}

	result, err := orchestrator.Process(context.Background(), viewConfig, []string{"merchant", "product"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.StatusCode != 200 {
		t.Errorf("expected status 200, got %d", result.StatusCode)
	}
	if _, ok := result.Data.Entities["merchant"]; !ok {
		t.Error("expected 'merchant' entity in result")
	}
	if _, ok := result.Data.Entities["product"]; !ok {
		t.Error("expected 'product' entity in result")
	}
}

func TestRequestOrchestrator_Process_PartialFailure_207(t *testing.T) {
	sd := newMockServiceDiscovery()
	sd.services["merchant"] = &ServiceInfo{
		Name:     "merchant-service",
		Entities: []string{"merchant"},
	}
	sd.services["order"] = &ServiceInfo{
		Name:     "order-service",
		Entities: []string{"order"},
	}
	sd.urls["merchant-service"] = "https://api.example.com/merchants"
	sd.urls["order-service"] = "https://api.example.com/orders"

	wp := newMockWorkerPool()
	wp.results["merchant-service"] = domain.FetchResult{
		ServiceName: "merchant-service",
		Data: map[string]interface{}{
			"merchant": []interface{}{
				map[string]interface{}{"merchant_id": "m1", "name": "Store A"},
			},
		},
		Duration: 3 * time.Millisecond,
	}
	wp.results["order-service"] = domain.FetchResult{
		ServiceName: "order-service",
		Error:       errors.New("connection timeout"),
		Duration:    10 * time.Second,
	}

	orchestrator := NewRequestOrchestrator(sd, wp)
	viewConfig := &domain.ViewConfig{
		ID:       "view-1",
		TenantID: "tenant-1",
		Name:     "default",
	}

	result, err := orchestrator.Process(context.Background(), viewConfig, []string{"merchant", "order"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.StatusCode != 207 {
		t.Errorf("expected status 207, got %d", result.StatusCode)
	}
	if len(result.Errors) != 1 {
		t.Errorf("expected 1 error, got %d", len(result.Errors))
	}
	if result.Errors[0].ServiceName != "order-service" {
		t.Errorf("expected error from order-service, got %s", result.Errors[0].ServiceName)
	}
	if result.Errors[0].ErrorType != "fetch_error" {
		t.Errorf("expected error type 'fetch_error', got %s", result.Errors[0].ErrorType)
	}
	// Successful data should still be present
	if _, ok := result.Data.Entities["merchant"]; !ok {
		t.Error("expected 'merchant' entity in partial result")
	}
}

func TestRequestOrchestrator_Process_TotalFailure_502(t *testing.T) {
	sd := newMockServiceDiscovery()
	sd.services["merchant"] = &ServiceInfo{
		Name:     "merchant-service",
		Entities: []string{"merchant"},
	}
	sd.services["order"] = &ServiceInfo{
		Name:     "order-service",
		Entities: []string{"order"},
	}
	sd.urls["merchant-service"] = "https://api.example.com/merchants"
	sd.urls["order-service"] = "https://api.example.com/orders"

	wp := newMockWorkerPool()
	wp.results["merchant-service"] = domain.FetchResult{
		ServiceName: "merchant-service",
		Error:       errors.New("service unavailable"),
		Duration:    5 * time.Second,
	}
	wp.results["order-service"] = domain.FetchResult{
		ServiceName: "order-service",
		Error:       errors.New("connection refused"),
		Duration:    5 * time.Second,
	}

	orchestrator := NewRequestOrchestrator(sd, wp)
	viewConfig := &domain.ViewConfig{
		ID:       "view-1",
		TenantID: "tenant-1",
		Name:     "default",
	}

	result, err := orchestrator.Process(context.Background(), viewConfig, []string{"merchant", "order"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.StatusCode != 502 {
		t.Errorf("expected status 502, got %d", result.StatusCode)
	}
	if len(result.Errors) != 2 {
		t.Errorf("expected 2 errors, got %d", len(result.Errors))
	}
}

func TestRequestOrchestrator_Process_ServiceDiscoveryError(t *testing.T) {
	sd := newMockServiceDiscovery()
	sd.errMap["merchant"] = errors.New("discovery service unavailable")

	wp := newMockWorkerPool()
	orchestrator := NewRequestOrchestrator(sd, wp)
	viewConfig := &domain.ViewConfig{
		ID:       "view-1",
		TenantID: "tenant-1",
		Name:     "default",
	}

	result, err := orchestrator.Process(context.Background(), viewConfig, []string{"merchant"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.StatusCode != 502 {
		t.Errorf("expected status 502, got %d", result.StatusCode)
	}
	if len(result.Errors) != 1 {
		t.Errorf("expected 1 error, got %d", len(result.Errors))
	}
	if result.Errors[0].ErrorType != "discovery_error" {
		t.Errorf("expected error type 'discovery_error', got %s", result.Errors[0].ErrorType)
	}
}

func TestRequestOrchestrator_Process_EntityNotFound(t *testing.T) {
	sd := newMockServiceDiscovery()
	// No service registered for "unknown_entity"

	wp := newMockWorkerPool()
	orchestrator := NewRequestOrchestrator(sd, wp)
	viewConfig := &domain.ViewConfig{
		ID:       "view-1",
		TenantID: "tenant-1",
		Name:     "default",
	}

	result, err := orchestrator.Process(context.Background(), viewConfig, []string{"unknown_entity"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.StatusCode != 502 {
		t.Errorf("expected status 502, got %d", result.StatusCode)
	}
	if len(result.Errors) != 1 {
		t.Errorf("expected 1 error, got %d", len(result.Errors))
	}
	if result.Errors[0].ErrorType != "entity_not_found" {
		t.Errorf("expected error type 'entity_not_found', got %s", result.Errors[0].ErrorType)
	}
}

func TestRequestOrchestrator_Process_URLResolutionError(t *testing.T) {
	sd := newMockServiceDiscovery()
	sd.services["merchant"] = &ServiceInfo{
		Name:     "merchant-service",
		Entities: []string{"merchant"},
	}
	// No URL configured for merchant-service, and add explicit error
	sd.errMap["merchant-service"] = errors.New("base URL not configured")

	wp := newMockWorkerPool()
	orchestrator := NewRequestOrchestrator(sd, wp)
	viewConfig := &domain.ViewConfig{
		ID:       "view-1",
		TenantID: "tenant-1",
		Name:     "default",
	}

	result, err := orchestrator.Process(context.Background(), viewConfig, []string{"merchant"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.StatusCode != 502 {
		t.Errorf("expected status 502, got %d", result.StatusCode)
	}
	if len(result.Errors) != 1 {
		t.Errorf("expected 1 error, got %d", len(result.Errors))
	}
	if result.Errors[0].ErrorType != "url_resolution_error" {
		t.Errorf("expected error type 'url_resolution_error', got %s", result.Errors[0].ErrorType)
	}
}

func TestRequestOrchestrator_Process_PartialDiscoveryFailure_207(t *testing.T) {
	// One entity resolves, another fails discovery → partial success with 207
	sd := newMockServiceDiscovery()
	sd.services["merchant"] = &ServiceInfo{
		Name:     "merchant-service",
		Entities: []string{"merchant"},
	}
	sd.urls["merchant-service"] = "https://api.example.com/merchants"
	// "order" entity has no service registered (returns nil)

	wp := newMockWorkerPool()
	wp.results["merchant-service"] = domain.FetchResult{
		ServiceName: "merchant-service",
		Data: map[string]interface{}{
			"merchant": []interface{}{
				map[string]interface{}{"merchant_id": "m1", "name": "Store A"},
			},
		},
		Duration: 3 * time.Millisecond,
	}

	orchestrator := NewRequestOrchestrator(sd, wp)
	viewConfig := &domain.ViewConfig{
		ID:       "view-1",
		TenantID: "tenant-1",
		Name:     "default",
	}

	result, err := orchestrator.Process(context.Background(), viewConfig, []string{"merchant", "order"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.StatusCode != 207 {
		t.Errorf("expected status 207, got %d", result.StatusCode)
	}
	if len(result.Errors) != 1 {
		t.Errorf("expected 1 error, got %d", len(result.Errors))
	}
	// Successful data should still be present
	if _, ok := result.Data.Entities["merchant"]; !ok {
		t.Error("expected 'merchant' entity in partial result")
	}
}

func TestRequestOrchestrator_Process_DataWithMapSlice(t *testing.T) {
	// Test that data returned as []map[string]interface{} (not []interface{}) is handled
	sd := newMockServiceDiscovery()
	sd.services["merchant"] = &ServiceInfo{
		Name:     "merchant-service",
		Entities: []string{"merchant"},
	}
	sd.urls["merchant-service"] = "https://api.example.com/merchants"

	wp := newMockWorkerPool()
	wp.results["merchant-service"] = domain.FetchResult{
		ServiceName: "merchant-service",
		Data: map[string]interface{}{
			"merchant": []map[string]interface{}{
				{"merchant_id": "m1", "name": "Store A"},
				{"merchant_id": "m2", "name": "Store B"},
			},
		},
		Duration: 3 * time.Millisecond,
	}

	orchestrator := NewRequestOrchestrator(sd, wp)
	viewConfig := &domain.ViewConfig{
		ID:       "view-1",
		TenantID: "tenant-1",
		Name:     "default",
	}

	result, err := orchestrator.Process(context.Background(), viewConfig, []string{"merchant"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.StatusCode != 200 {
		t.Errorf("expected status 200, got %d", result.StatusCode)
	}
	merchants := result.Data.Entities["merchant"]
	if len(merchants) != 2 {
		t.Errorf("expected 2 merchant records, got %d", len(merchants))
	}
}

func TestBuildGraphQLQuery(t *testing.T) {
	tests := []struct {
		name     string
		entities []string
		expected string
	}{
		{
			name:     "empty entities",
			entities: []string{},
			expected: "{ }",
		},
		{
			name:     "single entity",
			entities: []string{"merchant"},
			expected: "{ merchant { __all } }",
		},
		{
			name:     "multiple entities",
			entities: []string{"merchant", "order"},
			expected: "{ merchant { __all } order { __all } }",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildGraphQLQuery(tt.entities)
			if got != tt.expected {
				t.Errorf("buildGraphQLQuery(%v) = %q, want %q", tt.entities, got, tt.expected)
			}
		})
	}
}

func TestToRecordSlice(t *testing.T) {
	t.Run("[]map[string]interface{}", func(t *testing.T) {
		input := []map[string]interface{}{
			{"id": "1", "name": "test"},
		}
		result, ok := toRecordSlice(input)
		if !ok {
			t.Fatal("expected ok=true")
		}
		if len(result) != 1 {
			t.Errorf("expected 1 record, got %d", len(result))
		}
	})

	t.Run("[]interface{} with maps", func(t *testing.T) {
		input := []interface{}{
			map[string]interface{}{"id": "1"},
			map[string]interface{}{"id": "2"},
		}
		result, ok := toRecordSlice(input)
		if !ok {
			t.Fatal("expected ok=true")
		}
		if len(result) != 2 {
			t.Errorf("expected 2 records, got %d", len(result))
		}
	})

	t.Run("unsupported type", func(t *testing.T) {
		input := "not a slice"
		_, ok := toRecordSlice(input)
		if ok {
			t.Fatal("expected ok=false for unsupported type")
		}
	})

	t.Run("[]interface{} with non-map items", func(t *testing.T) {
		input := []interface{}{
			"not a map",
			42,
		}
		result, ok := toRecordSlice(input)
		if !ok {
			t.Fatal("expected ok=true (empty slice)")
		}
		if len(result) != 0 {
			t.Errorf("expected 0 records for non-map items, got %d", len(result))
		}
	})
}
