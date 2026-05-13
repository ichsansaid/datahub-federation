package datahub

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// SyncConfig holds configuration for the schema sync operation.
// Req 11.7: Sync function accepts config for URL, optional root path, and list of service configs.
type SyncConfig struct {
	GovernanceURL string
	RootPath      string // optional
	Services      []ServiceConfig
	MaxRetries    int           // default: 3
	RetryBackoff  time.Duration // default: 1s, doubles each retry
}

// ServiceConfig describes a service to register during sync.
type ServiceConfig struct {
	Name     string
	Path     string
	Entities []string // entity names served by this service
}

// SyncResult holds the result of a successful sync operation.
type SyncResult struct {
	SchemaVersionID string
	Services        []ServiceSyncStatus
}

// ServiceSyncStatus holds the sync status for an individual service.
type ServiceSyncStatus struct {
	Name            string
	SchemaVersionID string
	Status          string // "created", "updated", "unchanged"
}

// syncRequest is the JSON payload sent to the Governance Registry /sync endpoint.
type syncRequest struct {
	RootPath string               `json:"root_path,omitempty"`
	Services []syncServicePayload `json:"services"`
}

// syncServicePayload represents a single service in the sync request.
type syncServicePayload struct {
	Name      string                `json:"name"`
	Path      string                `json:"path"`
	Entities  []syncEntityPayload   `json:"entities"`
	Relations []syncRelationPayload `json:"relations"`
}

// syncEntityPayload represents an entity in the sync request.
type syncEntityPayload struct {
	Name   string             `json:"name"`
	Fields []syncFieldPayload `json:"fields"`
}

// syncFieldPayload represents a field in the sync request.
type syncFieldPayload struct {
	Name string `json:"name"`
	Type string `json:"type"`
	IsID bool   `json:"is_id"`
}

// syncRelationPayload represents a relation in the sync request.
type syncRelationPayload struct {
	SourceEntity string `json:"source_entity"`
	SourceField  string `json:"source_field"`
	TargetEntity string `json:"target_entity"`
	TargetField  string `json:"target_field"`
}

// syncResponse is the JSON response from the Governance Registry /sync endpoint.
type syncResponse struct {
	SchemaVersionID string                    `json:"schema_version_id"`
	Services        []syncServiceStatusResult `json:"services"`
}

// syncServiceStatusResult represents a service status in the sync response.
type syncServiceStatusResult struct {
	Name            string `json:"name"`
	SchemaVersionID string `json:"schema_version_id"`
	Status          string `json:"status"`
}

// Sync sends all registered entities, field metadata, and declared relations
// to the Governance Registry. It delegates to the default registry.
// Req 1.1: Sends service registrations, schema metadata, and relation declarations at startup.
// Req 1.7: Retries with exponential backoff if Governance Registry is unreachable.
// Req 11.7: Collects all registered entities, field metadata, and declared relations.
func Sync(config SyncConfig) (*SyncResult, error) {
	return defaultRegistry.Sync(config)
}

// Sync sends all registered entities, field metadata, and declared relations
// to the Governance Registry using the provided configuration.
func (r *Registry) Sync(config SyncConfig) (*SyncResult, error) {
	// Apply defaults
	if config.MaxRetries <= 0 {
		config.MaxRetries = 3
	}
	if config.RetryBackoff <= 0 {
		config.RetryBackoff = 1 * time.Second
	}

	if config.GovernanceURL == "" {
		return nil, fmt.Errorf("datahub: GovernanceURL must not be empty")
	}
	if len(config.Services) == 0 {
		return nil, fmt.Errorf("datahub: at least one service must be configured")
	}

	// Build the sync request payload
	payload := r.buildSyncPayload(config)

	// Marshal payload to JSON
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("datahub: failed to marshal sync payload: %w", err)
	}

	// Send with exponential backoff retry
	url := config.GovernanceURL + "/sync"
	var lastErr error
	backoff := config.RetryBackoff

	for attempt := 0; attempt <= config.MaxRetries; attempt++ {
		if attempt > 0 {
			time.Sleep(backoff)
			backoff *= 2
		}

		result, err := r.doSyncRequest(url, body)
		if err == nil {
			return result, nil
		}
		lastErr = err
	}

	return nil, fmt.Errorf("datahub: sync failed after %d retries: %w", config.MaxRetries, lastErr)
}

