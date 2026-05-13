package property

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/datahub-federation/datahub-federation/internal/federation/domain"
	"github.com/datahub-federation/datahub-federation/internal/federation/usecase"
	"pgregory.net/rapid"
)

// **Validates: Requirements 3.1, 8.1, 8.2**
//
// Property 8: Service Endpoint Resolution
// For any requested entity that is registered in Service Discovery, the orchestrator
// SHALL identify the correct API Source endpoint and include it in the fetch tasks.
//
// Property 15: Partial Response Completeness
// When some API Sources succeed and others fail, the response SHALL contain all
// successfully fetched data AND an errors array listing each failed source.

// --- Mock implementations for property tests ---

// propMockServiceDiscovery implements usecase.ServiceDiscoveryClient for property tests.
type propMockServiceDiscovery struct {
	// entityToService maps entity name -> ServiceInfo
	entityToService map[string]*usecase.ServiceInfo
	// serviceURLs maps service name -> full URL
	serviceURLs map[string]string
}

func newPropMockServiceDiscovery() *propMockServiceDiscovery {
	return &propMockServiceDiscovery{
		entityToService: make(map[string]*usecase.ServiceInfo),
		serviceURLs:     make(map[string]string),
	}
}

func (m *propMockServiceDiscovery) GetServiceForEntity(_ context.Context, entityName string) (*usecase.ServiceInfo, error) {
	svc, ok := m.entityToService[entityName]
	if !ok {
		return nil, nil
	}
	return svc, nil
}

func (m *propMockServiceDiscovery) ResolveFullURL(_ context.Context, serviceName string) (string, error) {
	url, ok := m.serviceURLs[serviceName]
	if !ok {
		return "", fmt.Errorf("no URL configured for service %q", serviceName)
	}
	return url, nil
}

// propTrackingWorkerPool implements usecase.WorkerPool and tracks dispatched tasks.
type propTrackingWorkerPool struct {
	// dispatchedTasks records all tasks that were dispatched
	dispatchedTasks []domain.FetchTask
	// resultFn generates results for each task
	resultFn func(task domain.FetchTask) domain.FetchResult
}

func newPropTrackingWorkerPool(resultFn func(domain.FetchTask) domain.FetchResult) *propTrackingWorkerPool {
	return &propTrackingWorkerPool{
		dispatchedTasks: nil,
		resultFn:        resultFn,
	}
}

func (m *propTrackingWorkerPool) Dispatch(_ context.Context, tasks []domain.FetchTask) []domain.FetchResult {
	m.dispatchedTasks = append(m.dispatchedTasks, tasks...)
	results := make([]domain.FetchResult, len(tasks))
	for i, task := range tasks {
		results[i] = m.resultFn(task)
	}
	return results
}

// propMockWorkerPoolWithResults implements usecase.WorkerPool with predefined results.
type propMockWorkerPoolWithResults struct {
	results map[string]domain.FetchResult // serviceName -> result
}

func newPropMockWorkerPoolWithResults(results map[string]domain.FetchResult) *propMockWorkerPoolWithResults {
	return &propMockWorkerPoolWithResults{results: results}
}

func (m *propMockWorkerPoolWithResults) Dispatch(_ context.Context, tasks []domain.FetchTask) []domain.FetchResult {
	var results []domain.FetchResult
	for _, task := range tasks {
		if result, ok := m.results[task.ServiceName]; ok {
			results = append(results, result)
		} else {
			results = append(results, domain.FetchResult{
				ServiceName: task.ServiceName,
				Error:       errors.New("no result configured"),
				Duration:    1 * time.Millisecond,
			})
		}
	}
	return results
}

// --- Generators ---

// genOrcServiceName generates a valid service name for orchestration property tests.
func genOrcServiceName(t *rapid.T, label string) string {
	return rapid.StringMatching(`[a-z][a-z0-9\-]{2,15}-service`).Draw(t, label)
}

