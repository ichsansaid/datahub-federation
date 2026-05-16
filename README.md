# Datahub Federation

**A schema-governed API federation platform for multi-tenant data access.**

Datahub Federation orchestrates data from multiple GraphQL API sources into unified, tenant-scoped views — with schema versioning, field-level access control, and response transformation built in.

## The Problem

Modern platforms often have dozens of backend services, each owning a slice of the data. Tenants (API consumers) need data from multiple services in a single call, but:

- **No unified access layer** — tenants must know about each service individually
- **No field-level governance** — sensitive fields leak across tenant boundaries
- **No schema evolution control** — breaking changes propagate silently
- **No per-tenant response shaping** — every consumer gets the same flat structure

Existing solutions don't quite fit:

| | Apollo Federation | Hasura | **Datahub Federation** |
|---|---|---|---|
| **Schema ownership** | Each service owns its subgraph | Hasura owns the schema (DB-first) | Services own schemas, governance layer validates |
| **Composition model** | Supergraph composition at build time | Auto-generated from DB schema | Runtime orchestration from registered schemas |
| **Multi-tenancy** | Not built-in (custom auth per service) | Row-level security per role | First-class: per-tenant views, field masking, response templates |
| **Response shaping** | Client decides via query | Client decides via query | **Server-side**: admin defines response templates per tenant view |
| **Schema governance** | Schema checks in CI | N/A (DB migrations) | Confluent-style compatibility modes (backward, forward, full, none) |
| **Field masking** | Manual per-resolver | Column permissions per role | Declarative per-view restricted fields, stripped at runtime |
| **Service registration** | Manual schema stitching | Auto-introspection from DB | **Auto-sync at startup** — services register schemas on boot |
| **Audit trail** | External tooling needed | External tooling needed | Built-in: who queried what, when, how long |

### When to use Datahub Federation

- You have **multiple backend services** exposing GraphQL endpoints
- You need **different API consumers (tenants)** to see different slices of data
- You want **schema governance** without blocking deployments
- You need **field-level access control** without modifying source services
- You want **response restructuring** (flat → nested) without client-side logic

### When NOT to use it

- You have a single database and want auto-generated GraphQL → use Hasura
- You need client-driven query flexibility with no governance → use Apollo
- You don't have multi-tenant requirements → a simple API gateway suffices

## How It Works

```
                         ┌─────────────────────┐
                         │   Tenant (Consumer)  │
                         └──────────┬──────────┘
                                    │ X-API-Key
                                    ▼
                         ┌─────────────────────┐
                         │  Federation Engine   │
                         │    (Data Plane)      │
                         │                     │
                         │  • Auth (API Key)    │
                         │  • View resolution   │
                         │  • Concurrent fetch  │
                         │  • Transform & mask  │
                         │  • Audit logging     │
                         └───┬─────────────┬───┘
                             │             │
              ┌──────────────┘             └──────────────┐
              ▼                                           ▼
   ┌─────────────────┐                        ┌─────────────────┐
   │  Service A       │                        │  Service B       │
   │  (GraphQL)       │                        │  (GraphQL)       │
   └─────────────────┘                        └─────────────────┘
              │                                           │
              └──────────────┐             ┌──────────────┘
                             ▼             ▼
                         ┌─────────────────────┐
                         │ Governance Registry  │
                         │  (Control Plane)     │
                         │                     │
                         │  • Schema registry   │
                         │  • Tenant policies   │
                         │  • Service discovery │
                         │  • RBAC              │
                         └─────────────────────┘
```

**1. Services register schemas on startup** — Each API source calls `datahub.Sync()` at boot, sending its entities, fields, and intra-service relations to the Governance Registry.

**2. Admin configures tenants and views** — Platform engineers define who can access what: which entities, which fields are restricted, and how the response should be shaped (flat or nested template).

**3. Tenants query through Federation Engine** — A single `GET /v1/data/{view}?entity=X&entity=Y` call triggers concurrent GraphQL queries to the relevant services, transforms the response per the view's template, strips restricted fields, and returns the result.

## Key Concepts

### Schema Governance

Like Confluent Schema Registry for Kafka, but for API schemas:

- **Compatibility modes**: `BACKWARD` (can only add fields), `FORWARD` (can only remove fields), `FULL` (no breaking changes), `NONE` (anything goes)
- **Version history**: Every schema change creates a new version with a diff
- **View validation**: When schemas change, affected tenant views are automatically flagged as invalid

### Tenant Views

A view defines how a specific tenant sees the data:

```
Tenant "acme-corp" → View "customer-orders"
  ├── Response format: template (nested)
  ├── Restricted fields: [customer.ssn, order.internal_notes]
  └── Template:
        Root: Customer
        └── Children: Order (join: customer.id = order.customer_id)
```

