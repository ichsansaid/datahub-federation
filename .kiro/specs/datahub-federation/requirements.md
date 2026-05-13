# Requirements Document: Datahub Federation

## Introduction

Datahub Federation adalah sistem federasi API yang dibangun dengan Go, terdiri dari tiga pilar utama: API Governance (Control Plane), API Federation (Data Plane), dan API Source (Resource Provider). Sistem ini memungkinkan orkestrasi data dari berbagai API Source, transformasi respons sesuai kebutuhan tenant, serta pengelolaan akses field-level secara terpusat. Tujuan utamanya adalah menyediakan satu titik akses terpadu bagi tenant untuk mengkonsumsi data dari berbagai sumber dengan overhead minimal (di bawah 10ms).

## Glossary

- **Governance_Registry**: Komponen Control Plane yang menyimpan metadata schema, konfigurasi tenant, dan daftar endpoint API Source. Menggunakan PostgreSQL untuk penyimpanan metadata dan Redis untuk caching schema.
- **Federation_Engine**: Komponen Data Plane berupa Go HTTP server berkinerja tinggi yang menerima request dari tenant, mengorkestrasi pengambilan data dari API Source, dan mentransformasi respons sesuai konfigurasi tenant.
- **API_Source**: Backend service (juga disebut "Service") yang dibuat dan di-deploy oleh Backend Engineer, menyediakan data melalui GraphQL endpoint menggunakan library Go pilihan tim (misal `graphql-go/graphql`), mengikuti standar penamaan dan format respons yang ditetapkan oleh Base_Contract_Library.
- **Schema_Registry**: Sub-komponen Governance_Registry yang menyimpan metadata schema dari setiap API_Source (tipe data, field, relasi semantik).
- **Tenant_Policy_Manager**: Sub-komponen Governance_Registry yang menyimpan konfigurasi per-tenant dan per-view (field yang dapat diakses, format respons yang diinginkan).
- **Service_Discovery**: Sub-komponen Governance_Registry yang menyimpan daftar service yang terdaftar, termasuk service path (dari sync), base URL (dari admin API), dan mapping entity per service. Federation_Engine menggunakan informasi ini untuk construct full endpoint URL (base URL + root path + service path) saat fetch data.
- **Code_First_Scraper**: *(Dihapus — digantikan oleh Schema_Gen_CLI)*
- **Schema_Gen_CLI**: CLI tool opsional bagian dari Base_Contract_Library yang mem-parse kode Go (struct tags `datahub`) saat build time dan menghasilkan JSON metadata schema. Dapat digunakan di CI/CD pipeline untuk validasi schema sebelum deploy.
- **Relation_Mapping**: Konfigurasi relasi antar entitas yang terbagi dua level: (1) **Intra-service relation** — dideklarasikan oleh API_Source via function call `datahub.Relate()` yang memvalidasi field existence saat startup, (2) **Cross-service relation** — didefinisikan di Governance_Registry oleh admin untuk relasi antar entitas dari API_Source yang berbeda.
- **Request_Orchestrator**: Sub-komponen Federation_Engine yang menerima request tenant, memvalidasi identitas tenant, dan mengorkestrasi pengambilan data dari API_Source.
- **Dynamic_Transformer**: Sub-komponen Federation_Engine yang mentransformasi respons bundle dari API_Source ke format yang diminta tenant (Flatten atau Template).
- **Field_Filter**: Sub-komponen Federation_Engine yang menghapus field sensitif secara on-the-fly berdasarkan aturan dari Governance_Registry.
- **Bundle**: Kumpulan entitas utama dan pendukung yang dikembalikan secara sejajar (flat) oleh satu resolver API_Source dalam satu respons. Dikenali secara otomatis oleh Base_Contract_Library ketika sebuah struct memiliki field bertipe slice of registered entity. Relasi antar entitas dalam bundle dideklarasikan oleh API_Source via `datahub.Relate()` function call, sedangkan nesting/hierarki ditentukan oleh tenant's Response_Template.
- **Tenant**: Pihak pemanggil API yang diidentifikasi melalui API Key atau Header, memiliki konfigurasi akses dan format respons tersendiri.
- **Schema_Version**: Versi dari metadata schema API_Source yang disimpan di Schema_Registry untuk mendukung evolusi schema. Setiap perubahan schema menghasilkan versi baru dengan schema version ID, mirip Confluent Schema Registry.
- **Partial_Response**: Standar respons Federation_Engine ketika sebagian data dari API_Source berhasil diambil dan sebagian lainnya gagal.
- **Audit_Log**: Catatan aktivitas yang mencatat tenant mana yang memanggil data apa, kapan, dan berapa lama proses berlangsung.
- **Tenant_Documentation**: Dokumentasi API otomatis yang di-generate per-tenant, menampilkan hanya field dan endpoint yang dapat diakses oleh tenant tersebut.
- **Response_Template**: Konfigurasi per-view yang mendefinisikan struktur custom respons, termasuk root entity, hierarki children, dan join keys antar entitas. Mendukung nesting tak terbatas.
- **Tenant_View**: Konfigurasi endpoint spesifik dalam satu tenant yang mendefinisikan response format, Response_Template, dan restricted fields. Satu tenant dapat memiliki beberapa view, masing-masing dengan policy berbeda.

