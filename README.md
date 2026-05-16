# Datahub Federation

A federated data gateway that orchestrates GraphQL queries across multiple API sources, providing unified access through tenant-scoped views with schema governance, access control, and audit logging.

## Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                    Governance Dashboard (Next.js)                │
│                         localhost:3000                           │
└──────────────────────────────┬──────────────────────────────────┘
                               │
              ┌────────────────┼────────────────┐
              ▼                                 ▼
┌──────────────────────┐          ┌──────────────────────┐
│  Governance Registry │          │  Federation Engine   │
│   (Control Plane)    │          │    (Data Plane)      │
│   localhost:8079     │          │   localhost:8081     │
└──────────┬───────────┘          └──────────┬───────────┘
           │                                 │
           ▼                                 ▼
┌──────────────────────┐          ┌──────────────────────┐
│     PostgreSQL       │          │    API Sources       │
│   localhost:5432     │          │  :8082, :8083, ...   │
└──────────────────────┘          └──────────────────────┘
```

### Components

| Component | Port | Description |
|-----------|------|-------------|
| **Governance Registry** | 8079 | Control plane — manages schemas, tenants, views, relations, RBAC, and audit |
| **Federation Engine** | 8081 | Data plane — authenticates tenants via API key, orchestrates concurrent GraphQL queries to API sources |
| **Governance Dashboard** | 3000 | Admin UI — Next.js app for managing the platform |
| **PostgreSQL** | 5432 | Primary data store |
| **Redis** | 6379 | Caching layer |

## Quick Start

### Prerequisites

- Docker & Docker Compose
- Go 1.25+ (for local development)
- Node.js 18+ (for frontend development)

### Run with Docker

```bash
docker compose up --build
```

Access points:
- Dashboard: http://localhost:3000
- Governance API: http://localhost:8079
- Federation API: http://localhost:8081

Default credentials:
- Username: `admin`
- Password: `admin123`

### Local Development

```bash
# Start infrastructure only
docker compose up -d postgres redis

# Run Governance Registry
go run ./cmd/governance

# Run Federation Engine
go run ./cmd/federation

# Run frontend
cd web && npm install && npm run dev
```

## Project Structure

```
├── cmd/
│   ├── federation/       # Federation Engine entry point
│   ├── governance/       # Governance Registry entry point
│   └── schema-gen/       # Schema generation CLI
├── internal/
│   ├── federation/       # Federation Engine internals
│   │   ├── adapter/      # HTTP handlers, PostgreSQL, GraphQL client, cache
│   │   ├── domain/       # Core domain types (Tenant, View, Bundle)
│   │   ├── port/         # Interface definitions
│   │   └── usecase/      # Orchestrator, validator, transformer, filter
│   ├── governance/       # Governance Registry internals
│   │   ├── adapter/      # HTTP handlers, PostgreSQL, JWT auth
│   │   ├── domain/       # Core domain types (Schema, User, Permission)
│   │   └── usecase/      # Schema registry, tenant policy, service discovery
│   └── shared/
│       └── migrations/   # SQL migrations
├── pkg/datahub/          # Shared library (auth, cache, GraphQL client)
├── tests/
│   ├── property/         # Go property-based tests (rapid)
│   ├── integration/      # Integration tests
│   └── unit/             # Unit tests
├── web/                  # Next.js frontend (Governance Dashboard)
│   ├── src/
│   │   ├── app/          # Pages (Next.js App Router)
│   │   ├── features/     # Feature modules (DDD structure)
│   │   ├── shared/       # Shared utilities, components, config
│   │   └── components/   # UI components
│   └── __tests__/        # Frontend tests (vitest + fast-check)
├── examples/             # Example API source services
├── iterations/           # Iteration summaries
└── .kiro/specs/          # Feature specifications
```

## Features

### Governance Registry (Admin API)

- **Schema Registry** — Version-controlled schema management with compatibility checks (backward, forward, full, none)
- **Tenant Management** — Multi-tenant with API key authentication
- **View Configuration** — Per-tenant views with response format (flatten/template), restricted fields, and validation
- **Cross-Service Relations** — Define relationships between entities across services
- **RBAC** — JWT-based auth with roles (admin, operator, viewer) and granular permissions
- **Audit Logging** — Query audit trail with filters (tenant, view, date range, status)
- **Entity LOV** — List of values for entities/fields per service from schema sync
- **API Playground** — Proxy endpoint for testing queries

### Federation Engine (Data Plane)

- **API Key Authentication** — Tenant identification via `X-API-Key` header
- **View-Based Access** — Queries scoped to tenant's view configuration
- **Concurrent Orchestration** — Worker pool dispatches parallel GraphQL queries to API sources
- **Response Transformation** — Flatten or template-based response restructuring
- **Field Filtering** — Automatic removal of restricted fields
- **Partial Failure Handling** — Returns 207 on partial success, 502 on total failure

### Governance Dashboard

- **Services** — View registered API sources, set base URLs, manage compatibility
- **Tenants** — Create/manage tenants, configure views
- **Relations** — Define cross-service relations with cascading entity/field dropdowns
- **Views** — Cross-tenant view list with filters (tenant, status, search)
- **Schemas** — Browse schema versions with change diffs
- **Audit** — Query audit logs with filters
- **Playground** — Interactive query testing with Monaco Editor and query history

## Testing

```bash
# Run all Go tests
make test

