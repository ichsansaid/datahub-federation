# Iteration 3 Summary — Datahub Federation

## Status: Implementation ✅ Complete (with pending architectural change)

## What Was Accomplished

Seluruh spec Iteration 3 (9 phases, 47 tasks) telah diimplementasi, mencakup: (1) Entity LOV endpoint + cascading dropdowns pada form Create Relation, (2) Views List page dengan cross-tenant visibility dan filters, dan (3) API Playground dengan code editor, result viewer, dan query history.

---

## Phases Completed

| Phase | Status | Deliverables |
|-------|--------|--------------|
| 1. Entity LOV Backend | ✅ | GET /admin/services/:serviceName/entities, GetLatestVersion, property tests |
| 2. Entity LOV Frontend | ✅ | Cascading dropdowns (service → entity → field), useServiceEntities hook, property tests |
| 3. Checkpoint Phase 1 & 2 | ✅ | All tests pass |
| 4. Views List Backend | ✅ | GET /admin/views with filters (tenant, status, search), AND logic, pagination |
| 5. Views List Frontend | ✅ | Views List page, filter bar, pagination, row click navigation, sidebar nav |
| 6. Checkpoint Phase 3 & 4 | ✅ | All tests pass |
| 7. API Playground Backend | ✅ | POST /admin/playground/query proxy handler (to be replaced — see feedback) |
| 8. API Playground Frontend | ✅ | Mode tabs, Monaco Editor, result viewer, query history (localStorage) |
| 9. Final Checkpoint | ✅ | All tests pass |

---

## Gaps Addressed from Iteration 2

| Gap (from Iteration 2) | Resolution |
|-------------------------|------------|
| Entity field harus LOV dari registered entities | ✅ Cascading dropdowns: service → entity → field |
| Views list page | ✅ Dedicated page with cross-tenant visibility, filters, pagination |
| API Playground UI | ✅ Integrated playground with Federation + Direct Service modes |

---

## New Backend Features

### Entity LOV Endpoint

- `GET /admin/services/:serviceName/entities` — returns entities + fields from latest schema version
- Extracts from `schema_versions.schema_metadata` JSON (no new tables needed)
- Sorted alphabetically by entity name
- 404 if service not found or has no schema versions

### Views List Endpoint

- `GET /admin/views` — paginated list of all views across all tenants
- Filters: `tenant` (ILIKE name OR exact ID), `status` (valid/invalid), `search` (name ILIKE)
- AND logic for multiple filters
- JOIN `tenant_views` with `tenants` for tenant_name

### API Playground Proxy (⚠️ To Be Replaced)

- `POST /admin/playground/query` — proxy endpoint for playground queries
- Federation mode: forwards to Federation Engine with tenant API key
- Direct mode: forwards to service GraphQL endpoint
- 30s timeout, error passthrough

---

## New Frontend Features

### Entity LOV — Cascading Dropdowns

- Service dropdown → fetches entities → Entity dropdown → populates Field dropdown
- Loading indicator while fetching entities
- Error handling with retry
- Field names displayed with type info (e.g., "customer_id (string)")
- Reset behavior: service change resets entity + field; entity change resets field

### Views List Page

- Table: Tenant Name, View Name, Response Format, Restricted Fields (count), Status badge, Created At
- Filter bar: tenant dropdown, status select (All/Valid/Invalid), search input
- Pagination with configurable page size (10, 20, 50)
- Row click navigates to tenant detail page
- Added to sidebar navigation

### API Playground

- Mode tabs: "Federation Query" and "Direct Service"
- Monaco Editor with GraphQL syntax highlighting
- Execute/Clear buttons with loading state
- Result viewer: formatted JSON, status code badge (color-coded), response time, response size
- Error panel with red styling
- Query history (localStorage, max 20 entries, prepend + cap)
- History panel: truncated query, mode, target, timestamp, status code
- Clear History button

---

## Property Tests Added (Iteration 3)

| Property | Description | Test File |
|----------|-------------|-----------|
| Property 1 | Entity Extraction Completeness | `tests/property/entity_lov_property_test.go` |
| Property 2 | Latest Version Extraction | `tests/property/entity_lov_property_test.go` |
| Property 3 | Cascading Field Population | `web/__tests__/property/entity-lov.property.test.ts` |
| Property 4 | Cascading Reset on Selection Change | `web/__tests__/property/entity-lov.property.test.ts` |
| Property 5 | Entity Names Sorted Alphabetically | `tests/property/entity_lov_property_test.go` |
| Property 6 | Views List Response Completeness | `web/__tests__/property/views-list.property.test.ts` |
| Property 7 | Views Tenant Filter Correctness | `tests/property/views_list_property_test.go` |
| Property 8 | Views Status Filter Correctness | `tests/property/views_list_property_test.go` |
| Property 9 | Views Search Filter Correctness | `tests/property/views_list_property_test.go` |
| Property 10 | Views Filter Composition (AND Logic) | `tests/property/views_list_property_test.go` |
| Property 11 | Playground Federation Mode Routing | `tests/property/playground_property_test.go` |
| Property 12 | Playground Direct Service Mode Routing | `tests/property/playground_property_test.go` |
| Property 13 | Playground Response Metadata Completeness | `tests/property/playground_property_test.go` |
| Property 14 | Playground Error Passthrough | `tests/property/playground_property_test.go` |
| Property 15 | Query History Prepend and Cap | `web/__tests__/property/playground-history.property.test.ts` |
| Property 16 | Query History Entry Display Completeness | `web/__tests__/property/playground-history.property.test.ts` |

---

## Test Coverage (Iteration 3 Additions)