## Requirements

### Requirement 1: Service Registration & Schema Management

**User Story:** Sebagai Backend Engineer, saya ingin API Source saya otomatis mendaftarkan service dan schema ke Governance Registry saat startup (mirip Confluent Kafka Schema Registry), sehingga saya tidak perlu setup CI/CD step terpisah untuk schema management.

#### Acceptance Criteria

1. THE Base_Contract_Library SHALL provide a sync function that sends the service registrations (service name, service path, and entity mappings), an optional root path, schema metadata, and intra-service relation declarations to the Governance_Registry at API_Source startup. A single deployment may register multiple services in one sync call.
2. WHEN the Governance_Registry receives a sync request with a service name that does not exist, THE Governance_Registry SHALL register the service in Service_Discovery (storing the service path and entity mappings) and store the schema metadata in Schema_Registry.
3. WHEN the Governance_Registry receives a sync request with a service name that already exists and the schema metadata is identical to the currently stored schema, THE Governance_Registry SHALL NOT create a new Schema_Version and SHALL return the existing schema version ID (idempotent submission).
4. WHEN the Governance_Registry receives a sync request with a service name that already exists and the schema metadata differs, THE Governance_Registry SHALL evaluate the schema change against the configured compatibility mode before accepting or rejecting the new schema.
5. WHEN the Governance_Registry accepts a new schema, THE Governance_Registry SHALL create a new Schema_Version and return the new schema version ID.
6. IF the sync request contains invalid or incomplete metadata, THEN THE Governance_Registry SHALL reject the request and return a descriptive error message specifying the missing or invalid fields.
7. IF the Governance_Registry is unreachable during API_Source startup, THEN THE Base_Contract_Library sync function SHALL retry using exponential backoff with a configurable maximum number of retries.
8. THE Governance_Registry SHALL provide an admin API endpoint for CRUD operations on service base URLs, allowing Platform Engineers to create, read, update, and delete the base URL for each registered service. The Federation_Engine SHALL construct the full endpoint URL by combining the base URL (from Governance admin) with the root path and service path (from sync).
9. THE Governance_Registry SHALL provide an admin API endpoint for defining cross-service Relation_Mappings between entities from different API_Sources, specifying the source service, source entity, source field, target service, target entity, and target field.

### Requirement 2: Tenant Identification

**User Story:** Sebagai operator sistem, saya ingin Federation Engine dapat mengidentifikasi setiap pemanggil API melalui mekanisme autentikasi yang bisa saya sesuaikan, sehingga sistem dapat menerapkan kebijakan akses yang sesuai untuk setiap tenant tanpa terikat pada satu metode autentikasi tertentu.

#### Acceptance Criteria

