# Design Document: Datahub Federation v3

## Overview

Dokumen ini mendeskripsikan desain teknis untuk Iteration 3 dari Datahub Federation. Scope mencakup tiga fitur utama:

1. **Entity LOV (List of Values)** — Endpoint baru `GET /admin/services/:serviceName/entities` yang mengekstrak entities dan fields dari `schema_versions.schema_metadata` (JSON), serta perubahan frontend pada form Create Relation agar menggunakan cascading dropdowns.
2. **Views List Page** — Endpoint baru `GET /admin/views` dengan filter (tenant, status, search) dan halaman dedicated di dashboard untuk melihat semua views across tenants.
3. **API Playground** — Endpoint proxy `POST /admin/playground/query` yang mem-forward request ke Federation Engine atau langsung ke service endpoint, beserta UI interaktif dengan code editor, result viewer, dan query history.

### Design Decisions & Rationale

| Decision | Rationale |
|----------|-----------|
| Ekstrak entities dari `schema_metadata` JSON di SchemaVersion | Data sudah tersedia dari schema sync, tidak perlu tabel baru. `SchemaMetadata.Entities` sudah berisi `EntitySchema` dengan fields |
| Cascading dropdown (service → entity → field) | UX yang natural untuk hierarchical data, menghindari typo pada free text |
| Views list endpoint terpisah dari per-tenant views | Memungkinkan cross-tenant visibility tanpa multiple API calls |
| Playground proxy di Governance Registry | Menghindari CORS issues, memanfaatkan auth yang sudah ada, single entry point |
| Query history di localStorage (bukan server) | Sederhana, tidak perlu tabel baru, data per-user tanpa auth complexity |
| Monaco Editor untuk code editor | Industry standard untuk code editing di browser, built-in GraphQL syntax highlighting |
| Timeout 30 detik pada playground proxy | Mencegah long-running queries memblokir server, cukup untuk debugging |

## Architecture

### System Context (Iteration 3 Additions)

```mermaid
graph TB
    subgraph "Governance Dashboard (Next.js)"
        RL[Relations Page - Enhanced]
        VLP[Views List Page - NEW]
        PG[API Playground Page - NEW]
    end

    subgraph "Governance Registry (Go/Gin) - Port 8079"
        EH[Entity Handler - NEW]
        VLH[Views List Handler - NEW]
        PGH[Playground Handler - NEW]
        SR[SchemaRegistry]
        TR[TenantRepo]
    end

    subgraph "Federation Engine - Port 8081"
        FE[HandleRequest]
    end

    subgraph "API Sources"
        SVC1[Service A]
        SVC2[Service B]
    end

    subgraph "PostgreSQL"
        DB_SV[schema_versions]
        DB_TV[tenant_views]
        DB_T[tenants]
        DB_S[services]
    end

    RL -->|GET /admin/services/:name/entities| EH
    VLP -->|GET /admin/views| VLH
    PG -->|POST /admin/playground/query| PGH

    EH --> SR
    SR --> DB_SV

    VLH --> TR
    TR --> DB_TV
    TR --> DB_T

    PGH -->|Federation Mode| FE
    PGH -->|Direct Mode| SVC1
    PGH -->|Direct Mode| SVC2

    FE --> SVC1
    FE --> SVC2

```

### Request Flow — Entity LOV

```mermaid
sequenceDiagram
    participant D as Dashboard (Relations Form)
    participant G as Governance Registry
    participant DB as PostgreSQL

    D->>G: GET /admin/services/merchant-service/entities
    G->>DB: SELECT schema_metadata FROM schema_versions<br/>WHERE service_id = ? ORDER BY version DESC LIMIT 1
    DB-->>G: JSON schema_metadata
    G->>G: Unmarshal → SchemaMetadata.Entities
    G-->>D: 200 {entities: [{name, fields: [{name, type, is_id}]}]}

    Note over D: User selects entity "Merchant"
    Note over D: Field dropdown populated with Merchant's fields
```

### Request Flow — Playground Proxy (Federation Mode)

```mermaid
sequenceDiagram
    participant D as Dashboard (Playground)
    participant G as Governance Registry
    participant FE as Federation Engine (8081)
    participant SVC as API Source

    D->>G: POST /admin/playground/query<br/>{tenant_id, view_name, query}
    G->>G: Lookup tenant API key
    G->>G: Build Federation Engine URL
    G->>FE: GET /v1/data/:view?entity=X<br/>Headers: X-API-Key: tenant_api_key
    FE->>SVC: Fetch data from source
    SVC-->>FE: Response data
    FE-->>G: Federation response
    G-->>D: {body, status, response_time_ms, error}
```

### Request Flow — Playground Proxy (Direct Service Mode)

```mermaid
sequenceDiagram
    participant D as Dashboard (Playground)
    participant G as Governance Registry
    participant SVC as API Source

    D->>G: POST /admin/playground/query<br/>{service_name, query}
    G->>G: Lookup service base_url
    G->>SVC: POST {base_url}/graphql<br/>Body: {query}
    SVC-->>G: GraphQL response
    G-->>D: {body, status, response_time_ms, error}
```

