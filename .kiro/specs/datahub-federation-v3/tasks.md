# Implementation Plan: Datahub Federation v3

## Overview

This plan implements Iteration 3 of Datahub Federation, covering three main features: (1) Entity LOV endpoint + cascading dropdowns on the Create Relation form, (2) Views List page with cross-tenant visibility and filters, and (3) API Playground with proxy handler, code editor, result viewer, and query history. Implementation uses Go (backend, Gin framework) and TypeScript/Next.js (frontend).

## Tasks

- [x] 1. Phase 1: Entity LOV Backend
  - [x] 1.1 Implement GET /admin/services/:serviceName/entities handler
    - Add `HandleListServiceEntities` method to `AdminHandler` in `internal/governance/adapter/http/admin.go`
    - Extract entities from latest schema version's `SchemaMetadata.Entities`
    - Create `entityResponse` and `fieldResponse` structs with JSON tags (name, type, is_id)
    - Return JSend success with `{entities: [...]}` on success
    - Return JSend fail 404 if service not found or has no schema versions
    - Sort entities alphabetically by name before returning
    - _Requirements: 1.1, 1.2, 1.3, 1.4, 1.5_

  - [x] 1.2 Add `GetLatestVersion` method to SchemaRegistry use case
    - Add `GetLatestVersion(ctx context.Context, serviceName string) (*domain.SchemaVersion, error)` to `internal/governance/usecase/schema_registry.go`
    - Query `schema_versions` table filtered by service name, ordered by version DESC, LIMIT 1
    - Return nil (not error) if no versions exist for the service
    - _Requirements: 1.3_

  - [x] 1.3 Register entity LOV route in routes.go
    - Add `protected.GET("/services/:serviceName/entities", RequirePermission(domain.PermManageRelations), adminHandler.HandleListServiceEntities)` to `internal/governance/adapter/http/routes.go`
    - _Requirements: 1.1_

  - [x] 1.4 Write property tests for Entity LOV
    - [x] 1.4.1 Property 1: Entity Extraction Completeness
      - **Property 1: Entity Extraction Completeness**
      - **Validates: Requirements 1.2**
      - For any service with valid schema metadata, response includes every entity with complete fields (name, type, is_id)
      - Test file: `tests/property/entity_lov_property_test.go`
      - Use `pgregory.net/rapid` with `SchemaMetadataGen()` generator

    - [x] 1.4.2 Property 2: Latest Version Extraction
      - **Property 2: Latest Version Extraction**
      - **Validates: Requirements 1.3**
      - For any service with multiple schema versions, entities come exclusively from the highest version number
      - Test file: `tests/property/entity_lov_property_test.go`
      - Use `SchemaVersionGen()` generator with multiple versions

    - [x] 1.4.3 Property 5: Entity Names Sorted Alphabetically
      - **Property 5: Entity Names Sorted Alphabetically**
      - **Validates: Requirements 2.9**
      - For any list of entities returned, they are ordered alphabetically by name
      - Test file: `tests/property/entity_lov_property_test.go`

  - [x] 1.5 Write unit tests for Entity LOV handler
    - Test service not found → 404 JSend fail
    - Test service with no schema versions → 404 JSend fail
    - Test successful extraction with multiple entities and fields
    - Test file: `internal/governance/adapter/http/admin_entity_test.go`
    - _Requirements: 1.4, 1.5_

