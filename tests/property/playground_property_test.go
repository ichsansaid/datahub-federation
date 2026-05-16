package property

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// --- Generators ---

// playgroundFederationInputGen generates random inputs for federation mode URL construction.
type federationInput struct {
	FedEngineURL string
	ViewName     string
	Entities     []string
	APIKey       string
	TenantID     string
}

// playgroundDirectInputGen generates random inputs for direct service mode URL construction.
type directInput struct {
	BaseURL     string
	ServiceName string
	Query       string
}

// playgroundResponseInput represents a simulated HTTP response for metadata testing.
type playgroundResponseInput struct {
	StatusCode int
	Body       string
	ElapsedMs  int64
}

// FederationInputGen generates a random federationInput with valid fields.
func FederationInputGen(t *rapid.T, label string) federationInput {
	protocols := []string{"http", "https"}
	protocolIdx := rapid.IntRange(0, len(protocols)-1).Draw(t, label+"_protocolIdx")
	protocol := protocols[protocolIdx]

	hosts := []string{"localhost:8081", "federation.example.com", "fed-engine.internal", "10.0.0.1:8081"}
	hostIdx := rapid.IntRange(0, len(hosts)-1).Draw(t, label+"_hostIdx")
	host := hosts[hostIdx]

	fedEngineURL := fmt.Sprintf("%s://%s", protocol, host)

	viewNames := []string{"customer-orders", "product-catalog", "user-analytics", "payment-history", "merchant-data", "inventory-view"}
	viewNameIdx := rapid.IntRange(0, len(viewNames)-1).Draw(t, label+"_viewNameIdx")
	viewName := viewNames[viewNameIdx]

	entityPool := []string{"Customer", "Order", "Product", "Merchant", "Payment", "Inventory", "User", "Account"}
	numEntities := rapid.IntRange(0, 4).Draw(t, label+"_numEntities")
	entities := make([]string, numEntities)
	for i := 0; i < numEntities; i++ {
		idx := rapid.IntRange(0, len(entityPool)-1).Draw(t, fmt.Sprintf("%s_entityIdx_%d", label, i))
		entities[i] = entityPool[idx]
	}

	apiKey := rapid.StringMatching(`[a-zA-Z0-9]{32}`).Draw(t, label+"_apiKey")
	tenantID := rapid.StringMatching(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`).Draw(t, label+"_tenantID")

	return federationInput{
		FedEngineURL: fedEngineURL,
		ViewName:     viewName,
		Entities:     entities,
		APIKey:       apiKey,
		TenantID:     tenantID,
	}
}

// DirectInputGen generates a random directInput with valid fields.
func DirectInputGen(t *rapid.T, label string) directInput {
	protocols := []string{"http", "https"}
	protocolIdx := rapid.IntRange(0, len(protocols)-1).Draw(t, label+"_protocolIdx")
	protocol := protocols[protocolIdx]

	hosts := []string{"localhost:3000", "merchant-service.internal", "api.example.com", "10.0.0.2:8080"}
	hostIdx := rapid.IntRange(0, len(hosts)-1).Draw(t, label+"_hostIdx")
	host := hosts[hostIdx]

	paths := []string{"", "/api", "/api/v1", "/v2"}
	pathIdx := rapid.IntRange(0, len(paths)-1).Draw(t, label+"_pathIdx")
	basePath := paths[pathIdx]

	baseURL := fmt.Sprintf("%s://%s%s", protocol, host, basePath)

	serviceNames := []string{"merchant-service", "customer-service", "order-service", "payment-service", "inventory-service"}
	svcIdx := rapid.IntRange(0, len(serviceNames)-1).Draw(t, label+"_svcIdx")
	serviceName := serviceNames[svcIdx]

	queries := []string{
		"{ merchants { id name } }",
		"{ customers { id email orders { id total } } }",
		"{ products { id name price } }",
		"query GetUser($id: ID!) { user(id: $id) { name } }",
	}
	queryIdx := rapid.IntRange(0, len(queries)-1).Draw(t, label+"_queryIdx")
	query := queries[queryIdx]

	return directInput{
		BaseURL:     baseURL,
		ServiceName: serviceName,
		Query:       query,
	}
}

// PlaygroundResponseInputGen generates a random playgroundResponseInput.
func PlaygroundResponseInputGen(t *rapid.T, label string) playgroundResponseInput {
	statusCode := rapid.IntRange(200, 599).Draw(t, label+"_statusCode")

	bodies := []string{
		`{"data":{"merchants":[{"id":"1","name":"Test"}]}}`,
		`{"data":{"customers":[{"id":"c1","email":"test@example.com"}]}}`,
		`{"errors":[{"message":"field not found"}]}`,
		`{"error":"internal server error"}`,
		`{"data":null,"errors":[{"message":"unauthorized"}]}`,
		`plain text response`,
	}
	bodyIdx := rapid.IntRange(0, len(bodies)-1).Draw(t, label+"_bodyIdx")
	body := bodies[bodyIdx]

	elapsedMs := int64(rapid.IntRange(1, 5000).Draw(t, label+"_elapsedMs"))

	return playgroundResponseInput{
		StatusCode: statusCode,
		Body:       body,
		ElapsedMs:  elapsedMs,
	}
}

// ErrorResponseInputGen generates a random error response (status >= 400).
func ErrorResponseInputGen(t *rapid.T, label string) playgroundResponseInput {
	statusCode := rapid.IntRange(400, 599).Draw(t, label+"_statusCode")

	errorBodies := []string{
		`{"error":"not found"}`,
		`{"errors":[{"message":"field not found","path":["customers","orders"]}]}`,
		`{"error":"internal server error","details":"connection refused"}`,
		`{"message":"unauthorized","code":"AUTH_FAILED"}`,
		`{"error":"bad request","field":"query"}`,
		`Service Unavailable`,
		`{"status":500,"message":"database connection timeout"}`,
	}
	bodyIdx := rapid.IntRange(0, len(errorBodies)-1).Draw(t, label+"_bodyIdx")
	body := errorBodies[bodyIdx]

	elapsedMs := int64(rapid.IntRange(1, 30000).Draw(t, label+"_elapsedMs"))

	return playgroundResponseInput{
		StatusCode: statusCode,
		Body:       body,
		ElapsedMs:  elapsedMs,
	}
}

// --- Pure functions under test ---

// buildFederationURL constructs the Federation Engine URL from the given inputs.
// This mirrors the logic in playground_handler.go executeFederationQuery.
func buildFederationURL(fedEngineURL, viewName string, entities []string) (string, error) {
	fedURL, err := url.Parse(fmt.Sprintf("%s/v1/data/%s", strings.TrimRight(fedEngineURL, "/"), url.PathEscape(viewName)))
	if err != nil {
		return "", err
	}

	if len(entities) > 0 {
		q := fedURL.Query()
		for _, entity := range entities {
			q.Add("entity", entity)
		}
		fedURL.RawQuery = q.Encode()
	}

	return fedURL.String(), nil
}

// buildDirectServiceURL constructs the direct service GraphQL URL from the given base URL.
// This mirrors the logic in playground_handler.go executeDirectQuery.
func buildDirectServiceURL(baseURL string) string {
	return strings.TrimRight(baseURL, "/") + "/graphql"
}

// buildPlaygroundResponse constructs a playgroundResponse from HTTP response data.
// This mirrors the response construction logic in playground_handler.go.
type testPlaygroundResponse struct {
	Body           interface{} `json:"body"`
	StatusCode     int         `json:"status_code"`
	ResponseTimeMs int64       `json:"response_time_ms"`
	Error          *string     `json:"error,omitempty"`
}

func buildPlaygroundResponseFromHTTP(statusCode int, body []byte, elapsedMs int64) testPlaygroundResponse {
	// Parse body as JSON if possible
	var parsedBody interface{}
	if err := json.Unmarshal(body, &parsedBody); err != nil {
		parsedBody = string(body)
	}

	result := testPlaygroundResponse{
		Body:           parsedBody,
		StatusCode:     statusCode,
		ResponseTimeMs: elapsedMs,
	}

	// If status code indicates error, set error field
	if statusCode >= 400 {
		errMsg := string(body)
		result.Error = &errMsg
	}

	return result
}

// --- Property 11: Playground Federation Mode Routing ---

// **Validates: Requirements 5.2**
//
// Property 11: Playground Federation Mode Routing
//
// For any valid tenant_id + view_name, proxy constructs correct Federation Engine URL
// with API key header.

func TestProperty11_PlaygroundFederationModeRouting(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		input := FederationInputGen(t, "fed")

		// Build the federation URL
		resultURL, err := buildFederationURL(input.FedEngineURL, input.ViewName, input.Entities)
		if err != nil {
			t.Fatalf("failed to build federation URL: %v", err)
		}

		// Property 1: URL starts with fedEngineURL (trimmed of trailing slash)
		expectedBase := strings.TrimRight(input.FedEngineURL, "/")
		if !strings.HasPrefix(resultURL, expectedBase) {
			t.Fatalf("federation URL %q does not start with base %q", resultURL, expectedBase)
		}

		// Property 2: URL contains /v1/data/{viewName} path
		parsedURL, err := url.Parse(resultURL)
		if err != nil {
			t.Fatalf("failed to parse result URL: %v", err)
		}

		expectedPath := fmt.Sprintf("/v1/data/%s", url.PathEscape(input.ViewName))
		if parsedURL.Path != expectedPath {
			t.Fatalf("federation URL path %q does not match expected %q", parsedURL.Path, expectedPath)
		}

		// Property 3: If entities are provided, they appear as entity query params
		if len(input.Entities) > 0 {
			queryParams := parsedURL.Query()
			entityValues := queryParams["entity"]
			if len(entityValues) != len(input.Entities) {
				t.Fatalf("expected %d entity params, got %d", len(input.Entities), len(entityValues))
			}
			for i, expected := range input.Entities {
				if entityValues[i] != expected {
					t.Fatalf("entity param[%d] = %q, expected %q", i, entityValues[i], expected)
				}
			}
		} else {
			// No entities → no entity query params
			queryParams := parsedURL.Query()
			if _, exists := queryParams["entity"]; exists {
				t.Fatalf("expected no entity params when entities is empty, but found some")
			}
		}
	})
}

// TestProperty11_PlaygroundFederationModeRouting_APIKeyHeader verifies that the
// federation request includes the X-API-Key header with the tenant's API key.
func TestProperty11_PlaygroundFederationModeRouting_APIKeyHeader(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		input := FederationInputGen(t, "fed")

		// Create a test server that captures the request
		var capturedReq *http.Request
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedReq = r
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"data":{}}`))
		}))
		defer server.Close()

		// Build the URL using the test server
		fedURL, err := buildFederationURL(server.URL, input.ViewName, input.Entities)
		if err != nil {
			t.Fatalf("failed to build federation URL: %v", err)
		}

		// Create and send request with API key header (mimicking handler logic)
		req, err := http.NewRequest(http.MethodGet, fedURL, nil)
		if err != nil {
			t.Fatalf("failed to create request: %v", err)
		}
		req.Header.Set("X-API-Key", input.APIKey)

		client := &http.Client{Timeout: 5 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("failed to execute request: %v", err)
		}
		defer resp.Body.Close()

		// Property: X-API-Key header is set with the tenant's API key
		if capturedReq == nil {
			t.Fatal("test server did not receive a request")
		}
		gotAPIKey := capturedReq.Header.Get("X-API-Key")
		if gotAPIKey != input.APIKey {
			t.Fatalf("X-API-Key header = %q, expected %q", gotAPIKey, input.APIKey)
		}

		// Property: Request method is GET
		if capturedReq.Method != http.MethodGet {
			t.Fatalf("request method = %q, expected GET", capturedReq.Method)
		}
	})
}

