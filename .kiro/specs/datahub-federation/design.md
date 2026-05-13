# Design Document: Datahub Federation

## Overview

Datahub Federation adalah sistem federasi API berbasis Go yang mengorkestrasi data dari berbagai API Source, mentransformasi respons sesuai kebutuhan tenant, dan mengelola akses field-level secara terpusat. Sistem terdiri dari tiga pilar utama:

1. **API Governance (Control Plane)** — Menyimpan metadata schema, konfigurasi tenant, relasi antar entitas, dan menyediakan admin API untuk pengelolaan.
2. **API Federation (Data Plane)** — HTTP server berkinerja tinggi yang menerima request tenant, mengorkestrasi fetch data dari API Source secara concurrent, dan mentransformasi respons.
3. **API Source (Resource Provider)** — Backend service yang menyediakan data melalui GraphQL endpoint menggunakan `graphql-go/graphql` library.

### Design Goals

- **Overhead minimal**: Federation Engine menambahkan < 10ms processing overhead (di luar network latency)
- **Pluggable**: Auth, caching, dan transport dapat diganti tanpa mengubah core logic
- **Schema-first**: Confluent-style schema registry dengan compatibility modes
- **Multi-tenant**: Per-view policy (response format, field masking, template)
- **Developer-friendly**: Base Contract Library menyediakan struct tags, auto-registration, dan GraphQL type generation

### Technology Stack

| Komponen | Teknologi |
|----------|-----------|
| Language | Go 1.26+ |
| GraphQL Library | `graphql-go/graphql` |
| HTTP Transport | HTTP/2, HTTP/3 (via `quic-go`) |
| Database | PostgreSQL |
| Default Cache | Redis |
| OpenAPI Generation | `getkin/kin-openapi` |
| HTTP Router | `net/http` (stdlib) dengan custom mux |
| Testing | `testing/quick` + `pgregory.net/rapid` (property-based) |

## Architecture

### C4 Level 1: System Context Diagram

```mermaid
C4Context
    title System Context Diagram - Datahub Federation

    Person(be, "Backend Engineer", "Develops and deploys API Sources")
    Person(pe, "Platform Engineer", "Manages infrastructure, base URLs, cross-service relations")
    Person(dg, "Data Governance", "Manages tenants, views, and field policies")
    Person(tenant, "Tenant", "Consumes federated data via views")

    System(datahub, "Datahub Federation", "Federates data from multiple API Sources, transforms responses per-tenant per-view")

    System_Ext(api_sources, "API Sources", "GraphQL services built by Backend Engineers using Base Contract Library")
    System_Ext(auth_provider, "Auth Provider", "External OAuth2/LDAP/Kerberos (optional)")

    Rel(tenant, datahub, "Queries data via views", "GraphQL over HTTP/2-3")
    Rel(be, api_sources, "Develops & deploys")
    Rel(api_sources, datahub, "Syncs schema at startup", "HTTP")
    Rel(pe, datahub, "Configures services & relations", "Admin API")
    Rel(dg, datahub, "Manages tenants & views", "Admin API")
    Rel(datahub, api_sources, "Fetches data", "GraphQL over HTTP/2-3")
    Rel(datahub, auth_provider, "Validates credentials", "HTTP (optional)")
```

### C4 Level 2: Container Diagram

```mermaid
C4Container
    title Container Diagram - Datahub Federation

    Person(tenant, "Tenant", "API consumer")
    Person(pe, "Platform Engineer", "")
    Person(dg, "Data Governance", "")

    System_Boundary(datahub, "Datahub Federation") {
        Container(federation, "Federation Engine", "Go, HTTP/2-3", "Receives tenant requests, orchestrates data fetching, transforms responses per-view")
        Container(governance, "Governance Registry", "Go, HTTP", "Stores schemas, tenant configs, relations. Provides admin API")
        ContainerDb(postgres, "PostgreSQL", "PostgreSQL", "Persistent storage for schemas, tenants, views, audit logs")
        ContainerDb(cache, "Cache", "Redis (pluggable)", "Caches schema metadata and tenant/view configurations")
    }

    System_Ext(api_sources, "API Sources", "GraphQL services")

    Rel(tenant, federation, "Queries data", "GraphQL over HTTP/2-3")
    Rel(pe, governance, "Manages services, base URLs, relations", "Admin API")
    Rel(dg, governance, "Manages tenants & views", "Admin API")
    Rel(federation, api_sources, "Fetches bundle data", "GraphQL over HTTP/2-3")
    Rel(api_sources, governance, "Syncs schema at startup", "HTTP")
    Rel(federation, cache, "Reads config (cache-first)", "")
    Rel(federation, postgres, "Fallback on cache miss", "")
    Rel(governance, postgres, "Reads/writes metadata", "")
    Rel(governance, cache, "Invalidates on update", "")
```

### C4 Level 3: Component Diagram — Federation Engine

```mermaid
C4Component
    title Component Diagram - Federation Engine

    Container_Boundary(federation, "Federation Engine") {
        Component(http_server, "HTTP Server", "net/http", "Receives incoming tenant requests")
        Component(auth_middleware, "Auth Middleware", "Authenticator interface", "Pluggable authentication, resolves tenant ID")
        Component(view_resolver, "View Resolver", "Go", "Resolves Tenant_View from request path")
        Component(request_validator, "Request Validator", "Go", "Validates entities, fields, and access per view")
        Component(orchestrator, "Request Orchestrator", "Go", "Identifies required services, dispatches fetch tasks")
        Component(worker_pool, "Worker Pool", "Go goroutines", "Concurrent GraphQL fetching from API Sources")
        Component(transformer, "Dynamic Transformer", "Go", "Resolves relations, applies Response Template")
        Component(field_filter, "Field Filter", "Go", "Removes restricted fields per view")
        Component(audit_logger, "Audit Logger", "Go, async", "Buffered async logging")
    }

    ContainerDb(cache, "Cache", "Redis (pluggable)")
    ContainerDb(postgres, "PostgreSQL", "")
    System_Ext(api_sources, "API Sources", "")

    Rel(http_server, auth_middleware, "")
    Rel(auth_middleware, view_resolver, "Tenant ID")
    Rel(view_resolver, request_validator, "View config")
    Rel(request_validator, orchestrator, "Validated request")
    Rel(orchestrator, worker_pool, "Fetch tasks")
    Rel(worker_pool, api_sources, "GraphQL queries", "HTTP/2-3")
    Rel(worker_pool, transformer, "Bundle responses")
    Rel(transformer, field_filter, "Transformed response")
    Rel(http_server, audit_logger, "Async log")
    Rel(orchestrator, cache, "Load view/schema config")
    Rel(orchestrator, postgres, "Fallback")
```

