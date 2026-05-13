# Requirements Document: Datahub Federation v2

## Introduction

Dokumen ini mendefinisikan requirements untuk Iteration 2 dari Datahub Federation. Iteration ini berfokus pada gap yang teridentifikasi di Iteration 1: backend endpoints yang belum diimplementasi, property tests yang hilang, Role-Based Access Control (RBAC) untuk Governance Dashboard, pagination di semua list endpoints, infrastructure improvements (structured logging, CI/CD, linting, Schema_Gen_CLI), dan frontend improvements (toast notifications, form validation, koneksi ke real backend endpoints).

## Glossary

- **Governance_Registry**: Komponen Control Plane yang menyimpan metadata schema, konfigurasi tenant, dan daftar endpoint API Source.
- **Federation_Engine**: Komponen Data Plane berupa Go HTTP server yang menerima request dari tenant dan mengorkestrasi pengambilan data dari API Source.
- **Admin_API**: HTTP REST API yang disediakan oleh Governance_Registry untuk operasi manajemen (tenants, views, services, relations, audit, schemas).
- **Governance_Dashboard**: Web-based UI (Next.js/TypeScript) yang mengkonsumsi Admin_API untuk manajemen sistem.
- **RBAC_System**: Sistem Role-Based Access Control yang mengatur autentikasi dan otorisasi pengguna Governance Dashboard dan Admin API.
- **User_Account**: Akun pengguna dashboard dengan username, password (hashed), dan role assignment.
- **Role**: Kumpulan permissions yang dapat di-assign ke User_Account (contoh: admin, viewer, operator).
- **Permission**: Hak akses granular untuk operasi tertentu (contoh: manage_tenants, view_audit, manage_relations).
- **Audit_Log**: Catatan aktivitas yang mencatat tenant mana yang memanggil data apa, kapan, dan berapa lama proses berlangsung.
- **Schema_Version**: Versi dari metadata schema API Source yang disimpan di Schema_Registry.
- **Cross_Service_Relation**: Relasi antar entitas dari API Source yang berbeda, didefinisikan oleh admin.
- **Pagination_Metadata**: Informasi pagination dalam response (total items, current page/offset, limit, has_next).
- **Schema_Gen_CLI**: CLI tool yang mem-parse kode Go (struct tags `datahub`) dan menghasilkan JSON metadata schema untuk validasi di CI/CD pipeline.
- **Structured_Logger**: Logging system yang menghasilkan output terstruktur (JSON) dengan level, timestamp, dan context fields.
- **Toast_Notification**: Komponen UI yang menampilkan feedback sementara kepada pengguna (success, error, warning, info).

## Requirements

### Requirement 1: Audit Log Endpoint

**User Story:** Sebagai Platform Engineer, saya ingin melihat audit logs melalui Admin API dengan filter berdasarkan tenant, view, date range, dan status, sehingga saya dapat melacak aktivitas sistem dan mendiagnosis masalah.

#### Acceptance Criteria

1. THE Admin_API SHALL provide a GET /admin/audit endpoint that returns a paginated list of Audit_Log entries.
2. WHEN the GET /admin/audit request includes a `tenant` query parameter, THE Admin_API SHALL return only Audit_Log entries matching the specified tenant identifier.
3. WHEN the GET /admin/audit request includes a `view` query parameter, THE Admin_API SHALL return only Audit_Log entries matching the specified view name.
4. WHEN the GET /admin/audit request includes `start_date` and `end_date` query parameters, THE Admin_API SHALL return only Audit_Log entries with timestamps within the specified date range (inclusive).
5. WHEN the GET /admin/audit request includes a `status` query parameter, THE Admin_API SHALL return only Audit_Log entries matching the specified HTTP response status code or status category (2xx, 4xx, 5xx).
6. WHEN multiple filter parameters are provided simultaneously, THE Admin_API SHALL apply all filters using AND logic, returning only entries that match all specified criteria.
7. IF the GET /admin/audit request contains an invalid date format, THEN THE Admin_API SHALL reject the request with HTTP status 400 and a descriptive error message specifying the expected date format (RFC3339).

### Requirement 2: Schema Version History Endpoint

**User Story:** Sebagai Platform Engineer, saya ingin melihat riwayat versi schema per service melalui Admin API, sehingga saya dapat melacak evolusi schema dan memahami perubahan yang terjadi.

#### Acceptance Criteria