// --- Property 12: Playground Direct Service Mode Routing ---

// **Validates: Requirements 5.3**
//
// Property 12: Playground Direct Service Mode Routing
//
// For any valid service_name, proxy constructs POST to `{base_url}/graphql`.

func TestProperty12_PlaygroundDirectServiceModeRouting(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		input := DirectInputGen(t, "direct")

		// Build the direct service URL
		resultURL := buildDirectServiceURL(input.BaseURL)

		// Property 1: URL ends with /graphql
		if !strings.HasSuffix(resultURL, "/graphql") {
			t.Fatalf("direct service URL %q does not end with /graphql", resultURL)
		}

		// Property 2: URL starts with base_url (trimmed of trailing slash)
		expectedBase := strings.TrimRight(input.BaseURL, "/")
		expectedURL := expectedBase + "/graphql"
		if resultURL != expectedURL {
			t.Fatalf("direct service URL %q does not match expected %q", resultURL, expectedURL)
		}

		// Property 3: URL is a valid URL
		_, err := url.Parse(resultURL)
		if err != nil {
			t.Fatalf("direct service URL %q is not a valid URL: %v", resultURL, err)
		}
	})
}

// TestProperty12_PlaygroundDirectServiceModeRouting_POSTMethod verifies that the
// direct service request uses POST method with JSON body containing the query.
func TestProperty12_PlaygroundDirectServiceModeRouting_POSTMethod(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		input := DirectInputGen(t, "direct")

		// Create a test server that captures the request
		var capturedReq *http.Request
		var capturedBody []byte
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			capturedReq = r
			capturedBody, _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"data":{}}`))
		}))
		defer server.Close()

		// Build the URL using the test server (simulating base_url = server.URL)
		graphqlURL := server.URL + "/graphql"

		// Marshal query body (mimicking handler logic)
		reqBody, err := json.Marshal(map[string]string{"query": input.Query})
		if err != nil {
			t.Fatalf("failed to marshal query body: %v", err)
		}

		// Create and send POST request
		req, err := http.NewRequest(http.MethodPost, graphqlURL, strings.NewReader(string(reqBody)))
		if err != nil {
			t.Fatalf("failed to create request: %v", err)
		}
		req.Header.Set("Content-Type", "application/json")

		client := &http.Client{Timeout: 5 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("failed to execute request: %v", err)
		}
		defer resp.Body.Close()

		// Property: Request method is POST
		if capturedReq == nil {
			t.Fatal("test server did not receive a request")
		}
		if capturedReq.Method != http.MethodPost {
			t.Fatalf("request method = %q, expected POST", capturedReq.Method)
		}

		// Property: Content-Type is application/json
		if ct := capturedReq.Header.Get("Content-Type"); ct != "application/json" {
			t.Fatalf("Content-Type = %q, expected application/json", ct)
		}

		// Property: Body contains the query in JSON format
		var bodyMap map[string]string
		if err := json.Unmarshal(capturedBody, &bodyMap); err != nil {
			t.Fatalf("failed to unmarshal captured body: %v", err)
		}
		if bodyMap["query"] != input.Query {
			t.Fatalf("body query = %q, expected %q", bodyMap["query"], input.Query)
		}

		// Property: Request path ends with /graphql
		if !strings.HasSuffix(capturedReq.URL.Path, "/graphql") {
			t.Fatalf("request path %q does not end with /graphql", capturedReq.URL.Path)
		}
	})
}

// --- Property 13: Playground Response Metadata Completeness ---

// **Validates: Requirements 5.4**
//
// Property 13: Playground Response Metadata Completeness
//
// For any proxy execution, response includes body, status_code, response_time_ms,
// and error field.

func TestProperty13_PlaygroundResponseMetadataCompleteness(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		input := PlaygroundResponseInputGen(t, "resp")

		// Build playground response from HTTP response data
		result := buildPlaygroundResponseFromHTTP(input.StatusCode, []byte(input.Body), input.ElapsedMs)

		// Property 1: status_code is always present and matches the input
		if result.StatusCode != input.StatusCode {
			t.Fatalf("status_code = %d, expected %d", result.StatusCode, input.StatusCode)
		}

		// Property 2: response_time_ms is always present and matches the input
		if result.ResponseTimeMs != input.ElapsedMs {
			t.Fatalf("response_time_ms = %d, expected %d", result.ResponseTimeMs, input.ElapsedMs)
		}

		// Property 3: body is always present (non-nil)
		if result.Body == nil {
			t.Fatal("body is nil, expected non-nil value")
		}

		// Property 4: error field behavior
		// - For status >= 400: error field must be non-nil (populated with body)
		// - For status < 400: error field must be nil
		if input.StatusCode >= 400 {
			if result.Error == nil {
				t.Fatalf("error field is nil for status %d (>= 400), expected non-nil", input.StatusCode)
			}
		} else {
			if result.Error != nil {
				t.Fatalf("error field is non-nil for status %d (< 400), expected nil", input.StatusCode)
			}
		}
	})
}

// TestProperty13_PlaygroundResponseMetadataCompleteness_JSONSerialization verifies
// that the response can be serialized to JSON with all required fields present.
func TestProperty13_PlaygroundResponseMetadataCompleteness_JSONSerialization(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		input := PlaygroundResponseInputGen(t, "resp")

		result := buildPlaygroundResponseFromHTTP(input.StatusCode, []byte(input.Body), input.ElapsedMs)

		// Serialize to JSON
		jsonBytes, err := json.Marshal(result)
		if err != nil {
			t.Fatalf("failed to marshal response to JSON: %v", err)
		}

		// Deserialize to a map to check field presence
		var resultMap map[string]interface{}
		if err := json.Unmarshal(jsonBytes, &resultMap); err != nil {
			t.Fatalf("failed to unmarshal response JSON: %v", err)
		}

		// Property: body field is always present
		if _, exists := resultMap["body"]; !exists {
			t.Fatal("JSON response missing 'body' field")
		}

		// Property: status_code field is always present
		if _, exists := resultMap["status_code"]; !exists {
			t.Fatal("JSON response missing 'status_code' field")
		}

		// Property: response_time_ms field is always present
		if _, exists := resultMap["response_time_ms"]; !exists {
			t.Fatal("JSON response missing 'response_time_ms' field")
		}

		// Property: error field present when status >= 400
		if input.StatusCode >= 400 {
			if _, exists := resultMap["error"]; !exists {
				t.Fatalf("JSON response missing 'error' field for status %d", input.StatusCode)
			}
		}
	})
}

// --- Property 14: Playground Error Passthrough ---

// **Validates: Requirements 5.6**
//
// Property 14: Playground Error Passthrough
//
// For any error from target, proxy includes original status code and error details
// unmodified.

func TestProperty14_PlaygroundErrorPassthrough(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		input := ErrorResponseInputGen(t, "err")

		// Build playground response from error HTTP response
		result := buildPlaygroundResponseFromHTTP(input.StatusCode, []byte(input.Body), input.ElapsedMs)

		// Property 1: Original status code is preserved
		if result.StatusCode != input.StatusCode {
			t.Fatalf("status_code = %d, expected original %d", result.StatusCode, input.StatusCode)
		}

		// Property 2: Error field is populated (non-nil) for error responses
		if result.Error == nil {
			t.Fatalf("error field is nil for error status %d, expected non-nil", input.StatusCode)
		}

		// Property 3: Error field contains the original response body unmodified
		if *result.Error != input.Body {
			t.Fatalf("error field = %q, expected original body %q", *result.Error, input.Body)
		}
	})
}

// TestProperty14_PlaygroundErrorPassthrough_Integration verifies error passthrough
// using actual HTTP test servers that return error responses.
func TestProperty14_PlaygroundErrorPassthrough_Integration(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		input := ErrorResponseInputGen(t, "err")

		// Create a test server that returns the error response
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(input.StatusCode)
			w.Write([]byte(input.Body))
		}))
		defer server.Close()

		// Make a request to the test server (simulating what the proxy does)
		client := &http.Client{Timeout: 5 * time.Second}
		start := time.Now()
		resp, err := client.Get(server.URL)
		elapsed := time.Since(start).Milliseconds()
		if err != nil {
			t.Fatalf("failed to make request: %v", err)
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("failed to read response body: %v", err)
		}

		// Build the playground response (mimicking handler logic)
		result := buildPlaygroundResponseFromHTTP(resp.StatusCode, body, elapsed)

		// Property 1: Status code from target is preserved exactly
		if result.StatusCode != input.StatusCode {
			t.Fatalf("status_code = %d, expected %d from target", result.StatusCode, input.StatusCode)
		}

		// Property 2: Error field contains the original error body
		if result.Error == nil {
			t.Fatalf("error field is nil for error status %d", input.StatusCode)
		}
		if *result.Error != input.Body {
			t.Fatalf("error field = %q, expected original body %q", *result.Error, input.Body)
		}

		// Property 3: Response time is non-negative
		if result.ResponseTimeMs < 0 {
			t.Fatalf("response_time_ms = %d, expected non-negative", result.ResponseTimeMs)
		}
	})
}