### C4 Level 3: Component Diagram — Governance Registry

```mermaid
C4Component
    title Component Diagram - Governance Registry

    Container_Boundary(governance, "Governance Registry") {
        Component(admin_api, "Admin API", "Go, HTTP", "CRUD tenants, views, services, relations, compatibility")
        Component(sync_api, "Sync API", "Go, HTTP", "Receives schema sync from API Sources at startup")
        Component(schema_registry, "Schema Registry", "Go", "Stores schema versions, checks compatibility")
        Component(tenant_policy, "Tenant Policy Manager", "Go", "Manages tenant and view configurations")
        Component(service_discovery, "Service Discovery", "Go", "Stores service paths, entity mappings, base URLs")
        Component(doc_generator, "Doc Generator", "Go, OpenAPI 3.0", "Generates per-view tenant documentation")
        Component(view_validator, "View Validator", "Go", "Validates views against schema changes")
    }

    ContainerDb(postgres, "PostgreSQL", "")
    ContainerDb(cache, "Cache", "Redis (pluggable)")
    System_Ext(api_sources, "API Sources", "")

    Rel(api_sources, sync_api, "Schema sync at startup")
    Rel(sync_api, schema_registry, "Check compatibility & store")
    Rel(sync_api, service_discovery, "Upsert service info")
    Rel(admin_api, tenant_policy, "CRUD tenants/views")
    Rel(admin_api, service_discovery, "CRUD base URLs, relations")
    Rel(admin_api, schema_registry, "Set compatibility mode")
    Rel(schema_registry, view_validator, "On schema change")
    Rel(view_validator, tenant_policy, "Flag invalid views")
    Rel(doc_generator, tenant_policy, "Read view config")
    Rel(doc_generator, schema_registry, "Read schema")
    Rel(schema_registry, postgres, "")
    Rel(tenant_policy, postgres, "")
    Rel(service_discovery, postgres, "")
    Rel(tenant_policy, cache, "Invalidate on update")
```

### Request Flow (Sequence Diagram)

```mermaid
sequenceDiagram
    participant T as Tenant
    participant FE as Federation Engine
    participant AUTH as Authenticator
    participant RO as Request Orchestrator
    participant CACHE as Cache
    participant PG as PostgreSQL
    participant WP as Worker Pool
    participant AS as API Source(s)
    participant DT as Dynamic Transformer
    participant FF as Field Filter
    participant AL as Audit Logger

    T->>FE: HTTP Request
    FE->>AUTH: Authenticate
    AUTH-->>FE: Tenant ID
    FE->>RO: Process Request
    RO->>CACHE: Load View Config
    CACHE-->>RO: Config (or miss)
    alt Cache Miss
        RO->>PG: Load View Config
        PG-->>RO: Config
    end
    RO->>RO: Validate Request (entity/field/access)
    RO->>WP: Dispatch Fetch Tasks
    par Concurrent Fetch
        WP->>AS: GraphQL Query (HTTP/2)
        AS-->>WP: Bundle Response
    end
    WP->>DT: Aggregate Responses
    DT->>DT: Resolve Relations & Transform
    DT->>FF: Apply Field Masking
    FF-->>T: Final Response
    FE->>AL: Async Log Entry
```

### Schema Sync Flow (Startup)

```mermaid
sequenceDiagram
    participant AS as API Source
    participant BCL as Base Contract Library
    participant GR as Governance Registry
    participant SR as Schema Registry
    participant SD as Service Discovery

    AS->>BCL: Register() entities
    AS->>BCL: Relate() intra-service relations
    AS->>BCL: Sync(config)
    BCL->>GR: POST /sync (services, schemas, relations)
    GR->>SD: Upsert service (name, path, entities)
    GR->>SR: Check schema compatibility
    alt New Service
        SR->>SR: Store initial schema version
    else Schema Changed
        SR->>SR: Validate compatibility mode
        alt Compatible
            SR->>SR: Create new version
        else Incompatible
            SR-->>BCL: Error (compatibility violation)
        end
    else Schema Identical
        SR-->>BCL: Existing version ID (idempotent)
    end
    GR-->>BCL: Success + Schema Version ID
```

### C4 Level 4: Code Diagram — Base Contract Library

```mermaid
classDiagram
    class Registry {
        -entities Map~string_EntityMeta~
        -relations List~RelationDecl~
        +Register(name, instance) error
        +Relate(sourceRef, targetRef) error
        +Sync(config) SyncResult
        +BuildGraphQLType(bundleStruct) Object
        +GetEntity(name) EntityMeta
        +GetRelations() List~RelationDecl~
    }

    class EntityMeta {
        +Name string
        +Fields List~FieldMeta~
        +StructType Type
    }

    class FieldMeta {
        +GoName string
        +JSONName string
        +GoType string
        +IsID bool
    }

    class RelationDecl {
        +SourceEntity string
        +SourceField string
        +TargetEntity string
        +TargetField string
    }

    class SyncConfig {
        +GovernanceURL string
        +RootPath string
        +Services List~ServiceConfig~
        +MaxRetries int
        +RetryBackoff Duration
    }

    class ServiceConfig {
        +Name string
        +Path string
        +Entities List~string~
    }

    class SyncResult {
        +SchemaVersionID string
        +Services List~ServiceSyncStatus~
    }

    class Response {
        +Data any
        +Errors List~ResponseError~
        +Metadata ResponseMetadata
    }

    class ResponseError {
        +Source string
        +Type string
        +Message string
    }

    class ResponseMetadata {
        +SchemaVersion string
        +Timestamp string
        +DurationMs int64
    }

    Registry --> EntityMeta : stores
    Registry --> RelationDecl : stores
    Registry --> SyncConfig : uses
    Registry --> SyncResult : returns
    EntityMeta --> FieldMeta : contains
    SyncConfig --> ServiceConfig : contains
    Response --> ResponseError : contains
    Response --> ResponseMetadata : contains
```