# Run property-based tests only
make test-property

# Run with coverage
make test-coverage

# Run frontend tests
cd web && npx vitest run
```

### Test Strategy

- **Property-Based Testing** — Core correctness properties validated with `pgregory.net/rapid` (Go) and `fast-check` (TypeScript)
- **Unit Tests** — Handler, use case, and utility tests
- **Integration Tests** — Schema sync roundtrip tests

## API Overview

### Governance Registry (port 8079)

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/admin/auth/login` | Authenticate and get JWT |
| GET | `/admin/services` | List registered services |
| POST | `/admin/sync` | Sync schema from API sources |
| GET | `/admin/services/:name/entities` | Get entities for a service (LOV) |
| GET | `/admin/tenants` | List tenants |
| POST | `/admin/tenants` | Create tenant |
| GET | `/admin/tenants/:id/views` | List tenant views |
| POST | `/admin/tenants/:id/views` | Create view |
| GET | `/admin/views` | List all views (cross-tenant) |
| GET | `/admin/relations/cross-service` | List cross-service relations |
| POST | `/admin/relations/cross-service` | Create relation |
| GET | `/admin/schemas/:service/versions` | Schema version history |
| GET | `/admin/audit` | Query audit logs |
| POST | `/admin/playground/query` | Playground proxy |

### Federation Engine (port 8081)

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/v1/data/:view?entity=X&entity=Y` | Fetch federated data |
| GET | `/health` | Health check |

## Make Commands

```bash
make build          # Build all binaries
make test           # Run all tests
make test-property  # Run property tests only
make test-coverage  # Run tests with coverage report
make lint           # Run golangci-lint
make dev-up         # Start Docker environment
make dev-down       # Stop Docker environment
make tidy           # Go mod tidy
make clean          # Remove build artifacts
```

## Environment Variables

### Governance Registry

| Variable | Default | Description |
|----------|---------|-------------|
| `DATABASE_URL` | — | PostgreSQL connection string |
| `REDIS_URL` | — | Redis connection string |
| `PORT` | `8079` | HTTP server port |
| `CACHE_TTL` | `300` | Cache TTL in seconds |

### Federation Engine

| Variable | Default | Description |
|----------|---------|-------------|
| `DATABASE_URL` | — | PostgreSQL connection string |
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `FEDERATION_PORT` | `8080` | HTTP server port |
| `WORKER_POOL_SIZE` | `100` | Max concurrent fetch workers |
| `API_KEY_HEADER` | `X-API-Key` | Header name for API key auth |
| `GRAPHQL_TIMEOUT` | `30s` | Per-source query timeout |
| `CACHE_TTL` | `5m` | Cache TTL |
| `AUDIT_BUFFER_SIZE` | `1000` | Async audit log buffer |
