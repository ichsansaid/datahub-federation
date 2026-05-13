package usecase

import (
	"context"
	"fmt"

	"github.com/datahub-federation/datahub-federation/internal/federation/domain"
)

// ServiceInfo holds information about a registered API source service.
type ServiceInfo struct {
	Name     string
	BaseURL  string
	RootPath string
	Path     string
	Entities []string
}

// ServiceDiscoveryClient defines the interface for resolving which service serves an entity.
type ServiceDiscoveryClient interface {
	GetServiceForEntity(ctx context.Context, entityName string) (*ServiceInfo, error)
	ResolveFullURL(ctx context.Context, serviceName string) (string, error)
}

// WorkerPool defines the interface for dispatching concurrent fetch tasks.
type WorkerPool interface {
	Dispatch(ctx context.Context, tasks []domain.FetchTask) []domain.FetchResult
}

// ProcessResult holds the aggregated result of orchestrating requests to multiple API Sources.
type ProcessResult struct {
	Data       *domain.BundleResponse
	Errors     []ProcessError
	StatusCode int // 200, 207, or 502
}

// ProcessError represents an error from a specific service during orchestration.
type ProcessError struct {
	ServiceName string
	ErrorType   string
	Message     string
}

// RequestOrchestrator identifies required API Source endpoints, dispatches concurrent
// fetch tasks, and aggregates results with proper partial/total failure handling.
type RequestOrchestrator struct {
	serviceDiscovery ServiceDiscoveryClient
	workerPool       WorkerPool
}

// NewRequestOrchestrator creates a new RequestOrchestrator with the given dependencies.
func NewRequestOrchestrator(sd ServiceDiscoveryClient, wp WorkerPool) *RequestOrchestrator {
	return &RequestOrchestrator{
		serviceDiscovery: sd,
		workerPool:       wp,
	}
}

// Process orchestrates data fetching from multiple API Sources for the given requested entities.
//
// Steps:
//  1. For each requested entity, look up which service serves it via ServiceDiscovery
//  2. Group entities by service (one fetch per service)
//  3. Resolve full URLs for each service
//  4. Create FetchTasks and dispatch to WorkerPool concurrently
//  5. Aggregate results into a BundleResponse
//  6. Handle partial failures (207) and total failures (502)
func (o *RequestOrchestrator) Process(
	ctx context.Context,
	viewConfig *domain.ViewConfig,
	requestedEntities []string,
) (*ProcessResult, error) {
	if len(requestedEntities) == 0 {
		return &ProcessResult{
			Data:       &domain.BundleResponse{Entities: make(map[string][]map[string]interface{})},
			StatusCode: 200,
		}, nil
	}

	// Step 1 & 2: Look up services for each entity and group by service
	serviceEntities, discoveryErrors := o.groupEntitiesByService(ctx, requestedEntities)

	// If all entities failed discovery, return 502
	if len(serviceEntities) == 0 && len(discoveryErrors) > 0 {
		return &ProcessResult{
			Data:       &domain.BundleResponse{Entities: make(map[string][]map[string]interface{})},
			Errors:     discoveryErrors,
			StatusCode: 502,
		}, nil
	}

	// Step 3 & 4: Resolve full URLs and create fetch tasks
	tasks, urlErrors := o.buildFetchTasks(ctx, serviceEntities)

	// Combine discovery errors with URL resolution errors
	allErrors := append(discoveryErrors, urlErrors...)

	// If no tasks could be created, return 502
	if len(tasks) == 0 && len(allErrors) > 0 {
		return &ProcessResult{
			Data:       &domain.BundleResponse{Entities: make(map[string][]map[string]interface{})},
			Errors:     allErrors,
			StatusCode: 502,
		}, nil
	}

	// Step 5: Dispatch tasks to worker pool
	results := o.workerPool.Dispatch(ctx, tasks)

	// Step 6: Aggregate results
	return o.aggregateResults(results, allErrors), nil
}

// serviceEntityGroup holds the entities grouped under a single service.
type serviceEntityGroup struct {
	ServiceName string
	Entities    []string
}