1. THE Federation_Engine SHALL support a pluggable authentication mechanism that accepts an HTTP request and returns the tenant identifier.
2. THE Federation_Engine SHALL invoke the configured authentication mechanism for every incoming HTTP request before processing the request.
3. WHEN the authentication mechanism returns a valid tenant identifier, THE Request_Orchestrator SHALL resolve the requested Tenant_View from the request path or parameters and load the corresponding view configuration from the Tenant_Policy_Manager.
4. IF the authentication mechanism returns an authentication error, THEN THE Federation_Engine SHALL reject the request with the HTTP status code and error message provided by the authenticator.
5. IF the tenant requests a view that does not exist or is not assigned to that tenant, THEN THE Federation_Engine SHALL reject the request with HTTP status 404 and a descriptive error message.
6. THE Base_Contract_Library SHALL provide a default API Key authenticator that reads the tenant identifier from a configurable HTTP header name.
7. THE Federation_Engine SHALL allow operators to replace the default authenticator with a custom authentication implementation (e.g., OAuth2, LDAP, Kerberos) at initialization time.

### Requirement 3: Request Orchestration dan Data Fetching

**User Story:** Sebagai tenant, saya ingin mengirim satu request ke Federation Engine dan mendapatkan data gabungan dari berbagai API Source, sehingga saya tidak perlu memanggil setiap source secara terpisah.

#### Acceptance Criteria

1. WHEN the Request_Orchestrator receives a valid tenant request, THE Request_Orchestrator SHALL identify the required API_Source endpoints from Service_Discovery based on the requested data entities.
2. WHEN the Request_Orchestrator identifies multiple API_Source endpoints, THE Request_Orchestrator SHALL fetch data from all identified API_Source endpoints concurrently using a worker pool.
3. THE Federation_Engine SHALL add no more than 10ms of processing overhead to the total response time, excluding network latency to API_Source endpoints.
4. THE Federation_Engine SHALL support handling at least 1000 concurrent tenant requests using a configurable worker pool.
5. WHEN the Request_Orchestrator queries an API_Source, THE Request_Orchestrator SHALL use GraphQL queries over HTTP/2 or HTTP/3 transport.

### Requirement 4: Bundle Mapping

**User Story:** Sebagai tenant, saya ingin Federation Engine dapat memetakan relasi antar entitas baik dalam satu bundle maupun lintas service, sehingga saya mendapatkan data yang terstruktur dengan benar.

#### Acceptance Criteria

1. WHEN the Federation_Engine receives a bundle response from an API_Source, THE Dynamic_Transformer SHALL resolve intra-service entity relationships using the relation declarations registered by the API_Source and stored in the Schema_Registry, including references that are part of composite keys.
2. WHEN the Federation_Engine receives data from multiple API_Sources, THE Dynamic_Transformer SHALL resolve cross-service entity relationships using the Relation_Mappings defined in the Governance_Registry.
3. WHEN resolving relationships involving composite keys, THE Dynamic_Transformer SHALL match entities using all fields that form the composite key.
4. IF the Dynamic_Transformer encounters an entity with a relation field value that does not match any record in the related entity, THEN THE Dynamic_Transformer SHALL include the entity in the response without association and log a warning to the Audit_Log.
5. THE API_Source SHALL return bundle data with entities at the same level (flat/sejajar) — the API_Source declares which entities are related via relation declaration functions, but does not determine the nesting or hierarchy of the response.

### Requirement 5: Dynamic Response Transformation

**User Story:** Sebagai tenant, saya ingin menerima respons dalam format yang saya inginkan (Flatten atau custom Template), sehingga saya dapat mengintegrasikan data dengan mudah ke sistem saya sesuai kebutuhan struktur data saya.

#### Acceptance Criteria

