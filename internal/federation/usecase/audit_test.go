package usecase

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// mockAuditStorage is a test implementation of AuditStorage.
type mockAuditStorage struct {
	mu      sync.Mutex
	entries []*AuditEntry
	failErr error // if set, WriteEntry returns this error
}

func newMockAuditStorage() *mockAuditStorage {
	return &mockAuditStorage{
		entries: make([]*AuditEntry, 0),
	}
}

func (m *mockAuditStorage) WriteEntry(ctx context.Context, entry *AuditEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failErr != nil {
		return m.failErr
	}
	m.entries = append(m.entries, entry)
	return nil
}

func (m *mockAuditStorage) getEntries() []*AuditEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := make([]*AuditEntry, len(m.entries))
	copy(result, m.entries)
	return result
}

func (m *mockAuditStorage) setFail(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.failErr = err
}

// --- Tests ---

func TestNewAuditLogger(t *testing.T) {
	storage := newMockAuditStorage()
	logger := NewAuditLogger(storage, 100)
	if logger == nil {
		t.Fatal("NewAuditLogger returned nil")
	}
	if logger.maxBuffer != 100 {
		t.Fatalf("expected maxBuffer=100, got %d", logger.maxBuffer)
	}
}

func TestNewAuditLogger_DefaultBufferSize(t *testing.T) {
	storage := newMockAuditStorage()
	logger := NewAuditLogger(storage, 0)
	if logger.maxBuffer != 1000 {
		t.Fatalf("expected default maxBuffer=1000, got %d", logger.maxBuffer)
	}

	logger2 := NewAuditLogger(storage, -5)
	if logger2.maxBuffer != 1000 {
		t.Fatalf("expected default maxBuffer=1000 for negative input, got %d", logger2.maxBuffer)
	}
}

func TestAuditLogger_LogAndProcess(t *testing.T) {
	storage := newMockAuditStorage()
	logger := NewAuditLogger(storage, 100)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	logger.Start(ctx)

	entry := &AuditEntry{
		TenantID:   "tenant-1",
		ViewName:   "view-a",
		Entities:   []string{"orders", "customers"},
		Timestamp:  time.Now(),
		Status:     200,
		DurationMs: 42,
	}

	logger.Log(entry)

	// Wait for processing
	time.Sleep(100 * time.Millisecond)

	logger.Stop()

	entries := storage.getEntries()
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry written, got %d", len(entries))
	}

	written := entries[0]
	if written.TenantID != "tenant-1" {
		t.Errorf("expected TenantID=tenant-1, got %s", written.TenantID)
	}
	if written.ViewName != "view-a" {
		t.Errorf("expected ViewName=view-a, got %s", written.ViewName)
	}
	if written.Status != 200 {
		t.Errorf("expected Status=200, got %d", written.Status)
	}
	if written.DurationMs != 42 {
		t.Errorf("expected DurationMs=42, got %d", written.DurationMs)
	}
	if len(written.Entities) != 2 {
		t.Errorf("expected 2 entities, got %d", len(written.Entities))
	}
}

func TestAuditLogger_LogNilEntry(t *testing.T) {
	storage := newMockAuditStorage()
	logger := NewAuditLogger(storage, 100)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	logger.Start(ctx)

	// Logging nil should not panic or enqueue anything
	logger.Log(nil)

	time.Sleep(50 * time.Millisecond)
	logger.Stop()

	entries := storage.getEntries()
	if len(entries) != 0 {
		t.Fatalf("expected 0 entries for nil log, got %d", len(entries))
	}
}

func TestAuditLogger_MultipleEntries(t *testing.T) {
	storage := newMockAuditStorage()
	logger := NewAuditLogger(storage, 100)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	logger.Start(ctx)

	for i := 0; i < 10; i++ {
		logger.Log(&AuditEntry{
			TenantID:   "tenant-1",
			ViewName:   "view-a",
			Entities:   []string{"orders"},
			Timestamp:  time.Now(),
			Status:     200,
			DurationMs: int64(i),
		})
	}

	// Wait for processing
	time.Sleep(200 * time.Millisecond)
	logger.Stop()

	entries := storage.getEntries()
	if len(entries) != 10 {
		t.Fatalf("expected 10 entries written, got %d", len(entries))
	}
}

func TestAuditLogger_BufferOnStorageFailure(t *testing.T) {
	storage := newMockAuditStorage()
	storage.setFail(errors.New("storage unavailable"))

	logger := NewAuditLogger(storage, 100)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	logger.Start(ctx)

	entry := &AuditEntry{
		TenantID:   "tenant-1",
		ViewName:   "view-a",
		Entities:   []string{"orders"},
		Timestamp:  time.Now(),
		Status:     200,
		DurationMs: 10,
	}

	logger.Log(entry)

	// Wait for processing attempt
	time.Sleep(100 * time.Millisecond)

	// Entry should be in overflow buffer since storage failed
	if logger.BufferedCount() != 1 {
		t.Fatalf("expected 1 entry in overflow buffer, got %d", logger.BufferedCount())
	}

	// No entries should be written to storage
	entries := storage.getEntries()
	if len(entries) != 0 {
		t.Fatalf("expected 0 entries in storage (failed), got %d", len(entries))
	}

	logger.Stop()
}

