package handler

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/federation/domain"
)

// mockAPISourceClient is a test double for port.APISourceClient.
type mockAPISourceClient struct {
	fetchFn func(ctx context.Context, task domain.FetchTask) domain.FetchResult
}

func (m *mockAPISourceClient) Fetch(ctx context.Context, task domain.FetchTask) domain.FetchResult {
	if m.fetchFn != nil {
		return m.fetchFn(ctx, task)
	}
	return domain.FetchResult{
		ServiceName: task.ServiceName,
		Data:        map[string]interface{}{"entity": []interface{}{}},
	}
}

func TestWorkerPool_DispatchEmpty(t *testing.T) {
	client := &mockAPISourceClient{}
	pool := NewWorkerPool(client, DefaultWorkerPoolConfig())

	results := pool.Dispatch(context.Background(), nil)
	if results != nil {
		t.Errorf("expected nil results for empty tasks, got %v", results)
	}
}

func TestWorkerPool_DispatchSingleTask(t *testing.T) {
	client := &mockAPISourceClient{
		fetchFn: func(ctx context.Context, task domain.FetchTask) domain.FetchResult {
			return domain.FetchResult{
				ServiceName: task.ServiceName,
				Data:        map[string]interface{}{"users": []interface{}{map[string]interface{}{"id": "1"}}},
				Duration:    10 * time.Millisecond,
			}
		},
	}

	pool := NewWorkerPool(client, WorkerPoolConfig{PoolSize: 10})

	tasks := []domain.FetchTask{
		{ServiceName: "user-service", FullURL: "http://localhost/graphql", Query: "{ users { id } }"},
	}

	results := pool.Dispatch(context.Background(), tasks)

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].ServiceName != "user-service" {
		t.Errorf("expected service name 'user-service', got %q", results[0].ServiceName)
	}
	if results[0].Error != nil {
		t.Errorf("expected no error, got %v", results[0].Error)
	}
	if results[0].Data == nil {
		t.Error("expected data, got nil")
	}
}

func TestWorkerPool_DispatchMultipleTasks(t *testing.T) {
	client := &mockAPISourceClient{
		fetchFn: func(ctx context.Context, task domain.FetchTask) domain.FetchResult {
			return domain.FetchResult{
				ServiceName: task.ServiceName,
				Data:        map[string]interface{}{task.ServiceName: "data"},
			}
		},
	}

	pool := NewWorkerPool(client, WorkerPoolConfig{PoolSize: 5})

	tasks := []domain.FetchTask{
		{ServiceName: "svc-a", FullURL: "http://a/graphql", Query: "{ a { id } }"},
		{ServiceName: "svc-b", FullURL: "http://b/graphql", Query: "{ b { id } }"},
		{ServiceName: "svc-c", FullURL: "http://c/graphql", Query: "{ c { id } }"},
	}

	results := pool.Dispatch(context.Background(), tasks)

	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}

	// Results should be in the same order as tasks
	for i, task := range tasks {
		if results[i].ServiceName != task.ServiceName {
			t.Errorf("result[%d]: expected service %q, got %q", i, task.ServiceName, results[i].ServiceName)
		}
	}
}

func TestWorkerPool_ConcurrencyLimit(t *testing.T) {
	var maxConcurrent int64
	var currentConcurrent int64

	client := &mockAPISourceClient{
		fetchFn: func(ctx context.Context, task domain.FetchTask) domain.FetchResult {
			current := atomic.AddInt64(&currentConcurrent, 1)
			defer atomic.AddInt64(&currentConcurrent, -1)

			for {
				old := atomic.LoadInt64(&maxConcurrent)
				if current <= old {
					break
				}
				if atomic.CompareAndSwapInt64(&maxConcurrent, old, current) {
					break
				}
			}

			time.Sleep(10 * time.Millisecond)
			return domain.FetchResult{ServiceName: task.ServiceName}
		},
	}

	poolSize := 3
	pool := NewWorkerPool(client, WorkerPoolConfig{PoolSize: poolSize})

	tasks := make([]domain.FetchTask, 10)
	for i := range tasks {
		tasks[i] = domain.FetchTask{ServiceName: "svc", FullURL: "http://svc/graphql"}
	}

	pool.Dispatch(context.Background(), tasks)

	observed := atomic.LoadInt64(&maxConcurrent)
	if observed > int64(poolSize) {
		t.Errorf("max concurrent workers (%d) exceeded pool size (%d)", observed, poolSize)
	}
}

func TestWorkerPool_ContextCancellation(t *testing.T) {
	client := &mockAPISourceClient{
		fetchFn: func(ctx context.Context, task domain.FetchTask) domain.FetchResult {
			select {
			case <-ctx.Done():
				return domain.FetchResult{ServiceName: task.ServiceName, Error: ctx.Err()}
			case <-time.After(5 * time.Second):
				return domain.FetchResult{ServiceName: task.ServiceName}
			}
		},
	}

	pool := NewWorkerPool(client, WorkerPoolConfig{PoolSize: 2})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	tasks := []domain.FetchTask{
		{ServiceName: "svc-1", FullURL: "http://svc/graphql"},
		{ServiceName: "svc-2", FullURL: "http://svc/graphql"},
	}

	results := pool.Dispatch(ctx, tasks)

	for i, result := range results {
		if result.Error == nil {
			t.Errorf("result[%d]: expected error due to cancellation, got nil", i)
		}
	}
}

func TestWorkerPool_ErrorPropagation(t *testing.T) {
	expectedErr := errors.New("fetch failed")

	client := &mockAPISourceClient{
		fetchFn: func(ctx context.Context, task domain.FetchTask) domain.FetchResult {
			if task.ServiceName == "failing-svc" {
				return domain.FetchResult{ServiceName: task.ServiceName, Error: expectedErr}
			}
			return domain.FetchResult{ServiceName: task.ServiceName, Data: map[string]interface{}{}}
		},
	}

	pool := NewWorkerPool(client, WorkerPoolConfig{PoolSize: 5})

	tasks := []domain.FetchTask{
		{ServiceName: "ok-svc", FullURL: "http://ok/graphql"},
		{ServiceName: "failing-svc", FullURL: "http://fail/graphql"},
	}

	results := pool.Dispatch(context.Background(), tasks)

	if results[0].Error != nil {
		t.Errorf("expected no error for ok-svc, got %v", results[0].Error)
	}
	if results[1].Error == nil {
		t.Error("expected error for failing-svc, got nil")
	}
	if results[1].Error.Error() != expectedErr.Error() {
		t.Errorf("expected error %q, got %q", expectedErr, results[1].Error)
	}
}

func TestWorkerPool_DefaultConfig(t *testing.T) {
	cfg := DefaultWorkerPoolConfig()
	if cfg.PoolSize != 100 {
		t.Errorf("expected default pool size 100, got %d", cfg.PoolSize)
	}
}

func TestWorkerPool_PoolSize(t *testing.T) {
	client := &mockAPISourceClient{}
	pool := NewWorkerPool(client, WorkerPoolConfig{PoolSize: 50})

	if pool.PoolSize() != 50 {
		t.Errorf("expected pool size 50, got %d", pool.PoolSize())
	}
}

func TestWorkerPool_ZeroPoolSizeDefaultsTo100(t *testing.T) {
	client := &mockAPISourceClient{}
	pool := NewWorkerPool(client, WorkerPoolConfig{PoolSize: 0})

	if pool.PoolSize() != 100 {
		t.Errorf("expected pool size 100 (default), got %d", pool.PoolSize())
	}
}
