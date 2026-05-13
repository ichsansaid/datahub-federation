# Merchant Service — Example API Source

This is an example API Source that demonstrates how a Backend Engineer integrates their service with the Datahub Federation system using the Base Contract Library (`pkg/datahub`).

## What This Example Shows

1. **Entity Registration** — Defining Go structs with `datahub` struct tags
2. **Relation Declaration** — Declaring intra-service relationships between entities
3. **Schema Sync** — Automatically syncing schema to the Governance Registry at startup
4. **GraphQL Type Generation** — Using `BuildGraphQLType()` to generate GraphQL types from struct tags
5. **Bundle Response** — Serving data in the flat/sejajar format expected by the Federation Engine

## Entities

| Entity | Fields | Description |
|--------|--------|-------------|
| Merchant | merchant_id, name, email, address, is_active | Store/merchant info |
| Product | product_id, merchant_id, title, price, category, stock | Products sold by merchants |
| Order | order_id, merchant_id, product_id, customer_id, quantity, total_price, status | Customer orders |

## Relations (Intra-Service)

```
Product.merchant_id → Merchant.merchant_id
Order.merchant_id   → Merchant.merchant_id
Order.product_id    → Product.product_id
```

## Running

```bash
# Prerequisites: Governance Registry running on port 8080
# (optional — service works without it, just won't sync schema)

# Start the merchant service
go run ./examples/merchant-service

# Or with custom config
GOVERNANCE_URL=http://localhost:8080 PORT=8082 go run ./examples/merchant-service
```

## Testing the GraphQL Endpoint

```bash
# Query merchants
curl -X POST http://localhost:8082/graphql \
  -H "Content-Type: application/json" \
  -d '{"query": "{ merchants { merchant_id name email is_active } }"}'

# Query products
curl -X POST http://localhost:8082/graphql \
  -H "Content-Type: application/json" \
  -d '{"query": "{ products { product_id title price merchant_id } }"}'

# Query orders
curl -X POST http://localhost:8082/graphql \
  -H "Content-Type: application/json" \
  -d '{"query": "{ orders { order_id merchant_id product_id status total_price } }"}'

# Query multiple entities (bundle)
curl -X POST http://localhost:8082/graphql \
  -H "Content-Type: application/json" \
  -d '{"query": "{ merchants { merchant_id name } products { product_id title price } orders { order_id status } }"}'

# Health check
curl http://localhost:8082/health
```

## Response Format

All responses follow the `datahub.Response` standard format:

```json
{
  "data": {
    "merchants": [
      {"merchant_id": "m-001", "name": "Toko Elektronik Jaya", ...}
    ]
  },
  "errors": null,
  "metadata": null
}
```

## How Federation Engine Uses This Service

1. At startup, this service syncs its schema to the Governance Registry
2. The Governance Registry stores the entity metadata and relations
3. When a tenant queries the Federation Engine, it:
   - Resolves which service serves the requested entities (via Service Discovery)
   - Sends a GraphQL query to this service's `/graphql` endpoint
   - Receives the flat bundle response
   - Transforms it according to the tenant's view configuration
   - Filters restricted fields
   - Returns the final response to the tenant

## Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `GOVERNANCE_URL` | `http://localhost:8080` | Governance Registry URL for schema sync |
| `PORT` | `8082` | HTTP server port |