## Components and Interfaces

### Backend — New Handler: Entity Handler

```go
// internal/governance/adapter/http/admin.go (extended)

// HandleListServiceEntities handles GET /admin/services/:serviceName/entities.
// Extracts entities and fields from the latest schema version's metadata.
func (h *AdminHandler) HandleListServiceEntities(c *gin.Context) {
    serviceName := c.Param("serviceName")

    // Get latest schema version for this service
    latestVersion, err := h.schemaRegistry.GetLatestVersion(c.Request.Context(), serviceName)
    if err != nil {
        JSendError(c, http.StatusInternalServerError, err.Error())
        return
    }
    if latestVersion == nil {
        JSendFail(c, http.StatusNotFound, gin.H{
            "service": fmt.Sprintf("service '%s' not found or has no schema versions", serviceName),
        })
        return
    }

    // Convert domain entities to response format
    entities := make([]entityResponse, 0, len(latestVersion.Schema.Entities))
    for _, e := range latestVersion.Schema.Entities {
        fields := make([]fieldResponse, 0, len(e.Fields))
        for _, f := range e.Fields {
            fields = append(fields, fieldResponse{
                Name: f.Name,
                Type: f.Type,
                IsID: f.IsID,
            })
        }
        entities = append(entities, entityResponse{
            Name:   e.Name,
            Fields: fields,
        })
    }

    JSendSuccess(c, http.StatusOK, gin.H{"entities": entities})
}

// entityResponse is the API response for a single entity.
type entityResponse struct {
    Name   string          `json:"name"`
    Fields []fieldResponse `json:"fields"`
}

// fieldResponse is the API response for a single field within an entity.
type fieldResponse struct {
    Name string `json:"name"`
    Type string `json:"type"`
    IsID bool   `json:"is_id"`
}
```

### Backend — New Handler: Views List (All Tenants)

```go
// internal/governance/adapter/http/admin.go (extended)

// HandleListAllViews handles GET /admin/views.
// Returns a paginated list of all views across all tenants with optional filters.
func (h *AdminHandler) HandleListAllViews(c *gin.Context) {
    params, err := domain.ParsePagination(c.Query("limit"), c.Query("offset"))
    if err != nil {
        JSendFail(c, http.StatusBadRequest, gin.H{"pagination": err.Error()})
        return
    }

    filter := ViewListFilter{
        Tenant: c.Query("tenant"),
        Status: c.Query("status"),
        Search: c.Query("search"),
    }

    views, total, err := h.tenantPolicy.ListAllViews(c.Request.Context(), filter, params)
    if err != nil {
        JSendError(c, http.StatusInternalServerError, err.Error())
        return
    }

    if views == nil {
        views = []ViewListItem{}
    }

    meta := domain.NewPaginationMetadata(params, total)
    JSendSuccess(c, http.StatusOK, gin.H{"views": views, "pagination": meta})
}

// ViewListFilter holds filter criteria for the all-views list endpoint.
type ViewListFilter struct {
    Tenant string // filter by tenant name or ID
    Status string // "valid" or "invalid"
    Search string // case-insensitive partial match on view name
}

// ViewListItem represents a single view in the all-views list response.
type ViewListItem struct {
    ID                  string `json:"id"`
    TenantID            string `json:"tenant_id"`
    TenantName          string `json:"tenant_name"`
    ViewName            string `json:"view_name"`
    ResponseFormat      string `json:"response_format"`
    RestrictedFieldsCount int  `json:"restricted_fields_count"`
    IsValid             bool   `json:"is_valid"`
    CreatedAt           string `json:"created_at"`
}
```

### Backend — New Handler: Playground Proxy