// genOrcEntityName generates a valid entity name for orchestration property tests.
func genOrcEntityName(t *rapid.T, label string) string {
	return rapid.StringMatching(`[a-z][a-z0-9_]{2,10}`).Draw(t, label)
}

// genOrcBaseURL generates a valid base URL for orchestration property tests.
func genOrcBaseURL(t *rapid.T, label string) string {
	host := rapid.StringMatching(`[a-z]{3,8}`).Draw(t, label+"_host")
	port := rapid.IntRange(80, 9999).Draw(t, label+"_port")
	path := rapid.StringMatching(`/[a-z]{2,6}/v[0-9]`).Draw(t, label+"_path")
	return fmt.Sprintf("https://%s.example.com:%d%s", host, port, path)
}

// serviceConfig holds generated service configuration for property tests.
type serviceConfig struct {
	Name     string
	URL      string
	Entities []string
}

// genOrcServiceConfigs generates a set of unique service configurations with entities.
func genOrcServiceConfigs(t *rapid.T) []serviceConfig {
	numServices := rapid.IntRange(1, 5).Draw(t, "numServices")
	serviceNameSet := make(map[string]bool)
	entityNameSet := make(map[string]bool)
	configs := make([]serviceConfig, 0, numServices)

	for i := 0; i < numServices; i++ {
		// Generate unique service name
		var svcName string
		for {
			svcName = genOrcServiceName(t, fmt.Sprintf("svc_%d", i))
			if !serviceNameSet[svcName] {
				serviceNameSet[svcName] = true
				break
			}
		}

		// Generate unique entities for this service
		numEntities := rapid.IntRange(1, 3).Draw(t, fmt.Sprintf("numEntities_%d", i))
		entities := make([]string, 0, numEntities)
		for j := 0; j < numEntities; j++ {
			for {
				entityName := genOrcEntityName(t, fmt.Sprintf("entity_%d_%d", i, j))
				if !entityNameSet[entityName] {
					entityNameSet[entityName] = true
					entities = append(entities, entityName)
					break
				}
			}
		}

		url := genOrcBaseURL(t, fmt.Sprintf("url_%d", i))
		configs = append(configs, serviceConfig{
			Name:     svcName,
			URL:      url,
			Entities: entities,
		})
	}

	return configs
}

// --- Property 8: Service Endpoint Resolution ---