1. WHEN the Tenant_View specifies a "Flatten" format, THE Dynamic_Transformer SHALL return the bundle response as-is from the API_Source, preserving the original flat/sejajar entity structure without any restructuring.
2. WHEN the Tenant_View specifies a "Template" format, THE Dynamic_Transformer SHALL restructure the bundle response according to the view's Response_Template configuration, using the defined root entity, children hierarchy, and joinOn keys.
3. WHEN the Response_Template defines nested children at any depth, THE Dynamic_Transformer SHALL recursively build the response structure by matching entities using the specified joinOn fields at each level, supporting both single-field and multi-field (composite key) joinOn specifications.
4. IF the Response_Template references an entity or joinOn field that does not exist in the bundle response, THEN THE Dynamic_Transformer SHALL omit that level from the output and log a warning to the Audit_Log.
5. THE Dynamic_Transformer SHALL produce valid JSON output for all transformation operations.

### Requirement 6: Field Masking

**User Story:** Sebagai operator sistem, saya ingin field sensitif dihapus secara otomatis dari respons berdasarkan kebijakan tenant, sehingga data yang tidak diizinkan tidak pernah terekspos ke tenant yang tidak berhak.

#### Acceptance Criteria

1. WHEN the Tenant_View defines restricted fields, THE Field_Filter SHALL remove all restricted fields from the response before sending the response to the tenant.
2. THE Field_Filter SHALL remove restricted fields from all levels of nested JSON structures, including fields within arrays of objects.
3. WHEN the Field_Filter removes fields from a response, THE Field_Filter SHALL produce a valid JSON response without null placeholders for the removed fields.
4. IF all requested fields are restricted for a view, THEN THE Field_Filter SHALL return an empty data object with HTTP status 200 and a metadata field indicating that no accessible fields were found.
5. FOR ALL responses processed by the Field_Filter, the output SHALL NOT contain any field listed in the view's restricted fields configuration (invariant property).

### Requirement 7: Schema Versioning & Compatibility

**User Story:** Sebagai operator sistem, saya ingin Governance Registry mendukung versioning schema dengan compatibility check (mirip Confluent Schema Registry), sehingga perubahan schema pada API Source yang tidak compatible otomatis ditolak dan tidak merusak konfigurasi tenant yang sudah ada.

#### Acceptance Criteria

1. WHEN the Schema_Registry receives an updated schema for an existing API_Source, THE Schema_Registry SHALL create a new Schema_Version and retain the previous version.
2. THE Schema_Registry SHALL support the following compatibility modes configurable per API_Source: BACKWARD (new schema can read old data), FORWARD (old schema can read new data), FULL (both backward and forward compatible), and NONE (no compatibility check).
3. WHEN the compatibility mode is set to BACKWARD, THE Schema_Registry SHALL reject a new schema that removes existing fields or changes field types.
4. WHEN the compatibility mode is set to FORWARD, THE Schema_Registry SHALL reject a new schema that adds required fields without defaults.
5. WHEN the compatibility mode is set to FULL, THE Schema_Registry SHALL enforce both BACKWARD and FORWARD compatibility rules.
6. WHEN the compatibility mode is set to NONE, THE Schema_Registry SHALL accept any schema change without compatibility validation.
7. WHEN a new Schema_Version is created, THE Schema_Registry SHALL compare the new version with the previous version and generate a list of changes (added fields, removed fields, renamed fields, type changes).
8. IF a schema submission is rejected due to compatibility violation, THEN THE Schema_Registry SHALL return a descriptive error message listing the specific incompatible changes.
9. THE Schema_Registry SHALL retain at least the 10 most recent Schema_Versions for each API_Source.
10. THE Governance_Registry SHALL provide an admin API endpoint for configuring the compatibility mode per API_Source.
11. WHEN a new Schema_Version is accepted, THE Governance_Registry SHALL validate all existing Tenant_Views that reference entities or fields from the updated API_Source and generate a list of affected views.
12. IF an accepted schema change causes existing Tenant_Views to reference entities or fields that no longer exist, THEN THE Governance_Registry SHALL flag those views as invalid and notify the Governance_Registry administrator with the list of affected views and the specific missing entities or fields.

### Requirement 8: Partial Response Handling

**User Story:** Sebagai tenant, saya ingin tetap menerima data yang berhasil diambil meskipun sebagian API Source gagal, sehingga saya tidak kehilangan semua data karena satu kegagalan.

#### Acceptance Criteria