- [x] 2. Phase 2: Entity LOV Frontend (Cascading Dropdowns)
  - [x] 2.1 Create entities feature domain and repository
    - Create `web/src/features/entities/domain/entity.entity.ts` with `EntityField` and `ServiceEntity` interfaces
    - Create `web/src/features/entities/domain/entity.repository.ts` with `EntityRepository` interface
    - Create `web/src/features/entities/data/entity.repository-impl.ts` calling `GET /admin/services/:serviceName/entities`
    - _Requirements: 2.1_

  - [x] 2.2 Create `useServiceEntities` hook
    - Create `web/src/features/entities/hooks/use-service-entities.ts`
    - Accept `serviceName: string | null`, fetch entities when serviceName changes
    - Return `{ entities, loading, error, retry }` state
    - Sort entities alphabetically by name
    - Reset entities to empty when serviceName is null
    - _Requirements: 2.1, 2.5, 2.6, 2.9_

  - [x] 2.3 Update Create Relation form with cascading dropdowns
    - Update `web/src/app/(auth)/relations/page.tsx` Create Modal section
    - Replace free text Entity/Field inputs with dropdown `<Select>` components
    - Source side: service dropdown → entity dropdown → field dropdown
    - Target side: service dropdown → entity dropdown → field dropdown
    - Show loading indicator on Entity dropdown while fetching
    - Show error message with retry on fetch failure
    - Display field names with type info (e.g., "customer_id (string)")
    - _Requirements: 2.1, 2.2, 2.3, 2.4, 2.5, 2.6, 2.10_

  - [x] 2.4 Implement cascading reset behavior
    - When service changes → reset entity and field dropdowns, fetch new entities
    - When entity changes → reset field dropdown, populate with selected entity's fields
    - _Requirements: 2.7, 2.8_

  - [x] 2.5 Write property tests for cascading dropdown logic
    - [x] 2.5.1 Property 3: Cascading Field Population
      - **Property 3: Cascading Field Population**
      - **Validates: Requirements 2.2, 2.4, 2.10**
      - For any entity selected, Field dropdown contains exactly that entity's fields with name and type
      - Test file: `web/__tests__/property/entity-lov.property.test.ts`
      - Use `fast-check` with `serviceEntityArb` generator

    - [x] 2.5.2 Property 4: Cascading Reset on Selection Change
      - **Property 4: Cascading Reset on Selection Change**
      - **Validates: Requirements 2.7, 2.8**
      - For any service change, entity and field reset; for any entity change, field resets
      - Test file: `web/__tests__/property/entity-lov.property.test.ts`

- [x] 3. Checkpoint — Phase 1 & 2 validation
  - Ensure all tests pass, ask the user if questions arise.

- [x] 4. Phase 3: Views List Backend
  - [x] 4.1 Implement `ListAllViewsPaginated` repository method
    - Add method to `internal/governance/adapter/postgres/tenant_repo.go`
    - SQL: JOIN `tenant_views` with `tenants` to get `tenant_name`
    - Support dynamic WHERE clauses: tenant filter (ILIKE name OR exact ID), status filter (is_valid), search filter (name ILIKE)
    - Apply AND logic for multiple filters
    - Return paginated results with total count
    - _Requirements: 3.1, 3.3, 3.4, 3.5, 3.6_

  - [x] 4.2 Add `ListAllViews` use case method
    - Add `ListAllViews(ctx, filter, params)` to `internal/governance/usecase/tenant_policy.go`
    - Define `ViewListFilter` struct (Tenant, Status, Search)
    - Define `ViewListItem` struct with all required fields
    - Delegate to `TenantRepo.ListAllViewsPaginated`
    - _Requirements: 3.1, 3.2_

  - [x] 4.3 Implement GET /admin/views handler
    - Add `HandleListAllViews` method to `AdminHandler` in `internal/governance/adapter/http/admin.go`
    - Parse query params: tenant, status, search, limit, offset
    - Validate pagination params using existing `domain.ParsePagination`
    - Return JSend success with `{views: [...], pagination: {...}}`
    - Return empty array (not null) when no views match
    - _Requirements: 3.1, 3.2, 3.3, 3.4, 3.5, 3.6_

  - [x] 4.4 Register views list route in routes.go
    - Add `protected.GET("/views", RequirePermission(domain.PermManageViews), adminHandler.HandleListAllViews)` to `internal/governance/adapter/http/routes.go`
    - _Requirements: 3.1_

  - [x] 4.5 Write property tests for Views List
    - [x] 4.5.1 Property 7: Views Tenant Filter Correctness
      - **Property 7: Views Tenant Filter Correctness**
      - **Validates: Requirements 3.3**
      - For any tenant filter, results contain only views matching that tenant name or ID
      - Test file: `tests/property/views_list_property_test.go`
      - Use `ViewListItemGen()` and `ViewListFilterGen()` generators

    - [x] 4.5.2 Property 8: Views Status Filter Correctness
      - **Property 8: Views Status Filter Correctness**
      - **Validates: Requirements 3.4**
      - For any status filter ("valid"/"invalid"), results contain only views with matching is_valid
      - Test file: `tests/property/views_list_property_test.go`

    - [x] 4.5.3 Property 9: Views Search Filter Correctness
      - **Property 9: Views Search Filter Correctness**
      - **Validates: Requirements 3.5**
      - For any search string, results contain only views whose name contains the search (case-insensitive)
      - Test file: `tests/property/views_list_property_test.go`

    - [x] 4.5.4 Property 10: Views Filter Composition (AND Logic)
      - **Property 10: Views Filter Composition (AND Logic)**
      - **Validates: Requirements 3.6**
      - For any multi-filter combination, result equals intersection of individual filters
      - Test file: `tests/property/views_list_property_test.go`

  - [x] 4.6 Write unit tests for Views List handler
    - Test no filters → returns all views paginated
    - Test single filter (tenant, status, search) → correct filtering
    - Test multiple filters → AND logic applied
    - Test empty results → returns empty array with pagination
    - Test file: `internal/governance/adapter/http/admin_views_test.go`
    - _Requirements: 3.1, 3.2, 3.3, 3.4, 3.5, 3.6_

