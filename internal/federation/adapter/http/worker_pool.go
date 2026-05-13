package handler

import (
	"context"
	"sync"

	"github.com/datahub-federation/datahub-federation/internal/federation/domain"
	"github.com/datahub-federation/datahub-federation/internal/federation/port"
)

// WorkerPoolConfig holds configuration for the worker pool.
type WorkerPoolConfig struct {
	// PoolSize is the maximum number of concurrent workers. Default: 100.
	PoolSize int
}

// DefaultWorkerPoolConfig returns a WorkerPoolConfig with sensible defaults.
func DefaultWorkerPoolConfig() WorkerPoolConfig {
	return WorkerPoolConfig{
		PoolSize: 100,
	}
}

// WorkerPool dispatches concurrent fetch tasks to API Sources.
// It uses a semaphore pattern to limit concurrency while supporting 1000+ concurrent requests.
type WorkerPool struct {
	client   port.APISourceClient
	poolSize int
	sem      chan struct{}
}

// Compile-time check that WorkerPool implements port.WorkerPool.
var _ port.WorkerPool = (*WorkerPool)(nil)

// NewWorkerPool creates a new WorkerPool with the given API source client and configuration.
func NewWorkerPool(client port.APISourceClient, config WorkerPoolConfig) *WorkerPool {
	if config.PoolSize <= 0 {
		config.PoolSize = 100
	}

	return &WorkerPool{
		client:   client,
		poolSize: config.PoolSize,
		sem:      make(chan struct{}, config.PoolSize),
	}
}

// Dispatch executes all fetch tasks concurrently, respecting the pool size limit.
// It collects results with per-source timeout (handled by the context).
// Results are returned in the same order as the input tasks.
func (wp *WorkerPool) Dispatch(ctx context.Context, tasks []domain.FetchTask) []domain.FetchResult {
	if len(tasks) == 0 {
		return nil
	}

	results := make([]domain.FetchResult, len(tasks))
	var wg sync.WaitGroup

	for i, task := range tasks {
		wg.Add(1)

		go func(idx int, t domain.FetchTask) {
			defer wg.Done()

			// Acquire semaphore slot
			select {
			case wp.sem <- struct{}{}:
				defer func() { <-wp.sem }()
			case <-ctx.Done():
				results[idx] = domain.FetchResult{
					ServiceName: t.ServiceName,
					Error:       ctx.Err(),
				}
				return
			}

			// Check context before executing
			if ctx.Err() != nil {
				results[idx] = domain.FetchResult{
					ServiceName: t.ServiceName,
					Error:       ctx.Err(),
				}
				return
			}

			// Execute fetch
			results[idx] = wp.client.Fetch(ctx, t)
		}(i, task)
	}

	wg.Wait()
	return results
}

// PoolSize returns the configured pool size.
func (wp *WorkerPool) PoolSize() int {
	return wp.poolSize
}

// ActiveWorkers returns the number of currently active workers.
func (wp *WorkerPool) ActiveWorkers() int {
	return len(wp.sem)
}