// TestProperty8_ServiceEndpointResolution verifies that for any requested entity
// registered in Service Discovery, the orchestrator identifies the correct API Source
// endpoint and includes it in the fetch tasks.
func TestProperty8_ServiceEndpointResolution(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate service configurations
		configs := genOrcServiceConfigs(t)

		// Setup mock service discovery
		sd := newPropMockServiceDiscovery()
		for _, cfg := range configs {
			svcInfo := &usecase.ServiceInfo{
				Name:     cfg.Name,
				Entities: cfg.Entities,
			}
			for _, entity := range cfg.Entities {
				sd.entityToService[entity] = svcInfo
			}
			sd.serviceURLs[cfg.Name] = cfg.URL
		}

		// Setup tracking worker pool that returns success for all tasks
		wp := newPropTrackingWorkerPool(func(task domain.FetchTask) domain.FetchResult {
			return domain.FetchResult{
				ServiceName: task.ServiceName,
				Data: map[string]interface{}{
					"placeholder": []interface{}{
						map[string]interface{}{"id": "1"},
					},
				},
				Duration: 1 * time.Millisecond,
			}
		})

		orchestrator := usecase.NewRequestOrchestrator(sd, wp)
		viewConfig := &domain.ViewConfig{
			ID:       "view-prop8",
			TenantID: "tenant-prop8",
			Name:     "test-view",
		}

		// Select a random subset of entities to request
		allEntities := make([]string, 0)
		for _, cfg := range configs {
			allEntities = append(allEntities, cfg.Entities...)
		}
		numRequested := rapid.IntRange(1, len(allEntities)).Draw(t, "numRequested")

		// Pick a random subset by selecting random indices
		selectedSet := make(map[int]bool)
		for len(selectedSet) < numRequested {
			idx := rapid.IntRange(0, len(allEntities)-1).Draw(t, fmt.Sprintf("idx_%d", len(selectedSet)))
			selectedSet[idx] = true
		}
		requestedEntities := make([]string, 0, numRequested)
		for idx := range selectedSet {
			requestedEntities = append(requestedEntities, allEntities[idx])
		}

		// Execute
		result, err := orchestrator.Process(context.Background(), viewConfig, requestedEntities)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Property: The orchestrator SHALL identify exactly the set of services
		// that serve the requested entities — no missing services and no extraneous services.

		// Determine expected services: the set of unique services that serve the requested entities
		expectedServices := make(map[string]string) // serviceName -> URL
		for _, entity := range requestedEntities {
			svcInfo := sd.entityToService[entity]
			if svcInfo != nil {
				expectedServices[svcInfo.Name] = sd.serviceURLs[svcInfo.Name]
			}
		}

		// Verify dispatched tasks match expected services
		dispatchedServiceNames := make(map[string]bool)
		dispatchedServiceURLs := make(map[string]string)
		for _, task := range wp.dispatchedTasks {
			dispatchedServiceNames[task.ServiceName] = true
			dispatchedServiceURLs[task.ServiceName] = task.FullURL
		}

		// No missing services
		for svcName, expectedURL := range expectedServices {
			if !dispatchedServiceNames[svcName] {
				t.Fatalf("expected service %q to be dispatched for requested entities, but it was not. "+
					"Requested entities: %v, dispatched tasks: %v",
					svcName, requestedEntities, wp.dispatchedTasks)
			}
			// Verify correct URL
			if dispatchedServiceURLs[svcName] != expectedURL {
				t.Fatalf("expected service %q to have URL %q, got %q",
					svcName, expectedURL, dispatchedServiceURLs[svcName])
			}
		}

		// No extraneous services
		for svcName := range dispatchedServiceNames {
			if _, expected := expectedServices[svcName]; !expected {
				t.Fatalf("service %q was dispatched but not expected for requested entities %v",
					svcName, requestedEntities)
			}
		}

		// Result should be successful (200) since all services are configured
		if result.StatusCode != 200 {
			t.Fatalf("expected status 200, got %d (errors: %v)", result.StatusCode, result.Errors)
		}
	})
}

// TestProperty8_EntitiesGroupedByService verifies that entities served by the same
// service are grouped into a single fetch task (not dispatched separately).
func TestProperty8_EntitiesGroupedByService(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate service configurations where at least one service has multiple entities
		configs := genOrcServiceConfigs(t)

		// Ensure at least one service has multiple entities for a meaningful test
		hasMultiEntity := false
		for _, cfg := range configs {
			if len(cfg.Entities) > 1 {
				hasMultiEntity = true
				break
			}
		}
		if !hasMultiEntity && len(configs) > 0 {
			// Add an extra entity to the first service
			extraEntity := genOrcEntityName(t, "extra_entity")
			configs[0].Entities = append(configs[0].Entities, extraEntity)
		}

		// Setup mock service discovery
		sd := newPropMockServiceDiscovery()
		for _, cfg := range configs {
			svcInfo := &usecase.ServiceInfo{
				Name:     cfg.Name,
				Entities: cfg.Entities,
			}
			for _, entity := range cfg.Entities {
				sd.entityToService[entity] = svcInfo
			}
			sd.serviceURLs[cfg.Name] = cfg.URL
		}

		// Setup tracking worker pool
		wp := newPropTrackingWorkerPool(func(task domain.FetchTask) domain.FetchResult {
			return domain.FetchResult{
				ServiceName: task.ServiceName,
				Data:        map[string]interface{}{},
				Duration:    1 * time.Millisecond,
			}
		})

		orchestrator := usecase.NewRequestOrchestrator(sd, wp)
		viewConfig := &domain.ViewConfig{
			ID:       "view-prop8-group",
			TenantID: "tenant-prop8",
			Name:     "test-view",
		}

		// Request all entities from all services
		allEntities := make([]string, 0)
		for _, cfg := range configs {
			allEntities = append(allEntities, cfg.Entities...)
		}

		// Execute
		_, err := orchestrator.Process(context.Background(), viewConfig, allEntities)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Property: The number of dispatched tasks SHALL equal the number of unique services
		// (entities from the same service are grouped into one task).
		expectedTaskCount := len(configs)
		actualTaskCount := len(wp.dispatchedTasks)

		if actualTaskCount != expectedTaskCount {
			t.Fatalf("expected %d fetch tasks (one per service), got %d. "+
				"Services: %v, Tasks: %v",
				expectedTaskCount, actualTaskCount, configs, wp.dispatchedTasks)
		}

		// Verify each task corresponds to exactly one service
		taskServiceNames := make(map[string]bool)
		for _, task := range wp.dispatchedTasks {
			if taskServiceNames[task.ServiceName] {
				t.Fatalf("service %q has multiple fetch tasks — entities should be grouped",
					task.ServiceName)
			}
			taskServiceNames[task.ServiceName] = true
		}
	})
}

