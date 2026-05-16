# Requirements Document: Datahub Federation v3

## Introduction

Dokumen ini mendefinisikan requirements untuk Iteration 3 dari Datahub Federation. Iteration ini berfokus pada tiga fitur utama yang teridentifikasi sebagai gap di Iteration 2: (1) Entity List of Values (LOV) pada form Create Cross-Service Relation agar Entity dan Field menggunakan dropdown dari data schema sync, bukan free text input; (2) Views List Page — halaman dedicated untuk melihat semua views yang sudah dibuat across all tenants; dan (3) API Playground — UI interaktif terintegrasi di dashboard untuk testing Federation Engine dan service endpoints, mirip GraphiQL/GraphQL Playground.

## Glossary

- **Governance_Registry**: Komponen Control Plane yang menyimpan metadata schema, konfigurasi tenant, dan daftar endpoint API Source.
- **Federation_Engine**: Komponen Data Plane berupa Go HTTP server yang menerima request dari tenant dan mengorkestrasi pengambilan data dari API Source.
- **Admin_API**: HTTP REST API yang disediakan oleh Governance_Registry untuk operasi manajemen (tenants, views, services, relations, audit, schemas).
- **Governance_Dashboard**: Web-based UI (Next.js/TypeScript) yang mengkonsumsi Admin_API untuk manajemen sistem.
- **Schema_Registry**: Komponen di dalam Governance_Registry yang menyimpan metadata schema (entities, fields, relations) per service beserta version history.
- **Entity_LOV**: List of Values — daftar entities yang ter-register per service, diambil dari data schema sync yang tersimpan di Schema_Registry.
- **Field_LOV**: List of Values — daftar fields yang dimiliki oleh entity tertentu, diambil dari data schema sync yang tersimpan di Schema_Registry.
- **Cross_Service_Relation**: Relasi antar entitas dari API Source yang berbeda, didefinisikan oleh admin melalui form di Governance Dashboard.
- **Tenant_View**: Konfigurasi view milik tenant yang mendefinisikan entities, response format, restricted fields, dan response template.
- **Views_List_Page**: Halaman di Governance Dashboard yang menampilkan semua Tenant_View dari seluruh tenant dalam satu tabel terpaginasi.
- **API_Playground**: Komponen UI interaktif di Governance Dashboard untuk mengirim query ke Federation Engine atau langsung ke service endpoint, menampilkan response, timing, dan errors.
- **GraphQL_Query**: Query string dalam format GraphQL yang dikirim ke Federation Engine untuk mengambil data dari satu atau lebih API Source.
- **Query_Execution_Result**: Hasil eksekusi query di API Playground yang mencakup response body, HTTP status, response time, dan error details.
- **Service_Endpoint**: URL endpoint dari API Source yang terdaftar di Governance Registry, dapat di-hit langsung melalui API Playground.

## Requirements

### Requirement 1: Entity List Endpoint per Service

**User Story:** Sebagai Platform Engineer, saya ingin mendapatkan daftar entities yang ter-register per service melalui Admin API, sehingga frontend dapat menampilkan dropdown Entity pada form Create Relation tanpa free text input.

#### Acceptance Criteria

1. THE Admin_API SHALL provide a GET /admin/services/:serviceName/entities endpoint that returns a list of entities registered for the specified service.
2. WHEN the GET /admin/services/:serviceName/entities endpoint is called, THE Admin_API SHALL return for each entity: entity name and list of fields (field name, field type, is_id flag).
3. WHEN the GET /admin/services/:serviceName/entities endpoint is called, THE Admin_API SHALL retrieve entity data from the latest schema version stored in the Schema_Registry for the specified service.
4. IF the specified service does not exist in the Schema_Registry, THEN THE Admin_API SHALL return HTTP status 404 with a descriptive error message indicating the service is not found.
5. IF the specified service has no schema versions registered, THEN THE Admin_API SHALL return HTTP status 404 with a descriptive error message indicating no schema is available for the service.

### Requirement 2: Entity LOV pada Form Create Relation

**User Story:** Sebagai Platform Engineer, saya ingin field Entity dan Field pada form Create Cross-Service Relation menggunakan dropdown yang menampilkan data dari schema sync, sehingga saya tidak perlu mengetik manual dan terhindar dari typo.

#### Acceptance Criteria

