package datahub

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// Cache defines a pluggable caching mechanism for storing schema metadata
// and tenant configurations. Implementations can use Redis, Memcached,
// DragonflyDB, in-memory stores, or any custom caching provider.
//
// Validates: Requirements 12.2, 12.4
type Cache interface {
	// Get retrieves a cached value by key. Returns nil and no error on cache miss.
	Get(ctx context.Context, key string) ([]byte, error)

	// Set stores a value with the given key and TTL. A zero TTL means no expiration.
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error

	// Delete removes a single cached entry by key.
	Delete(ctx context.Context, key string) error

	// DeletePattern removes all cached entries matching the given pattern.
	// Pattern syntax follows Redis KEYS pattern (e.g., "tenant:*").
	DeletePattern(ctx context.Context, pattern string) error
}

// RedisCache implements the Cache interface using Redis.
//
// Validates: Requirement 12.3
type RedisCache struct {
	client *redis.Client
}

// NewRedisCache creates a new RedisCache backed by the given Redis client.
func NewRedisCache(client *redis.Client) *RedisCache {
	return &RedisCache{client: client}
}

// Get retrieves a cached value by key from Redis.
// Returns nil and no error on cache miss (redis.Nil).
func (c *RedisCache) Get(ctx context.Context, key string) ([]byte, error) {
	val, err := c.client.Get(ctx, key).Bytes()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return val, nil
}

// Set stores a value in Redis with the given key and TTL.
// A zero TTL means the key will not expire.
func (c *RedisCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	return c.client.Set(ctx, key, value, ttl).Err()
}

// Delete removes a single cached entry by key from Redis.
func (c *RedisCache) Delete(ctx context.Context, key string) error {
	return c.client.Del(ctx, key).Err()
}

// DeletePattern removes all cached entries matching the given pattern from Redis.
// Uses SCAN to iterate keys matching the pattern and deletes them in batches.
func (c *RedisCache) DeletePattern(ctx context.Context, pattern string) error {
	var cursor uint64
	for {
		keys, nextCursor, err := c.client.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return err
		}
		if len(keys) > 0 {
			if err := c.client.Del(ctx, keys...).Err(); err != nil {
				return err
			}
		}
		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}
	return nil
}