### C4 Level 4: Code Diagram — Federation Engine

```mermaid
classDiagram
    class Engine {
        -authenticator Authenticator
        -cache Cache
        -orchestrator RequestOrchestrator
        -auditLogger AuditLogger
        +ServeHTTP(w, r)
    }

    class Authenticator {
        <<interface>>
        +Authenticate(r Request) string
    }

    class APIKeyAuthenticator {
        -headerName string
        -validateFn Function
        +Authenticate(r Request) string
    }

    class RequestOrchestrator {
        -serviceDiscovery ServiceDiscoveryClient
        -workerPool WorkerPool
        -transformer DynamicTransformer
        -fieldFilter FieldFilter
        -validator RequestValidator
        +Process(ctx, tenantID, viewConfig, query) Response
    }

    class ViewResolver {
        -policyManager TenantPolicyClient
        +Resolve(tenantID, requestPath) ViewConfig
    }

    class RequestValidator {
        -schemaRegistry SchemaRegistryClient
        +Validate(query, viewConfig) error
    }

    class WorkerPool {
        -size int
        -fetchTimeout Duration
        +Dispatch(tasks) List~FetchResult~
    }

    class FetchTask {
        +ServiceName string
        +FullURL string
        +Query string
        +Variables Map~string_any~
    }

    class FetchResult {
        +ServiceName string
        +Data Map~string_any~
        +Error error
        +Duration Duration
    }

    class DynamicTransformer {
        -relationStore RelationStore
        +Transform(mode, data, template) any
    }

    class FieldFilter {
        +Filter(data, restrictedFields) any
    }

    class AuditLogger {
        -buffer Channel~AuditEntry~
        -storage AuditStorage
        -bufferMax int
        +Log(entry AuditEntry)
        +Flush()
    }

    class AuditEntry {
        +TenantID string
        +ViewName string
        +Entities List~string~
        +Timestamp Time
        +Status int
        +DurationMs int64
    }

    Engine --> Authenticator : uses
    Engine --> RequestOrchestrator : uses
    Engine --> AuditLogger : uses
    Authenticator <|.. APIKeyAuthenticator : implements
    RequestOrchestrator --> ViewResolver : uses
    RequestOrchestrator --> RequestValidator : uses
    RequestOrchestrator --> WorkerPool : uses
    RequestOrchestrator --> DynamicTransformer : uses
    RequestOrchestrator --> FieldFilter : uses
    WorkerPool --> FetchTask : processes
    WorkerPool --> FetchResult : returns
    AuditLogger --> AuditEntry : buffers
```

### C4 Level 4: Code Diagram — Governance Registry

```mermaid
classDiagram
    class GovernanceServer {
        -schemaRegistry SchemaRegistry
        -tenantPolicy TenantPolicyManager
        -serviceDiscovery ServiceDiscoveryManager
        -docGenerator DocGenerator
        -viewValidator ViewValidator
        +HandleSync(w, r)
        +HandleAdmin(w, r)
    }

    class SchemaRegistry {
        -db DB
        +Submit(serviceName, schema) SchemaVersion
        +CheckCompatibility(serviceName, newSchema, mode) bool
        +GetLatest(serviceName) SchemaVersion
        +GetHistory(serviceName, limit) List~SchemaVersion~
        +SetCompatibilityMode(serviceName, mode) error
    }

    class SchemaVersion {
        +ID string
        +ServiceName string
        +Version int
        +Schema SchemaMetadata
        +Changes List~SchemaChange~
        +CreatedAt Time
    }

    class SchemaMetadata {
        +Entities List~EntitySchema~
        +Relations List~StoredRelation~
    }

    class EntitySchema {
        +Name string
        +Fields List~FieldSchema~
    }

    class FieldSchema {
        +Name string
        +Type string
        +IsID bool
    }

    class SchemaChange {
        +Type string
        +Entity string
        +Field string
        +OldValue string
        +NewValue string
    }

    class CompatibilityMode {
        <<enumeration>>
        BACKWARD
        FORWARD
        FULL
        NONE
    }

    class TenantPolicyManager {
        -db DB
        -cache Cache
        +CreateTenant(name, credentials) Tenant
        +DeleteTenant(id) error
        +CreateView(tenantID, config) TenantView
        +UpdateView(viewID, config) error
        +DeleteView(viewID) error
        +GetView(tenantID, viewName) ViewConfig
        +ListViews(tenantID) List~TenantView~
    }

    class TenantView {
        +ID string
        +TenantID string
        +Name string
        +ResponseFormat TransformMode
        +ResponseTemplate ResponseTemplate
        +RestrictedFields List~string~
        +IsValid bool
    }

    class ResponseTemplate {
        +Root TemplateNode
    }

    class TemplateNode {
        +Entity string
        +JoinOn List~JoinKey~
        +Children List~TemplateNode~
    }

    class JoinKey {
        +ParentField string
        +ChildField string
    }

    class ServiceDiscoveryManager {
        -db DB
        +UpsertService(name, path, rootPath, entities) error
        +SetBaseURL(serviceName, baseURL) error
        +GetBaseURL(serviceName) string
        +GetServiceForEntity(entityName) ServiceInfo
        +ResolveFullURL(serviceName) string
    }

    class ServiceInfo {
        +Name string
        +BaseURL string
        +RootPath string
        +Path string
        +Entities List~string~
    }

    class DocGenerator {
        -schemaRegistry SchemaRegistry
        -tenantPolicy TenantPolicyManager
        +Generate(tenantID, viewName) OpenAPISpec
    }

    class ViewValidator {
        -tenantPolicy TenantPolicyManager
        +ValidateAgainstSchema(serviceName, newSchema) List~InvalidView~
    }

    class InvalidView {
        +ViewID string
        +TenantID string
        +ViewName string
        +MissingEntities List~string~
        +MissingFields List~string~
    }

    GovernanceServer --> SchemaRegistry : uses
    GovernanceServer --> TenantPolicyManager : uses
    GovernanceServer --> ServiceDiscoveryManager : uses
    GovernanceServer --> DocGenerator : uses
    GovernanceServer --> ViewValidator : uses
    SchemaRegistry --> SchemaVersion : manages
    SchemaRegistry --> SchemaMetadata : validates
    SchemaRegistry --> CompatibilityMode : uses
    SchemaMetadata --> EntitySchema : contains
    EntitySchema --> FieldSchema : contains
    SchemaVersion --> SchemaChange : contains
    TenantPolicyManager --> TenantView : manages
    TenantView --> ResponseTemplate : contains
    ResponseTemplate --> TemplateNode : contains
    TemplateNode --> JoinKey : contains
    ServiceDiscoveryManager --> ServiceInfo : manages
    ViewValidator --> InvalidView : returns
```