- [x] 5. Phase 4: Views List Frontend
  - [x] 5.1 Create views feature domain and repository
    - Create `web/src/features/views/domain/view.entity.ts` with `ViewListItem` and `ViewListFilter` interfaces
    - Create `web/src/features/views/domain/view.repository.ts` with `ViewRepository` interface
    - Create `web/src/features/views/data/view.repository-impl.ts` calling `GET /admin/views` with query params
    - _Requirements: 4.1_

  - [x] 5.2 Create `useViewsList` hook
    - Create `web/src/features/views/hooks/use-views-list.ts`
    - Accept filter and pagination params, fetch views on param change
    - Return `{ views, pagination, loading, error, retry }` state
    - _Requirements: 4.1, 4.4_

  - [x] 5.3 Create Views List page
    - Create `web/src/app/(auth)/views/page.tsx`
    - Display table with columns: Tenant Name, View Name, Response Format, Restricted Fields (count), Status (badge), Created At
    - Status badge: green "Valid" for is_valid=true, red "Invalid" for is_valid=false
    - Show loading skeleton while fetching
    - Show error toast + empty state with retry on failure
    - _Requirements: 4.1, 4.2, 4.7, 4.8, 4.9_

  - [x] 5.4 Implement filter bar on Views List page
    - Add tenant filter dropdown (populated from existing tenants list)
    - Add status filter select (All / Valid / Invalid)
    - Add search input for view name
    - On filter change → call API with updated query params
    - _Requirements: 4.3, 4.4_

  - [x] 5.5 Add pagination to Views List page
    - Integrate existing `Pagination` component
    - Support configurable page size (10, 20, 50)
    - Sync pagination state with URL query params
    - _Requirements: 4.5_

  - [x] 5.6 Implement row click navigation
    - When user clicks a view row → navigate to tenant detail page showing that view
    - _Requirements: 4.6_

  - [x] 5.7 Add Views List to sidebar navigation
    - Add "Views" navigation item to the auth layout sidebar
    - _Requirements: 4.1_

  - [x] 5.8 Write property test for Views List response completeness
    - **Property 6: Views List Response Completeness**
    - **Validates: Requirements 3.2**
    - For any view item, all required fields are present and correctly typed
    - Test file: `web/__tests__/property/views-list.property.test.ts`
    - Use `fast-check` with `ViewListItem` arbitrary

- [x] 6. Checkpoint — Phase 3 & 4 validation
  - Ensure all tests pass, ask the user if questions arise.