1. WHEN the user selects a source service in the Create Relation form, THE Governance_Dashboard SHALL fetch the list of entities for that service from the GET /admin/services/:serviceName/entities endpoint and populate the source Entity dropdown.
2. WHEN the user selects a source entity in the Create Relation form, THE Governance_Dashboard SHALL populate the source Field dropdown with the fields belonging to the selected entity.
3. WHEN the user selects a target service in the Create Relation form, THE Governance_Dashboard SHALL fetch the list of entities for that service from the GET /admin/services/:serviceName/entities endpoint and populate the target Entity dropdown.
4. WHEN the user selects a target entity in the Create Relation form, THE Governance_Dashboard SHALL populate the target Field dropdown with the fields belonging to the selected entity.
5. WHILE the entity list is being fetched from the API, THE Governance_Dashboard SHALL display a loading indicator on the Entity dropdown.
6. IF the entity list fetch fails, THEN THE Governance_Dashboard SHALL display an error message in the Entity dropdown area and allow the user to retry.
7. WHEN the user changes the selected service, THE Governance_Dashboard SHALL reset the Entity and Field dropdowns to empty state and fetch the new entity list.
8. WHEN the user changes the selected entity, THE Governance_Dashboard SHALL reset the Field dropdown to empty state and populate it with fields from the newly selected entity.
9. THE Governance_Dashboard Entity dropdown SHALL display entity names sorted alphabetically.
10. THE Governance_Dashboard Field dropdown SHALL display field names with their type information (e.g., "customer_id (string)").

### Requirement 3: Views List Page — All Views Across Tenants

**User Story:** Sebagai Platform Engineer, saya ingin melihat semua views yang sudah dibuat dari seluruh tenant dalam satu halaman, sehingga saya dapat memantau konfigurasi view secara keseluruhan tanpa harus membuka setiap tenant satu per satu.

#### Acceptance Criteria

1. THE Admin_API SHALL provide a GET /admin/views endpoint that returns a paginated list of all Tenant_View entries across all tenants.
2. WHEN the GET /admin/views endpoint is called, THE Admin_API SHALL return for each view: view ID, tenant ID, tenant name, view name, response format, restricted fields count, validation status (is_valid), and creation timestamp.
3. WHEN the GET /admin/views endpoint is called with a `tenant` query parameter, THE Admin_API SHALL return only views belonging to the specified tenant (matched by tenant name or tenant ID).
4. WHEN the GET /admin/views endpoint is called with a `status` query parameter of value "valid" or "invalid", THE Admin_API SHALL return only views matching the specified validation status.
5. WHEN the GET /admin/views endpoint is called with a `search` query parameter, THE Admin_API SHALL return only views whose name contains the search string (case-insensitive partial match).
6. WHEN multiple filter parameters are provided simultaneously, THE Admin_API SHALL apply all filters using AND logic.

### Requirement 4: Views List Page — Frontend

**User Story:** Sebagai Platform Engineer, saya ingin halaman Views List di Governance Dashboard menampilkan semua views dengan filter dan navigasi, sehingga saya dapat dengan cepat menemukan dan mengelola view tertentu.

#### Acceptance Criteria

1. THE Governance_Dashboard SHALL provide a dedicated Views List page accessible from the main navigation sidebar.
2. THE Governance_Dashboard Views List page SHALL display a table with columns: Tenant Name, View Name, Response Format, Restricted Fields (count), Status (valid/invalid badge), and Created At.
3. THE Governance_Dashboard Views List page SHALL provide a filter bar with: tenant filter (dropdown of all tenants), status filter (All/Valid/Invalid), and search input (by view name).
4. WHEN the user applies a filter, THE Governance_Dashboard SHALL update the table results immediately by calling the GET /admin/views endpoint with the corresponding query parameters.
5. THE Governance_Dashboard Views List page SHALL support pagination with configurable page size (10, 20, 50 items per page).
6. WHEN the user clicks on a view row, THE Governance_Dashboard SHALL navigate to the tenant detail page showing that specific view configuration.
7. THE Governance_Dashboard Views List page SHALL display a status badge: green "Valid" for is_valid=true and red "Invalid" for is_valid=false.
8. WHILE the views data is being fetched, THE Governance_Dashboard SHALL display a loading skeleton on the table area.
9. IF the views fetch fails, THEN THE Governance_Dashboard SHALL display an error message using the Toast Notification system and show an empty state with retry option.

### Requirement 5: API Playground — Backend Proxy Endpoint

