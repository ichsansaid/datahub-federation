# Examples — Datahub Federation API Sources

This directory contains example API Source services that demonstrate how Backend Engineers integrate with the Datahub Federation system.

## Services

| Service | Port | Entities | Description |
|---------|------|----------|-------------|
| [merchant-service](./merchant-service/) | 8082 | Merchant, Product, Order | E-commerce merchant data |
| [customer-service](./customer-service/) | 8083 | Customer, CustomerAddress | Customer management |

## Architecture

```
┌─────────────────┐     ┌─────────────────┐
│ Merchant Service│     │ Customer Service │
│   (port 8082)   │     │   (port 8083)    │
│                 │     │                  │
│ • Merchant      │     │ • Customer       │
│ • Product       │     │ • CustomerAddress│
│ • Order         │     │                  │
└────────┬────────┘     └────────┬─────────┘
         │ Schema Sync           │ Schema Sync
         ▼                       ▼
┌─────────────────────────────────────────────┐
│         Governance Registry (port 8080)      │
│                                              │
│  • Stores schema metadata                   │
│  • Manages tenant views                     │
│  • Defines cross-service relations          │
└──────────────────────┬───────────────────────┘
                       │
                       ▼
┌─────────────────────────────────────────────┐
│         Federation Engine (port 8081)         │
│                                              │
│  • Receives tenant requests                 │
│  • Fetches from API Sources via GraphQL     │
│  • Transforms & filters responses           │
└──────────────────────────────────────────────┘
```

## Quick Start

```bash
# Terminal 1: Start infrastructure
docker compose up -d

# Terminal 2: Start Governance Registry
go run ./cmd/governance

# Terminal 3: Start Merchant Service
go run ./examples/merchant-service

# Terminal 4: Start Customer Service
go run ./examples/customer-service

# Terminal 5: Start Federation Engine
FEDERATION_PORT=8081 go run ./cmd/federation
```

## Setup Cross-Service Relations

After both services have synced their schemas, define the cross-service relation between Order (merchant-service) and Customer (customer-service):

```bash
curl -X POST http://localhost:8080/admin/relations/cross-service \
  -H "Content-Type: application/json" \
  -d '{
    "source_service_id": "merchant-service",
    "source_entity": "Order",
    "source_field": "customer_id",
    "target_service_id": "customer-service",
    "target_entity": "Customer",
    "target_field": "customer_id"
  }'
```

## Setup a Tenant

```bash
# Create a tenant
curl -X POST http://localhost:8080/admin/tenants \
  -H "Content-Type: application/json" \
  -d '{"name": "partner-app", "api_key": "pk_test_123"}'

# Create a view with template format
curl -X POST http://localhost:8080/admin/tenants/tenant-partner-app/views \
  -H "Content-Type: application/json" \
  -d '{
    "name": "merchant-orders",
    "response_format": "template",
    "response_template": {
      "root": {
        "entity": "Merchant",
        "joinOn": [],
        "children": [
          {
            "entity": "Order",
            "joinOn": [{"parentField": "merchant_id", "childField": "merchant_id"}],
            "children": [
              {
                "entity": "Customer",
                "joinOn": [{"parentField": "customer_id", "childField": "customer_id"}],
                "children": []
              }
            ]
          }
        ]
      }
    },
    "restricted_fields": ["Customer.phone", "Customer.email"]
  }'
```

## Query via Federation Engine

```bash
# Query federated data (requires API key)
curl http://localhost:8081/v1/data/merchant-orders?entity=Merchant&entity=Order&entity=Customer \
  -H "X-API-Key: pk_test_123"
```

Expected response (template mode with nested structure):
```json
{
  "data": [
    {
      "merchant_id": "m-001",
      "name": "Toko Elektronik Jaya",
      "Order": [
        {
          "order_id": "o-001",
          "customer_id": "c-001",
          "status": "completed",
          "Customer": [
            {
              "customer_id": "c-001",
              "name": "Budi Santoso",
              "city": "Jakarta",
              "tier": "gold"
            }
          ]
        }
      ]
    }
  ],
  "status_code": 200
}
```

Note: `phone` and `email` fields are masked (not shown) because they're in the restricted fields list.