### C4 Level 4: Code Diagram — Cache Interface

```mermaid
classDiagram
    class Cache {
        <<interface>>
        +Get(ctx, key) bytes
        +Set(ctx, key, value, ttl) error
        +Delete(ctx, key) error
        +DeletePattern(ctx, pattern) error
    }

    class RedisCache {
        -client RedisClient
        +Get(ctx, key) bytes
        +Set(ctx, key, value, ttl) error
        +Delete(ctx, key) error
        +DeletePattern(ctx, pattern) error
    }

    class InMemoryCache {
        -store SyncMap
        -ttls SyncMap
        +Get(ctx, key) bytes
        +Set(ctx, key, value, ttl) error
        +Delete(ctx, key) error
        +DeletePattern(ctx, pattern) error
    }

    Cache <|.. RedisCache : implements
    Cache <|.. InMemoryCache : implements
```

## Codebase Structure

```
datahub-federation/
├── cmd/
│   ├── federation/                  # Federation Engine binary
│   │   └── main.go
│   ├── governance/                  # Governance Registry binary
│   │   └── main.go
│   └── schema-gen/                  # Schema_Gen_CLI binary (optional)
│       └── main.go
├── pkg/
│   └── datahub/                     # Base Contract Library (flat, importable by BE)
│       ├── registry.go              # Register()
│       ├── relation.go              # Relate()
│       ├── sync.go                  # Sync(), SyncConfig
│       ├── graphql.go               # BuildGraphQLType()
│       ├── response.go              # Response, ResponseError, ResponseMetadata
│       ├── auth.go                  # Authenticator interface, APIKeyAuthenticator
│       └── cache.go                 # Cache interface
├── internal/
│   ├── federation/                  # Federation Engine (Clean Architecture)
│   │   ├── domain/                  # Entities & business rules (zero deps)
│   │   │   ├── tenant.go
│   │   │   ├── view.go
│   │   │   ├── schema.go
│   │   │   ├── relation.go
│   │   │   └── bundle.go
│   │   ├── usecase/                 # Application logic (depends on domain)
│   │   │   ├── orchestrate.go      # Request orchestration
│   │   │   ├── transform.go        # Dynamic transformation (flatten/template)
│   │   │   ├── filter.go           # Field masking
│   │   │   ├── validate.go         # Request validation
│   │   │   └── audit.go            # Audit logging
│   │   ├── port/                    # Interfaces (inbound & outbound)
│   │   │   ├── inbound.go          # HTTP handler interfaces
│   │   │   └── outbound.go         # Cache, DB, API Source client interfaces
│   │   └── adapter/                 # Implementations of ports
│   │       ├── http/                # HTTP server & handlers (inbound)
│   │       │   ├── server.go
│   │       │   ├── middleware.go    # Auth middleware
│   │       │   └── routes.go
│   │       ├── graphql/             # GraphQL client to API Sources (outbound)
│   │       │   └── client.go
│   │       ├── cache/               # Cache adapter (outbound)
│   │       │   └── adapter.go
│   │       └── postgres/            # DB queries (outbound)
│   │           └── queries.go
│   ├── governance/                  # Governance Registry (Clean Architecture)
│   │   ├── domain/                  # Entities & business rules
│   │   │   ├── schema_version.go
│   │   │   ├── compatibility.go
│   │   │   ├── tenant.go
│   │   │   ├── view.go
│   │   │   └── service.go
│   │   ├── usecase/                 # Application logic
│   │   │   ├── schema_registry.go  # Submit, compatibility check
│   │   │   ├── tenant_policy.go    # CRUD tenant & views
│   │   │   ├── service_discovery.go# Upsert service, base URL
│   │   │   ├── doc_generator.go    # OpenAPI generation
│   │   │   └── view_validator.go   # Validate views on schema change
│   │   ├── port/                    # Interfaces
│   │   │   ├── inbound.go          # Admin API, Sync API interfaces
│   │   │   └── outbound.go         # DB, Cache interfaces
│   │   └── adapter/                 # Implementations
│   │       ├── http/                # Admin API & Sync API handlers
│   │       │   ├── admin.go
│   │       │   ├── sync.go
│   │       │   └── routes.go
│   │       ├── cache/               # Cache adapter
│   │       │   └── adapter.go
│   │       └── postgres/            # DB repositories
│   │           ├── schema_repo.go
│   │           ├── tenant_repo.go
│   │           └── service_repo.go
│   └── shared/                      # Shared utilities
│       ├── config/                  # Configuration loading
│       └── migrations/              # SQL migrations
│           └── 001_init.sql
├── web/                             # Governance Dashboard (Next.js + TypeScript)
│   ├── src/
│   │   ├── app/                     # Next.js App Router
│   │   │   ├── layout.tsx
│   │   │   ├── page.tsx             # Dashboard home
│   │   │   ├── services/            # Service management pages
│   │   │   ├── tenants/             # Tenant & view management pages
│   │   │   ├── relations/           # Cross-service relation pages
│   │   │   ├── schemas/             # Schema version & history pages
│   │   │   └── audit/               # Audit log viewer
│   │   ├── components/              # Reusable UI components
│   │   │   ├── template-editor/     # Visual Response Template editor
│   │   │   └── ...
│   │   ├── lib/                     # API client, utilities
│   │   │   └── api.ts               # Governance admin API client
│   │   └── types/                   # TypeScript type definitions
│   ├── package.json
│   ├── tsconfig.json
│   └── next.config.js
├── tests/
│   ├── property/                    # Property-based tests
│   │   ├── generators/
│   │   │   ├── entity_gen.go
│   │   │   ├── schema_gen.go
│   │   │   ├── bundle_gen.go
│   │   │   └── template_gen.go
│   │   ├── schema_sync_test.go
│   │   ├── schema_compat_test.go
│   │   ├── transform_test.go
│   │   ├── filter_test.go
│   │   ├── validation_test.go
│   │   └── ...
│   ├── unit/
│   └── integration/
├── go.mod
├── go.sum
├── Makefile
└── docker-compose.yml               # Local dev (PostgreSQL + Redis)
```