1. THE Admin_API SHALL provide a GET /admin/schemas/:service/versions endpoint that returns a paginated list of Schema_Version entries for the specified service.
2. WHEN the GET /admin/schemas/:service/versions endpoint is called, THE Admin_API SHALL return Schema_Version entries ordered by creation date descending (newest first).
3. WHEN the GET /admin/schemas/:service/versions endpoint is called, THE Admin_API SHALL include for each version: version ID, schema content, change summary (added/removed/modified fields), compatibility status, and creation timestamp.
4. IF the specified service does not exist in the Schema_Registry, THEN THE Admin_API SHALL return HTTP status 404 with a descriptive error message.

### Requirement 3: Cross-Service Relations List and Delete Endpoints

**User Story:** Sebagai Platform Engineer, saya ingin melihat daftar semua cross-service relations dan menghapus relation yang tidak diperlukan lagi, sehingga saya dapat mengelola relasi antar service secara efektif.

#### Acceptance Criteria

1. THE Admin_API SHALL provide a GET /admin/relations/cross-service endpoint that returns a paginated list of all Cross_Service_Relation entries.
2. WHEN the GET /admin/relations/cross-service endpoint is called, THE Admin_API SHALL return for each relation: relation ID, source service, source entity, source field, target service, target entity, target field, and creation timestamp.
3. THE Admin_API SHALL provide a DELETE /admin/relations/:id endpoint that removes the specified Cross_Service_Relation.
4. WHEN the DELETE /admin/relations/:id endpoint is called with a valid relation ID, THE Admin_API SHALL remove the relation and return HTTP status 204 (No Content).
5. IF the DELETE /admin/relations/:id endpoint is called with a relation ID that does not exist, THEN THE Admin_API SHALL return HTTP status 404 with a descriptive error message.

### Requirement 4: Missing Property Tests

**User Story:** Sebagai developer, saya ingin property-based tests yang teridentifikasi hilang di Iteration 1 diimplementasi, sehingga correctness properties dari sistem tervalidasi secara formal.

#### Acceptance Criteria

1. THE test suite SHALL include Property 6 (Authentication Invariant): FOR ALL valid tenant requests, the Federation_Engine SHALL always invoke the configured authentication mechanism before processing the request, and FOR ALL requests with invalid credentials, the Federation_Engine SHALL reject the request without invoking any API Source.
2. THE test suite SHALL include Property 7 (View Resolution Correctness): FOR ALL authenticated tenant requests with a valid view name, the Federation_Engine SHALL resolve the correct Tenant_View configuration, and the resolved view SHALL match the view stored in the Tenant_Policy_Manager for that tenant and view name combination.
3. THE test suite SHALL include Property 26 (Cache-First Read Pattern): FOR ALL schema metadata and tenant configuration reads by the Federation_Engine, the system SHALL check the cache first, and WHEN the cache contains the requested data, the system SHALL NOT query PostgreSQL.

### Requirement 5: Role-Based Access Control (RBAC)

**User Story:** Sebagai Platform Engineer, saya ingin Governance Dashboard dan Admin API dilindungi oleh sistem RBAC, sehingga hanya pengguna yang berwenang yang dapat mengakses dan memodifikasi konfigurasi sistem.

#### Acceptance Criteria

1. THE RBAC_System SHALL support User_Account entities with username, hashed password (bcrypt), display name, assigned roles, and account status (active/inactive).
2. THE RBAC_System SHALL support predefined roles: "admin" (full access), "operator" (manage tenants, views, relations), and "viewer" (read-only access to all data).
3. THE RBAC_System SHALL define permissions: manage_tenants, manage_views, manage_services, manage_relations, view_audit, manage_schemas, manage_users.
4. THE Admin_API SHALL provide a POST /admin/auth/login endpoint that accepts username and password, validates credentials, and returns a JWT token with user identity and roles.
5. THE Admin_API SHALL provide a POST /admin/auth/logout endpoint that invalidates the current session token.
6. THE Admin_API SHALL provide a GET /admin/auth/me endpoint that returns the current authenticated user's profile and permissions.
7. WHEN a request to any Admin_API endpoint (except login) does not include a valid JWT token, THE Admin_API SHALL reject the request with HTTP status 401 and an error message "unauthorized".
8. WHEN a request to an Admin_API endpoint requires a permission that the authenticated user's role does not include, THE Admin_API SHALL reject the request with HTTP status 403 and an error message specifying the required permission.
9. THE Governance_Dashboard SHALL provide a login page that accepts username and password and stores the JWT token for subsequent API calls.
10. THE Governance_Dashboard SHALL provide a logout function that clears the stored JWT token and redirects to the login page.
11. WHEN the stored JWT token expires or becomes invalid, THE Governance_Dashboard SHALL redirect the user to the login page automatically.
12. THE Governance_Dashboard SHALL render UI elements (buttons, menu items, pages) based on the authenticated user's permissions, hiding elements for which the user lacks the required permission.
13. THE Admin_API SHALL provide endpoints for user management (create, list, update, delete User_Account) accessible only to users with the "admin" role.