- [x] 7. Phase 5: API Playground Backend
  - [x] 7.1 Create PlaygroundHandler struct and constructor
    - Create `internal/governance/adapter/http/playground_handler.go`
    - Define `PlaygroundHandler` struct with dependencies: `TenantPolicyManager`, `ServiceRepo`, `http.Client` (30s timeout), `fedEngineURL` string
    - Define `playgroundRequest` struct (tenant_id, view_name, service_name, query, entities)
    - Define `playgroundResponse` struct (body, status_code, response_time_ms, error)
    - Implement `NewPlaygroundHandler` constructor
    - _Requirements: 5.1, 5.7_

  - [x] 7.2 Implement HandlePlaygroundQuery with mode detection
    - Parse JSON request body, validate `query` is non-empty
    - Detect mode: if `tenant_id` + `view_name` → federation mode; if `service_name` → direct mode
    - Return 400 JSend fail if neither mode is satisfied
    - Return 400 JSend fail if query is empty
    - _Requirements: 5.1, 5.2, 5.3_

  - [x] 7.3 Implement executeFederationQuery
    - Lookup tenant by ID to get API key
    - Build Federation Engine URL: `{fedEngineURL}/v1/data/{viewName}?entity=X&entity=Y`
    - Forward request with `X-API-Key` header
    - Measure response time using `time.Now()` before/after
    - Return `playgroundResponse` with body, status, timing
    - Handle not-found (tenant) → return error with "not found" message
    - Handle timeout → return error with "timeout" message
    - _Requirements: 5.2, 5.4, 5.5, 5.6, 5.7_

  - [x] 7.4 Implement executeDirectQuery
    - Lookup service by name to get `base_url`
    - Build service GraphQL URL: `{base_url}/graphql`
    - Forward GraphQL query as POST body `{"query": "..."}`
    - Measure response time
    - Return `playgroundResponse` with body, status, timing
    - Handle not-found (service) → return error with "not found" message
    - Handle timeout → return error with "timeout" message
    - _Requirements: 5.3, 5.4, 5.5, 5.6, 5.7_

  - [x] 7.5 Register playground route in routes.go
    - Add `protected.POST("/playground/query", RequirePermission(domain.PermViewAudit), playgroundHandler.HandlePlaygroundQuery)` to routes
    - Wire `PlaygroundHandler` in the router constructor (add parameter)
    - _Requirements: 5.1_

  - [x] 7.6 Write property tests for Playground proxy
    - [x] 7.6.1 Property 11: Playground Federation Mode Routing
      - **Property 11: Playground Federation Mode Routing**
      - **Validates: Requirements 5.2**
      - For any valid tenant_id + view_name, proxy constructs correct Federation Engine URL with API key header
      - Test file: `tests/property/playground_property_test.go`

    - [x] 7.6.2 Property 12: Playground Direct Service Mode Routing
      - **Property 12: Playground Direct Service Mode Routing**
      - **Validates: Requirements 5.3**
      - For any valid service_name, proxy constructs POST to `{base_url}/graphql`
      - Test file: `tests/property/playground_property_test.go`

    - [x] 7.6.3 Property 13: Playground Response Metadata Completeness
      - **Property 13: Playground Response Metadata Completeness**
      - **Validates: Requirements 5.4**
      - For any proxy execution, response includes body, status_code, response_time_ms, and error field
      - Test file: `tests/property/playground_property_test.go`

    - [x] 7.6.4 Property 14: Playground Error Passthrough
      - **Property 14: Playground Error Passthrough**
      - **Validates: Requirements 5.6**
      - For any error from target, proxy includes original status code and error details unmodified
      - Test file: `tests/property/playground_property_test.go`

  - [x] 7.7 Write unit tests for Playground handler
    - Test missing query → 400
    - Test invalid mode (no tenant_id/view_name and no service_name) → 400
    - Test tenant not found → 404
    - Test service not found → 404
    - Test timeout → 504
    - Test successful federation query → 200 with result
    - Test successful direct query → 200 with result
    - Test file: `internal/governance/adapter/http/playground_handler_test.go`
    - _Requirements: 5.1, 5.2, 5.3, 5.4, 5.5, 5.6, 5.7_