### Architecture Principles

- **Dependency Rule**: domain ← usecase ← port ← adapter. Inner layers tidak tahu outer layers.
- **Base Contract Library (`pkg/datahub`)**: Flat structure, tidak pakai clean architecture. Ini library publik yang di-import BE — harus simpel dan mudah dipahami.
- **Federation Engine & Governance Registry**: Clean architecture penuh. Business logic di usecase, infrastructure di adapter, boundary via port interfaces.
- **Testability**: Usecase bisa di-unit-test tanpa infra (mock ports). Property-based tests di level usecase.

## Components and Interfaces

### 1. Base Contract Library (`pkg/datahub`)

```go
// Entity registration
func Register(entityName string, structInstance interface{}) error

// Intra-service relation declaration
func Relate(sourceEntity, sourceField, targetEntity, targetField string) error

// GraphQL type generation
func BuildGraphQLType(entityName string) (*graphql.Object, error)

// Schema sync to Governance Registry
func Sync(config SyncConfig) (*SyncResult, error)

// Standard response struct
type Response struct {
    Data     interface{}       `json:"data"`
    Errors   []ResponseError   `json:"errors,omitempty"`
    Metadata *ResponseMetadata `json:"metadata,omitempty"`
}

type ResponseError struct {
    Source  string `json:"source"`
    Type    string `json:"type"`
    Message string `json:"message"`
}

type ResponseMetadata struct {
    SchemaVersion string `json:"schema_version,omitempty"`
    Timestamp     string `json:"timestamp"`
    Duration      int64  `json:"duration_ms"`
}

// Sync configuration
type SyncConfig struct {
    GovernanceURL string
    RootPath      string // optional
    Services      []ServiceConfig
}

type ServiceConfig struct {
    Name     string
    Path     string
    Entities []string // entity names served by this service
}

type SyncResult struct {
    SchemaVersionID string
    Services        []ServiceSyncStatus
}
```

### 2. Authenticator Interface

```go
// Pluggable authentication
type Authenticator interface {
    // Authenticate extracts tenant identity from request.
    // Returns tenant ID on success, error on failure.
    Authenticate(r *http.Request) (tenantID string, err error)
}

// Default API Key authenticator
type APIKeyAuthenticator struct {
    HeaderName string // configurable header name
    // internal: lookup function to validate key
    validate func(key string) (tenantID string, err error)
}
```

### 3. Cache Interface

```go
// Pluggable caching
type Cache interface {
    Get(ctx context.Context, key string) ([]byte, error)
    Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
    Delete(ctx context.Context, key string) error
    DeletePattern(ctx context.Context, pattern string) error
}

// Default Redis implementation
type RedisCache struct {
    client *redis.Client
}
```

### 4. Federation Engine

```go
// Core engine configuration
type EngineConfig struct {
    Authenticator   Authenticator
    Cache           Cache
    WorkerPoolSize  int           // default: 100
    MaxConcurrency  int           // default: 1000
    FetchTimeout    time.Duration // per-source timeout
    AuditBufferSize int           // default: 1000
    GovernanceURL   string
    DatabaseDSN     string
}

// Request Orchestrator
type RequestOrchestrator struct {
    serviceDiscovery ServiceDiscoveryClient
    workerPool       *WorkerPool
    transformer      *DynamicTransformer
    fieldFilter      *FieldFilter
    validator        *RequestValidator
}

// Worker Pool for concurrent fetching
type WorkerPool struct {
    size    int
    tasks   chan FetchTask
    results chan FetchResult
}

type FetchTask struct {
    ServiceName string
    BaseURL     string
    RootPath    string
    ServicePath string
    Query       string
    Variables   map[string]interface{}
}

type FetchResult struct {
    ServiceName string
    Data        map[string]interface{}
    Error       error
    Duration    time.Duration
}
```

### 5. Dynamic Transformer

```go
type DynamicTransformer struct {
    relationStore RelationStore
}

// Transform modes
type TransformMode string

const (
    TransformFlatten  TransformMode = "flatten"
    TransformTemplate TransformMode = "template"
)

// Response Template configuration
type ResponseTemplate struct {
    Root     TemplateNode `json:"root"`
}

type TemplateNode struct {
    Entity   string         `json:"entity"`
    JoinOn   []JoinKey      `json:"join_on,omitempty"`
    Children []TemplateNode `json:"children,omitempty"`
}

type JoinKey struct {
    ParentField string `json:"parent_field"`
    ChildField  string `json:"child_field"`
}
```

### 6. Field Filter

```go
type FieldFilter struct{}

// Filter removes restricted fields from response
func (f *FieldFilter) Filter(data interface{}, restrictedFields []string) interface{}
```

### 7. Schema Registry

```go
type SchemaRegistry struct {
    db *sql.DB
}

type CompatibilityMode string

const (
    CompatBackward CompatibilityMode = "BACKWARD"
    CompatForward  CompatibilityMode = "FORWARD"
    CompatFull     CompatibilityMode = "FULL"
    CompatNone     CompatibilityMode = "NONE"
)

type SchemaVersion struct {
    ID            string
    ServiceName   string
    Version       int
    Schema        SchemaMetadata
    Changes       []SchemaChange
    CreatedAt     time.Time
}

type SchemaMetadata struct {
    Entities  []EntitySchema  `json:"entities"`
    Relations []RelationDecl  `json:"relations"`
}

type EntitySchema struct {
    Name   string        `json:"name"`
    Fields []FieldSchema `json:"fields"`
}

type FieldSchema struct {
    Name     string `json:"name"`     // JSON tag name (canonical)
    Type     string `json:"type"`
    IsID     bool   `json:"is_id"`
    GoType   string `json:"go_type"`
}

type SchemaChange struct {
    Type      string // "added", "removed", "type_changed"
    Entity    string
    Field     string
    OldValue  string
    NewValue  string
}

// Compatibility check
func (sr *SchemaRegistry) CheckCompatibility(
    serviceName string,
    newSchema SchemaMetadata,
    mode CompatibilityMode,
) (compatible bool, violations []string, err error)
```