```go
// internal/governance/adapter/http/playground_handler.go (NEW)

// PlaygroundHandler handles API Playground proxy requests.
type PlaygroundHandler struct {
    tenantPolicy *usecase.TenantPolicyManager
    serviceRepo  ServiceRepo
    httpClient   *http.Client // with 30s timeout
    fedEngineURL string       // e.g., "http://localhost:8081"
}

// NewPlaygroundHandler creates a new PlaygroundHandler.
func NewPlaygroundHandler(
    tp *usecase.TenantPolicyManager,
    svcRepo ServiceRepo,
    fedEngineURL string,
) *PlaygroundHandler {
    return &PlaygroundHandler{
        tenantPolicy: tp,
        serviceRepo:  svcRepo,
        httpClient: &http.Client{
            Timeout: 30 * time.Second,
        },
        fedEngineURL: fedEngineURL,
    }
}

// playgroundRequest is the request body for POST /admin/playground/query.
type playgroundRequest struct {
    // Federation mode fields
    TenantID string `json:"tenant_id,omitempty"`
    ViewName string `json:"view_name,omitempty"`

    // Direct service mode field
    ServiceName string `json:"service_name,omitempty"`

    // The GraphQL query to execute
    Query string `json:"query"`

    // Optional: entities to request (for federation mode)
    Entities []string `json:"entities,omitempty"`
}

// playgroundResponse is the response body for POST /admin/playground/query.
type playgroundResponse struct {
    Body           interface{} `json:"body"`
    StatusCode     int         `json:"status_code"`
    ResponseTimeMs int64       `json:"response_time_ms"`
    Error          *string     `json:"error,omitempty"`
}

// HandlePlaygroundQuery handles POST /admin/playground/query.
func (h *PlaygroundHandler) HandlePlaygroundQuery(c *gin.Context) {
    var req playgroundRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        JSendFail(c, http.StatusBadRequest, gin.H{"body": "invalid JSON request body"})
        return
    }

    if req.Query == "" {
        JSendFail(c, http.StatusBadRequest, gin.H{"query": "query is required"})
        return
    }

    var result *playgroundResponse
    var err error

    if req.TenantID != "" && req.ViewName != "" {
        // Federation mode
        result, err = h.executeFederationQuery(c.Request.Context(), req)
    } else if req.ServiceName != "" {
        // Direct service mode
        result, err = h.executeDirectQuery(c.Request.Context(), req)
    } else {
        JSendFail(c, http.StatusBadRequest, gin.H{
            "mode": "either (tenant_id + view_name) or service_name is required",
        })
        return
    }

    if err != nil {
        if strings.Contains(err.Error(), "not found") {
            JSendFail(c, http.StatusNotFound, gin.H{"target": err.Error()})
            return
        }
        if strings.Contains(err.Error(), "timeout") {
            JSendError(c, http.StatusGatewayTimeout, "query execution timed out (30s limit)")
            return
        }
        JSendError(c, http.StatusInternalServerError, err.Error())
        return
    }

    JSendSuccess(c, http.StatusOK, gin.H{"result": result})
}

// executeFederationQuery forwards the query to the Federation Engine.
func (h *PlaygroundHandler) executeFederationQuery(ctx context.Context, req playgroundRequest) (*playgroundResponse, error) {
    // 1. Lookup tenant to get API key
    // 2. Build Federation Engine URL: {fedEngineURL}/v1/data/{viewName}?entity=X&entity=Y
    // 3. Forward request with X-API-Key header
    // 4. Measure response time
    // 5. Return response body + metadata
}

// executeDirectQuery forwards the query directly to a service's GraphQL endpoint.
func (h *PlaygroundHandler) executeDirectQuery(ctx context.Context, req playgroundRequest) (*playgroundResponse, error) {
    // 1. Lookup service to get base_url
    // 2. Build service GraphQL URL: {base_url}/graphql
    // 3. Forward GraphQL query as POST body
    // 4. Measure response time
    // 5. Return response body + metadata
}
```

### Backend — Updated Routes

```go
// internal/governance/adapter/http/routes.go (additions)

// Inside protected group:

// Entity LOV (requires manage_relations — needed for relation form)
protected.GET("/services/:serviceName/entities",
    RequirePermission(domain.PermManageRelations),
    adminHandler.HandleListServiceEntities)

// Views list across all tenants (requires manage_views)
protected.GET("/views",
    RequirePermission(domain.PermManageViews),
    adminHandler.HandleListAllViews)

// API Playground (requires view_audit — read-only query execution)
protected.POST("/playground/query",
    RequirePermission(domain.PermViewAudit),
    playgroundHandler.HandlePlaygroundQuery)
```

### Backend — New Use Case Method: ListAllViews

```go
// internal/governance/usecase/tenant_policy.go (extended)

// ListAllViews returns a paginated list of all views across all tenants,
// with optional filtering by tenant, status, and search.
func (m *TenantPolicyManager) ListAllViews(
    ctx context.Context,
    filter handler.ViewListFilter,
    params domain.PaginationParams,
) ([]handler.ViewListItem, int, error) {
    // Delegates to TenantRepository.ListAllViewsPaginated
}
```

### Backend — New Repository Method

```go
// internal/governance/adapter/postgres/tenant_repo.go (extended)

// ListAllViewsPaginated returns all views across tenants with filters and pagination.
// Joins tenant_views with tenants to get tenant_name.
func (r *TenantRepo) ListAllViewsPaginated(
    ctx context.Context,
    filter ViewListFilter,
    params domain.PaginationParams,
) ([]ViewListItem, int, error) {
    // SQL:
    // SELECT tv.id, tv.tenant_id, t.name as tenant_name, tv.name as view_name,
    //        tv.response_format, tv.restricted_fields, tv.is_valid, tv.created_at
    // FROM tenant_views tv
    // JOIN tenants t ON t.id = tv.tenant_id
    // WHERE 1=1
    //   AND (t.name ILIKE $tenant OR t.id = $tenant)  -- if tenant filter
    //   AND tv.is_valid = $status                      -- if status filter
    //   AND tv.name ILIKE '%' || $search || '%'        -- if search filter
    // ORDER BY tv.created_at DESC
    // LIMIT $limit OFFSET $offset
}
```

### Frontend — Component Hierarchy (New Pages)

