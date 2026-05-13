package graphql

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/federation/domain"
	"github.com/datahub-federation/datahub-federation/internal/federation/port"
)

// ClientConfig holds configuration for the GraphQL client adapter.
type ClientConfig struct {
	// DefaultTimeout is the default per-source timeout for GraphQL queries.
	DefaultTimeout time.Duration
	// MaxIdleConns controls the maximum number of idle HTTP connections.
	MaxIdleConns int
	// MaxConnsPerHost controls the maximum connections per host.
	MaxConnsPerHost int
}

// DefaultClientConfig returns a ClientConfig with sensible defaults.
func DefaultClientConfig() ClientConfig {
	return ClientConfig{
		DefaultTimeout:  30 * time.Second,
		MaxIdleConns:    100,
		MaxConnsPerHost: 10,
	}
}

// Client implements port.APISourceClient using HTTP/2 transport for GraphQL queries.
type Client struct {
	httpClient *http.Client
	config     ClientConfig
}

// Compile-time check that Client implements port.APISourceClient.
var _ port.APISourceClient = (*Client)(nil)

// NewClient creates a new GraphQL client with HTTP/2 transport.
func NewClient(config ClientConfig) *Client {
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          config.MaxIdleConns,
		MaxConnsPerHost:       config.MaxConnsPerHost,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	return &Client{
		httpClient: &http.Client{
			Transport: transport,
			Timeout:   config.DefaultTimeout,
		},
		config: config,
	}
}

// graphqlRequest represents a GraphQL request body.
type graphqlRequest struct {
	Query     string                 `json:"query"`
	Variables map[string]interface{} `json:"variables,omitempty"`
}

// graphqlResponse represents a GraphQL response body.
type graphqlResponse struct {
	Data   map[string]interface{} `json:"data,omitempty"`
	Errors []graphqlError         `json:"errors,omitempty"`
}

// graphqlError represents a single GraphQL error.
type graphqlError struct {
	Message string `json:"message"`
}

// Fetch executes a GraphQL query against the API Source specified in the FetchTask.
// It returns a FetchResult containing the response data or an error.
func (c *Client) Fetch(ctx context.Context, task domain.FetchTask) domain.FetchResult {
	start := time.Now()

	result := domain.FetchResult{
		ServiceName: task.ServiceName,
	}

	// Build request body
	reqBody := graphqlRequest{
		Query:     task.Query,
		Variables: task.Variables,
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		result.Error = fmt.Errorf("marshal request: %w", err)
		result.Duration = time.Since(start)
		return result
	}

	// Create HTTP request
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, task.FullURL, bytes.NewReader(bodyBytes))
	if err != nil {
		result.Error = fmt.Errorf("create request: %w", err)
		result.Duration = time.Since(start)
		return result
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	// Execute request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		result.Error = fmt.Errorf("execute request to %s: %w", task.ServiceName, err)
		result.Duration = time.Since(start)
		return result
	}
	defer resp.Body.Close()

	// Read response body
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		result.Error = fmt.Errorf("read response from %s: %w", task.ServiceName, err)
		result.Duration = time.Since(start)
		return result
	}

	// Check HTTP status
	if resp.StatusCode != http.StatusOK {
		result.Error = fmt.Errorf("service %s returned HTTP %d: %s", task.ServiceName, resp.StatusCode, string(respBody))
		result.Duration = time.Since(start)
		return result
	}

	// Parse GraphQL response
	var gqlResp graphqlResponse
	if err := json.Unmarshal(respBody, &gqlResp); err != nil {
		result.Error = fmt.Errorf("parse response from %s: %w", task.ServiceName, err)
		result.Duration = time.Since(start)
		return result
	}

	// Check for GraphQL errors
	if len(gqlResp.Errors) > 0 {
		result.Error = fmt.Errorf("graphql errors from %s: %s", task.ServiceName, gqlResp.Errors[0].Message)
		result.Duration = time.Since(start)
		return result
	}

	result.Data = gqlResp.Data
	result.Duration = time.Since(start)
	return result
}