1. WHEN the Request_Orchestrator fetches data from multiple API_Source endpoints and one or more endpoints fail, THE Federation_Engine SHALL return a Partial_Response containing the successfully fetched data.
2. WHEN the Federation_Engine returns a Partial_Response, THE Federation_Engine SHALL include an `errors` array in the response listing each failed API_Source, the error type, and a descriptive error message.
3. WHEN the Federation_Engine returns a Partial_Response, THE Federation_Engine SHALL set the HTTP status to 207 (Multi-Status).
4. IF all API_Source endpoints fail, THEN THE Federation_Engine SHALL return HTTP status 502 with an `errors` array listing all failures.

### Requirement 9: Audit Logging

**User Story:** Sebagai operator sistem, saya ingin setiap request tenant dicatat dalam audit log, sehingga saya dapat melacak siapa mengakses data apa dan berapa lama prosesnya.

#### Acceptance Criteria

1. WHEN the Federation_Engine completes processing a tenant request, THE Federation_Engine SHALL write an Audit_Log entry containing the tenant identifier, requested data entities, timestamp, response status, and total processing duration in milliseconds.
2. THE Federation_Engine SHALL write the Audit_Log entry asynchronously to avoid adding latency to the tenant response.
3. IF the Audit_Log storage is unavailable, THEN THE Federation_Engine SHALL buffer log entries in memory (up to 1000 entries) and retry writing when storage becomes available.
4. THE Audit_Log entry SHALL NOT contain the actual response data payload to minimize storage usage.

### Requirement 10: Tenant-Specific Auto-Documentation

**User Story:** Sebagai tenant, saya ingin mendapatkan dokumentasi API otomatis yang hanya menampilkan field dan endpoint yang dapat saya akses, sehingga saya dapat memahami data yang tersedia untuk saya tanpa melihat field yang di-mask.

#### Acceptance Criteria

1. WHEN a tenant requests documentation via the `/docs` endpoint for a specific view, THE Governance_Registry SHALL generate a Tenant_Documentation page showing only the fields and endpoints accessible to that tenant's view.
2. WHEN the Tenant_View configuration changes, THE Governance_Registry SHALL regenerate the Tenant_Documentation for that view within 30 seconds.
3. THE Tenant_Documentation SHALL follow the OpenAPI 3.0 specification format, enabling compatibility with Swagger UI and similar tools.
4. THE Tenant_Documentation SHALL include field descriptions, data types, and example values for each accessible field.
5. WHEN a new Schema_Version is published, THE Governance_Registry SHALL update all affected Tenant_Documentation to reflect the latest schema.

### Requirement 11: Base Contract Library

**User Story:** Sebagai Backend Engineer, saya ingin menggunakan library Go standar yang menyediakan format Response, struct tags untuk deklarasi schema, fungsi untuk generate GraphQL type, dan CLI tool untuk extract schema, sehingga semua API Source mengikuti kontrak yang konsisten dan saya bisa fokus ke business logic.

#### Acceptance Criteria