// --- Property 15: Partial Response Completeness ---

// TestProperty15_PartialResponseCompleteness verifies that when some API Sources
// succeed and others fail, the response contains all successfully fetched data
// AND an errors array listing each failed source.
func TestProperty15_PartialResponseCompleteness(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate service configurations (at least 2 services for partial failure)
		numServices := rapid.IntRange(2, 5).Draw(t, "numServices")
		serviceNameSet := make(map[string]bool)
		entityNameSet := make(map[string]bool)
		configs := make([]serviceConfig, 0, numServices)

		for i := 0; i < numServices; i++ {
			var svcName string
			for {
				svcName = genOrcServiceName(t, fmt.Sprintf("svc_%d", i))
				if !serviceNameSet[svcName] {
					serviceNameSet[svcName] = true
					break
				}
			}

			var entityName string
			for {
				entityName = genOrcEntityName(t, fmt.Sprintf("entity_%d", i))
				if !entityNameSet[entityName] {
					entityNameSet[entityName] = true
					break
				}
			}

			url := genOrcBaseURL(t, fmt.Sprintf("url_%d", i))
			configs = append(configs, serviceConfig{
				Name:     svcName,
				URL:      url,
				Entities: []string{entityName},
			})
		}

		// Decide which services fail: pick numFailing random indices
		numFailing := rapid.IntRange(1, numServices-1).Draw(t, "numFailing")
		failingIndices := make(map[int]bool)
		for len(failingIndices) < numFailing {
			idx := rapid.IntRange(0, numServices-1).Draw(t, fmt.Sprintf("failIdx_%d", len(failingIndices)))
			failingIndices[idx] = true
		}

		// Setup mock service discovery
		sd := newPropMockServiceDiscovery()
		for _, cfg := range configs {
			svcInfo := &usecase.ServiceInfo{
				Name:     cfg.Name,
				Entities: cfg.Entities,
			}
			for _, entity := range cfg.Entities {
				sd.entityToService[entity] = svcInfo
			}
			sd.serviceURLs[cfg.Name] = cfg.URL
		}

		// Setup worker pool with success/failure results
		fetchResults := make(map[string]domain.FetchResult)
		successfulServices := make(map[string]bool)
		failedServices := make(map[string]bool)
		successfulEntities := make(map[string]bool)

		for i, cfg := range configs {
			if failingIndices[i] {
				// This service fails
				errMsg := fmt.Sprintf("connection timeout to %s", cfg.Name)
				fetchResults[cfg.Name] = domain.FetchResult{
					ServiceName: cfg.Name,
					Error:       errors.New(errMsg),
					Duration:    5 * time.Second,
				}
				failedServices[cfg.Name] = true
			} else {
				// This service succeeds
				data := make(map[string]interface{})
				for _, entity := range cfg.Entities {
					numRecords := rapid.IntRange(1, 3).Draw(t, fmt.Sprintf("numRecords_%s", entity))
					records := make([]interface{}, numRecords)
					for r := 0; r < numRecords; r++ {
						records[r] = map[string]interface{}{
							"id":   fmt.Sprintf("%s_%d", entity, r),
							"name": fmt.Sprintf("Record %d", r),
						}
					}
					data[entity] = records
					successfulEntities[entity] = true
				}
				fetchResults[cfg.Name] = domain.FetchResult{
					ServiceName: cfg.Name,
					Data:        data,
					Duration:    3 * time.Millisecond,
				}
				successfulServices[cfg.Name] = true
			}
		}

		wp := newPropMockWorkerPoolWithResults(fetchResults)
		orchestrator := usecase.NewRequestOrchestrator(sd, wp)
		viewConfig := &domain.ViewConfig{
			ID:       "view-prop15",
			TenantID: "tenant-prop15",
			Name:     "test-view",
		}

		// Request all entities
		allEntities := make([]string, 0)
		for _, cfg := range configs {
			allEntities = append(allEntities, cfg.Entities...)
		}

		// Execute
		result, err := orchestrator.Process(context.Background(), viewConfig, allEntities)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Property 15.1: Status code SHALL be 207 (Multi-Status) for partial failure
		if result.StatusCode != 207 {
			t.Fatalf("expected status 207 for partial failure, got %d. "+
				"Successful services: %v, Failed services: %v, Errors: %v",
				result.StatusCode, successfulServices, failedServices, result.Errors)
		}

		// Property 15.2: Response SHALL contain all successfully fetched data
		for entity := range successfulEntities {
			records, ok := result.Data.Entities[entity]
			if !ok {
				t.Fatalf("expected entity %q in response data (from successful service), "+
					"but it was missing. Data entities: %v",
					entity, result.Data.Entities)
			}
			if len(records) == 0 {
				t.Fatalf("expected non-empty records for entity %q from successful service",
					entity)
			}
		}

		// Property 15.3: Response SHALL include an errors array listing each failed source
		if len(result.Errors) == 0 {
			t.Fatalf("expected errors array to be non-empty for partial failure, got empty")
		}

		// Verify each failed service is represented in the errors array
		errorServiceNames := make(map[string]bool)
		for _, procErr := range result.Errors {
			errorServiceNames[procErr.ServiceName] = true
			// Each error must have a non-empty message
			if procErr.Message == "" {
				t.Fatalf("error for service %q has empty message", procErr.ServiceName)
			}
			// Each error must have an error type
			if procErr.ErrorType == "" {
				t.Fatalf("error for service %q has empty error type", procErr.ServiceName)
			}
		}

		for svcName := range failedServices {
			if !errorServiceNames[svcName] {
				t.Fatalf("failed service %q not found in errors array. Errors: %v",
					svcName, result.Errors)
			}
		}

		// Property 15.4: Successful services SHALL NOT appear in the errors array
		for svcName := range successfulServices {
			if errorServiceNames[svcName] {
				t.Fatalf("successful service %q should NOT appear in errors array, but it does",
					svcName)
			}
		}
	})
}