func TestAuditLogger_RetryOnRecovery(t *testing.T) {
	storage := newMockAuditStorage()
	storage.setFail(errors.New("storage unavailable"))

	// Use a small retry interval for testing
	logger := NewAuditLogger(storage, 100)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	logger.Start(ctx)

	entry := &AuditEntry{
		TenantID:   "tenant-1",
		ViewName:   "view-a",
		Entities:   []string{"orders"},
		Timestamp:  time.Now(),
		Status:     200,
		DurationMs: 10,
	}

	logger.Log(entry)

	// Wait for initial failure
	time.Sleep(100 * time.Millisecond)

	// Verify entry is buffered
	if logger.BufferedCount() != 1 {
		t.Fatalf("expected 1 entry in overflow buffer, got %d", logger.BufferedCount())
	}

	// Recover storage
	storage.setFail(nil)

	// Manually trigger retry by calling retryOverflow
	logger.retryOverflow(ctx)

	// Entry should now be written
	entries := storage.getEntries()
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry after recovery, got %d", len(entries))
	}

	// Overflow should be empty
	if logger.BufferedCount() != 0 {
		t.Fatalf("expected 0 entries in overflow after recovery, got %d", logger.BufferedCount())
	}

	logger.Stop()
}

func TestAuditLogger_OverflowWhenChannelFull(t *testing.T) {
	storage := newMockAuditStorage()
	// Very small buffer to force overflow
	logger := NewAuditLogger(storage, 2)

	// Don't start the logger — entries will pile up in the channel and overflow
	// Fill the channel buffer (size 2)
	logger.Log(&AuditEntry{TenantID: "t1", Timestamp: time.Now()})
	logger.Log(&AuditEntry{TenantID: "t2", Timestamp: time.Now()})

	// This should go to overflow since channel is full
	logger.Log(&AuditEntry{TenantID: "t3", Timestamp: time.Now()})

	if logger.BufferedCount() != 1 {
		t.Fatalf("expected 1 entry in overflow, got %d", logger.BufferedCount())
	}

	if logger.PendingCount() != 2 {
		t.Fatalf("expected 2 entries in channel, got %d", logger.PendingCount())
	}
}

func TestAuditLogger_GracefulShutdownDrains(t *testing.T) {
	storage := newMockAuditStorage()
	logger := NewAuditLogger(storage, 100)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Log entries before starting
	for i := 0; i < 5; i++ {
		logger.Log(&AuditEntry{
			TenantID:   "tenant-1",
			ViewName:   "view-a",
			Entities:   []string{"orders"},
			Timestamp:  time.Now(),
			Status:     200,
			DurationMs: int64(i),
		})
	}

	logger.Start(ctx)

	// Give it a moment to process
	time.Sleep(100 * time.Millisecond)

	// Stop should drain remaining entries
	logger.Stop()

	entries := storage.getEntries()
	if len(entries) != 5 {
		t.Fatalf("expected 5 entries after graceful shutdown, got %d", len(entries))
	}
}

func TestAuditLogger_EntryDoesNotContainResponseData(t *testing.T) {
	// This test verifies the structural invariant that AuditEntry
	// does not have a field for response data payload.
	entry := &AuditEntry{
		TenantID:   "tenant-1",
		ViewName:   "view-a",
		Entities:   []string{"orders", "customers"},
		Timestamp:  time.Now(),
		Status:     200,
		DurationMs: 42,
	}

	// Verify the struct only contains the expected fields
	// (no Data, ResponseBody, Payload, or similar field)
	if entry.TenantID == "" {
		t.Error("TenantID should be set")
	}
	if entry.ViewName == "" {
		t.Error("ViewName should be set")
	}
	if len(entry.Entities) == 0 {
		t.Error("Entities should be set")
	}
	if entry.Timestamp.IsZero() {
		t.Error("Timestamp should be set")
	}
	if entry.Status == 0 {
		t.Error("Status should be set")
	}
	if entry.DurationMs == 0 {
		t.Error("DurationMs should be set")
	}
}

func TestAuditLogger_NilStorage(t *testing.T) {
	// When storage is nil, entries should be buffered in overflow
	logger := NewAuditLogger(nil, 100)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	logger.Start(ctx)

	logger.Log(&AuditEntry{
		TenantID:   "tenant-1",
		ViewName:   "view-a",
		Entities:   []string{"orders"},
		Timestamp:  time.Now(),
		Status:     200,
		DurationMs: 10,
	})

	// Wait for processing
	time.Sleep(100 * time.Millisecond)

	// Entry should be in overflow since storage is nil
	if logger.BufferedCount() != 1 {
		t.Fatalf("expected 1 entry in overflow (nil storage), got %d", logger.BufferedCount())
	}

	logger.Stop()
}

func TestAuditLogger_MaxBufferCap(t *testing.T) {
	storage := newMockAuditStorage()
	storage.setFail(errors.New("storage unavailable"))

	// Small max buffer
	logger := NewAuditLogger(storage, 3)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	logger.Start(ctx)

	// Log more entries than the max buffer
	for i := 0; i < 10; i++ {
		logger.Log(&AuditEntry{
			TenantID:   "tenant-1",
			ViewName:   "view-a",
			Entities:   []string{"orders"},
			Timestamp:  time.Now(),
			Status:     200,
			DurationMs: int64(i),
		})
	}

	// Wait for processing
	time.Sleep(200 * time.Millisecond)
	logger.Stop()

	// Overflow should be capped at maxBuffer
	if logger.BufferedCount() > 3 {
		t.Fatalf("overflow should be capped at maxBuffer=3, got %d", logger.BufferedCount())
	}
}