- [x] 8. Phase 6: API Playground Frontend
  - [x] 8.1 Create playground feature domain and repository
    - Create `web/src/features/playground/domain/playground.entity.ts` with `PlaygroundMode`, `PlaygroundRequest`, `PlaygroundResult`, `QueryHistoryEntry` types
    - Create `web/src/features/playground/domain/playground.repository.ts` with `PlaygroundRepository` interface
    - Create `web/src/features/playground/data/playground.repository-impl.ts` calling `POST /admin/playground/query`
    - _Requirements: 6.1_

  - [x] 8.2 Implement query history localStorage utility
    - Create `web/src/features/playground/lib/query-history.ts`
    - Implement `getQueryHistory()`: read from localStorage, parse JSON, return array
    - Implement `addToHistory(entry)`: prepend to list, cap at 20 items, save to localStorage
    - Implement `clearHistory()`: remove key from localStorage
    - Use storage key `"playground_query_history"` and max 20 entries
    - _Requirements: 7.1, 7.4, 7.5_

  - [x] 8.3 Create `usePlayground` hook
    - Create `web/src/features/playground/hooks/use-playground.ts`
    - Manage state: mode, query, result, loading, error, history
    - Implement `executeQuery()`: call repository, measure time, update result, add to history
    - Implement `clearResult()`: reset query editor and result panel
    - Implement `loadFromHistory(entry)`: populate editor and selectors from history entry
    - Disable execute while loading to prevent duplicate submissions
    - _Requirements: 6.6, 6.10, 6.11, 7.3_

  - [x] 8.4 Create API Playground page with mode tabs
    - Create `web/src/app/(auth)/playground/page.tsx`
    - Implement mode tabs: "Federation Query" and "Direct Service"
    - Federation mode: show tenant dropdown + view dropdown (filtered by selected tenant)
    - Direct mode: show service dropdown
    - Provide default placeholder query template based on selected mode
    - _Requirements: 6.1, 6.2, 6.3, 6.4, 6.12_

  - [x] 8.5 Integrate code editor for query input
    - Add Monaco Editor (or textarea with syntax highlighting) for GraphQL query input
    - Configure for GraphQL language mode
    - Wire to playground hook's query state
    - Add "Execute" button that triggers query execution
    - Add "Clear" button that resets editor and results
    - _Requirements: 6.5, 6.6, 6.11_

  - [x] 8.6 Implement result viewer panel
    - Display query result as formatted JSON with syntax highlighting
    - Show execution metadata: HTTP status code (color-coded), response time (ms), response size (bytes)
    - Show error details in distinct red error panel when query returns error
    - Show loading indicator on Execute button during execution
    - _Requirements: 6.7, 6.8, 6.9, 6.10_

  - [x] 8.7 Implement query history panel
    - Display history list showing: query text (truncated 80 chars), mode, target, timestamp, status code
    - On history entry click → populate editor with stored query, set mode and target selections
    - Add "Clear History" button to remove all entries
    - _Requirements: 7.2, 7.3, 7.4_

  - [x] 8.8 Add API Playground to sidebar navigation
    - Add "Playground" navigation item to the auth layout sidebar
    - _Requirements: 6.1_

  - [x] 8.9 Write property tests for query history
    - [x] 8.9.1 Property 15: Query History Prepend and Cap
      - **Property 15: Query History Prepend and Cap**
      - **Validates: Requirements 7.1, 7.5**
      - For any history state (0-25 entries) and new execution, new entry is prepended and list capped at 20
      - Test file: `web/__tests__/property/playground-history.property.test.ts`
      - Use `fast-check` with `queryHistoryEntryArb` generator

    - [x] 8.9.2 Property 16: Query History Entry Display Completeness
      - **Property 16: Query History Entry Display Completeness**
      - **Validates: Requirements 7.2**
      - For any history entry, display includes query (truncated 80 chars), mode, target, timestamp, status
      - Test file: `web/__tests__/property/playground-history.property.test.ts`

- [x] 9. Final Checkpoint — Full integration validation
  - Ensure all tests pass, ask the user if questions arise.
  - Verify Entity LOV: select service → entities populate → select entity → fields populate
  - Verify Views List: filters work, pagination works, row click navigates
  - Verify Playground: federation mode query, direct mode query, history saves and restores

## Notes

- Tasks marked with `*` are optional and can be skipped for faster MVP
- Each task references specific requirements for traceability
- Checkpoints ensure incremental validation between phases
- Property tests validate universal correctness properties using `pgregory.net/rapid` (Go) and `fast-check` (TypeScript)
- No database migrations required — all data already exists in `schema_versions.schema_metadata`, `tenant_views`, `tenants`, and `services` tables
- Query history stored in browser localStorage (no server-side persistence needed)
- Playground proxy uses 30-second timeout to prevent long-running queries from blocking the server
- Monaco Editor provides built-in GraphQL syntax highlighting for the code editor