1. THE Base_Contract_Library SHALL provide a standard Go struct for API response format containing `data`, `errors`, and `metadata` fields.
2. THE Base_Contract_Library SHALL provide Go struct tags (`datahub:"id"`, `datahub:"field"`) for Backend Engineers to declare field metadata directly in Go code.
3. THE Base_Contract_Library SHALL provide a registration function that accepts an entity name and a Go struct instance, associating the entity name with the struct's field metadata for use by `BuildGraphQLType()` and Schema_Gen_CLI. The registration function SHALL support programmatic and dynamic invocation, allowing developers to register entities conditionally, from configuration files, or with entity names that differ from the struct name.
4. THE Base_Contract_Library SHALL provide a relation declaration function that accepts two field references (entity name and JSON field name pairs) and registers an intra-service relationship between them. The function SHALL validate at invocation time (runtime startup) that both referenced entities are registered and both referenced fields exist, and SHALL return an error if validation fails.
5. THE Base_Contract_Library SHALL provide a `BuildGraphQLType()` function that uses Go reflection to read `datahub` struct tags from registered entities and generate corresponding `graphql.Object` types compatible with the `graphql-go/graphql` library.
6. WHEN `BuildGraphQLType()` is called with a struct containing fields that are slices of registered entities, THE function SHALL automatically recognize those fields as bundle fields and generate a GraphQL type with each field represented as a list of the corresponding entity's GraphQL type.
7. THE Base_Contract_Library SHALL provide a sync function that collects all registered entities, their field metadata, and declared intra-service relations, and sends them to the Governance_Registry at API_Source startup. The sync function SHALL accept configuration for Governance Registry URL, an optional root path, and a list of service configurations each containing a service name, service path, and list of entities served by that service. A single sync call SHALL support registering multiple services from one deployment.
8. IF the Schema_Gen_CLI is used, WHEN it encounters a struct containing fields that are slices of registered entities, THE Schema_Gen_CLI SHALL extract the bundle structure including which entities are grouped together and their intra-service relationships declared via relation declaration functions.
9. IF the Schema_Gen_CLI encounters Go structs without `datahub` struct tags, THEN THE Schema_Gen_CLI SHALL skip those structs without error.
10. THE Base_Contract_Library SHALL support composite keys where multiple fields are marked as `id`, and the combination of those fields forms the unique identifier for the entity.
11. THE Base_Contract_Library SHALL allow a field to serve as both part of a composite key (`id`) and an intra-service relation simultaneously.
12. THE Base_Contract_Library SHALL use the JSON tag name (from Go `json` struct tag) as the canonical field identifier throughout the system (schema metadata, relation declarations, Response_Template joinOn keys, field masking configuration). IF a field does not have a `json` tag, THE Base_Contract_Library SHALL fall back to the Go struct field name.
13. THE Base_Contract_Library SHALL enforce standard ID naming convention where all ID fields follow the snake_case pattern `{entity_name}_id` (e.g., `merchant_id`, `customer_id`) as defined by their `json` struct tags.
14. WHEN a Backend Engineer imports the Base_Contract_Library, THE Base_Contract_Library SHALL provide Go interfaces that the API_Source must implement to be compatible with the Federation_Engine.
15. THE Base_Contract_Library SHALL optionally provide a Schema_Gen_CLI tool for CI/CD validation that parses Go source code, extracts all `datahub` struct tags, and produces a JSON metadata document conforming to the Schema_Registry format, using JSON tag names as field identifiers.
16. FOR ALL responses produced using the Base_Contract_Library standard struct, serializing to JSON and deserializing back SHALL produce an equivalent Go struct (round-trip property).

### Requirement 12: Governance Data Storage

**User Story:** Sebagai operator sistem, saya ingin metadata schema dan konfigurasi tenant disimpan secara persisten dan dapat diakses dengan cepat melalui mekanisme caching yang bisa saya pilih, sehingga Federation Engine dapat beroperasi tanpa delay dan saya tidak terikat pada satu caching provider tertentu.

#### Acceptance Criteria

1. THE Governance_Registry SHALL store all schema metadata and tenant configurations in PostgreSQL.
2. THE Federation_Engine SHALL support a pluggable caching mechanism for caching schema metadata and tenant configurations from the Governance_Registry.
3. THE Base_Contract_Library SHALL provide a default caching implementation using Redis.
4. THE Federation_Engine SHALL allow operators to replace the default caching implementation with a custom caching provider (e.g., Memcached, DragonflyDB, in-memory) at initialization time.
5. WHEN the Governance_Registry updates schema metadata or tenant configuration, THE Governance_Registry SHALL invalidate the corresponding cache entry within 1 second.
6. WHEN the Federation_Engine reads schema metadata or tenant configuration, THE Federation_Engine SHALL first check the cache and fall back to PostgreSQL only on cache miss.
7. IF the cache is unavailable, THEN THE Federation_Engine SHALL read directly from PostgreSQL and log a warning to the Audit_Log.

### Requirement 13: Tenant Management API