// buildSyncPayload constructs the sync request payload from the registry state.
func (r *Registry) buildSyncPayload(config SyncConfig) syncRequest {
	r.mu.RLock()
	defer r.mu.RUnlock()

	payload := syncRequest{
		RootPath: config.RootPath,
		Services: make([]syncServicePayload, 0, len(config.Services)),
	}

	for _, svc := range config.Services {
		servicePayload := syncServicePayload{
			Name:      svc.Name,
			Path:      svc.Path,
			Entities:  make([]syncEntityPayload, 0),
			Relations: make([]syncRelationPayload, 0),
		}

		// Build entity set for this service for quick lookup
		entitySet := make(map[string]bool, len(svc.Entities))
		for _, e := range svc.Entities {
			entitySet[e] = true
		}

		// Collect entities for this service
		for _, entityName := range svc.Entities {
			meta, ok := r.entities[entityName]
			if !ok {
				continue
			}

			entityPayload := syncEntityPayload{
				Name:   meta.Name,
				Fields: make([]syncFieldPayload, 0, len(meta.Fields)),
			}

			for _, field := range meta.Fields {
				entityPayload.Fields = append(entityPayload.Fields, syncFieldPayload{
					Name: field.JSONName,
					Type: field.GoType,
					IsID: field.IsID,
				})
			}

			servicePayload.Entities = append(servicePayload.Entities, entityPayload)
		}

		// Collect relations where both source and target entities belong to this service
		for _, rel := range r.relations {
			if entitySet[rel.SourceEntity] && entitySet[rel.TargetEntity] {
				servicePayload.Relations = append(servicePayload.Relations, syncRelationPayload{
					SourceEntity: rel.SourceEntity,
					SourceField:  rel.SourceField,
					TargetEntity: rel.TargetEntity,
					TargetField:  rel.TargetField,
				})
			}
		}

		payload.Services = append(payload.Services, servicePayload)
	}

	return payload
}

// jsendResponse is the JSend envelope returned by the Governance Registry.
type jsendResponse struct {
	Status  string          `json:"status"`
	Data    json.RawMessage `json:"data"`
	Message string          `json:"message,omitempty"`
	Code    int             `json:"code,omitempty"`
}

// doSyncRequest performs a single POST request to the sync endpoint.
func (r *Registry) doSyncRequest(url string, body []byte) (*SyncResult, error) {
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("sync endpoint returned status %d: %s", resp.StatusCode, string(respBody))
	}

	// Unwrap JSend envelope
	var envelope jsendResponse
	if err := json.Unmarshal(respBody, &envelope); err != nil {
		return nil, fmt.Errorf("failed to decode sync response: %w", err)
	}

	if envelope.Status != "success" {
		if envelope.Message != "" {
			return nil, fmt.Errorf("sync failed: %s", envelope.Message)
		}
		return nil, fmt.Errorf("sync failed with status: %s", envelope.Status)
	}

	var syncResp syncResponse
	if err := json.Unmarshal(envelope.Data, &syncResp); err != nil {
		return nil, fmt.Errorf("failed to decode sync response data: %w", err)
	}

	result := &SyncResult{
		SchemaVersionID: syncResp.SchemaVersionID,
		Services:        make([]ServiceSyncStatus, 0, len(syncResp.Services)),
	}

	for _, svc := range syncResp.Services {
		result.Services = append(result.Services, ServiceSyncStatus{
			Name:            svc.Name,
			SchemaVersionID: svc.SchemaVersionID,
			Status:          svc.Status,
		})
	}

	return result, nil
}