```mermaid
graph TB
    subgraph "App Shell (Existing)"
        AuthLayout[Auth Layout + Sidebar]
    end

    subgraph "Relations Page (Enhanced)"
        RP[Relations Page]
        CM[Create Modal - Enhanced]
        CSD[Cascading Service Dropdown]
        CED[Cascading Entity Dropdown]
        CFD[Cascading Field Dropdown]
    end

    subgraph "Views List Page (NEW)"
        VLP[Views List Page]
        VFB[View Filter Bar]
        VTF[Tenant Filter Dropdown]
        VSF[Status Filter Select]
        VSI[Search Input]
        VT[Views Table]
        VP[Pagination]
    end

    subgraph "API Playground Page (NEW)"
        PGP[Playground Page]
        PMT[Mode Tabs]
        PFS[Federation Selector]
        PDS[Direct Service Selector]
        PCE[Code Editor - Monaco]
        PRV[Result Viewer - JSON]
        PEM[Execution Metadata]
        PEP[Error Panel]
        PQH[Query History Panel]
    end

    AuthLayout --> RP
    AuthLayout --> VLP
    AuthLayout --> PGP

    RP --> CM
    CM --> CSD
    CM --> CED
    CM --> CFD

    VLP --> VFB
    VFB --> VTF
    VFB --> VSF
    VFB --> VSI
    VLP --> VT
    VLP --> VP

    PGP --> PMT
    PMT --> PFS
    PMT --> PDS
    PGP --> PCE
    PGP --> PRV
    PRV --> PEM
    PRV --> PEP
    PGP --> PQH
```

### Frontend — Entity LOV Feature (DDD Structure)

```typescript
// web/src/features/entities/domain/entity.entity.ts

export interface EntityField {
  name: string;
  type: string;
  is_id: boolean;
}

export interface ServiceEntity {
  name: string;
  fields: EntityField[];
}

// web/src/features/entities/domain/entity.repository.ts

export interface EntityRepository {
  getEntitiesByService(serviceName: string): Promise<ServiceEntity[]>;
}

// web/src/features/entities/data/entity.repository-impl.ts

import { httpClient } from "@shared/lib/http-client";
import { EntityRepository } from "../domain/entity.repository";
import { ServiceEntity } from "../domain/entity.entity";

export class EntityRepositoryImpl implements EntityRepository {
  async getEntitiesByService(serviceName: string): Promise<ServiceEntity[]> {
    const data = await httpClient.get<{ entities: ServiceEntity[] }>(
      `/admin/services/${encodeURIComponent(serviceName)}/entities`
    );
    return data.entities;
  }
}

// web/src/features/entities/hooks/use-service-entities.ts

import { useState, useEffect, useCallback } from "react";
import { ServiceEntity } from "../domain/entity.entity";
import { EntityRepositoryImpl } from "../data/entity.repository-impl";

const repo = new EntityRepositoryImpl();

export function useServiceEntities(serviceName: string | null) {
  const [entities, setEntities] = useState<ServiceEntity[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const fetch = useCallback(async () => {
    if (!serviceName) {
      setEntities([]);
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const result = await repo.getEntitiesByService(serviceName);
      // Sort entities alphabetically
      setEntities(result.sort((a, b) => a.name.localeCompare(b.name)));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to fetch entities");
      setEntities([]);
    } finally {
      setLoading(false);
    }
  }, [serviceName]);

  useEffect(() => { fetch(); }, [fetch]);

  return { entities, loading, error, retry: fetch };
}
```

### Frontend — Views List Feature (DDD Structure)

```typescript
// web/src/features/views/domain/view.entity.ts

export interface ViewListItem {
  id: string;
  tenant_id: string;
  tenant_name: string;
  view_name: string;
  response_format: string;
  restricted_fields_count: number;
  is_valid: boolean;
  created_at: string;
}

export interface ViewListFilter {
  tenant?: string;
  status?: "valid" | "invalid";
  search?: string;
}

// web/src/features/views/domain/view.repository.ts

import { PaginatedResponse } from "@shared/lib/types";
import { ViewListItem, ViewListFilter } from "./view.entity";

export interface ViewRepository {
  listAllViews(
    filter: ViewListFilter,
    params?: { limit?: number; offset?: number }
  ): Promise<PaginatedResponse<ViewListItem>>;
}

// web/src/features/views/data/view.repository-impl.ts

import { httpClient } from "@shared/lib/http-client";
import { ViewRepository } from "../domain/view.repository";
import { ViewListItem, ViewListFilter } from "../domain/view.entity";
import { PaginatedResponse, PaginationMeta } from "@shared/lib/types";

export class ViewRepositoryImpl implements ViewRepository {
  async listAllViews(
    filter: ViewListFilter,
    params?: { limit?: number; offset?: number }
  ): Promise<PaginatedResponse<ViewListItem>> {
    const queryParams = new URLSearchParams();

    if (filter.tenant) queryParams.set("tenant", filter.tenant);
    if (filter.status) queryParams.set("status", filter.status);
    if (filter.search) queryParams.set("search", filter.search);
    if (params?.limit !== undefined) queryParams.set("limit", String(params.limit));
    if (params?.offset !== undefined) queryParams.set("offset", String(params.offset));

    const query = queryParams.toString();
    const path = `/admin/views${query ? `?${query}` : ""}`;

    const data = await httpClient.get<{
      views: ViewListItem[];
      pagination: PaginationMeta;
    }>(path);

    return { items: data.views, pagination: data.pagination };
  }
}
```

