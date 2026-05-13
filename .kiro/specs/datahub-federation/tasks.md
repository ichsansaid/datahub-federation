# Implementation Plan: Datahub Federation

## Overview

Implementasi Datahub Federation dibagi menjadi fase-fase inkremental: dimulai dari foundation (Base Contract Library), lalu Governance Registry (Control Plane), Federation Engine (Data Plane), dan terakhir Governance Dashboard (Frontend). Setiap fase membangun di atas fase sebelumnya, memastikan tidak ada kode orphan.

## Tasks

- [x] 1. Project Setup & Foundation
  - [x] 1.1 Initialize Go module, directory structure, and dependencies
    - Create `go.mod` with module name and Go 1.26+
    - Create directory structure sesuai design: `cmd/`, `pkg/datahub/`, `internal/federation/`, `internal/governance/`, `internal/shared/`, `tests/`
    - Add dependencies: `graphql-go/graphql`, `pgregory.net/rapid`, `lib/pq` atau `pgx`, `go-redis/redis`
    - Create `Makefile` dengan targets: build, test, lint, migrate
    - Create `docker-compose.yml` untuk PostgreSQL + Redis local dev
    - _Requirements: 11.1, 12.1, 12.3_

  - [x] 1.2 Create PostgreSQL migration files
    - Implement `internal/shared/migrations/001_init.sql` dengan semua 9 tabel sesuai design (services, service_paths, service_entities, schema_versions, intra_service_relations, cross_service_relations, tenants, tenant_views, audit_logs, view_entity_references)
    - Include indexes untuk audit_logs
    - _Requirements: 12.1_

- [x] 2. Base Contract Library (`pkg/datahub`)
  - [x] 2.1 Implement entity registration (`registry.go`)
    - Implement `Register(entityName string, structInstance interface{}) error`
    - Parse `datahub` struct tags (`id`, `field`) dan `json` struct tags
    - Use JSON tag name as canonical field identifier, fallback to Go field name
    - Support composite keys (multiple `datahub:"id"` fields)
    - Store entity metadata in internal registry map
    - _Requirements: 11.2, 11.3, 11.10, 11.11, 11.12, 11.13_

  - [x] 2.2 Write property test for struct tag metadata extraction
    - **Property 19: Struct Tag Metadata Extraction**
    - **Validates: Requirements 11.2, 11.10, 11.11, 11.12**

  - [x] 2.3 Implement relation declaration (`relation.go`)
    - Implement `Relate(sourceEntity, sourceField, targetEntity, targetField string) error`
    - Validate both entities are registered and both fields exist at invocation time
    - Return descriptive error if validation fails
    - Store relation declarations in internal list
    - _Requirements: 11.4_

  - [x] 2.4 Write property test for relation declaration validation
    - **Property 20: Relation Declaration Validation**
    - **Validates: Requirements 11.4**

  - [x] 2.5 Implement response struct (`response.go`)
    - Define `Response`, `ResponseError`, `ResponseMetadata` structs with JSON tags
    - Ensure proper serialization/deserialization round-trip
    - _Requirements: 11.1, 11.16_

  - [x] 2.6 Write property test for response struct serialization round-trip
    - **Property 18: Response Struct Serialization Round-Trip**
    - **Validates: Requirements 11.16**

  - [x] 2.7 Implement GraphQL type generation (`graphql.go`)
    - Implement `BuildGraphQLType(entityName string) (*graphql.Object, error)`
    - Use reflection to read `datahub` struct tags from registered entities
    - Map Go types to GraphQL scalar types
    - Auto-detect bundle fields (slice of registered entity) and generate GraphQL List types
    - _Requirements: 11.5, 11.6_

  - [x] 2.8 Write property test for BuildGraphQLType correctness
    - **Property 21: BuildGraphQLType Correctness**
    - **Validates: Requirements 11.5, 11.6**

  - [x] 2.9 Implement pluggable interfaces (`auth.go`, `cache.go`)
    - Define `Authenticator` interface with `Authenticate(r *http.Request) (string, error)`
    - Implement `APIKeyAuthenticator` with configurable header name
    - Define `Cache` interface with `Get`, `Set`, `Delete`, `DeletePattern`
    - _Requirements: 2.1, 2.6, 12.2_

  - [x] 2.10 Implement schema sync function (`sync.go`)
    - Implement `Sync(config SyncConfig) (*SyncResult, error)`
    - Collect all registered entities, field metadata, and declared relations
    - Send POST request to Governance Registry `/sync` endpoint
    - Support multiple services in one sync call
    - Implement exponential backoff retry on failure (configurable max retries)
    - _Requirements: 1.1, 1.7, 11.7_

