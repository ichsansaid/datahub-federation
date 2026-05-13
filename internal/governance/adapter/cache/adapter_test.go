package cache

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// mockCache is a simple in-memory mock of datahub.Cache for testing.
type mockCache struct {
	mu    sync.RWMutex
	store map[string][]byte
}

func newMockCache() *mockCache {
	return &mockCache{store: make(map[string][]byte)}
}

func (m *mockCache) Get(ctx context.Context, key string) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	val, ok := m.store[key]
	if !ok {
		return nil, nil
	}
	return val, nil
}

func (m *mockCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.store[key] = value
	return nil
}

func (m *mockCache) Delete(ctx context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.store, key)
	return nil
}

func (m *mockCache) DeletePattern(ctx context.Context, pattern string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Simple pattern matching: only supports trailing "*"
	prefix := ""
	if len(pattern) > 0 && pattern[len(pattern)-1] == '*' {
		prefix = pattern[:len(pattern)-1]
	}
	for k := range m.store {
		if prefix != "" && len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			delete(m.store, k)
		}
	}
	return nil
}

// errorCache always returns errors for testing error propagation.
type errorCache struct{}

func (e *errorCache) Get(ctx context.Context, key string) ([]byte, error) {
	return nil, errors.New("cache unavailable")
}

func (e *errorCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	return errors.New("cache unavailable")
}

func (e *errorCache) Delete(ctx context.Context, key string) error {
	return errors.New("cache unavailable")
}

func (e *errorCache) DeletePattern(ctx context.Context, pattern string) error {
	return errors.New("cache unavailable")
}

func TestAdapter_GetSetDelete(t *testing.T) {
	mc := newMockCache()
	adapter := NewAdapter(mc, 5*time.Minute)
	ctx := context.Background()

	// Get on missing key returns nil
	val, err := adapter.Get(ctx, "missing")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if val != nil {
		t.Fatalf("expected nil for missing key, got %v", val)
	}

	// Set and Get
	err = adapter.Set(ctx, "key1", []byte("value1"), 10*time.Second)
	if err != nil {
		t.Fatalf("Set failed: %v", err)
	}

	val, err = adapter.Get(ctx, "key1")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if string(val) != "value1" {
		t.Fatalf("expected 'value1', got '%s'", string(val))
	}

	// Delete
	err = adapter.Delete(ctx, "key1")
	if err != nil {
		t.Fatalf("Delete failed: %v", err)
	}

	val, err = adapter.Get(ctx, "key1")
	if err != nil {
		t.Fatalf("Get after delete failed: %v", err)
	}
	if val != nil {
		t.Fatalf("expected nil after delete, got %v", val)
	}
}

func TestAdapter_SetUsesDefaultTTL(t *testing.T) {
	// We can't directly observe TTL in mock, but we verify Set doesn't error with zero TTL.
	mc := newMockCache()
	adapter := NewAdapter(mc, 5*time.Minute)
	ctx := context.Background()

	err := adapter.Set(ctx, "key", []byte("val"), 0)
	if err != nil {
		t.Fatalf("Set with zero TTL failed: %v", err)
	}

	val, err := adapter.Get(ctx, "key")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if string(val) != "val" {
		t.Fatalf("expected 'val', got '%s'", string(val))
	}
}

func TestAdapter_DeletePattern(t *testing.T) {
	mc := newMockCache()
	adapter := NewAdapter(mc, 5*time.Minute)
	ctx := context.Background()

	// Set multiple keys
	_ = adapter.Set(ctx, "view:tenant1:orders", []byte("v1"), time.Minute)
	_ = adapter.Set(ctx, "view:tenant1:users", []byte("v2"), time.Minute)
	_ = adapter.Set(ctx, "view:tenant2:orders", []byte("v3"), time.Minute)
	_ = adapter.Set(ctx, "schema:svc1", []byte("s1"), time.Minute)

	// Delete pattern for tenant1 views
	err := adapter.DeletePattern(ctx, "view:tenant1:*")
	if err != nil {
		t.Fatalf("DeletePattern failed: %v", err)
	}

	// tenant1 views should be gone
	val, _ := adapter.Get(ctx, "view:tenant1:orders")
	if val != nil {
		t.Fatal("expected view:tenant1:orders to be deleted")
	}
	val, _ = adapter.Get(ctx, "view:tenant1:users")
	if val != nil {
		t.Fatal("expected view:tenant1:users to be deleted")
	}

	// tenant2 and schema should remain
	val, _ = adapter.Get(ctx, "view:tenant2:orders")
	if string(val) != "v3" {
		t.Fatal("expected view:tenant2:orders to remain")
	}
	val, _ = adapter.Get(ctx, "schema:svc1")
	if string(val) != "s1" {
		t.Fatal("expected schema:svc1 to remain")
	}
}

func TestAdapter_ErrorPropagation(t *testing.T) {
	adapter := NewAdapter(&errorCache{}, 5*time.Minute)
	ctx := context.Background()

	_, err := adapter.Get(ctx, "key")
	if err == nil {
		t.Fatal("expected error from Get")
	}

	err = adapter.Set(ctx, "key", []byte("val"), time.Minute)
	if err == nil {
		t.Fatal("expected error from Set")
	}

	err = adapter.Delete(ctx, "key")
	if err == nil {
		t.Fatal("expected error from Delete")
	}

	err = adapter.DeletePattern(ctx, "key:*")
	if err == nil {
		t.Fatal("expected error from DeletePattern")
	}
}

func TestCacheKeyHelpers(t *testing.T) {
	tests := []struct {
		name     string
		fn       func() string
		expected string
	}{
		{
			name:     "ViewCacheKey",
			fn:       func() string { return ViewCacheKey("tenant1", "orders") },
			expected: "view:tenant1:orders",
		},
		{
			name:     "SchemaCacheKey",
			fn:       func() string { return SchemaCacheKey("user-service") },
			expected: "schema:user-service",
		},
		{
			name:     "ServiceCacheKey",
			fn:       func() string { return ServiceCacheKey("order-service") },
			expected: "service:order-service",
		},
		{
			name:     "TenantViewPattern",
			fn:       func() string { return TenantViewPattern("tenant-abc") },
			expected: "view:tenant-abc:*",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.fn()
			if got != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, got)
			}
		})
	}
}