### Frontend — API Playground Feature (DDD Structure)

```typescript
// web/src/features/playground/domain/playground.entity.ts

export type PlaygroundMode = "federation" | "direct";

export interface PlaygroundRequest {
  // Federation mode
  tenant_id?: string;
  view_name?: string;
  // Direct mode
  service_name?: string;
  // Common
  query: string;
  entities?: string[];
}

export interface PlaygroundResult {
  body: unknown;
  status_code: number;
  response_time_ms: number;
  error?: string;
}

export interface QueryHistoryEntry {
  id: string;
  query: string;
  mode: PlaygroundMode;
  target: string; // "tenant/view" or "service_name"
  timestamp: string;
  status_code: number;
}

// web/src/features/playground/domain/playground.repository.ts

import { PlaygroundRequest, PlaygroundResult } from "./playground.entity";

export interface PlaygroundRepository {
  executeQuery(request: PlaygroundRequest): Promise<PlaygroundResult>;
}

// web/src/features/playground/data/playground.repository-impl.ts

import { httpClient } from "@shared/lib/http-client";
import { PlaygroundRepository } from "../domain/playground.repository";
import { PlaygroundRequest, PlaygroundResult } from "../domain/playground.entity";

export class PlaygroundRepositoryImpl implements PlaygroundRepository {
  async executeQuery(request: PlaygroundRequest): Promise<PlaygroundResult> {
    const data = await httpClient.post<{ result: PlaygroundResult }>(
      "/admin/playground/query",
      request
    );
    return data.result;
  }
}

// web/src/features/playground/lib/query-history.ts

import { QueryHistoryEntry } from "../domain/playground.entity";

const STORAGE_KEY = "playground_query_history";
const MAX_HISTORY = 20;

export function getQueryHistory(): QueryHistoryEntry[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    return raw ? JSON.parse(raw) : [];
  } catch {
    return [];
  }
}

export function addToHistory(entry: QueryHistoryEntry): QueryHistoryEntry[] {
  const history = getQueryHistory();
  const updated = [entry, ...history].slice(0, MAX_HISTORY);
  localStorage.setItem(STORAGE_KEY, JSON.stringify(updated));
  return updated;
}

export function clearHistory(): void {
  localStorage.removeItem(STORAGE_KEY);
}
```

### Frontend — Enhanced Relations Form (Cascading Dropdowns)

```typescript
// web/src/app/(auth)/relations/page.tsx (enhanced Create Modal section)

// The Create Relation Modal will be updated to use cascading dropdowns:
// 1. Service dropdown (existing) → triggers entity fetch
// 2. Entity dropdown (NEW) → populated from useServiceEntities hook
// 3. Field dropdown (NEW) → populated from selected entity's fields

// Key state changes:
// - formSourceEntity: string → selected from dropdown (not free text)
// - formSourceField: string → selected from dropdown (not free text)
// - When service changes → reset entity + field, fetch new entities
// - When entity changes → reset field, populate field options from entity.fields
```

## Data Models

### Existing Tables Used (No Schema Changes Required)

Iteration 3 tidak memerlukan migrasi database baru. Semua data yang dibutuhkan sudah tersedia:

| Table | Used For | Existing Data |
|-------|----------|---------------|
| `schema_versions` | Entity LOV | `schema_metadata` JSON column berisi `{entities: [{name, fields: [{name, type, is_id}]}]}` |
| `tenant_views` | Views List | Semua kolom yang dibutuhkan sudah ada |
| `tenants` | Views List (join) | `name` untuk display di views list |
| `services` | Playground | `base_url` untuk direct mode |

### Schema Metadata Structure (Existing)

```json
// schema_versions.schema_metadata (JSONB column)
{
  "Entities": [
    {
      "Name": "Merchant",
      "Fields": [
        {"Name": "merchant_id", "Type": "string", "IsID": true},
        {"Name": "name", "Type": "string", "IsID": false},
        {"Name": "email", "Type": "string", "IsID": false},
        {"Name": "created_at", "Type": "time.Time", "IsID": false}
      ]
    },
    {
      "Name": "Product",
      "Fields": [
        {"Name": "product_id", "Type": "string", "IsID": true},
        {"Name": "merchant_id", "Type": "string", "IsID": false},
        {"Name": "name", "Type": "string", "IsID": false},
        {"Name": "price", "Type": "float64", "IsID": false}
      ]
    }
  ],
  "Relations": [
    {
      "SourceEntity": "Product",
      "SourceField": "merchant_id",
      "TargetEntity": "Merchant",
      "TargetField": "merchant_id"
    }
  ]
}
```

### API Endpoint Specifications

#### GET /admin/services/:serviceName/entities

**Headers:** `Authorization: Bearer <jwt_token>`