- [x] 3. Checkpoint - Base Contract Library
  - Ensure all tests pass, ask the user if questions arise.

- [x] 4. Governance Registry — Domain & Use Cases
  - [x] 4.1 Implement Governance domain models (`internal/governance/domain/`)
    - Create `schema_version.go`: SchemaVersion, SchemaMetadata, EntitySchema, FieldSchema, SchemaChange, CompatibilityMode
    - Create `compatibility.go`: Compatibility check logic (BACKWARD, FORWARD, FULL, NONE rules)
    - Create `tenant.go`: Tenant entity with soft-delete support
    - Create `view.go`: TenantView, ResponseTemplate, TemplateNode, JoinKey, TransformMode
    - Create `service.go`: ServiceInfo, ServiceEntity, RelationDecl (intra + cross)
    - _Requirements: 7.2, 7.3, 7.4, 7.5, 7.6, 13.9_

  - [x] 4.2 Write property test for schema compatibility enforcement
    - **Property 3: Schema Compatibility Enforcement**
    - **Validates: Requirements 1.4, 7.2, 7.3, 7.4, 7.5, 7.6**

  - [x] 4.3 Implement Schema Registry use case (`internal/governance/usecase/schema_registry.go`)
    - Implement `Submit(serviceName string, schema SchemaMetadata) (*SchemaVersion, error)`
    - Check idempotence: identical schema returns existing version ID
    - Check compatibility mode before accepting changes
    - Generate change list (diff) between versions
    - Retain at least 10 most recent versions per service
    - _Requirements: 1.2, 1.3, 1.4, 1.5, 7.1, 7.7, 7.9_

  - [x] 4.4 Write property tests for schema sync idempotence and diff completeness
    - **Property 2: Schema Sync Idempotence**
    - **Property 4: Schema Diff Completeness**
    - **Validates: Requirements 1.3, 7.7, 7.8**

  - [x] 4.5 Implement Service Discovery use case (`internal/governance/usecase/service_discovery.go`)
    - Implement `UpsertService(name, path, rootPath string, entities []string) error`
    - Implement `SetBaseURL(serviceName, baseURL string) error`
    - Implement `GetServiceForEntity(entityName string) (*ServiceInfo, error)`
    - Implement `ResolveFullURL(serviceName string) (string, error)` — base URL + root path + service path
    - _Requirements: 1.2, 1.8_

  - [x] 4.6 Implement Tenant Policy Manager use case (`internal/governance/usecase/tenant_policy.go`)
    - Implement CRUD operations: CreateTenant, DeleteTenant (soft-delete if audit logs exist), CreateView, UpdateView, DeleteView, ListTenants, ListViews
    - Validate view name uniqueness within tenant
    - Validate view config references existing entities/fields in Schema Registry
    - Invalidate cache on view update
    - _Requirements: 13.1, 13.2, 13.3, 13.4, 13.5, 13.6, 13.7, 13.8, 13.9_

  - [x] 4.7 Write property tests for view creation validation and tenant soft-delete
    - **Property 23: View Creation Validation**
    - **Property 24: Tenant Soft-Delete Preservation**
    - **Validates: Requirements 13.7, 13.9**

  - [x] 4.8 Implement View Validator use case (`internal/governance/usecase/view_validator.go`)
    - On schema change, validate all existing Tenant_Views referencing affected entities/fields
    - Flag invalid views and generate list of affected views with missing entities/fields
    - _Requirements: 7.11, 7.12_

  - [x] 4.9 Write property test for view impact detection
    - **Property 5: View Impact Detection**
    - **Validates: Requirements 7.11, 7.12**

  - [x] 4.10 Implement Doc Generator use case (`internal/governance/usecase/doc_generator.go`)
    - Generate OpenAPI 3.0 spec per tenant view
    - Include only accessible fields (exclude restricted fields)
    - Include field descriptions, data types, and example values
    - Use `getkin/kin-openapi` library
    - _Requirements: 10.1, 10.3, 10.4, 10.5_

  - [x] 4.11 Write property test for tenant documentation field filtering
    - **Property 17: Tenant Documentation Field Filtering**
    - **Validates: Requirements 10.1, 10.3**