### Response Transformation

Two modes:

- **Flatten** — Returns entities side-by-side as received from sources (like a SQL join result)
- **Template** — Restructures into nested JSON based on admin-defined relationships (parent → children → grandchildren)

### Cross-Service Relations

Define relationships between entities from different services without modifying the services:

```
merchant-service.Product.merchant_id → customer-service.Customer.id
```

The Federation Engine uses these to join data across service boundaries.

## Architecture

| Component | Port | Role |
|-----------|------|------|
| **Governance Registry** | 8079 | Control plane — schema registry, tenant management, RBAC, audit |
| **Federation Engine** | 8081 | Data plane — auth, orchestration, transformation, field masking |
| **Dashboard** | 3000 | Admin UI (Next.js) |
| **PostgreSQL** | 5432 | Metadata storage |
| **Redis** | 6379 | Cache layer |

## Quick Start

### Prerequisites

- Docker & Docker Compose

### Run

```bash
docker compose up --build
```

Access:
- **Dashboard**: http://localhost:3000 (admin / admin123)
- **Governance API**: http://localhost:8079
- **Federation API**: http://localhost:8081

### Try a query

```bash
# Query federated data through a tenant view
curl -H "X-API-Key: YOUR_TENANT_API_KEY" \
  "http://localhost:8081/v1/data/my-view?entity=Merchant&entity=Product"
```

## Building an API Source

API sources use the Base Contract Library (`pkg/datahub`) to register and sync:

```go
package main

import "github.com/datahub-federation/datahub-federation/pkg/datahub"

type Merchant struct {
    MerchantID string  `datahub:"id"`
    Name       string  `datahub:"field"`
    Email      string  `datahub:"field"`
}

type Product struct {
    ProductID  string  `datahub:"id"`
    MerchantID string  `datahub:"field"`
    Name       string  `datahub:"field"`
    Price      float64 `datahub:"field"`
}

func main() {
    // Register entities
    datahub.Register("Merchant", Merchant{})
    datahub.Register("Product", Product{})

    // Declare intra-service relation
    datahub.Relate("Product", "MerchantID", "Merchant", "MerchantID")

    // Sync schema to Governance Registry on startup
    datahub.Sync(datahub.SyncConfig{
        GovernanceURL: "http://localhost:8079",
        RootPath:      "/api/v1",
        Services: []datahub.ServiceConfig{
            {Name: "merchant-service", Path: "/merchants", Entities: []string{"Merchant", "Product"}},
        },
    })

    // Start your GraphQL server...
}
```

## Development

### Local setup (without Docker)

```bash
# Start infrastructure
docker compose up -d postgres redis

# Run backend
go run ./cmd/governance   # Control plane on :8079
go run ./cmd/federation   # Data plane on :8081

# Run frontend
cd web && npm install && npm run dev  # Dashboard on :3000
```

### Testing

```bash
# All Go tests (unit + property-based)
make test

# Property-based tests only
make test-property

# Frontend tests
cd web && npx vitest run

# With coverage
make test-coverage
```

### Make commands

```bash
make build          # Build all binaries
make test           # Run all tests
make test-property  # Property-based tests only
make lint           # golangci-lint
make dev-up         # Start Docker environment
make dev-down       # Stop Docker environment
make tidy           # go mod tidy
make clean          # Remove build artifacts
```

## Project Structure

```
├── cmd/
│   ├── federation/       # Federation Engine entry point
│   ├── governance/       # Governance Registry entry point
│   └── schema-gen/       # Schema generation CLI (optional)
├── pkg/datahub/          # Base Contract Library (imported by API sources)
├── internal/
│   ├── federation/       # Data plane (clean architecture)
│   ├── governance/       # Control plane (clean architecture)
│   └── shared/migrations/
├── web/                  # Governance Dashboard (Next.js)
├── examples/             # Example API source services
├── tests/property/       # Property-based tests (rapid + fast-check)
└── docker-compose.yml
```

## Configuration

### Governance Registry

| Variable | Default | Description |
|----------|---------|-------------|
| `DATABASE_URL` | — | PostgreSQL connection string |
| `REDIS_URL` | — | Redis connection string |
| `PORT` | `8079` | Server port |

### Federation Engine

| Variable | Default | Description |
|----------|---------|-------------|
| `DATABASE_URL` | — | PostgreSQL connection string |
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `FEDERATION_PORT` | `8080` | Server port |
| `WORKER_POOL_SIZE` | `100` | Max concurrent fetch workers |
| `API_KEY_HEADER` | `X-API-Key` | Auth header name |
| `GRAPHQL_TIMEOUT` | `30s` | Per-source query timeout |

## License

[MIT](LICENSE)
