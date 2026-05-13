package datahub

import (
	"encoding/json"
	"testing"
)

func TestNewResponse(t *testing.T) {
	data := map[string]interface{}{"key": "value"}
	resp := NewResponse(data)

	if resp.Data == nil {
		t.Fatal("expected Data to be non-nil")
	}
	if len(resp.Errors) != 0 {
		t.Fatalf("expected no errors, got %d", len(resp.Errors))
	}
	if resp.Metadata != nil {
		t.Fatal("expected Metadata to be nil")
	}
}

func TestNewErrorResponse(t *testing.T) {
	errs := []ResponseError{
		{Source: "service-a", Type: "timeout", Message: "connection timed out"},
	}
	resp := NewErrorResponse(errs)

	if resp.Data != nil {
		t.Fatalf("expected Data to be nil, got %v", resp.Data)
	}
	if len(resp.Errors) != 1 {
		t.Fatalf("expected 1 error, got %d", len(resp.Errors))
	}
	if resp.Errors[0].Source != "service-a" {
		t.Fatalf("expected source 'service-a', got %q", resp.Errors[0].Source)
	}
}

func TestNewPartialResponse(t *testing.T) {
	data := map[string]interface{}{"items": []string{"a", "b"}}
	errs := []ResponseError{
		{Source: "service-b", Type: "500", Message: "internal error"},
	}
	resp := NewPartialResponse(data, errs)

	if resp.Data == nil {
		t.Fatal("expected Data to be non-nil")
	}
	if len(resp.Errors) != 1 {
		t.Fatalf("expected 1 error, got %d", len(resp.Errors))
	}
}

func TestResponseJSONRoundTrip(t *testing.T) {
	original := &Response{
		Data: map[string]interface{}{
			"merchant_id": "m-123",
			"name":        "Test Merchant",
		},
		Errors: []ResponseError{
			{Source: "service-x", Type: "warning", Message: "partial data"},
		},
		Metadata: &ResponseMetadata{
			SchemaVersion: "1.0.0",
			Timestamp:     "2024-01-01T00:00:00Z",
			Duration:      42,
		},
	}

	// Serialize to JSON
	jsonBytes, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("failed to marshal: %v", err)
	}

	// Deserialize back
	var restored Response
	if err := json.Unmarshal(jsonBytes, &restored); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	// Verify fields
	if restored.Metadata == nil {
		t.Fatal("expected Metadata to be non-nil after round-trip")
	}
	if restored.Metadata.SchemaVersion != "1.0.0" {
		t.Fatalf("expected schema_version '1.0.0', got %q", restored.Metadata.SchemaVersion)
	}
	if restored.Metadata.Timestamp != "2024-01-01T00:00:00Z" {
		t.Fatalf("expected timestamp '2024-01-01T00:00:00Z', got %q", restored.Metadata.Timestamp)
	}
	if restored.Metadata.Duration != 42 {
		t.Fatalf("expected duration_ms 42, got %d", restored.Metadata.Duration)
	}
	if len(restored.Errors) != 1 {
		t.Fatalf("expected 1 error, got %d", len(restored.Errors))
	}
	if restored.Errors[0].Source != "service-x" {
		t.Fatalf("expected error source 'service-x', got %q", restored.Errors[0].Source)
	}
	if restored.Errors[0].Type != "warning" {
		t.Fatalf("expected error type 'warning', got %q", restored.Errors[0].Type)
	}
	if restored.Errors[0].Message != "partial data" {
		t.Fatalf("expected error message 'partial data', got %q", restored.Errors[0].Message)
	}

	// Verify data round-trip
	dataMap, ok := restored.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("expected Data to be map[string]interface{}, got %T", restored.Data)
	}
	if dataMap["merchant_id"] != "m-123" {
		t.Fatalf("expected merchant_id 'm-123', got %v", dataMap["merchant_id"])
	}
	if dataMap["name"] != "Test Merchant" {
		t.Fatalf("expected name 'Test Merchant', got %v", dataMap["name"])
	}
}

func TestResponseJSONOmitsEmptyFields(t *testing.T) {
	// Response with no errors and no metadata should omit those fields
	resp := NewResponse("hello")

	jsonBytes, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("failed to marshal: %v", err)
	}

	var raw map[string]interface{}
	if err := json.Unmarshal(jsonBytes, &raw); err != nil {
		t.Fatalf("failed to unmarshal to map: %v", err)
	}

	if _, exists := raw["errors"]; exists {
		t.Fatal("expected 'errors' field to be omitted when empty")
	}
	if _, exists := raw["metadata"]; exists {
		t.Fatal("expected 'metadata' field to be omitted when nil")
	}
	if _, exists := raw["data"]; !exists {
		t.Fatal("expected 'data' field to be present")
	}
}

func TestResponseJSONWithNilData(t *testing.T) {
	resp := NewErrorResponse([]ResponseError{
		{Source: "svc", Type: "err", Message: "fail"},
	})

	jsonBytes, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("failed to marshal: %v", err)
	}

	var restored Response
	if err := json.Unmarshal(jsonBytes, &restored); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if restored.Data != nil {
		t.Fatalf("expected Data to be nil, got %v", restored.Data)
	}
	if len(restored.Errors) != 1 {
		t.Fatalf("expected 1 error, got %d", len(restored.Errors))
	}
}

func TestResponseMetadataOmitsEmptySchemaVersion(t *testing.T) {
	resp := &Response{
		Data: "test",
		Metadata: &ResponseMetadata{
			Timestamp: "2024-01-01T00:00:00Z",
			Duration:  10,
		},
	}

	jsonBytes, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("failed to marshal: %v", err)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(jsonBytes, &raw); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	var metaRaw map[string]interface{}
	if err := json.Unmarshal(raw["metadata"], &metaRaw); err != nil {
		t.Fatalf("failed to unmarshal metadata: %v", err)
	}

	if _, exists := metaRaw["schema_version"]; exists {
		t.Fatal("expected 'schema_version' to be omitted when empty")
	}
}