// TestProperty15_AllSucceed_NoErrors verifies that when all services succeed,
// the response has status 200 and no errors.
func TestProperty15_AllSucceed_NoErrors(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate service configurations
		configs := genOrcServiceConfigs(t)

		// Setup mock service discovery
		sd := newPropMockServiceDiscovery()
		for _, cfg := range configs {
			svcInfo := &usecase.ServiceInfo{
				Name:     cfg.Name,
				Entities: cfg.Entities,
			}
			for _, entity := range cfg.Entities {
				sd.entityToService[entity] = svcInfo
			}
			sd.serviceURLs[cfg.Name] = cfg.URL
		}

		// All services succeed
		fetchResults := make(map[string]domain.FetchResult)
		for _, cfg := range configs {
			data := make(map[string]interface{})
			for _, entity := range cfg.Entities {
				data[entity] = []interface{}{
					map[string]interface{}{"id": "1", "name": "test"},
				}
			}
			fetchResults[cfg.Name] = domain.FetchResult{
				ServiceName: cfg.Name,
				Data:        data,
				Duration:    2 * time.Millisecond,
			}
		}

		wp := newPropMockWorkerPoolWithResults(fetchResults)
		orchestrator := usecase.NewRequestOrchestrator(sd, wp)
		viewConfig := &domain.ViewConfig{
			ID:       "view-prop15-ok",
			TenantID: "tenant-prop15",
			Name:     "test-view",
		}

		// Request all entities
		allEntities := make([]string, 0)
		for _, cfg := range configs {
			allEntities = append(allEntities, cfg.Entities...)
		}

		// Execute
		result, err := orchestrator.Process(context.Background(), viewConfig, allEntities)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Property: When all succeed, status SHALL be 200 and errors SHALL be empty
		if result.StatusCode != 200 {
			t.Fatalf("expected status 200 when all services succeed, got %d", result.StatusCode)
		}
		if len(result.Errors) != 0 {
			t.Fatalf("expected no errors when all services succeed, got %v", result.Errors)
		}

		// All entities should be present in the response
		for _, cfg := range configs {
			for _, entity := range cfg.Entities {
				if _, ok := result.Data.Entities[entity]; !ok {
					t.Fatalf("expected entity %q in response data, but it was missing", entity)
				}
			}
		}
	})
}