- [ ] 5. Governance Registry — Ports & Adapters
  - [x] 5.1 Define Governance port interfaces (`internal/governance/port/`)
    - Create `inbound.go`: SyncHandler, AdminHandler interfaces
    - Create `outbound.go`: SchemaRepository, TenantRepository, ServiceRepository, CachePort interfaces
    - _Requirements: 1.8, 1.9, 13.1-13.8_

  - [x] 5.2 Implement PostgreSQL repositories (`internal/governance/adapter/postgres/`)
    - Implement `schema_repo.go`: CRUD schema versions, compatibility mode
    - Implement `tenant_repo.go`: CRUD tenants, views, view_entity_references
    - Implement `service_repo.go`: CRUD services, service_paths, service_entities, relations (intra + cross)
    - _Requirements: 12.1_

  - [x] 5.3 Implement Cache adapter (`internal/governance/adapter/cache/`)
    - Implement Redis-based cache adapter using `Cache` interface from `pkg/datahub`
    - Support `DeletePattern` for cache invalidation
    - Invalidate on schema/tenant config updates (< 1 second)
    - _Requirements: 12.2, 12.3, 12.5_

  - [x] 5.4 Implement Sync API HTTP handler (`internal/governance/adapter/http/sync.go`)
    - Handle `POST /sync` endpoint
    - Parse sync request (services, schemas, relations)
    - Validate metadata completeness (reject invalid/incomplete with descriptive error)
    - Orchestrate: upsert service → check compatibility → store schema → store relations
    - Return schema version ID on success
    - _Requirements: 1.1, 1.2, 1.3, 1.4, 1.5, 1.6_

  - [x] 5.5 Write property test for invalid schema rejection
    - **Property 25: Invalid Schema Rejection with Descriptive Error**
    - **Validates: Requirements 1.6**

  - [x] 5.6 Implement Admin API HTTP handlers (`internal/governance/adapter/http/admin.go`)
    - Implement all admin endpoints sesuai design: tenants CRUD, views CRUD, base URL, compatibility mode, cross-service relations
    - _Requirements: 1.8, 1.9, 7.10, 13.1-13.8_

  - [x] 5.7 Implement Governance HTTP routes and server (`internal/governance/adapter/http/routes.go`, `cmd/governance/main.go`)
    - Wire all handlers with routes
    - Create `cmd/governance/main.go` entry point
    - Load config, connect DB, initialize cache, start server
    - _Requirements: 1.8, 13.1_

- [x] 6. Checkpoint - Governance Registry
  - Ensure all tests pass, ask the user if questions arise.

- [x] 7. Federation Engine — Domain & Use Cases
  - [x] 7.1 Implement Federation domain models (`internal/federation/domain/`)
    - Create `tenant.go`: Tenant domain entity
    - Create `view.go`: ViewConfig, TransformMode, ResponseTemplate, TemplateNode, JoinKey
    - Create `schema.go`: EntitySchema, FieldSchema for validation
    - Create `relation.go`: IntraRelation, CrossRelation
    - Create `bundle.go`: BundleResponse, FetchResult
    - _Requirements: 2.3, 3.1, 4.1, 5.1_

  - [x] 7.2 Implement Request Validator use case (`internal/federation/usecase/validate.go`)
    - Validate entities exist in Schema Registry
    - Validate fields exist in entity schema
    - Validate tenant view has access (check restricted fields)
    - Validate GraphQL query syntax
    - All validation before any outbound fetch
    - _Requirements: 14.1, 14.2, 14.3, 14.4, 14.5_

  - [x] 7.3 Write property test for request validation before fetch
    - **Property 22: Request Validation Before Fetch**
    - **Validates: Requirements 14.1, 14.2, 14.3, 14.5**

  - [x] 7.4 Implement Request Orchestrator use case (`internal/federation/usecase/orchestrate.go`)
    - Identify required API Source endpoints from Service Discovery based on requested entities
    - Dispatch concurrent fetch tasks via Worker Pool
    - Aggregate results, handle partial failures (207) and total failures (502)
    - _Requirements: 3.1, 3.2, 3.4, 8.1, 8.2, 8.3, 8.4_

  - [x] 7.5 Write property tests for service endpoint resolution and partial response
    - **Property 8: Service Endpoint Resolution**
    - **Property 15: Partial Response Completeness**
    - **Validates: Requirements 3.1, 8.1, 8.2**

  - [x] 7.6 Implement Dynamic Transformer use case (`internal/federation/usecase/transform.go`)
    - Implement Flatten mode: return bundle as-is (identity transformation)
    - Implement Template mode: recursive nesting based on Response_Template
    - Resolve intra-service relations (including composite keys)
    - Resolve cross-service relations
    - Handle dangling references (include entity without association, log warning)
    - Handle missing entities/fields in template (omit level, log warning)
    - _Requirements: 4.1, 4.2, 4.3, 4.4, 5.1, 5.2, 5.3, 5.4, 5.5_

  - [x] 7.7 Write property tests for transformation
    - **Property 9: Intra-Service Relation Resolution**
    - **Property 10: Cross-Service Relation Resolution**
    - **Property 11: Flatten Transformation Identity**
    - **Property 12: Template Transformation Correctness**
    - **Property 13: Template Graceful Degradation**
    - **Validates: Requirements 4.1, 4.2, 4.3, 4.4, 5.1, 5.2, 5.3, 5.4, 5.5**

  - [x] 7.8 Implement Field Filter use case (`internal/federation/usecase/filter.go`)
    - Remove restricted fields from all levels of nested JSON (including arrays of objects)
    - Produce valid JSON without null placeholders
    - Handle edge case: all fields restricted → return empty data with metadata
    - _Requirements: 6.1, 6.2, 6.3, 6.4, 6.5_

  - [x] 7.9 Write property test for field masking invariant
    - **Property 14: Field Masking Invariant**
    - **Validates: Requirements 6.1, 6.2, 6.3, 6.5**

  - [x] 7.10 Implement Audit Logger use case (`internal/federation/usecase/audit.go`)
    - Async logging via buffered channel (configurable buffer max: 1000)
    - Write audit entry with: tenant ID, view name, entities, timestamp, status, duration
    - Do NOT include response data payload
    - Buffer in memory if storage unavailable, retry on recovery
    - _Requirements: 9.1, 9.2, 9.3, 9.4_

  - [x] 7.11 Write property test for audit log content invariant
    - **Property 16: Audit Log Content Invariant**
    - **Validates: Requirements 9.1, 9.4**

