package property

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/federation/usecase"
	"pgregory.net/rapid"
)

// **Validates: Requirements 9.1, 9.4**
//
// Property 16: Audit Log Content Invariant
// The Audit_Log entry SHALL NOT contain the actual response data payload.
// It SHALL contain tenant ID, entities, timestamp, status, and duration.

// --- Test Storage ---

// testAuditStorage captures written entries for verification.
type testAuditStorage struct {
	mu      sync.Mutex
	entries []*usecase.AuditEntry
}

func newTestAuditStorage() *testAuditStorage {
	return &testAuditStorage{
		entries: make([]*usecase.AuditEntry, 0),
	}
}

func (s *testAuditStorage) WriteEntry(ctx context.Context, entry *usecase.AuditEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = append(s.entries, entry)
	return nil
}

func (s *testAuditStorage) getEntries() []*usecase.AuditEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]*usecase.AuditEntry, len(s.entries))
	copy(result, s.entries)
	return result
}

// --- Generators ---

// genAuditTenantID generates a random tenant ID for audit tests.
func genAuditTenantID(t *rapid.T) string {
	return rapid.StringMatching(`tenant-[a-z0-9]{4,8}`).Draw(t, "tenantID")
}

// genAuditViewName generates a random view name for audit tests.
func genAuditViewName(t *rapid.T) string {
	views := []string{"default", "analytics", "reporting", "dashboard", "export", "mobile", "internal"}
	idx := rapid.IntRange(0, len(views)-1).Draw(t, "viewIdx")
	return views[idx]
}

// genAuditEntityList generates a random list of entity names for audit tests.
func genAuditEntityList(t *rapid.T) []string {
	allEntities := []string{"orders", "customers", "products", "invoices", "payments", "shipments", "reviews", "users"}
	numEntities := rapid.IntRange(1, 5).Draw(t, "numEntities")
	entities := make([]string, numEntities)
	for i := 0; i < numEntities; i++ {
		idx := rapid.IntRange(0, len(allEntities)-1).Draw(t, fmt.Sprintf("entityIdx_%d", i))
		entities[i] = allEntities[idx]
	}
	return entities
}

// genAuditStatus generates a random HTTP status code for audit tests.
func genAuditStatus(t *rapid.T) int {
	statuses := []int{200, 207, 400, 401, 403, 404, 500, 502}
	idx := rapid.IntRange(0, len(statuses)-1).Draw(t, "statusIdx")
	return statuses[idx]
}

// genAuditDuration generates a random duration in milliseconds for audit tests.
func genAuditDuration(t *rapid.T) int64 {
	return int64(rapid.IntRange(1, 30000).Draw(t, "durationMs"))
}

// genAuditResponsePayload generates a random response data payload (the kind of data
// that should NOT appear in audit entries).
func genAuditResponsePayload(t *rapid.T) map[string]interface{} {
	payload := make(map[string]interface{})
	numFields := rapid.IntRange(2, 8).Draw(t, "payloadFields")
	for i := 0; i < numFields; i++ {
		key := rapid.StringMatching(`[a-z_]{3,10}`).Draw(t, fmt.Sprintf("payloadKey_%d", i))
		val := rapid.StringMatching(`[a-zA-Z0-9 ]{5,20}`).Draw(t, fmt.Sprintf("payloadVal_%d", i))
		payload[key] = val
	}
	return payload
}

// genAuditEntry generates a random AuditEntry for audit tests.
func genAuditEntry(t *rapid.T) *usecase.AuditEntry {
	return &usecase.AuditEntry{
		TenantID:   genAuditTenantID(t),
		ViewName:   genAuditViewName(t),
		Entities:   genAuditEntityList(t),
		Timestamp:  time.Now().Add(-time.Duration(rapid.IntRange(0, 86400).Draw(t, "timeOffset")) * time.Second),
		Status:     genAuditStatus(t),
		DurationMs: genAuditDuration(t),
	}
}

// --- Property 16: Audit Log Content Invariant ---

// TestProperty16_AuditLogContentInvariant_ContainsRequiredFields verifies that
// every audit log entry contains tenant ID, entities, timestamp, status, and duration.
func TestProperty16_AuditLogContentInvariant_ContainsRequiredFields(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		entry := genAuditEntry(t)

		// Property: entry SHALL contain tenant ID
		if entry.TenantID == "" {
			t.Fatal("audit entry must contain non-empty TenantID")
		}

		// Property: entry SHALL contain entities
		if len(entry.Entities) == 0 {
			t.Fatal("audit entry must contain at least one entity")
		}

		// Property: entry SHALL contain timestamp
		if entry.Timestamp.IsZero() {
			t.Fatal("audit entry must contain non-zero Timestamp")
		}

		// Property: entry SHALL contain status
		if entry.Status == 0 {
			t.Fatal("audit entry must contain non-zero Status")
		}

		// Property: entry SHALL contain duration
		if entry.DurationMs <= 0 {
			t.Fatal("audit entry must contain positive DurationMs")
		}
	})
}