**User Story:** Sebagai Platform Engineer, saya ingin backend menyediakan proxy endpoint untuk API Playground, sehingga dashboard dapat mengirim query ke Federation Engine atau service endpoint tanpa masalah CORS.

#### Acceptance Criteria

1. THE Admin_API SHALL provide a POST /admin/playground/query endpoint that proxies a GraphQL query to the Federation Engine on behalf of the authenticated user.
2. WHEN the POST /admin/playground/query endpoint is called with a tenant_id and view_name in the request body, THE Admin_API SHALL forward the GraphQL query to the Federation Engine using the specified tenant's API key and view configuration.
3. WHEN the POST /admin/playground/query endpoint is called with a service_name in the request body (without tenant_id), THE Admin_API SHALL forward the query directly to the specified service's GraphQL endpoint.
4. THE Admin_API playground query response SHALL include: response body (raw JSON from the target), HTTP status code from the target, response time in milliseconds, and any error details.
5. IF the specified tenant or service does not exist, THEN THE Admin_API SHALL return HTTP status 404 with a descriptive error message.
6. IF the target service or Federation Engine returns an error, THEN THE Admin_API SHALL return the error details in the response body with the original HTTP status code from the target.
7. THE Admin_API playground endpoint SHALL enforce a maximum query timeout of 30 seconds and return HTTP status 504 if the target does not respond within that time.

### Requirement 6: API Playground — Frontend UI

**User Story:** Sebagai Platform Engineer, saya ingin UI interaktif di dashboard untuk mengirim query ke Federation Engine atau service endpoint, sehingga saya dapat testing dan debugging tanpa perlu tools eksternal seperti Postman atau GraphiQL.

#### Acceptance Criteria

1. THE Governance_Dashboard SHALL provide a dedicated API Playground page accessible from the main navigation sidebar.
2. THE Governance_Dashboard API Playground SHALL provide two execution modes selectable via tabs: "Federation Query" (query via tenant + view) and "Direct Service" (query langsung ke service endpoint).
3. WHEN the user selects "Federation Query" mode, THE Governance_Dashboard SHALL display dropdowns for selecting a tenant and a view belonging to that tenant.
4. WHEN the user selects "Direct Service" mode, THE Governance_Dashboard SHALL display a dropdown for selecting a registered service.
5. THE Governance_Dashboard API Playground SHALL provide a code editor area for writing GraphQL queries with syntax highlighting.
6. WHEN the user clicks the "Execute" button, THE Governance_Dashboard SHALL send the query to the POST /admin/playground/query endpoint and display the result.
7. THE Governance_Dashboard API Playground SHALL display the query result in a formatted JSON viewer with syntax highlighting.
8. THE Governance_Dashboard API Playground SHALL display execution metadata: HTTP status code (with color coding), response time in milliseconds, and response size in bytes.
9. IF the query execution returns an error, THEN THE Governance_Dashboard SHALL display the error details in a distinct error panel with red styling.
10. WHILE the query is being executed, THE Governance_Dashboard SHALL display a loading indicator on the Execute button and disable it to prevent duplicate submissions.
11. THE Governance_Dashboard API Playground SHALL provide a "Clear" button that resets the query editor and result panel.
12. THE Governance_Dashboard API Playground query editor SHALL provide a default placeholder query template based on the selected mode (Federation or Direct Service).

### Requirement 7: API Playground — Query History

**User Story:** Sebagai Platform Engineer, saya ingin API Playground menyimpan history query yang sudah dieksekusi, sehingga saya dapat dengan mudah menjalankan ulang query sebelumnya tanpa mengetik ulang.

#### Acceptance Criteria

1. THE Governance_Dashboard API Playground SHALL store the last 20 executed queries in browser localStorage.
2. THE Governance_Dashboard API Playground SHALL display a query history panel showing: query text (truncated to 80 characters), execution mode (Federation/Direct), target (tenant+view or service name), timestamp, and HTTP status of the result.
3. WHEN the user clicks on a history entry, THE Governance_Dashboard SHALL populate the query editor with the stored query and set the execution mode and target selections accordingly.
4. THE Governance_Dashboard API Playground SHALL provide a "Clear History" button that removes all stored query history from localStorage.
5. WHEN a new query is executed, THE Governance_Dashboard SHALL prepend it to the history list and remove the oldest entry if the list exceeds 20 items.