| Category | Count | Framework |
|----------|-------|-----------|
| Go property tests (new) | 16 properties | `pgregory.net/rapid` |
| Go unit tests (new) | ~20 tests (entity LOV, views list, playground handlers) | `testing` |
| TypeScript property tests (new) | 9 test functions | `fast-check` + `vitest` |
| **Total new tests** | **~45+ tests** | All pass |

### Cumulative Test Count (Iteration 1 + 2 + 3)

| Category | Count |
|----------|-------|
| Go tests (unit + property + integration) | ~255+ |
| TypeScript tests (unit + property) | ~77+ |
| **Grand Total** | **~330+ tests** |

---

## Bug Fixes During Iteration 3

| Bug | Fix |
|-----|-----|
| `generateVersionID` non-deterministic (SHA256 + time.Now()) causing 6 test failures | Changed to deterministic format `{serviceName}-v{version}` |
| `viewResponse.RestrictedFields` with `omitempty` causing frontend TypeError | Removed `omitempty` tag so empty arrays serialize as `[]` |

---

## Key Technical Decisions (Iteration 3)

| Decision | Rationale |
|----------|-----------|
| Extract entities from `schema_metadata` JSON | Data already available from schema sync, no new tables needed |
| Cascading dropdown (service → entity → field) | Natural UX for hierarchical data, prevents typos |
| Views list endpoint terpisah dari per-tenant views | Cross-tenant visibility without multiple API calls |
| Monaco Editor for code editor | Industry standard, built-in GraphQL syntax highlighting |
| Query history di localStorage | Simple, no server-side persistence needed, per-user without auth complexity |
| Timeout 30 detik pada playground proxy | Prevents long-running queries from blocking server |

---

## ⚠️ Feedback & Architectural Change (Pending Implementation)

### API Playground: Proxy → Client-Direct

**Feedback:** API Playground seharusnya BUKAN proxy. Client (browser) yang langsung hit URL target, bukan backend yang mem-forward request.

**Current (Proxy):**
```
Browser → POST /admin/playground/query → Governance Registry → Federation Engine / Service
```

**Target (Client-Direct):**
```
Browser → GET http://localhost:8081/v1/data/{viewName}?entity=X (Federation mode)
Browser → POST http://localhost:8081/v1/service/{serviceName}/graphql (Direct mode)
```

**Changes Required:**

1. **Federation Engine — New Endpoint:**
   - `POST /v1/service/:serviceName/graphql` — direct service query lewat Federation Engine
   - Tetap pakai `X-API-Key` header untuk auth
   - Federation Engine resolve service URL dan forward GraphQL query

2. **Frontend Playground — Refactor:**
   - Hapus call ke `POST /admin/playground/query`
   - Federation mode: frontend langsung hit `GET {FEDERATION_URL}/v1/data/{viewName}?entity=X`
   - Direct mode: frontend langsung hit `POST {FEDERATION_URL}/v1/service/{serviceName}/graphql`
   - API key otomatis di-set dari tenant yang dipilih (tanpa user input manual)

3. **Backend Proxy — Deprecate:**
   - `POST /admin/playground/query` di Governance Registry bisa dihapus
   - PlaygroundHandler tidak lagi diperlukan

4. **API Key Auto-Fill:**
   - Frontend ambil API key dari tenant yang sedang login / tenant yang dipilih di dropdown
   - Otomatis set `X-API-Key` header pada request ke Federation Engine

**Status:** Belum diimplementasi. Akan dikerjakan sebagai follow-up.

---

## Remaining Gaps (for Iteration 4)

### Backend

| Gap | Priority |
|-----|----------|
| Federation Engine: `POST /v1/service/:serviceName/graphql` endpoint | **Critical** (needed for Playground refactor) |
| Playground proxy removal (setelah client-direct selesai) | High |
| Structured logging (slog/zerolog) | Medium |
| CI/CD pipeline | Medium |
| Performance benchmarking | Medium |
| Real DB integration tests (testcontainers) | Medium |

### Frontend

| Gap | Priority |
|-----|----------|
| Playground refactor: client-direct instead of proxy | **Critical** |
| API key auto-fill from selected tenant | **Critical** |
| Playground: Query builder UI — tombol entity/field picker untuk construct query (seperti Hasura Explorer) | High |
| View detail page: tampilkan entities yang bisa diakses oleh view + help construct query URL | High |
| Entity whitelist per view: admin bisa restrict entity mana yang boleh di-query lewat view tertentu | High |
| Playground: saat pilih view, otomatis tampilkan available entities untuk di-query | High |
| Edit View: Root Entity dan Fields harus dropdown (LOV dari schema sync), bukan free text | High |
| Edit View: Pindah dari modal ke halaman/menu terpisah (less compact, better UX) | High |
| Schema page: Tampilkan detail schema (entities, fields, types) dalam view-only mode | High |
| E2E tests (Playwright/Cypress) | Medium |
| User management page | Low |
| Dark mode | Low |

### Examples

| Gap | Priority |
|-----|----------|
| Tambah `examples/order-service` sebagai contoh API source ketiga | High |

### Testing

| Gap | Priority |
|-----|----------|
| Property tests for new direct service endpoint | High |
| Load testing / benchmarks | Medium |
| Frontend component tests (more coverage) | Low |

---

## Running the System

```bash
# Start everything
docker compose up --build

# Access points:
# Dashboard:        http://localhost:3000
# Governance API:   http://localhost:8079
# Federation API:   http://localhost:8081
# Merchant Service: http://localhost:8082
# Customer Service: http://localhost:8083

# Default admin credentials:
# Username: admin
# Password: admin123

# Run Go tests
go test ./... -count=1

# Run frontend tests
cd web && npx vitest run
```