- [x] 8. Federation Engine — Ports & Adapters
  - [x] 8.1 Define Federation port interfaces (`internal/federation/port/`)
    - Create `inbound.go`: RequestHandler interface
    - Create `outbound.go`: ServiceDiscoveryClient, SchemaRegistryClient, TenantPolicyClient, CachePort, AuditStorage, APISourceClient interfaces
    - _Requirements: 2.1, 3.1, 12.2_

  - [x] 8.2 Implement GraphQL client adapter (`internal/federation/adapter/graphql/client.go`)
    - HTTP/2 transport for GraphQL queries to API Sources
    - Configurable per-source timeout
    - Parse bundle responses
    - _Requirements: 3.5_

  - [x] 8.3 Implement Cache adapter (`internal/federation/adapter/cache/adapter.go`)
    - Implement cache-first read pattern: check cache → fallback to PostgreSQL on miss
    - Log warning if cache unavailable
    - _Requirements: 12.2, 12.4, 12.6, 12.7_

  - [x] 8.4 Write property test for cache-first read pattern
    - **Property 26: Cache-First Read Pattern**
    - **Validates: Requirements 12.6**

  - [x] 8.5 Implement PostgreSQL adapter (`internal/federation/adapter/postgres/queries.go`)
    - Read view configs, schema metadata, service info from PostgreSQL
    - Used as fallback when cache misses
    - _Requirements: 12.1, 12.6_

  - [x] 8.6 Implement Auth Middleware (`internal/federation/adapter/http/middleware.go`)
    - Invoke configured Authenticator for every incoming request
    - On success: pass tenant ID to next handler
    - On failure: reject with authenticator's HTTP status and error message
    - Support pluggable replacement at initialization time
    - _Requirements: 2.1, 2.2, 2.4, 2.7_

  - [x] 8.7 Write property test for authentication invariant
    - **Property 6: Authentication Invariant**
    - **Validates: Requirements 2.2, 2.4**

  - [x] 8.8 Implement View Resolver and HTTP handlers (`internal/federation/adapter/http/server.go`, `routes.go`)
    - Resolve Tenant_View from request path/parameters
    - Return 404 for non-existent or unassigned views
    - Wire orchestrator, transformer, filter, audit logger into request pipeline
    - _Requirements: 2.3, 2.5_

  - [x] 8.9 Write property test for view resolution correctness
    - **Property 7: View Resolution Correctness**
    - **Validates: Requirements 2.3, 2.5**

  - [x] 8.10 Implement Worker Pool (`internal/federation/adapter/http/server.go` or separate file)
    - Configurable pool size (default: 100)
    - Support 1000+ concurrent requests
    - Dispatch fetch tasks concurrently
    - Collect results with per-source timeout
    - _Requirements: 3.2, 3.4_

  - [x] 8.11 Implement Federation Engine entry point (`cmd/federation/main.go`)
    - Load config (EngineConfig)
    - Initialize authenticator, cache, worker pool, audit logger
    - Connect to PostgreSQL
    - Wire all components and start HTTP server
    - _Requirements: 2.7, 3.3, 3.4, 12.4_