// TestProperty15_AllFail_502 verifies that when all services fail,
// the response has status 502 and errors for all services.
func TestProperty15_AllFail_502(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Generate service configurations
		configs := genOrcServiceConfigs(t)

		// Setup mock service discovery
		sd := newPropMockServiceDiscovery()
		for _, cfg := range configs {
			svcInfo := &usecase.ServiceInfo{
				Name:     cfg.Name,
				Entities: cfg.Entities,
			}
			for _, entity := range cfg.Entities {
				sd.entityToService[entity] = svcInfo
			}
			sd.serviceURLs[cfg.Name] = cfg.URL
		}

		// All services fail
		fetchResults := make(map[string]domain.FetchResult)
		for _, cfg := range configs {
			fetchResults[cfg.Name] = domain.FetchResult{
				ServiceName: cfg.Name,
				Error:       fmt.Errorf("service %s unavailable", cfg.Name),
				Duration:    5 * time.Second,
			}
		}

		wp := newPropMockWorkerPoolWithResults(fetchResults)
		orchestrator := usecase.NewRequestOrchestrator(sd, wp)
		viewConfig := &domain.ViewConfig{
			ID:       "view-prop15-fail",
			TenantID: "tenant-prop15",
			Name:     "test-view",
		}

		// Request all entities
		allEntities := make([]string, 0)
		for _, cfg := range configs {
			allEntities = append(allEntities, cfg.Entities...)
		}

		// Execute
		result, err := orchestrator.Process(context.Background(), viewConfig, allEntities)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Property: When all fail, status SHALL be 502
		if result.StatusCode != 502 {
			t.Fatalf("expected status 502 when all services fail, got %d", result.StatusCode)
		}

		// Errors array SHALL list all failed services
		if len(result.Errors) == 0 {
			t.Fatalf("expected non-empty errors array when all services fail")
		}

		errorServiceNames := make(map[string]bool)
		for _, procErr := range result.Errors {
			errorServiceNames[procErr.ServiceName] = true
			if procErr.Message == "" {
				t.Fatalf("error for service %q has empty message", procErr.ServiceName)
			}
		}

		for _, cfg := range configs {
			if !errorServiceNames[cfg.Name] {
				t.Fatalf("failed service %q not found in errors array", cfg.Name)
			}
		}
	})
}
