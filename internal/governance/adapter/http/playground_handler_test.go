package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
)

// createPlaygroundTestRouter sets up a gin router with the playground endpoint
// and returns the router, mock tenant repo, and mock service repo for test manipulation.
func createPlaygroundTestRouter(fedEngineURL string) (*gin.Engine, *mockAdminTenantRepo, *mockAdminServiceRepo) {
	gin.SetMode(gin.TestMode)

	tenantRepo := newMockAdminTenantRepo()
	schemaRepo := newMockSchemaRepo()
	serviceRepo := newMockAdminServiceRepo()
	cache := &mockCachePort{}

	tp := usecase.NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	playgroundHandler := NewPlaygroundHandler(tp, serviceRepo, fedEngineURL)

	router := gin.New()
	admin := router.Group("/admin")
	{
		admin.POST("/playground/query", playgroundHandler.HandlePlaygroundQuery)
	}

	return router, tenantRepo, serviceRepo
}

func TestPlaygroundHandler_MissingQuery(t *testing.T) {
	router, _, _ := createPlaygroundTestRouter("http://localhost:8081")

	body := map[string]interface{}{
		"tenant_id": "tenant-1",
		"view_name": "my-view",
		"query":     "",
	}
	req := makeAdminRequest(http.MethodPost, "/admin/playground/query", body)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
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
	if data["query"] != "query is required" {
		t.Errorf("expected 'query is required' error, got %q", data["query"])
	}
}

func TestPlaygroundHandler_InvalidMode_NoTenantOrService(t *testing.T) {
	router, _, _ := createPlaygroundTestRouter("http://localhost:8081")

	// Neither tenant_id+view_name nor service_name provided
	body := map[string]interface{}{
		"query": "{ merchants { id } }",
	}
	req := makeAdminRequest(http.MethodPost, "/admin/playground/query", body)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d: %s", rr.Code, rr.Body.String())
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
	if data["mode"] == "" {
		t.Error("expected non-empty 'mode' error message in data")
	}
}

func TestPlaygroundHandler_TenantNotFound(t *testing.T) {
	router, _, _ := createPlaygroundTestRouter("http://localhost:8081")

	// Tenant does not exist in the mock repo
	body := map[string]interface{}{
		"tenant_id": "nonexistent-tenant",
		"view_name": "my-view",
		"query":     "{ customers { id } }",
	}
	req := makeAdminRequest(http.MethodPost, "/admin/playground/query", body)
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
	if data["target"] == "" {
		t.Error("expected non-empty 'target' error message in data")
	}
}

func TestPlaygroundHandler_ServiceNotFound(t *testing.T) {
	router, _, _ := createPlaygroundTestRouter("http://localhost:8081")

	// Service does not exist in the mock repo
	body := map[string]interface{}{
		"service_name": "nonexistent-service",
		"query":        "{ merchants { id } }",
	}
	req := makeAdminRequest(http.MethodPost, "/admin/playground/query", body)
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
	if data["target"] == "" {
		t.Error("expected non-empty 'target' error message in data")
	}
}