### 8. Governance Admin API

```go
// Admin API endpoints
// POST   /admin/tenants                    - Create tenant
// GET    /admin/tenants                    - List tenants
// DELETE /admin/tenants/:id                - Delete tenant
// POST   /admin/tenants/:id/views          - Create view
// PUT    /admin/tenants/:id/views/:viewId  - Update view
// DELETE /admin/tenants/:id/views/:viewId  - Delete view
// GET    /admin/tenants/:id/views          - List views
// PUT    /admin/services/:name/base-url    - Set base URL
// GET    /admin/services/:name/base-url    - Get base URL
// PUT    /admin/services/:name/compatibility - Set compatibility mode
// POST   /admin/relations/cross-service    - Define cross-service relation
// GET    /admin/relations/cross-service    - List cross-service relations
// DELETE /admin/relations/cross-service/:id - Delete cross-service relation
```

### 9. Audit Logger

```go
type AuditLogger struct {
    buffer    chan AuditEntry
    storage   AuditStorage
    bufferMax int
}

type AuditEntry struct {
    TenantID    string        `json:"tenant_id"`
    ViewName    string        `json:"view_name"`
    Entities    []string      `json:"entities"`
    Timestamp   time.Time     `json:"timestamp"`
    Status      int           `json:"status"`
    DurationMs  int64         `json:"duration_ms"`
    RequestPath string        `json:"request_path"`
}
```

## Data Models

### PostgreSQL Schema

```sql
-- Service Discovery
CREATE TABLE services (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) UNIQUE NOT NULL,
    base_url VARCHAR(1024),          -- managed by Platform Engineer via admin API
    root_path VARCHAR(512) DEFAULT '',
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE service_paths (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id UUID REFERENCES services(id) ON DELETE CASCADE,
    path VARCHAR(512) NOT NULL,
    UNIQUE(service_id, path)
);

CREATE TABLE service_entities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id UUID REFERENCES services(id) ON DELETE CASCADE,
    entity_name VARCHAR(255) NOT NULL,
    UNIQUE(service_id, entity_name)
);

-- Schema Registry
CREATE TABLE schema_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id UUID REFERENCES services(id) ON DELETE CASCADE,
    version INT NOT NULL,
    schema_metadata JSONB NOT NULL,
    changes JSONB,                    -- diff from previous version
    compatibility_mode VARCHAR(20) DEFAULT 'BACKWARD',
    created_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE(service_id, version)
);

-- Relations
CREATE TABLE intra_service_relations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id UUID REFERENCES services(id) ON DELETE CASCADE,
    source_entity VARCHAR(255) NOT NULL,
    source_field VARCHAR(255) NOT NULL,
    target_entity VARCHAR(255) NOT NULL,
    target_field VARCHAR(255) NOT NULL,
    schema_version_id UUID REFERENCES schema_versions(id),
    UNIQUE(service_id, source_entity, source_field, target_entity, target_field)
);

CREATE TABLE cross_service_relations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_service_id UUID REFERENCES services(id) ON DELETE CASCADE,
    source_entity VARCHAR(255) NOT NULL,
    source_field VARCHAR(255) NOT NULL,
    target_service_id UUID REFERENCES services(id) ON DELETE CASCADE,
    target_entity VARCHAR(255) NOT NULL,
    target_field VARCHAR(255) NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

-- Tenant Management
CREATE TABLE tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) UNIQUE NOT NULL,
    api_key VARCHAR(512),
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE tenant_views (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    response_format VARCHAR(20) NOT NULL CHECK (response_format IN ('flatten', 'template')),
    response_template JSONB,          -- ResponseTemplate JSON (null for flatten)
    restricted_fields JSONB DEFAULT '[]',
    is_valid BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE(tenant_id, name)
);

-- Audit Log
CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID REFERENCES tenants(id),
    view_name VARCHAR(255),
    entities TEXT[],
    status INT,
    duration_ms BIGINT,
    request_path VARCHAR(1024),
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_tenant ON audit_logs(tenant_id, created_at DESC);
CREATE INDEX idx_audit_logs_created ON audit_logs(created_at DESC);

-- View Impact Tracking
CREATE TABLE view_entity_references (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    view_id UUID REFERENCES tenant_views(id) ON DELETE CASCADE,
    entity_name VARCHAR(255) NOT NULL,
    field_name VARCHAR(255),          -- null means entire entity reference
    UNIQUE(view_id, entity_name, field_name)
);
```

### Key Data Structures (Go)

```go
// Schema metadata as stored in JSONB
type StoredSchemaMetadata struct {
    Entities  []StoredEntity  `json:"entities"`
    Relations []StoredRelation `json:"relations"`
}

type StoredEntity struct {
    Name   string        `json:"name"`
    Fields []StoredField `json:"fields"`
}

type StoredField struct {
    Name   string `json:"name"`   // canonical: JSON tag name
    Type   string `json:"type"`   // Go type as string
    IsID   bool   `json:"is_id"`
    GoType string `json:"go_type"`
}

type StoredRelation struct {
    SourceEntity string `json:"source_entity"`
    SourceField  string `json:"source_field"`
    TargetEntity string `json:"target_entity"`
    TargetField  string `json:"target_field"`
}

// Response Template as stored in JSONB
type StoredResponseTemplate struct {
    Root StoredTemplateNode `json:"root"`
}

type StoredTemplateNode struct {
    Entity   string               `json:"entity"`
    JoinOn   []StoredJoinKey      `json:"join_on,omitempty"`
    Children []StoredTemplateNode `json:"children,omitempty"`
}

type StoredJoinKey struct {
    ParentField string `json:"parent_field"`
    ChildField  string `json:"child_field"`
}
```

## Correctness Properties

*A property is a characteristic or behavior that should hold true across all valid executions of a system — essentially, a formal statement about what the system should do. Properties serve as the bridge between human-readable specifications and machine-verifiable correctness guarantees.*

### Property 1: Schema Sync Round-Trip

*For any* valid set of registered entities (with datahub struct tags and JSON tags) and declared intra-service relations, calling `Sync()` and then querying the Governance Registry SHALL return schema metadata that contains all registered entities with their correct field names (using JSON tag as canonical identifier), field types, ID markers, and all declared relations.