### Requirement 6: Pagination

**User Story:** Sebagai pengguna API dan Dashboard, saya ingin semua list endpoints mendukung pagination, sehingga saya dapat mengakses data dalam jumlah besar secara efisien tanpa overload.

#### Acceptance Criteria

1. THE Admin_API SHALL support pagination on all list endpoints using `limit` and `offset` query parameters.
2. WHEN a list endpoint is called without pagination parameters, THE Admin_API SHALL apply default values of limit=20 and offset=0.
3. WHEN a list endpoint is called with pagination parameters, THE Admin_API SHALL return a response containing a `data` array and a `pagination` object with fields: total (total item count), limit, offset, and has_next (boolean indicating more items exist).
4. IF the `limit` parameter exceeds 100, THEN THE Admin_API SHALL cap the limit at 100 and proceed with the capped value.
5. IF the `offset` parameter is negative or the `limit` parameter is less than 1, THEN THE Admin_API SHALL reject the request with HTTP status 400 and a descriptive error message.
6. THE Governance_Dashboard SHALL provide reusable pagination UI components that display current page information and navigation controls (previous, next, page size selector).
7. THE Governance_Dashboard pagination components SHALL synchronize with URL query parameters, enabling bookmarkable paginated views.

### Requirement 7: Structured Logging

**User Story:** Sebagai operator sistem, saya ingin semua Go services menggunakan structured logging, sehingga logs dapat di-parse oleh log aggregation tools dan memudahkan debugging di production.

#### Acceptance Criteria

1. THE Governance_Registry and Federation_Engine SHALL use a Structured_Logger (slog or zerolog) for all log output, replacing all existing log.Printf calls.
2. THE Structured_Logger SHALL output logs in JSON format with fields: timestamp (RFC3339), level (debug, info, warn, error), message, and contextual fields (request_id, tenant_id, service_name as applicable).
3. THE Structured_Logger SHALL support configurable log level via environment variable (LOG_LEVEL), defaulting to "info".
4. WHEN processing a tenant request, THE Federation_Engine SHALL include a unique request_id in all log entries related to that request for correlation.
5. WHEN an error occurs, THE Structured_Logger SHALL include the error message, stack context, and any relevant identifiers (tenant_id, service_name, schema_version) in the log entry.

### Requirement 8: CI/CD Pipeline

**User Story:** Sebagai developer, saya ingin CI/CD pipeline yang otomatis menjalankan tests, linting, dan build pada setiap push, sehingga kualitas kode terjaga dan regresi terdeteksi lebih awal.

#### Acceptance Criteria

1. THE CI/CD pipeline SHALL be implemented using GitHub Actions with a workflow file at .github/workflows/ci.yml.
2. WHEN code is pushed to any branch or a pull request is opened, THE CI/CD pipeline SHALL execute the following steps in order: lint, test, build.
3. THE CI/CD pipeline lint step SHALL run golangci-lint with the project's .golangci.yml configuration file.
4. THE CI/CD pipeline test step SHALL run all Go tests (unit, property, integration) and report results.
5. THE CI/CD pipeline build step SHALL build all Go binaries (cmd/governance, cmd/federation, cmd/schema-gen) and verify successful compilation.
6. THE CI/CD pipeline SHALL run the Next.js frontend build (npm run build) and verify successful compilation.
7. IF any step in the CI/CD pipeline fails, THEN THE pipeline SHALL stop execution and report the failure with clear error output.
8. THE project SHALL include a .golangci.yml configuration file enabling linters: govet, errcheck, staticcheck, unused, gosimple, ineffassign, and misspell.

### Requirement 9: Schema_Gen_CLI Implementation

**User Story:** Sebagai Backend Engineer, saya ingin CLI tool yang mem-parse kode Go dan menghasilkan JSON metadata schema, sehingga saya dapat memvalidasi schema di CI/CD pipeline sebelum deploy.