**User Story:** Sebagai operator sistem, saya ingin dapat membuat, mengubah, dan menghapus tenant beserta view-view-nya melalui admin API, sehingga saya dapat mengelola lifecycle tenant, view, dan policy-nya secara terpusat.

#### Acceptance Criteria

1. THE Governance_Registry SHALL provide an admin API endpoint for creating a new tenant, accepting the tenant name and authentication credentials.
2. THE Governance_Registry SHALL provide an admin API endpoint for creating a Tenant_View within a tenant, accepting the view name, response format, Response_Template (if template format), and restricted fields.
3. THE Governance_Registry SHALL provide an admin API endpoint for updating an existing Tenant_View's configuration, including response format, Response_Template, and restricted fields.
4. THE Governance_Registry SHALL provide an admin API endpoint for deleting a Tenant_View from a tenant.
5. THE Governance_Registry SHALL provide an admin API endpoint for deleting a tenant and all associated views and policy configurations.
6. THE Governance_Registry SHALL provide an admin API endpoint for listing all registered tenants, their views, and current policy configurations.
7. WHEN a view is created, THE Governance_Registry SHALL validate that the view name is unique within the tenant and the policy configuration references only entities and fields that exist in the Schema_Registry.
8. WHEN a view configuration is updated, THE Governance_Registry SHALL invalidate the corresponding cache entry so the Federation_Engine picks up the new configuration on the next request.
9. IF a tenant deletion is requested for a tenant that has Audit_Log entries, THEN THE Governance_Registry SHALL soft-delete the tenant (mark as inactive) and retain the Audit_Log entries.

### Requirement 14: Request Validation

**User Story:** Sebagai tenant, saya ingin mendapatkan pesan error yang jelas ketika request saya tidak valid, sehingga saya dapat memperbaiki request saya tanpa harus menebak-nebak.

#### Acceptance Criteria

1. WHEN the Federation_Engine receives a request for an entity that does not exist in the Schema_Registry, THE Federation_Engine SHALL reject the request with HTTP status 400 and an error message listing the unknown entities.
2. WHEN the Federation_Engine receives a request for a field that does not exist in the schema of the requested entity, THE Federation_Engine SHALL reject the request with HTTP status 400 and an error message listing the unknown fields.
3. WHEN the Federation_Engine receives a request for an entity that the tenant's view does not have access to (per Tenant_View restricted fields), THE Federation_Engine SHALL reject the request with HTTP status 403 and an error message indicating insufficient access.
4. WHEN the Federation_Engine receives a syntactically invalid GraphQL query, THE Federation_Engine SHALL reject the request with HTTP status 400 and a descriptive parsing error message.
5. THE Federation_Engine SHALL perform all validation checks before making any requests to API_Source endpoints to avoid unnecessary network calls.

### Requirement 15: Governance Dashboard

**User Story:** Sebagai Platform Engineer dan Data Governance, saya ingin mengelola services, tenants, views, relations, dan schema melalui web dashboard, sehingga saya tidak perlu menggunakan API secara langsung dan dapat memvisualisasikan konfigurasi sistem dengan mudah.

#### Acceptance Criteria

1. THE Governance Dashboard SHALL provide a web-based UI built with Next.js (TypeScript) that consumes the Governance Registry admin API.
2. THE Governance Dashboard SHALL provide pages for CRUD operations on services (name, base URL, compatibility mode).
3. THE Governance Dashboard SHALL provide pages for CRUD operations on tenants and their views (response format, response template, restricted fields).
4. THE Governance Dashboard SHALL provide pages for managing cross-service Relation_Mappings.
5. THE Governance Dashboard SHALL provide a page for viewing schema versions per service, including change history and compatibility status.
6. THE Governance Dashboard SHALL provide a page for viewing audit logs with filtering by tenant, view, date range, and status.
7. THE Governance Dashboard SHALL display invalid views (flagged by schema changes) with details about missing entities or fields.
8. THE Governance Dashboard SHALL provide a visual editor for Response_Template configuration, allowing drag-and-drop or tree-based nesting of entities with joinOn key selection.
9. THE Governance Dashboard SHALL be served as part of the monorepo alongside the Go backend services.
