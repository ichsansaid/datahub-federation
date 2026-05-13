package cache

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/federation/port"
	"github.com/datahub-federation/datahub-federation/pkg/datahub"
)

// Adapter implements port.CachePort by wrapping a datahub.Cache implementation.
// It provides a cache-first read pattern with fallback logging when cache is unavailable.
type Adapter struct {
	cache      datahub.Cache
	defaultTTL time.Duration
	logger     *log.Logger
}

// Compile-time check that Adapter implements port.CachePort.
var _ port.CachePort = (*Adapter)(nil)

// NewAdapter creates a new cache adapter wrapping the given datahub.Cache.
// If logger is nil, a default logger is used.
func NewAdapter(cache datahub.Cache, defaultTTL time.Duration, logger *log.Logger) *Adapter {
	if logger == nil {
		logger = log.Default()
	}
	return &Adapter{
		cache:      cache,
		defaultTTL: defaultTTL,
		logger:     logger,
	}
}

// Get retrieves a cached value by key.
// Returns nil and no error on cache miss.
// Logs a warning if the cache is unavailable.
func (a *Adapter) Get(ctx context.Context, key string) ([]byte, error) {
	if a.cache == nil {
		a.logger.Printf("[WARN] cache unavailable: cannot get key %q", key)
		return nil, nil
	}

	val, err := a.cache.Get(ctx, key)
	if err != nil {
		a.logger.Printf("[WARN] cache get error for key %q: %v", key, err)
		return nil, nil // Treat cache errors as misses
	}

	return val, nil
}

// Set stores a value with the given key and TTL.
// If ttl is zero, the adapter's default TTL is used.
// Logs a warning if the cache is unavailable.
func (a *Adapter) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if a.cache == nil {
		a.logger.Printf("[WARN] cache unavailable: cannot set key %q", key)
		return nil
	}

	if ttl == 0 {
		ttl = a.defaultTTL
	}

	if err := a.cache.Set(ctx, key, value, ttl); err != nil {
		a.logger.Printf("[WARN] cache set error for key %q: %v", key, err)
		return err
	}

	return nil
}

// Delete removes a single cached entry by key.
// Logs a warning if the cache is unavailable.
func (a *Adapter) Delete(ctx context.Context, key string) error {
	if a.cache == nil {
		a.logger.Printf("[WARN] cache unavailable: cannot delete key %q", key)
		return nil
	}

	if err := a.cache.Delete(ctx, key); err != nil {
		a.logger.Printf("[WARN] cache delete error for key %q: %v", key, err)
		return err
	}

	return nil
}

// DeletePattern removes all cached entries matching the given pattern.
// Logs a warning if the cache is unavailable.
func (a *Adapter) DeletePattern(ctx context.Context, pattern string) error {
	if a.cache == nil {
		a.logger.Printf("[WARN] cache unavailable: cannot delete pattern %q", pattern)
		return nil
	}

	if err := a.cache.DeletePattern(ctx, pattern); err != nil {
		a.logger.Printf("[WARN] cache delete pattern error for %q: %v", pattern, err)
		return err
	}

	return nil
}

// --- Cache Key Helpers ---

// ViewCacheKey returns the cache key for a tenant view configuration.
func ViewCacheKey(tenantID, viewName string) string {
	return fmt.Sprintf("federation:view:%s:%s", tenantID, viewName)
}

// SchemaCacheKey returns the cache key for an entity schema.
func SchemaCacheKey(entityName string) string {
	return fmt.Sprintf("federation:schema:%s", entityName)
}

// ServiceCacheKey returns the cache key for a service's info.
func ServiceCacheKey(serviceName string) string {
	return fmt.Sprintf("federation:service:%s", serviceName)
}

// TenantCacheKey returns the cache key for a tenant by API key.
func TenantCacheKey(apiKey string) string {
	return fmt.Sprintf("federation:tenant:apikey:%s", apiKey)
}