**Validates: Requirements 1.1, 11.7**

### Property 2: Schema Sync Idempotence

*For any* valid schema metadata, syncing the same schema to the Governance Registry twice SHALL return the same schema version ID and SHALL NOT create a duplicate Schema_Version entry.

**Validates: Requirements 1.3**

### Property 3: Schema Compatibility Enforcement

*For any* pair of schemas (old and new) and any compatibility mode:
- BACKWARD mode SHALL reject if new schema removes fields or changes field types from old schema
- FORWARD mode SHALL reject if new schema adds required fields without defaults
- FULL mode SHALL reject if either BACKWARD or FORWARD rules are violated
- NONE mode SHALL accept any schema change regardless of differences

**Validates: Requirements 1.4, 7.2, 7.3, 7.4, 7.5, 7.6**

### Property 4: Schema Diff Completeness

*For any* two schema versions of the same service, the generated change list SHALL contain every field addition, field removal, and type change between the two versions — no change is omitted and no spurious change is reported.

**Validates: Requirements 7.7, 7.8**

### Property 5: View Impact Detection

*For any* schema change that removes or renames entities/fields, and any set of Tenant_Views referencing those entities/fields, the system SHALL correctly identify all affected views and flag them as invalid.

**Validates: Requirements 7.11, 7.12**

### Property 6: Authentication Invariant

*For any* incoming HTTP request to the Federation Engine, the configured authenticator SHALL be invoked before any request processing occurs. If authentication fails, no downstream processing (view resolution, data fetching) SHALL occur.

**Validates: Requirements 2.2, 2.4**

### Property 7: View Resolution Correctness

*For any* valid tenant ID and request path, the Request Orchestrator SHALL resolve to the correct Tenant_View configuration. For any tenant ID with a non-existent or unassigned view path, the system SHALL return HTTP 404.

**Validates: Requirements 2.3, 2.5**

### Property 8: Service Endpoint Resolution

*For any* set of requested data entities and a service registry containing entity-to-service mappings, the Request Orchestrator SHALL identify exactly the set of API Source endpoints that serve those entities — no missing services and no extraneous services.

**Validates: Requirements 3.1**

### Property 9: Intra-Service Relation Resolution

*For any* bundle response containing multiple entities with declared intra-service relations (including composite key relations), the Dynamic Transformer SHALL correctly associate entities by matching all specified join fields. Entities with dangling references (no matching target) SHALL remain in the output without association.

**Validates: Requirements 4.1, 4.3, 4.4**

### Property 10: Cross-Service Relation Resolution

*For any* set of responses from multiple API Sources with declared cross-service relations, the Dynamic Transformer SHALL correctly associate entities across services by matching the specified source and target fields.

**Validates: Requirements 4.2**

### Property 11: Flatten Transformation Identity

*For any* bundle response and a Tenant_View with "Flatten" format, the Dynamic Transformer output SHALL be identical to the input bundle structure (identity transformation).

**Validates: Requirements 5.1**

### Property 12: Template Transformation Correctness

*For any* bundle response and a valid Response_Template with arbitrary nesting depth, the Dynamic Transformer SHALL produce output where:
- The root entity is at the top level
- Each child level contains only entities matching the joinOn keys from their parent
- Nesting depth matches the template depth
- All entities from the bundle that match join conditions are included at their correct level

**Validates: Requirements 5.2, 5.3**

### Property 13: Template Graceful Degradation

*For any* Response_Template that references entities or joinOn fields not present in the bundle response, the Dynamic Transformer SHALL omit those levels from the output while preserving all valid levels, and the output SHALL remain valid JSON.

**Validates: Requirements 5.4, 5.5**

### Property 14: Field Masking Invariant

*For any* JSON response (at any nesting depth, including arrays of objects) and any set of restricted field names, the Field Filter output SHALL:
- Contain zero occurrences of any restricted field name as a key
- Be valid JSON
- Not contain null placeholders for removed fields

**Validates: Requirements 6.1, 6.2, 6.3, 6.5**

### Property 15: Partial Response Completeness

*For any* set of API Source fetch results where at least one succeeds and at least one fails, the Federation Engine response SHALL contain all successfully fetched data AND an errors array listing every failed source with error type and message.

**Validates: Requirements 8.1, 8.2**

### Property 16: Audit Log Content Invariant

*For any* completed tenant request, the generated Audit Log entry SHALL contain tenant ID, requested entities, timestamp, response status, and duration — and SHALL NOT contain the actual response data payload.

**Validates: Requirements 9.1, 9.4**

### Property 17: Tenant Documentation Field Filtering

*For any* Tenant_View configuration with restricted fields, the generated OpenAPI 3.0 documentation SHALL only include fields that are NOT in the restricted fields list. No restricted field SHALL appear in the documentation schemas.

**Validates: Requirements 10.1, 10.3**

### Property 18: Response Struct Serialization Round-Trip

*For any* valid `Response` struct (containing data, errors, and metadata), serializing to JSON and deserializing back SHALL produce a struct equivalent to the original.

**Validates: Requirements 11.16**

### Property 19: Struct Tag Metadata Extraction

*For any* Go struct with `datahub` struct tags and `json` struct tags, the Base Contract Library SHALL extract field metadata using the JSON tag name as canonical identifier. Fields without `json` tags SHALL fall back to Go struct field name. Fields marked `datahub:"id"` SHALL be recognized as ID fields, including support for multiple ID fields (composite keys) that can simultaneously serve as relation fields.

**Validates: Requirements 11.2, 11.10, 11.11, 11.12**

### Property 20: Relation Declaration Validation

*For any* relation declaration referencing two entity-field pairs, the `Relate()` function SHALL succeed if and only if both entities are registered AND both fields exist in their respective entity schemas. Otherwise it SHALL return an error.

**Validates: Requirements 11.4**

### Property 21: BuildGraphQLType Correctness

*For any* registered entity with datahub-tagged fields, `BuildGraphQLType()` SHALL produce a `graphql.Object` where every tagged field in the struct has a corresponding GraphQL field with the correct type. Slice fields of registered entities SHALL be represented as GraphQL List types.

**Validates: Requirements 11.5, 11.6**

