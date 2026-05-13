package datahub

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestRedisCache_ImplementsCache(t *testing.T) {
	// Compile-time check that RedisCache implements Cache
	var _ Cache = (*RedisCache)(nil)
}

func TestNewRedisCache(t *testing.T) {
	client := redis.NewClient(&redis.Options{
		Addr: "localhost:6379",
	})
	cache := NewRedisCache(client)
	if cache == nil {
		t.Fatal("expected non-nil RedisCache")
	}
	if cache.client != client {
		t.Error("expected RedisCache to hold the provided client")
	}
}

// TestRedisCache_Integration tests the RedisCache against a real Redis instance.
// These tests are skipped if Redis is not available.
func TestRedisCache_Integration(t *testing.T) {
	client := redis.NewClient(&redis.Options{
		Addr: "localhost:6379",
	})
	ctx := context.Background()

	// Check if Redis is available
	if err := client.Ping(ctx).Err(); err != nil {
		t.Skipf("Redis not available, skipping integration tests: %v", err)
	}
	defer client.Close()

	cache := NewRedisCache(client)

	// Use a unique prefix to avoid conflicts with other tests
	prefix := "datahub_test_" + time.Now().Format("20060102150405") + "_"

	t.Run("Set and Get", func(t *testing.T) {
		key := prefix + "key1"
		value := []byte("hello world")
		defer client.Del(ctx, key)

		err := cache.Set(ctx, key, value, 10*time.Second)
		if err != nil {
			t.Fatalf("Set failed: %v", err)
		}

		got, err := cache.Get(ctx, key)
		if err != nil {
			t.Fatalf("Get failed: %v", err)
		}
		if string(got) != string(value) {
			t.Errorf("expected %q, got %q", value, got)
		}
	})

	t.Run("Get returns nil on cache miss", func(t *testing.T) {
		key := prefix + "nonexistent"

		got, err := cache.Get(ctx, key)
		if err != nil {
			t.Fatalf("Get failed: %v", err)
		}
		if got != nil {
			t.Errorf("expected nil on cache miss, got %q", got)
		}
	})

	t.Run("Delete removes key", func(t *testing.T) {
		key := prefix + "key2"
		defer client.Del(ctx, key)

		err := cache.Set(ctx, key, []byte("value"), 10*time.Second)
		if err != nil {
			t.Fatalf("Set failed: %v", err)
		}

		err = cache.Delete(ctx, key)
		if err != nil {
			t.Fatalf("Delete failed: %v", err)
		}

		got, err := cache.Get(ctx, key)
		if err != nil {
			t.Fatalf("Get after Delete failed: %v", err)
		}
		if got != nil {
			t.Errorf("expected nil after delete, got %q", got)
		}
	})

	t.Run("DeletePattern removes matching keys", func(t *testing.T) {
		patternPrefix := prefix + "pattern_"
		keys := []string{
			patternPrefix + "a",
			patternPrefix + "b",
			patternPrefix + "c",
		}
		defer func() {
			for _, k := range keys {
				client.Del(ctx, k)
			}
		}()

		for _, k := range keys {
			err := cache.Set(ctx, k, []byte("val"), 10*time.Second)
			if err != nil {
				t.Fatalf("Set %s failed: %v", k, err)
			}
		}

		err := cache.DeletePattern(ctx, patternPrefix+"*")
		if err != nil {
			t.Fatalf("DeletePattern failed: %v", err)
		}

		for _, k := range keys {
			got, err := cache.Get(ctx, k)
			if err != nil {
				t.Fatalf("Get %s failed: %v", k, err)
			}
			if got != nil {
				t.Errorf("expected key %s to be deleted, got %q", k, got)
			}
		}
	})

	t.Run("Set with zero TTL does not expire", func(t *testing.T) {
		key := prefix + "no_ttl"
		defer client.Del(ctx, key)

		err := cache.Set(ctx, key, []byte("persistent"), 0)
		if err != nil {
			t.Fatalf("Set failed: %v", err)
		}

		// Verify the key has no expiration
		ttl := client.TTL(ctx, key).Val()
		if ttl != -1*time.Nanosecond && ttl != -1 {
			// Redis returns -1 for keys with no expiration
			// go-redis returns it as -1ns
			if ttl > 0 {
				t.Errorf("expected no expiration, got TTL %v", ttl)
			}
		}

		got, err := cache.Get(ctx, key)
		if err != nil {
			t.Fatalf("Get failed: %v", err)
		}
		if string(got) != "persistent" {
			t.Errorf("expected %q, got %q", "persistent", got)
		}
	})
}