**Response (200):**
```json
{
  "status": "success",
  "data": {
    "entities": [
      {
        "name": "Merchant",
        "fields": [
          {"name": "merchant_id", "type": "string", "is_id": true},
          {"name": "name", "type": "string", "is_id": false},
          {"name": "email", "type": "string", "is_id": false}
        ]
      },
      {
        "name": "Product",
        "fields": [
          {"name": "product_id", "type": "string", "is_id": true},
          {"name": "merchant_id", "type": "string", "is_id": false},
          {"name": "name", "type": "string", "is_id": false},
          {"name": "price", "type": "float64", "is_id": false}
        ]
      }
    ]
  }
}
```

**Response (404 — service not found):**
```json
{
  "status": "fail",
  "data": {
    "service": "service 'unknown-service' not found or has no schema versions"
  }
}
```

#### GET /admin/views

**Headers:** `Authorization: Bearer <jwt_token>`

**Query Parameters:**
| Param | Type | Required | Description |
|-------|------|----------|-------------|
| tenant | string | No | Filter by tenant name or ID |
| status | string | No | "valid" or "invalid" |
| search | string | No | Case-insensitive partial match on view name |
| limit | int | No | Page size (default 20, max 100) |
| offset | int | No | Offset (default 0) |

**Response (200):**
```json
{
  "status": "success",
  "data": {
    "views": [
      {
        "id": "uuid",
        "tenant_id": "uuid",
        "tenant_name": "acme-corp",
        "view_name": "customer-orders",
        "response_format": "template",
        "restricted_fields_count": 3,
        "is_valid": true,
        "created_at": "2024-01-15T10:30:00Z"
      }
    ],
    "pagination": {
      "total": 25,
      "limit": 20,
      "offset": 0,
      "has_next": true
    }
  }
}
```

#### POST /admin/playground/query

**Headers:** `Authorization: Bearer <jwt_token>`

**Request Body (Federation Mode):**
```json
{
  "tenant_id": "uuid",
  "view_name": "customer-orders",
  "query": "{ customers { id name orders { id total } } }",
  "entities": ["Customer", "Order"]
}
```

**Request Body (Direct Service Mode):**
```json
{
  "service_name": "merchant-service",
  "query": "{ merchants { merchant_id name } }"
}
```

**Response (200):**
```json
{
  "status": "success",
  "data": {
    "result": {
      "body": {
        "data": {
          "customers": [
            {"id": "c1", "name": "John", "orders": [{"id": "o1", "total": 100}]}
          ]
        }
      },
      "status_code": 200,
      "response_time_ms": 145,
      "error": null
    }
  }
}
```

**Response (404 — tenant/service not found):**
```json
{
  "status": "fail",
  "data": {
    "target": "tenant 'unknown' not found"
  }
}
```

**Response (504 — timeout):**
```json
{
  "status": "error",
  "message": "query execution timed out (30s limit)",
  "code": 504
}
```

### Query History localStorage Schema

```typescript
// Key: "playground_query_history"
// Value: JSON array of QueryHistoryEntry (max 20 items)
[
  {
    "id": "uuid-v4",
    "query": "{ customers { id name } }",
    "mode": "federation",
    "target": "acme-corp/customer-orders",
    "timestamp": "2024-01-15T10:30:00Z",
    "status_code": 200
  }
]
```

## Correctness Properties

*A property is a characteristic or behavior that should hold true across all valid executions of a system—essentially, a formal statement about what the system should do. Properties serve as the bridge between human-readable specifications and machine-verifiable correctness guarantees.*

### Property 1: Entity Extraction Completeness

*For any* service with a valid schema version containing entities, the `GET /admin/services/:serviceName/entities` response SHALL include every entity from the schema metadata, and each entity SHALL contain its name and a complete list of fields with (name, type, is_id) for each field.

**Validates: Requirements 1.2**

### Property 2: Latest Version Extraction

*For any* service with multiple schema versions, the entity list endpoint SHALL return entities exclusively from the schema version with the highest version number, ignoring all previous versions.

**Validates: Requirements 1.3**

### Property 3: Cascading Field Population

*For any* entity selected in the Create Relation form (source or target side), the Field dropdown SHALL be populated with exactly the fields belonging to that entity, displaying each field's name and type information.

**Validates: Requirements 2.2, 2.4, 2.10**

### Property 4: Cascading Reset on Selection Change

*For any* change to the selected service in the Create Relation form, the Entity and Field dropdowns SHALL be reset to empty state. *For any* change to the selected entity, the Field dropdown SHALL be reset to empty state.

**Validates: Requirements 2.7, 2.8**

### Property 5: Entity Names Sorted Alphabetically

*For any* list of entities returned by the entity LOV endpoint or displayed in the Entity dropdown, the entities SHALL be ordered alphabetically by name.

**Validates: Requirements 2.9**

### Property 6: Views List Response Completeness

*For any* view returned by the `GET /admin/views` endpoint, the response item SHALL contain all required fields: view ID, tenant ID, tenant name, view name, response format, restricted fields count, is_valid status, and creation timestamp.

**Validates: Requirements 3.2**

### Property 7: Views Tenant Filter Correctness

*For any* set of views across multiple tenants and *for any* tenant filter value, the `GET /admin/views?tenant=X` response SHALL contain only views whose tenant name or tenant ID matches the filter value.

**Validates: Requirements 3.3**

### Property 8: Views Status Filter Correctness