### Property 22: Request Validation Before Fetch

*For any* request containing unknown entities, unknown fields, or accessing restricted fields, the Federation Engine SHALL reject the request with the appropriate HTTP status (400 or 403) and descriptive error message WITHOUT making any outbound requests to API Source endpoints.

**Validates: Requirements 14.1, 14.2, 14.3, 14.5**

### Property 23: View Creation Validation

*For any* view creation request, the Governance Registry SHALL reject the request if the view name already exists within the tenant OR if the configuration references entities/fields not present in the Schema Registry.

**Validates: Requirements 13.7**

### Property 24: Tenant Soft-Delete Preservation

*For any* tenant that has associated Audit Log entries, deletion SHALL result in a soft-delete (marked inactive) with all Audit Log entries preserved. Tenants without audit logs MAY be hard-deleted.

**Validates: Requirements 13.9**

### Property 25: Invalid Schema Rejection with Descriptive Error

*For any* sync request containing invalid or incomplete metadata (missing entity names, empty field lists, invalid field types), the Governance Registry SHALL reject the request and return an error message that specifically identifies the missing or invalid fields.

**Validates: Requirements 1.6**

### Property 26: Cache-First Read Pattern

*For any* schema metadata or tenant configuration read by the Federation Engine, the cache SHALL be checked first. Only on cache miss SHALL the system fall back to PostgreSQL.

**Validates: Requirements 12.6**

## Error Handling

### Error Categories

| Category | HTTP Status | Contoh |
|----------|-------------|--------|
| Authentication Error | Dari authenticator (401/403) | Invalid API key, expired token |
| View Not Found | 404 | View tidak ada atau tidak assigned ke tenant |
| Validation Error | 400 | Entity/field tidak ada, invalid GraphQL |
| Access Denied | 403 | Field restricted untuk view |
| Partial Failure | 207 | Sebagian API Source gagal |
| Total Failure | 502 | Semua API Source gagal |
| Schema Incompatible | 409 | Schema change melanggar compatibility |
| Internal Error | 500 | Unexpected error |

### Error Response Format

```json
{
  "data": null,
  "errors": [
    {
      "source": "federation_engine",
      "type": "validation_error",
      "message": "Unknown entities: [order_item, payment_detail]"
    }
  ],
  "metadata": {
    "timestamp": "2025-01-15T10:30:00Z",
    "duration_ms": 2
  }
}
```

### Retry & Resilience Strategy

| Komponen | Strategy |
|----------|----------|
| Schema Sync (startup) | Exponential backoff, configurable max retries |
| Cache miss | Fallback ke PostgreSQL, log warning |
| Cache unavailable | Direct PostgreSQL read, log warning |
| API Source timeout | Per-source configurable timeout, partial response |
| Audit Log storage down | In-memory buffer (max 1000), retry on recovery |

### Circuit Breaker (per API Source)

```go
type CircuitBreakerConfig struct {
    FailureThreshold int           // consecutive failures before open
    ResetTimeout     time.Duration // time before half-open
    HalfOpenMax      int           // max requests in half-open state
}
```

## Testing Strategy

### Property-Based Testing

Library: **`pgregory.net/rapid`** (Go property-based testing library)

Setiap correctness property di atas akan diimplementasikan sebagai property-based test dengan minimum **100 iterasi** per property. Setiap test di-tag dengan format:

```
// Feature: datahub-federation, Property {N}: {property_text}
```

**Key generators yang diperlukan:**

1. **Entity Generator** — Random entity names, field sets (with datahub/json tags), composite keys
2. **Schema Generator** — Random schema metadata (entities + relations)
3. **Schema Pair Generator** — Pairs of schemas with controlled changes (additions, removals, type changes)
4. **Bundle Generator** — Random bundle responses with entities and relation data
5. **Response Template Generator** — Random templates with varying depth and join keys
6. **JSON Response Generator** — Arbitrary nested JSON structures
7. **Restricted Fields Generator** — Random subsets of fields from a schema
8. **Tenant View Config Generator** — Random view configurations
9. **GraphQL Query Generator** — Valid and invalid GraphQL query strings
10. **Response Struct Generator** — Random `datahub.Response` instances

### Unit Tests (Example-Based)

Untuk acceptance criteria yang classified sebagai EXAMPLE atau EDGE_CASE:

- Admin API CRUD operations (tenants, views, base URLs, relations)
- Default API Key authenticator behavior
- Pluggable interface verification (auth, cache)
- All-fields-restricted edge case (empty data with metadata)
- All-endpoints-fail edge case (HTTP 502)
- HTTP 207 status code for partial responses

### Integration Tests

- Schema sync retry with exponential backoff (mock unreachable registry)
- Concurrent worker pool fetching from multiple services
- Cache invalidation timing (< 1 second)
- Audit log async behavior (non-blocking)
- Tenant documentation regeneration timing (< 30 seconds)
- Performance benchmark (< 10ms overhead, 1000 concurrent requests)
- HTTP/2 transport verification

### Test Organization

```
tests/
├── property/
│   ├── schema_sync_test.go          # Properties 1, 2, 25
│   ├── schema_compat_test.go        # Properties 3, 4, 5
│   ├── auth_test.go                 # Properties 6, 7
│   ├── orchestration_test.go        # Properties 8, 15
│   ├── transform_test.go            # Properties 9, 10, 11, 12, 13
│   ├── field_filter_test.go         # Property 14
│   ├── audit_test.go                # Property 16
│   ├── documentation_test.go        # Property 17
│   ├── contract_lib_test.go         # Properties 18, 19, 20, 21
│   ├── validation_test.go           # Property 22
│   ├── tenant_mgmt_test.go          # Properties 23, 24
│   ├── cache_test.go                # Property 26
│   └── generators/
│       ├── entity_gen.go
│       ├── schema_gen.go
│       ├── bundle_gen.go
│       ├── template_gen.go
│       └── response_gen.go
├── unit/
│   ├── admin_api_test.go
│   ├── authenticator_test.go
│   ├── edge_cases_test.go
│   └── pluggable_test.go
└── integration/
    ├── sync_retry_test.go
    ├── worker_pool_test.go
    ├── cache_invalidation_test.go
    ├── audit_async_test.go
    ├── benchmark_test.go
    └── transport_test.go
```