// groupEntitiesByService looks up which service serves each entity and groups them.
func (o *RequestOrchestrator) groupEntitiesByService(
	ctx context.Context,
	requestedEntities []string,
) (map[string]*serviceEntityGroup, []ProcessError) {
	groups := make(map[string]*serviceEntityGroup)
	var errors []ProcessError

	for _, entity := range requestedEntities {
		svcInfo, err := o.serviceDiscovery.GetServiceForEntity(ctx, entity)
		if err != nil {
			errors = append(errors, ProcessError{
				ServiceName: "service_discovery",
				ErrorType:   "discovery_error",
				Message:     fmt.Sprintf("failed to resolve service for entity %q: %v", entity, err),
			})
			continue
		}
		if svcInfo == nil {
			errors = append(errors, ProcessError{
				ServiceName: "service_discovery",
				ErrorType:   "entity_not_found",
				Message:     fmt.Sprintf("no service found for entity %q", entity),
			})
			continue
		}

		group, exists := groups[svcInfo.Name]
		if !exists {
			group = &serviceEntityGroup{
				ServiceName: svcInfo.Name,
				Entities:    []string{},
			}
			groups[svcInfo.Name] = group
		}
		group.Entities = append(group.Entities, entity)
	}

	return groups, errors
}

// buildFetchTasks resolves full URLs and creates FetchTask instances for each service group.
func (o *RequestOrchestrator) buildFetchTasks(
	ctx context.Context,
	serviceEntities map[string]*serviceEntityGroup,
) ([]domain.FetchTask, []ProcessError) {
	var tasks []domain.FetchTask
	var errors []ProcessError

	for serviceName, group := range serviceEntities {
		fullURL, err := o.serviceDiscovery.ResolveFullURL(ctx, serviceName)
		if err != nil {
			errors = append(errors, ProcessError{
				ServiceName: serviceName,
				ErrorType:   "url_resolution_error",
				Message:     fmt.Sprintf("failed to resolve URL for service %q: %v", serviceName, err),
			})
			continue
		}

		task := domain.FetchTask{
			ServiceName: serviceName,
			FullURL:     fullURL,
			Query:       buildGraphQLQuery(group.Entities),
			Variables:   make(map[string]interface{}),
		}
		tasks = append(tasks, task)
	}

	return tasks, errors
}

// aggregateResults combines fetch results into a ProcessResult with appropriate status codes.
func (o *RequestOrchestrator) aggregateResults(
	results []domain.FetchResult,
	priorErrors []ProcessError,
) *ProcessResult {
	bundleResponse := &domain.BundleResponse{
		Entities: make(map[string][]map[string]interface{}),
	}

	var fetchErrors []ProcessError
	successCount := 0

	for _, result := range results {
		if result.Error != nil {
			fetchErrors = append(fetchErrors, ProcessError{
				ServiceName: result.ServiceName,
				ErrorType:   "fetch_error",
				Message:     result.Error.Error(),
			})
			continue
		}

		successCount++
		// Merge data from this service into the bundle response
		for entityName, records := range result.Data {
			if recordSlice, ok := toRecordSlice(records); ok {
				bundleResponse.Entities[entityName] = append(
					bundleResponse.Entities[entityName],
					recordSlice...,
				)
			}
		}
	}

	allErrors := append(priorErrors, fetchErrors...)

	// Determine status code
	statusCode := 200
	if len(allErrors) > 0 && successCount > 0 {
		// Partial failure: some succeeded, some failed
		statusCode = 207
	} else if successCount == 0 && len(results) > 0 {
		// Total failure: all fetches failed
		statusCode = 502
	} else if successCount == 0 && len(results) == 0 && len(allErrors) > 0 {
		// No tasks dispatched but had prior errors
		statusCode = 502
	}

	return &ProcessResult{
		Data:       bundleResponse,
		Errors:     allErrors,
		StatusCode: statusCode,
	}
}

// buildGraphQLQuery constructs a simple GraphQL query for the given entities.
func buildGraphQLQuery(entities []string) string {
	if len(entities) == 0 {
		return "{ }"
	}

	query := "{ "
	for i, entity := range entities {
		if i > 0 {
			query += " "
		}
		query += entity + " { __all }"
	}
	query += " }"
	return query
}

// toRecordSlice attempts to convert an interface{} value to a slice of record maps.
func toRecordSlice(v interface{}) ([]map[string]interface{}, bool) {
	switch val := v.(type) {
	case []map[string]interface{}:
		return val, true
	case []interface{}:
		records := make([]map[string]interface{}, 0, len(val))
		for _, item := range val {
			if record, ok := item.(map[string]interface{}); ok {
				records = append(records, record)
			}
		}
		return records, true
	default:
		return nil, false
	}
}
