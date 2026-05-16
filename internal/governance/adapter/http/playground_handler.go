package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
)

// PlaygroundHandler handles API Playground proxy requests.
type PlaygroundHandler struct {
	tenantPolicy *usecase.TenantPolicyManager
	serviceRepo  usecase.ServiceRepository
	httpClient   *http.Client // with 30s timeout
	fedEngineURL string       // e.g., "http://localhost:8081"
}

// NewPlaygroundHandler creates a new PlaygroundHandler.
func NewPlaygroundHandler(
	tp *usecase.TenantPolicyManager,
	svcRepo usecase.ServiceRepository,
	fedEngineURL string,
) *PlaygroundHandler {
	return &PlaygroundHandler{
		tenantPolicy: tp,
		serviceRepo:  svcRepo,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		fedEngineURL: fedEngineURL,
	}
}

// playgroundRequest is the request body for POST /admin/playground/query.
type playgroundRequest struct {
	// Federation mode fields
	TenantID string `json:"tenant_id,omitempty"`
	ViewName string `json:"view_name,omitempty"`

	// Direct service mode field
	ServiceName string `json:"service_name,omitempty"`

	// The GraphQL query to execute
	Query string `json:"query"`

	// Optional: entities to request (for federation mode)
	Entities []string `json:"entities,omitempty"`
}

// playgroundResponse is the response body for POST /admin/playground/query.
type playgroundResponse struct {
	Body           interface{} `json:"body"`
	StatusCode     int         `json:"status_code"`
	ResponseTimeMs int64       `json:"response_time_ms"`
	Error          *string     `json:"error,omitempty"`
}

// HandlePlaygroundQuery handles POST /admin/playground/query.
func (h *PlaygroundHandler) HandlePlaygroundQuery(c *gin.Context) {
	var req playgroundRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"body": "invalid JSON request body"})
		return
	}

	if req.Query == "" {
		JSendFail(c, http.StatusBadRequest, gin.H{"query": "query is required"})
		return
	}

	var result *playgroundResponse
	var err error

	if req.TenantID != "" && req.ViewName != "" {
		// Federation mode
		result, err = h.executeFederationQuery(c.Request.Context(), req)
	} else if req.ServiceName != "" {
		// Direct service mode
		result, err = h.executeDirectQuery(c.Request.Context(), req)
	} else {
		JSendFail(c, http.StatusBadRequest, gin.H{
			"mode": "either (tenant_id + view_name) or service_name is required",
		})
		return
	}

	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			JSendFail(c, http.StatusNotFound, gin.H{"target": err.Error()})
			return
		}
		if strings.Contains(err.Error(), "timeout") {
			JSendError(c, http.StatusGatewayTimeout, "query execution timed out (30s limit)")
			return
		}
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	JSendSuccess(c, http.StatusOK, gin.H{"result": result})
}

// executeFederationQuery forwards the query to the Federation Engine.
func (h *PlaygroundHandler) executeFederationQuery(ctx context.Context, req playgroundRequest) (*playgroundResponse, error) {
	// 1. Lookup tenant to get API key
	tenant, err := h.tenantPolicy.GetTenant(ctx, req.TenantID)
	if err != nil {
		return nil, err
	}
	if tenant == nil {
		return nil, fmt.Errorf("tenant '%s' not found", req.TenantID)
	}

	// 2. Build Federation Engine URL: {fedEngineURL}/v1/data/{viewName}?entity=X&entity=Y
	fedURL, err := url.Parse(fmt.Sprintf("%s/v1/data/%s", strings.TrimRight(h.fedEngineURL, "/"), url.PathEscape(req.ViewName)))
	if err != nil {
		return nil, fmt.Errorf("failed to build federation URL: %w", err)
	}

	if len(req.Entities) > 0 {
		q := fedURL.Query()
		for _, entity := range req.Entities {
			q.Add("entity", entity)
		}
		fedURL.RawQuery = q.Encode()
	}

	// 3. Create request and forward with X-API-Key header
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, fedURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create federation request: %w", err)
	}
	httpReq.Header.Set("X-API-Key", tenant.APIKey)

	// 4. Measure response time
	start := time.Now()
	resp, err := h.httpClient.Do(httpReq)
	elapsed := time.Since(start).Milliseconds()

	if err != nil {
		if isTimeoutError(err) {
			return nil, fmt.Errorf("timeout: federation engine did not respond within 30s")
		}
		return nil, fmt.Errorf("failed to execute federation query: %w", err)
	}
	defer resp.Body.Close()

	// 5. Read response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read federation response: %w", err)
	}

	// Parse body as JSON if possible
	var parsedBody interface{}
	if err := json.Unmarshal(body, &parsedBody); err != nil {
		// If not valid JSON, return as string
		parsedBody = string(body)
	}

	result := &playgroundResponse{
		Body:           parsedBody,
		StatusCode:     resp.StatusCode,
		ResponseTimeMs: elapsed,
	}

	// If status code indicates error, set error field
	if resp.StatusCode >= 400 {
		errMsg := string(body)
		result.Error = &errMsg
	}

	return result, nil
}

// executeDirectQuery forwards the query directly to a service's GraphQL endpoint.
func (h *PlaygroundHandler) executeDirectQuery(ctx context.Context, req playgroundRequest) (*playgroundResponse, error) {
	// 1. Lookup service to get base_url
	svc, err := h.serviceRepo.GetServiceByName(ctx, req.ServiceName)
	if err != nil {
		return nil, err
	}
	if svc == nil {
		return nil, fmt.Errorf("service '%s' not found", req.ServiceName)
	}
	if svc.BaseURL == "" {
		return nil, fmt.Errorf("service '%s' has no base_url configured", req.ServiceName)
	}

	// 2. Build service GraphQL URL: {base_url}/graphql
	graphqlURL := strings.TrimRight(svc.BaseURL, "/") + "/graphql"

	// 3. Forward GraphQL query as POST body {"query": "..."}
	reqBody, err := json.Marshal(map[string]string{"query": req.Query})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal query body: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, graphqlURL, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create direct query request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	// 4. Measure response time
	start := time.Now()
	resp, err := h.httpClient.Do(httpReq)
	elapsed := time.Since(start).Milliseconds()

	if err != nil {
		if isTimeoutError(err) {
			return nil, fmt.Errorf("timeout: service did not respond within 30s")
		}
		return nil, fmt.Errorf("failed to execute direct query: %w", err)
	}
	defer resp.Body.Close()

	// 5. Read response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read service response: %w", err)
	}

	// Parse body as JSON if possible
	var parsedBody interface{}
	if err := json.Unmarshal(body, &parsedBody); err != nil {
		// If not valid JSON, return as string
		parsedBody = string(body)
	}

	result := &playgroundResponse{
		Body:           parsedBody,
		StatusCode:     resp.StatusCode,
		ResponseTimeMs: elapsed,
	}

	// If status code indicates error, set error field
	if resp.StatusCode >= 400 {
		errMsg := string(body)
		result.Error = &errMsg
	}

	return result, nil
}

// isTimeoutError checks if an error is a timeout error.
func isTimeoutError(err error) bool {
	if err == nil {
		return false
	}
	// Check for context deadline exceeded
	if strings.Contains(err.Error(), "context deadline exceeded") {
		return true
	}
	// Check for client timeout
	if strings.Contains(err.Error(), "Client.Timeout") {
		return true
	}
	// Check for net.Error timeout interface
	type timeoutErr interface {
		Timeout() bool
	}
	if te, ok := err.(timeoutErr); ok {
		return te.Timeout()
	}
	return false
}