#### Acceptance Criteria

1. THE Schema_Gen_CLI SHALL be implemented as a Go binary at cmd/schema-gen/main.go.
2. WHEN invoked with a directory path argument, THE Schema_Gen_CLI SHALL scan all Go files in the directory for structs with `datahub` struct tags.
3. WHEN the Schema_Gen_CLI finds structs with `datahub` struct tags, THE Schema_Gen_CLI SHALL extract field metadata (field name from json tag, field type, datahub tag value) and produce a JSON output conforming to the Schema_Registry metadata format.
4. WHEN the Schema_Gen_CLI encounters a struct containing fields that are slices of other registered entities, THE Schema_Gen_CLI SHALL identify the struct as a bundle and include bundle relationship information in the output.
5. THE Schema_Gen_CLI SHALL use the JSON tag name as the canonical field identifier, falling back to the Go struct field name if no json tag is present.
6. IF the Schema_Gen_CLI encounters Go structs without `datahub` struct tags, THEN THE Schema_Gen_CLI SHALL skip those structs without error.
7. THE Schema_Gen_CLI SHALL support a `--output` flag to specify the output file path, defaulting to stdout if not specified.
8. THE Schema_Gen_CLI SHALL support a `--validate` flag that compares the generated schema against the currently registered schema in the Governance_Registry and reports compatibility issues.
9. FOR ALL valid Go source files with datahub struct tags, generating the JSON schema and parsing it back SHALL produce metadata equivalent to what the Base_Contract_Library runtime registration produces (round-trip property).

### Requirement 10: Frontend Toast/Notification System

**User Story:** Sebagai pengguna Dashboard, saya ingin mendapatkan feedback visual (toast notifications) saat melakukan aksi (create, update, delete), sehingga saya tahu apakah operasi berhasil atau gagal.

#### Acceptance Criteria

1. THE Governance_Dashboard SHALL provide a Toast_Notification component that displays temporary messages to the user.
2. THE Toast_Notification component SHALL support four severity levels: success (green), error (red), warning (yellow), and info (blue).
3. THE Toast_Notification component SHALL auto-dismiss after 5 seconds for success and info messages, and remain visible until manually dismissed for error and warning messages.
4. WHEN a create, update, or delete operation succeeds, THE Governance_Dashboard SHALL display a success Toast_Notification with a descriptive message.
5. WHEN an API call fails, THE Governance_Dashboard SHALL display an error Toast_Notification with the error message from the API response.
6. THE Toast_Notification component SHALL support stacking multiple notifications without overlapping.

### Requirement 11: Client-Side Form Validation

**User Story:** Sebagai pengguna Dashboard, saya ingin form input divalidasi sebelum dikirim ke server, sehingga saya mendapatkan feedback langsung tentang kesalahan input tanpa menunggu response dari server.

#### Acceptance Criteria

1. THE Governance_Dashboard SHALL validate all form inputs on the client side before submitting to the Admin_API.
2. WHEN a required field is empty, THE Governance_Dashboard SHALL display an inline error message below the field indicating the field is required.
3. WHEN a field value does not match the expected format (URL for base_url, valid identifier for names), THE Governance_Dashboard SHALL display an inline error message describing the expected format.
4. THE Governance_Dashboard SHALL disable the submit button until all required fields pass validation.
5. WHEN the user corrects a validation error, THE Governance_Dashboard SHALL immediately remove the error message and re-enable the submit button if all validations pass.

### Requirement 12: Frontend Backend Integration

**User Story:** Sebagai pengguna Dashboard, saya ingin halaman schemas, audit, dan relations terhubung ke real backend endpoints, sehingga saya melihat data aktual dari sistem bukan placeholder.

#### Acceptance Criteria

1. THE Governance_Dashboard schemas page SHALL fetch schema version data from the GET /admin/schemas/:service/versions endpoint and display the version history.
2. THE Governance_Dashboard audit page SHALL fetch audit log data from the GET /admin/audit endpoint with filter parameters and display the results.
3. THE Governance_Dashboard relations page SHALL fetch cross-service relations from the GET /admin/relations/cross-service endpoint and display the list.
4. THE Governance_Dashboard relations page SHALL support deleting a relation by calling the DELETE /admin/relations/:id endpoint and refreshing the list.
5. WHEN the backend returns an error for any of these pages, THE Governance_Dashboard SHALL display the error using the Toast_Notification system and show an appropriate empty state.
