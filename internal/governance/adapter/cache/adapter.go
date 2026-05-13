package cache

import (
	"context"
	"fmt"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/governance/port"
	"github.com/datahub-federation/datahub-federation/pkg/datahub"
)

// Adapter implements port.CachePort by wrapping a datahub.Cache implementation.
type Adapter struct {
	cache      datahub.Cache
	defaultTTL time.Duration
}

// NewAdapter creates a new cache adapter wrapping the given datahub.Cache.
func NewAdapter(cache datahub.Cache, defaultTTL time.Duration) *Adapter {
	return &Adapter{
		cache:      cache,
		defaultTTL: defaultTTL,
	}
}

// Get retrieves a cached value by key.
func (a *Adapter) Get(ctx context.Context, key string) ([]byte, error) {
	return a.cache.Get(ctx, key)
}

// Set stores a value with the given key and TTL.
// If ttl is zero, the adapter's default TTL is used.
func (a *Adapter) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if ttl == 0 {
		ttl = a.defaultTTL
	}
	return a.cache.Set(ctx, key, value, ttl)
}

// Delete removes a single cached entry by key.
func (a *Adapter) Delete(ctx context.Context, key string) error {
	return a.cache.Delete(ctx, key)
}

// DeletePattern removes all cached entries matching the given pattern.
// Pattern syntax follows Redis KEYS pattern (e.g., "tenant:*").
func (a *Adapter) DeletePattern(ctx context.Context, pattern string) error {
	return a.cache.DeletePattern(ctx, pattern)
}

// Compile-time check that Adapter implements port.CachePort.
var _ port.CachePort = (*Adapter)(nil)

// --- Cache Key Helpers ---

// ViewCacheKey returns the cache key for a tenant view configuration.
func ViewCacheKey(tenantID, viewName string) string {
	return fmt.Sprintf("view:%s:%s", tenantID, viewName)
}

// SchemaCacheKey returns the cache key for a service's schema.
func SchemaCacheKey(serviceName string) string {
	return fmt.Sprintf("schema:%s", serviceName)
}

// ServiceCacheKey returns the cache key for a service's info.
func ServiceCacheKey(serviceName string) string {
	return fmt.Sprintf("service:%s", serviceName)
}

// TenantViewPattern returns the cache pattern for all views of a tenant.
func TenantViewPattern(tenantID string) string {
	return fmt.Sprintf("view:%s:*", tenantID)
}