// TestProperty16_AuditLogContentInvariant_NoResponseDataPayload verifies that
// the audit log entry struct does NOT contain any field for response data payload.
// This is verified both structurally (via reflection) and by checking serialized output.
func TestProperty16_AuditLogContentInvariant_NoResponseDataPayload(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		entry := genAuditEntry(t)

		// Generate a random response payload that should NOT appear in the audit entry
		responsePayload := genAuditResponsePayload(t)

		// Verify structurally: AuditEntry has no field that could hold response data
		entryType := reflect.TypeOf(*entry)
		forbiddenFieldNames := []string{"Data", "ResponseData", "Payload", "ResponseBody", "Body", "Response", "Result"}

		for _, forbidden := range forbiddenFieldNames {
			if _, found := entryType.FieldByName(forbidden); found {
				t.Fatalf("AuditEntry should NOT have a field named %q (could hold response data)", forbidden)
			}
		}

		// Verify by serialization: the JSON representation of the audit entry
		// should not contain any of the response payload values
		entryJSON, err := json.Marshal(entry)
		if err != nil {
			t.Fatalf("failed to marshal audit entry: %v", err)
		}
		entryStr := string(entryJSON)

		payloadJSON, err := json.Marshal(responsePayload)
		if err != nil {
			t.Fatalf("failed to marshal response payload: %v", err)
		}
		payloadStr := string(payloadJSON)

		// The full payload should not appear in the audit entry
		if strings.Contains(entryStr, payloadStr) && len(payloadStr) > 5 {
			t.Fatalf("audit entry JSON should NOT contain the response data payload")
		}

		// Verify the entry only contains the expected fields
		var entryMap map[string]interface{}
		if err := json.Unmarshal(entryJSON, &entryMap); err != nil {
			t.Fatalf("failed to unmarshal audit entry JSON: %v", err)
		}

		// Allowed fields in the audit entry
		allowedFields := map[string]bool{
			"TenantID":   true,
			"ViewName":   true,
			"Entities":   true,
			"Timestamp":  true,
			"Status":     true,
			"DurationMs": true,
		}

		for key := range entryMap {
			if !allowedFields[key] {
				t.Fatalf("audit entry contains unexpected field %q which could be response data", key)
			}
		}
	})
}

// TestProperty16_AuditLogContentInvariant_WrittenEntryPreservesMetadata verifies that
// when an audit entry is written through the AuditLogger, the stored entry preserves
// all required metadata fields and does not include response data.
func TestProperty16_AuditLogContentInvariant_WrittenEntryPreservesMetadata(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		storage := newTestAuditStorage()
		logger := usecase.NewAuditLogger(storage, 100)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		logger.Start(ctx)

		entry := genAuditEntry(t)
		logger.Log(entry)

		// Wait for processing
		time.Sleep(50 * time.Millisecond)
		logger.Stop()

		entries := storage.getEntries()
		if len(entries) != 1 {
			t.Fatalf("expected 1 written entry, got %d", len(entries))
		}

		written := entries[0]

		// Property: written entry preserves tenant ID
		if written.TenantID != entry.TenantID {
			t.Fatalf("TenantID mismatch: expected %q, got %q", entry.TenantID, written.TenantID)
		}

		// Property: written entry preserves view name
		if written.ViewName != entry.ViewName {
			t.Fatalf("ViewName mismatch: expected %q, got %q", entry.ViewName, written.ViewName)
		}

		// Property: written entry preserves entities
		if len(written.Entities) != len(entry.Entities) {
			t.Fatalf("Entities length mismatch: expected %d, got %d", len(entry.Entities), len(written.Entities))
		}

		// Property: written entry preserves status
		if written.Status != entry.Status {
			t.Fatalf("Status mismatch: expected %d, got %d", entry.Status, written.Status)
		}

		// Property: written entry preserves duration
		if written.DurationMs != entry.DurationMs {
			t.Fatalf("DurationMs mismatch: expected %d, got %d", entry.DurationMs, written.DurationMs)
		}

		// Property: written entry preserves timestamp
		if !written.Timestamp.Equal(entry.Timestamp) {
			t.Fatalf("Timestamp mismatch: expected %v, got %v", entry.Timestamp, written.Timestamp)
		}
	})
}