func TestPlaygroundHandler_FederationTimeout(t *testing.T) {
	// Create a mock federation engine that delays longer than the client timeout
	slowServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"data": {}}`)
	}))
	defer slowServer.Close()

	// Create handler with a very short timeout client
	gin.SetMode(gin.TestMode)
	tenantRepo := newMockAdminTenantRepo()
	schemaRepo := newMockSchemaRepo()
	serviceRepo := newMockAdminServiceRepo()
	cache := &mockCachePort{}

	tp := usecase.NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	playgroundHandler := NewPlaygroundHandler(tp, serviceRepo, slowServer.URL)
	// Override the http client with a very short timeout
	playgroundHandler.httpClient = &http.Client{Timeout: 50 * time.Millisecond}

	router := gin.New()
	admin := router.Group("/admin")
	admin.POST("/playground/query", playgroundHandler.HandlePlaygroundQuery)

	// Add a tenant so the lookup succeeds
	tenantRepo.tenants = append(tenantRepo.tenants, domain.Tenant{
		ID:       "tenant-1",
		Name:     "acme-corp",
		APIKey:   "test-api-key",
		IsActive: true,
	})

	body := map[string]interface{}{
		"tenant_id": "tenant-1",
		"view_name": "my-view",
		"query":     "{ customers { id } }",
	}
	req := makeAdminRequest(http.MethodPost, "/admin/playground/query", body)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusGatewayTimeout {
		t.Fatalf("expected status 504, got %d: %s", rr.Code, rr.Body.String())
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

func TestPlaygroundHandler_DirectTimeout(t *testing.T) {
	// Create a mock service that delays longer than the client timeout
	slowServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"data": {}}`)
	}))
	defer slowServer.Close()

	gin.SetMode(gin.TestMode)
	tenantRepo := newMockAdminTenantRepo()
	schemaRepo := newMockSchemaRepo()
	serviceRepo := newMockAdminServiceRepo()
	cache := &mockCachePort{}

	tp := usecase.NewTenantPolicyManager(tenantRepo, schemaRepo, cache)

	playgroundHandler := NewPlaygroundHandler(tp, serviceRepo, "http://localhost:8081")
	// Override the http client with a very short timeout
	playgroundHandler.httpClient = &http.Client{Timeout: 50 * time.Millisecond}

	router := gin.New()
	admin := router.Group("/admin")
	admin.POST("/playground/query", playgroundHandler.HandlePlaygroundQuery)

	// Add a service with the slow server URL
	serviceRepo.services["slow-service"] = &domain.ServiceInfo{
		Name:    "slow-service",
		BaseURL: slowServer.URL,
	}

	body := map[string]interface{}{
		"service_name": "slow-service",
		"query":        "{ merchants { id } }",
	}
	req := makeAdminRequest(http.MethodPost, "/admin/playground/query", body)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusGatewayTimeout {
		t.Fatalf("expected status 504, got %d: %s", rr.Code, rr.Body.String())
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

func TestPlaygroundHandler_SuccessfulFederationQuery(t *testing.T) {
	// Create a mock federation engine that returns a successful response
	fedServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify the request has the correct API key header
		apiKey := r.Header.Get("X-API-Key")
		if apiKey != "test-api-key" {
			t.Errorf("expected X-API-Key 'test-api-key', got %q", apiKey)
		}

		// Verify the URL path contains the view name
		if r.URL.Path != "/v1/data/customer-orders" {
			t.Errorf("expected path '/v1/data/customer-orders', got %q", r.URL.Path)
		}

		// Verify entity query params
		entities := r.URL.Query()["entity"]
		if len(entities) != 2 || entities[0] != "Customer" || entities[1] != "Order" {
			t.Errorf("expected entities [Customer, Order], got %v", entities)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"data":{"customers":[{"id":"c1","name":"John"}]}}`)
	}))
	defer fedServer.Close()

	router, tenantRepo, _ := createPlaygroundTestRouter(fedServer.URL)

	// Add a tenant
	tenantRepo.tenants = append(tenantRepo.tenants, domain.Tenant{
		ID:       "tenant-1",
		Name:     "acme-corp",
		APIKey:   "test-api-key",
		IsActive: true,
	})

	body := map[string]interface{}{
		"tenant_id": "tenant-1",
		"view_name": "customer-orders",
		"query":     "{ customers { id name } }",
		"entities":  []string{"Customer", "Order"},
	}
	req := makeAdminRequest(http.MethodPost, "/admin/playground/query", body)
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
		Result struct {
			Body           interface{} `json:"body"`
			StatusCode     int         `json:"status_code"`
			ResponseTimeMs int64       `json:"response_time_ms"`
			Error          *string     `json:"error"`
		} `json:"result"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("failed to decode data: %v", err)
	}

	if data.Result.StatusCode != 200 {
		t.Errorf("expected result status_code 200, got %d", data.Result.StatusCode)
	}
	if data.Result.ResponseTimeMs < 0 {
		t.Errorf("expected non-negative response_time_ms, got %d", data.Result.ResponseTimeMs)
	}
	if data.Result.Error != nil {
		t.Errorf("expected no error, got %q", *data.Result.Error)
	}
	if data.Result.Body == nil {
		t.Error("expected non-nil body in result")
	}

	// Verify the body contains the expected data
	bodyMap, ok := data.Result.Body.(map[string]interface{})
	if !ok {
		t.Fatalf("expected body to be a map, got %T", data.Result.Body)
	}
	if _, exists := bodyMap["data"]; !exists {
		t.Error("expected 'data' key in body")
	}
}

func TestPlaygroundHandler_SuccessfulDirectQuery(t *testing.T) {
	// Create a mock service endpoint that returns a successful GraphQL response
	svcServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify it's a POST to /graphql
		if r.Method != http.MethodPost {
			t.Errorf("expected POST method, got %s", r.Method)
		}
		if r.URL.Path != "/graphql" {
			t.Errorf("expected path '/graphql', got %q", r.URL.Path)
		}

		// Verify content type
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("expected Content-Type 'application/json', got %q", r.Header.Get("Content-Type"))
		}

		// Verify request body contains the query
		var reqBody map[string]string
		if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
			t.Errorf("failed to decode request body: %v", err)
		}
		if reqBody["query"] != "{ merchants { merchant_id name } }" {
			t.Errorf("expected query '{ merchants { merchant_id name } }', got %q", reqBody["query"])
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `{"data":{"merchants":[{"merchant_id":"m1","name":"Shop A"}]}}`)
	}))
	defer svcServer.Close()

	router, _, serviceRepo := createPlaygroundTestRouter("http://localhost:8081")

	// Add a service with the mock server URL as base_url
	serviceRepo.services["merchant-service"] = &domain.ServiceInfo{
		Name:    "merchant-service",
		BaseURL: svcServer.URL,
	}

	body := map[string]interface{}{
		"service_name": "merchant-service",
		"query":        "{ merchants { merchant_id name } }",
	}
	req := makeAdminRequest(http.MethodPost, "/admin/playground/query", body)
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
		Result struct {
			Body           interface{} `json:"body"`
			StatusCode     int         `json:"status_code"`
			ResponseTimeMs int64       `json:"response_time_ms"`
			Error          *string     `json:"error"`
		} `json:"result"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("failed to decode data: %v", err)
	}

	if data.Result.StatusCode != 200 {
		t.Errorf("expected result status_code 200, got %d", data.Result.StatusCode)
	}
	if data.Result.ResponseTimeMs < 0 {
		t.Errorf("expected non-negative response_time_ms, got %d", data.Result.ResponseTimeMs)
	}
	if data.Result.Error != nil {
		t.Errorf("expected no error, got %q", *data.Result.Error)
	}
	if data.Result.Body == nil {
		t.Error("expected non-nil body in result")
	}

	// Verify the body contains the expected data
	bodyMap, ok := data.Result.Body.(map[string]interface{})
	if !ok {
		t.Fatalf("expected body to be a map, got %T", data.Result.Body)
	}
	dataField, exists := bodyMap["data"]
	if !exists {
		t.Fatal("expected 'data' key in body")
	}
	dataMap, ok := dataField.(map[string]interface{})
	if !ok {
		t.Fatalf("expected data to be a map, got %T", dataField)
	}
	if _, exists := dataMap["merchants"]; !exists {
		t.Error("expected 'merchants' key in data")
	}
}