- [x] 9. Checkpoint - Federation Engine
  - Ensure all tests pass, ask the user if questions arise.

- [x] 10. Schema Sync Integration (End-to-End)
  - [x] 10.1 Implement schema sync round-trip integration
    - Verify `pkg/datahub` → `Sync()` → Governance Registry `/sync` → schema stored correctly
    - Verify idempotent sync (same schema, same version ID)
    - Verify compatibility rejection flow
    - _Requirements: 1.1, 1.2, 1.3, 1.4, 1.5, 11.7_

  - [x] 10.2 Write property test for schema sync round-trip
    - **Property 1: Schema Sync Round-Trip**
    - **Validates: Requirements 1.1, 11.7**

- [x] 11. Governance Dashboard (Next.js Frontend)
  - [x] 11.1 Initialize Next.js project and setup
    - Create `web/` directory with Next.js + TypeScript + App Router
    - Setup `package.json`, `tsconfig.json`, `next.config.js`
    - Create API client library (`web/src/lib/api.ts`) for Governance admin API
    - Define TypeScript types (`web/src/types/`) matching Go domain models
    - Create reusable layout (`web/src/app/layout.tsx`)
    - Ensure dashboard served as part of monorepo alongside Go backend
    - _Requirements: 15.1, 15.9_

  - [x] 11.2 Implement Service Management pages
    - Create pages for CRUD operations on services (name, base URL, compatibility mode)
    - List services, create service, edit base URL, set compatibility mode
    - _Requirements: 15.2_

  - [x] 11.3 Implement Tenant & View Management pages
    - Create pages for CRUD operations on tenants and views
    - Form for response format selection (flatten/template)
    - Response Template editor (visual or JSON)
    - Restricted fields configuration
    - _Requirements: 15.3_

  - [x] 11.4 Implement Cross-Service Relations page
    - Create page for managing cross-service Relation_Mappings
    - Form: source service, source entity, source field → target service, target entity, target field
    - _Requirements: 15.4_

  - [x] 11.5 Implement Schema Versions page
    - Create page for viewing schema versions per service
    - Show change history and compatibility status
    - Display invalid views flagged by schema changes with details about missing entities/fields
    - _Requirements: 15.5, 15.7_

  - [x] 11.6 Implement Audit Log Viewer page
    - Create page for viewing audit logs
    - Filter by tenant, view, date range, and status
    - _Requirements: 15.6_

  - [x] 11.7 Implement Visual Response Template Editor
    - Create visual editor component for Response_Template configuration
    - Support drag-and-drop or tree-based nesting of entities
    - JoinOn key selection UI
    - _Requirements: 15.8_

- [x] 12. Checkpoint - Governance Dashboard
  - Ensure all tests pass, ask the user if questions arise.

- [x] 13. Property-Based Test Generators
  - [x] 13.1 Implement test generators (`tests/property/generators/`)
    - Create `entity_gen.go`: Random entity names, field sets with datahub/json tags, composite keys
    - Create `schema_gen.go`: Random schema metadata, schema pairs with controlled changes
    - Create `bundle_gen.go`: Random bundle responses with entities and relation data
    - Create `template_gen.go`: Random Response Templates with varying depth and join keys
    - Create `response_gen.go`: Random `datahub.Response` instances, arbitrary nested JSON
    - _Requirements: All properties_

- [x] 14. Final Checkpoint
  - Ensure all tests pass, ask the user if questions arise.
  - Verify all 15 requirements are covered by implementation
  - Verify all 26 correctness properties have corresponding property tests

## Notes

- Tasks marked with `*` are optional and can be skipped for faster MVP
- Each task references specific requirements for traceability
- Checkpoints ensure incremental validation
- Property tests validate universal correctness properties (26 total)
- Unit tests validate specific examples and edge cases
- Base Contract Library (`pkg/datahub`) harus selesai duluan karena menjadi dependency untuk Governance Registry dan Federation Engine
- Governance Registry harus selesai sebelum Federation Engine karena Federation Engine bergantung pada data dari Governance
- Dashboard bisa dikerjakan paralel setelah Admin API Governance selesai