*For any* set of views with mixed validity status and *for any* status filter ("valid" or "invalid"), the `GET /admin/views?status=X` response SHALL contain only views whose `is_valid` field matches the filter (true for "valid", false for "invalid").

**Validates: Requirements 3.4**

### Property 9: Views Search Filter Correctness

*For any* set of views and *for any* non-empty search string, the `GET /admin/views?search=X` response SHALL contain only views whose name contains the search string as a case-insensitive substring.

**Validates: Requirements 3.5**

### Property 10: Views Filter Composition (AND Logic)

*For any* set of views and *for any* combination of two or more filter parameters (tenant, status, search) applied simultaneously, the returned result set SHALL equal the intersection of applying each filter individually.

**Validates: Requirements 3.6**

### Property 11: Playground Federation Mode Routing

*For any* valid playground request with `tenant_id` and `view_name`, the proxy SHALL construct a request to the Federation Engine at `{fedEngineURL}/v1/data/{viewName}` with the tenant's API key in the `X-API-Key` header.

**Validates: Requirements 5.2**

### Property 12: Playground Direct Service Mode Routing

*For any* valid playground request with `service_name` (and no `tenant_id`), the proxy SHALL construct a POST request to `{service_base_url}/graphql` with the query in the request body.

**Validates: Requirements 5.3**

### Property 13: Playground Response Metadata Completeness

*For any* successful proxy execution (regardless of target response status), the playground response SHALL include: response body, HTTP status code from target, response time in milliseconds, and error field (null or string).

**Validates: Requirements 5.4**

### Property 14: Playground Error Passthrough

*For any* error response from the target (Federation Engine or service), the playground proxy SHALL include the original HTTP status code and error details in the response body without modification.

**Validates: Requirements 5.6**

### Property 15: Query History Prepend and Cap

*For any* existing query history state (0 to 25 entries) and *for any* new query execution, the new entry SHALL be prepended to the history list, and if the resulting list exceeds 20 items, the oldest entries SHALL be removed to maintain a maximum of 20 entries.

**Validates: Requirements 7.1, 7.5**

### Property 16: Query History Entry Display Completeness

*For any* query history entry, the history panel SHALL display: query text (truncated to 80 characters), execution mode (Federation/Direct), target identifier, timestamp, and HTTP status code.

**Validates: Requirements 7.2**

## Error Handling

### Backend Error Responses

Semua error responses mengikuti JSend format yang sudah established di v2:

| Scenario | HTTP Status | Response |
|----------|-------------|----------|
| Service not found (entities) | 404 | `{status: "fail", data: {service: "service 'X' not found or has no schema versions"}}` |
| Invalid pagination params | 400 | `{status: "fail", data: {pagination: "limit must be >= 1"}}` |
| Invalid playground request | 400 | `{status: "fail", data: {mode: "either (tenant_id + view_name) or service_name is required"}}` |
| Playground target not found | 404 | `{status: "fail", data: {target: "tenant 'X' not found"}}` |
| Playground timeout | 504 | `{status: "error", message: "query execution timed out (30s limit)", code: 504}` |
| Playground target error | 200 | `{status: "success", data: {result: {body: ..., status_code: 500, error: "..."}}}` |
| Internal server error | 500 | `{status: "error", message: "internal server error", code: 500}` |

### Frontend Error Handling Strategy

| Scenario | Handling |
|----------|----------|
| Entity fetch fails | Show error message in dropdown area + retry button |
| Views list fetch fails | Toast error + empty state with retry |
| Playground query fails (network) | Toast error "Network error" |
| Playground query returns error from target | Display in error panel (red) with status code |
| Playground timeout (504) | Display timeout message in error panel |
| Invalid form state | Disable Execute button, show inline validation |

### Playground Error Flow

```mermaid
stateDiagram-v2
    [*] --> Idle: Page loaded
    Idle --> Executing: Click Execute
    Executing --> Success: 200 + target status 2xx
    Executing --> TargetError: 200 + target status 4xx/5xx
    Executing --> ProxyError: 404/504/500 from proxy
    Executing --> NetworkError: Fetch fails

    Success --> Idle: Display result in JSON viewer
    TargetError --> Idle: Display error in red panel
    ProxyError --> Idle: Display error in red panel
    NetworkError --> Idle: Toast notification

    Idle --> Idle: Click Clear
```

## Testing Strategy

### Property-Based Testing (Backend - Go)

**Library:** `pgregory.net/rapid`

**Configuration:** Minimum 100 iterations per property test.

**Tag format:** `Feature: datahub-federation-v3, Property {number}: {property_text}`

| Property | Test File | What's Generated |
|----------|-----------|-----------------|
| 1: Entity Extraction Completeness | `tests/property/entity_lov_property_test.go` | Random SchemaMetadata with random entities/fields |
| 2: Latest Version Extraction | `tests/property/entity_lov_property_test.go` | Multiple schema versions with different version numbers |
| 5: Entity Names Sorted | `tests/property/entity_lov_property_test.go` | Random entity name lists |
| 7: Views Tenant Filter | `tests/property/views_list_property_test.go` | Random views across random tenants, random filter values |
| 8: Views Status Filter | `tests/property/views_list_property_test.go` | Random views with mixed is_valid, random status filter |
| 9: Views Search Filter | `tests/property/views_list_property_test.go` | Random views with random names, random search strings |
| 10: Views Filter Composition | `tests/property/views_list_property_test.go` | Random views, random multi-filter combinations |
| 11: Federation Mode Routing | `tests/property/playground_property_test.go` | Random tenant/view combinations |
| 12: Direct Service Mode Routing | `tests/property/playground_property_test.go` | Random service names with base URLs |
| 13: Response Metadata Completeness | `tests/property/playground_property_test.go` | Random proxy responses |
| 14: Error Passthrough | `tests/property/playground_property_test.go` | Random error responses from target |

### Frontend Property-Based Testing

**Library:** `fast-check`

**Configuration:** Minimum 100 iterations per property test.

| Property | Test File | What's Generated |
|----------|-----------|-----------------|
| 3: Cascading Field Population | `web/__tests__/property/entity-lov.property.test.ts` | Random entities with random fields |
| 4: Cascading Reset | `web/__tests__/property/entity-lov.property.test.ts` | Random service/entity selection sequences |
| 6: Views Response Completeness | `web/__tests__/property/views-list.property.test.ts` | Random view list items |
| 15: Query History Cap | `web/__tests__/property/playground-history.property.test.ts` | Random history states + new entries |
| 16: History Entry Display | `web/__tests__/property/playground-history.property.test.ts` | Random history entries |

### Unit Tests (Example-Based)

| Area | Test Focus |
|------|-----------|
| Entity Handler | Service not found (404), service with no schema (404), successful extraction |
| Views List Handler | No filters, single filter, multiple filters, empty results |
| Playground Handler | Missing query (400), invalid mode (400), timeout (504), success |
| Frontend Entity LOV | Loading state, error state, retry, dropdown population |
| Frontend Views List | Filter bar interaction, pagination, row click navigation |
| Frontend Playground | Mode switching, execute flow, clear, placeholder templates |
| Frontend Query History | Add entry, max cap, clear history, restore from history |

### Integration Tests

| Scenario | What's Tested |
|----------|--------------|
| Entity LOV end-to-end | Sync schema → call entities endpoint → verify correct entities returned |
| Views List with real DB | Create tenants + views → query with filters → verify results |
| Playground Federation mode | Start Federation Engine → proxy query → verify response |
| Playground Direct mode | Start mock service → proxy query → verify response |

### Test Generators (Rapid - New)

```go
// tests/property/generators/entity_gen.go (extend existing)

// EntitySchemaGen generates a random EntitySchema with random fields.
func EntitySchemaGen() *rapid.Generator[domain.EntitySchema]

// SchemaMetadataGen generates a random SchemaMetadata with 1-10 entities.
func SchemaMetadataGen() *rapid.Generator[domain.SchemaMetadata]

// SchemaVersionGen generates a random SchemaVersion with metadata.
func SchemaVersionGen(serviceName string) *rapid.Generator[domain.SchemaVersion]

// tests/property/generators/view_gen.go (NEW)

// ViewListItemGen generates a random ViewListItem.
func ViewListItemGen() *rapid.Generator[handler.ViewListItem]

// ViewListFilterGen generates a random ViewListFilter.
func ViewListFilterGen(tenants []string) *rapid.Generator[handler.ViewListFilter]
```

### Test Generators (fast-check - New)

```typescript
// web/__tests__/generators/entity.gen.ts

import * as fc from "fast-check";
import { ServiceEntity, EntityField } from "@/features/entities/domain/entity.entity";

export const entityFieldArb: fc.Arbitrary<EntityField> = fc.record({
  name: fc.string({ minLength: 1, maxLength: 30 }).filter(s => /^[a-z_]+$/.test(s)),
  type: fc.oneof(fc.constant("string"), fc.constant("int"), fc.constant("float64"), fc.constant("bool"), fc.constant("time.Time")),
  is_id: fc.boolean(),
});

export const serviceEntityArb: fc.Arbitrary<ServiceEntity> = fc.record({
  name: fc.string({ minLength: 1, maxLength: 30 }).filter(s => /^[A-Z][a-zA-Z]*$/.test(s)),
  fields: fc.array(entityFieldArb, { minLength: 1, maxLength: 10 }),
});

// web/__tests__/generators/playground.gen.ts

import * as fc from "fast-check";
import { QueryHistoryEntry, PlaygroundMode } from "@/features/playground/domain/playground.entity";

export const queryHistoryEntryArb: fc.Arbitrary<QueryHistoryEntry> = fc.record({
  id: fc.uuid(),
  query: fc.string({ minLength: 5, maxLength: 200 }),
  mode: fc.oneof(fc.constant("federation" as PlaygroundMode), fc.constant("direct" as PlaygroundMode)),
  target: fc.string({ minLength: 3, maxLength: 50 }),
  timestamp: fc.date().map(d => d.toISOString()),
  status_code: fc.oneof(fc.constant(200), fc.constant(400), fc.constant(500)),
});
```
