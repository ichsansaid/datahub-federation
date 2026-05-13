    # Implementation Plan: Datahub Federation v2

## Overview

This plan implements the Governance Dashboard backend and frontend improvements for Iteration 2, covering: JSend response format standardization, pagination on all list endpoints, RBAC (authentication + authorization), new backend endpoints (audit, schema versions, relations list/delete), and frontend improvements (auth flow, toast notifications, form validation, real backend integration).

## Tasks

- [x] 1. Phase 1: JSend Response Format Foundation
  - [x] 1.1 Create JSend helper functions
    - Create `internal/governance/adapter/http/jsend.go` with `JSendSuccess`, `JSendFail`, `JSendError` functions
    - `JSendSuccess(c *gin.Context, statusCode int, data interface{})` wraps data in `{"status":"success","data":...}`
    - `JSendFail(c *gin.Context, statusCode int, data interface{})` wraps data in `{"status":"fail","data":...}`
    - `JSendError(c *gin.Context, statusCode int, message string)` wraps in `{"status":"error","message":...,"code":...}`
    - _Requirements: 6.3 (response format), Design: JSend Response Format Standard_

  - [x] 1.2 Refactor all existing Admin handlers to use JSend format
    - Update `HandleCreateTenant`, `HandleDeleteTenant`, `HandleListTenants` to use JSend helpers
    - Update `HandleCreateView`, `HandleUpdateView`, `HandleDeleteView`, `HandleListViews` to use JSend helpers
    - Update `HandleListServices`, `HandleSetBaseURL`, `HandleSetCompatibility` to use JSend helpers
    - Update `HandleCreateCrossServiceRelation` to use JSend helpers
    - Replace all `c.JSON(...)` with appropriate `JSendSuccess`/`JSendFail`/`JSendError` calls
    - Replace `adminErrorResponse` struct usage with JSend fail/error patterns
    - _Requirements: 6.3, Design: HTTP Status Code Mapping_

  - [x] 1.3 Update frontend HTTP client to unwrap JSend responses
    - Update `web/src/shared/lib/http-client.ts` to define `JSendSuccess<T>`, `JSendFail`, `JSendError` types
    - Implement response unwrapping: on "success" return `data`, on "fail" throw `ValidationError`, on "error" throw `ServerError`
    - Create `ValidationError` class with field errors map
    - Create `ServerError` class with message and code
    - Update all existing repository implementations to work with unwrapped responses
    - _Requirements: 12.5, Design: Frontend HTTP Client Adaptation_

  - [x] 1.4 Write property test for JSend response format consistency
    - **Property 4: Pagination Correctness** (partial — response format aspect)
    - **Validates: Requirements 6.3**
    - Verify all success responses have `{"status":"success","data":...}` structure
    - Verify all fail responses have `{"status":"fail","data":...}` structure

- [x] 2. Phase 2: Pagination
  - [x] 2.1 Create pagination domain types and parser
    - Create `internal/governance/domain/pagination.go` with `PaginationParams`, `PaginatedResult[T]`, `PaginationMetadata` types
    - Implement `ParsePagination(limitStr, offsetStr string) (PaginationParams, error)` with defaults (limit=20, offset=0), max cap (limit=100), and validation (limit>=1, offset>=0)
    - Define constants `DefaultLimit = 20`, `MaxLimit = 100`
    - _Requirements: 6.1, 6.2, 6.4, 6.5_

  - [x] 2.2 Write property tests for pagination
    - **Property 4: Pagination Correctness** — For any valid limit/offset, response contains at most `limit` items, pagination.has_next == (offset+limit < total)
    - **Property 5: Pagination Limit Cap** — For any limit > 100, system proceeds with limit=100
    - **Validates: Requirements 6.1, 6.3, 6.4**
    - Test file: `tests/property/pagination_property_test.go`
    - Use `pgregory.net/rapid` generators for random limit/offset values

  - [x] 2.3 Add pagination to existing list endpoints (tenants, views, services)
    - Update `HandleListTenants` to parse pagination params, call paginated repository method, return JSend with pagination metadata
    - Update `HandleListViews` to parse pagination params, call paginated repository method, return JSend with pagination metadata
    - Update `HandleListServices` to parse pagination params, call paginated repository method, return JSend with pagination metadata
    - Update `TenantPolicyManager` and `ServiceRepo` interfaces to accept `PaginationParams` and return `PaginatedResult`
    - Update PostgreSQL repository implementations to use `LIMIT/OFFSET` with `COUNT(*)` for total
    - _Requirements: 6.1, 6.2, 6.3, 6.4, 6.5_

  - [x] 2.4 Create frontend pagination component
    - Create `web/src/components/ui/pagination.tsx` with `PaginationProps` interface (total, limit, offset, onPageChange, onLimitChange, pageSizeOptions)
    - Implement page navigation (previous, next), current page display, page size selector
    - Synchronize pagination state with URL query parameters for bookmarkable views
    - _Requirements: 6.6, 6.7_

- [x] 3. Checkpoint — Phase 1 & 2 validation
  - Ensure all tests pass, ask the user if questions arise.

- [x] 4. Phase 3: RBAC Backend
  - [x] 4.1 Create database migration for RBAC tables
    - Create `migrations/002_rbac.sql` with `users`, `roles`, `user_roles` tables
    - Add indexes on `users(username)`, `user_roles(user_id)`, `user_roles(role_id)`
    - Seed predefined roles: admin (all permissions), operator (manage_tenants, manage_views, manage_relations, view_audit), viewer (view_audit)
    - Seed default admin user (username: admin, bcrypt hashed password)
    - _Requirements: 5.1, 5.2, 5.3_

  - [x] 4.2 Create auth domain types
    - Create `internal/governance/domain/user.go` with `User`, `Role`, `Permission`, `UserRole` types
    - Define permission constants: `PermManageTenants`, `PermManageViews`, `PermManageServices`, `PermManageRelations`, `PermViewAudit`, `PermManageSchemas`, `PermManageUsers`
    - Create `internal/governance/domain/auth.go` with `AuthProvider` interface, `AuthIdentity`, `LoginCredentials`, `LoginResult`, `UserProfile` types
    - Define sentinel errors: `ErrInvalidCredentials`, `ErrTokenExpired`, `ErrTokenInvalid`, `ErrUserNotFound`, `ErrUserInactive`
    - _Requirements: 5.1, 5.2, 5.3_

  - [x] 4.3 Create UserRepository port interface and PostgreSQL implementation
    - Add `UserRepository` interface to `internal/governance/usecase/ports.go` with methods: `GetByUsername`, `GetByID`, `Create`, `Update`, `Delete`, `List`, `GetUserRoles`, `AssignRole`, `RemoveRole`
    - Implement PostgreSQL adapter in `internal/governance/adapter/postgres/user_repo.go`
    - _Requirements: 5.1, 5.13_

  - [x] 4.4 Implement JWT Auth Provider
    - Create `internal/governance/adapter/auth/jwt_provider.go` implementing `domain.AuthProvider`
    - Implement `Authenticate`: extract Bearer token from Authorization header, validate JWT signature and expiry, return `AuthIdentity`
    - Implement `Login`: validate username/password with bcrypt, generate JWT with claims (sub, username, roles, permissions, iat, exp), return `LoginResult`
    - Implement `Logout`: no-op for stateless JWT
    - Implement `GetUserProfile`: fetch user with roles from repository
    - Use HS256 algorithm, configurable secret via `JWT_SECRET` env var, 24h TTL
    - _Requirements: 5.4, 5.5, 5.6_

  - [x] 4.5 Write property tests for authentication and authorization
    - **Property 6: Authentication Gate** — For any request without valid JWT, system returns 401
    - **Property 7: Authorization Enforcement** — For any user without required permission, system returns 403
    - **Property 8: Login Credential Validation** — Login succeeds iff password matches bcrypt hash
    - **Validates: Requirements 5.4, 5.7, 5.8**
    - Test file: `tests/property/auth_property_test.go`
    - Create generators: `tests/property/generators/user_gen.go` with `UserGen()`, `RoleGen()`, `CredentialsGen()`

  - [x] 4.6 Implement auth middleware (provider-agnostic)
    - Create `internal/governance/adapter/http/auth_middleware.go`
    - Implement `AuthMiddleware` struct with `Authenticate() gin.HandlerFunc` — calls `provider.Authenticate()`, injects `AuthIdentity` into gin context on success, returns 401 JSendFail on failure
    - Implement `RequirePermission(perm domain.Permission) gin.HandlerFunc` — checks `AuthIdentity` from context for required permission, returns 403 JSendFail if missing
    - _Requirements: 5.7, 5.8_

  - [x] 4.7 Implement auth handler (login, logout, me)
    - Create `internal/governance/adapter/http/auth_handler.go`
    - Implement `HandleLogin` (POST /admin/auth/login): parse credentials, call `provider.Login()`, return JSend success with token + user profile
    - Implement `HandleLogout` (POST /admin/auth/logout): extract token, call `provider.Logout()`, return JSend success
    - Implement `HandleMe` (GET /admin/auth/me): get identity from context, call `provider.GetUserProfile()`, return JSend success with profile
    - _Requirements: 5.4, 5.5, 5.6_

  - [x] 4.8 Protect existing endpoints with permissions and wire routes
    - Update `routes.go`: add auth routes (login, logout outside middleware; me inside)
    - Create protected route group with `AuthMiddleware.Authenticate()`
    - Wrap tenant endpoints with `RequirePermission(PermManageTenants)`
    - Wrap view endpoints with `RequirePermission(PermManageViews)`
    - Wrap service endpoints with `RequirePermission(PermManageServices)`
    - Wrap relation endpoints with `RequirePermission(PermManageRelations)`
    - Keep `/sync` endpoint unprotected (API Source communication)
    - _Requirements: 5.7, 5.8_

  - [x] 4.9 Implement user management endpoints (CRUD)
    - Add to admin handler: `HandleCreateUser` (POST /admin/users), `HandleListUsers` (GET /admin/users), `HandleUpdateUser` (PUT /admin/users/:id), `HandleDeleteUser` (DELETE /admin/users/:id)
    - All user management endpoints require `PermManageUsers` permission (admin role only)
    - CreateUser: hash password with bcrypt, assign roles
    - ListUsers: paginated, exclude password_hash from response
    - UpdateUser: update display_name, is_active, roles (not password via this endpoint)
    - DeleteUser: soft-delete or hard-delete
    - _Requirements: 5.13_

- [x] 5. Checkpoint — Phase 3 validation
  - Ensure all tests pass, ask the user if questions arise.

- [x] 6. Phase 4: New Backend Endpoints
  - [x] 6.1 Implement GET /admin/audit endpoint with filters
    - Extend `AuditRepository` interface with `ListAuditLogs(ctx, filter, pagination)` method
    - Create `AuditFilter` struct with fields: TenantID, ViewName, StartDate, EndDate, Status
    - Implement PostgreSQL query with dynamic WHERE clauses (AND logic for multiple filters)
    - Parse `start_date`/`end_date` as RFC3339, return 400 JSendFail on invalid format
    - Parse `status` param supporting exact codes (200, 404) and categories (2xx, 4xx, 5xx)
    - Return paginated JSend response with `audit_logs` array and `pagination` object
    - Protect with `RequirePermission(PermViewAudit)`
    - _Requirements: 1.1, 1.2, 1.3, 1.4, 1.5, 1.6, 1.7_

  - [x] 6.2 Write property tests for audit filter correctness
    - **Property 1: Audit Filter Correctness** — For any single filter, results contain only matching entries
    - **Property 2: Audit Filter Composition** — For any multi-filter combination, result equals intersection of individual filters
    - **Validates: Requirements 1.2, 1.3, 1.4, 1.5, 1.6**
    - Test file: `tests/property/audit_filter_property_test.go`
    - Create generator: `tests/property/generators/audit_gen.go` with `AuditLogGen()`, `AuditFilterGen()`

  - [x] 6.3 Implement GET /admin/schemas/:service/versions endpoint
    - Extend `SchemaRegistry` use case with `ListSchemaVersions(ctx, serviceName, pagination)` method
    - Return versions ordered by `created_at` descending (newest first)
    - Each version includes: id, version number, schema content, change summary (added/removed/modified fields), compatibility_mode, created_at
    - Return 404 JSendFail if service not found
    - Return paginated JSend response with `versions` array and `pagination` object
    - Protect with `RequirePermission(PermManageSchemas)`
    - _Requirements: 2.1, 2.2, 2.3, 2.4_

  - [x] 6.4 Write property test for schema version ordering
    - **Property 3: Schema Version Ordering** — For any service with multiple versions, results are sorted by created_at descending
    - **Validates: Requirements 2.2**
    - Test file: `tests/property/schema_version_property_test.go`

  - [x] 6.5 Implement GET /admin/relations/cross-service endpoint
    - Extend `RelationRepository` interface with `ListCrossServiceRelations(ctx, pagination)` method
    - Return all relations with: id, source_service_id, source_entity, source_field, target_service_id, target_entity, target_field, created_at
    - Return paginated JSend response with `relations` array and `pagination` object
    - Protect with `RequirePermission(PermManageRelations)`
    - _Requirements: 3.1, 3.2_

  - [x] 6.6 Implement DELETE /admin/relations/:id endpoint
    - Extend `RelationRepository` interface with `DeleteCrossServiceRelation(ctx, id)` and `GetCrossServiceRelation(ctx, id)` methods
    - Check if relation exists first, return 404 JSendFail if not found
    - Delete relation and return JSend success with `data: null`
    - Protect with `RequirePermission(PermManageRelations)`
    - _Requirements: 3.3, 3.4, 3.5_

  - [x] 6.7 Write property test for relation delete
    - **Property 9: Delete Relation Removes from List** — After successful delete, relation no longer appears in list
    - **Validates: Requirements 3.3, 3.4**
    - Test file: `tests/property/relation_crud_property_test.go`

  - [x] 6.8 Register new endpoints in routes.go
    - Add `GET /admin/audit` → `HandleListAuditLogs`
    - Add `GET /admin/schemas/:service/versions` → `HandleListSchemaVersions`
    - Add `GET /admin/relations/cross-service` → `HandleListCrossServiceRelations`
    - Add `DELETE /admin/relations/:id` → `HandleDeleteCrossServiceRelation`
    - All within the protected route group with appropriate permission middleware
    - _Requirements: 1.1, 2.1, 3.1, 3.3_

- [x] 7. Checkpoint — Phase 4 validation
  - Ensure all tests pass, ask the user if questions arise.

- [x] 8. Phase 5: Frontend Auth
  - [x] 8.1 Create auth domain and repository
    - Update `web/src/features/auth/domain/user.entity.ts` with `User`, `Permission` types matching backend
    - Update `web/src/features/auth/domain/auth.repository.ts` with `AuthRepository` interface (login, logout, me)
    - Update `web/src/features/auth/data/auth.repository-impl.ts` to call real backend endpoints (POST /admin/auth/login, POST /admin/auth/logout, GET /admin/auth/me)
    - _Requirements: 5.4, 5.5, 5.6, 5.9_

  - [x] 8.2 Create auth context/provider
    - Create `web/src/features/auth/context/auth-context.tsx` with `AuthContextValue` interface
    - Implement `AuthProvider` component: manages user state, token storage (localStorage), loading state
    - Implement `login(username, password)`: call API, store token, set user state
    - Implement `logout()`: call API, clear token, clear user state
    - Implement `hasPermission(permission)`: check user's permissions array
    - On mount: check stored token, call `/admin/auth/me` to validate, redirect to login if invalid
    - _Requirements: 5.9, 5.10, 5.11, 5.12_

  - [x] 8.3 Create login page
    - Update `web/src/app/login/page.tsx` with login form (username, password fields)
    - Connect to auth context `login()` function
    - Show error message on failed login
    - Redirect to dashboard on successful login
    - _Requirements: 5.9_

  - [x] 8.4 Create auth guard component
    - Create `web/src/features/auth/components/auth-guard.tsx`
    - Wrap protected routes: if no valid token/user, redirect to `/login`
    - Show loading state while checking auth
    - Integrate into `web/src/app/(auth)/layout.tsx`
    - _Requirements: 5.11_

  - [x] 8.5 Implement permission-based UI rendering
    - Create `web/src/features/auth/components/permission-gate.tsx` component
    - Accept `permission` prop, render children only if user has that permission
    - Hide navigation items, buttons, and pages based on user permissions
    - _Requirements: 5.12_

  - [x] 8.6 Update HTTP client with JWT token injection
    - Update `web/src/shared/lib/http-client.ts` to read token from localStorage
    - Add `Authorization: Bearer <token>` header to all requests
    - On 401 response: clear token, redirect to login page
    - _Requirements: 5.7, 5.9, 5.11_

- [x] 9. Phase 6: Frontend Improvements
  - [x] 9.1 Create toast notification system
    - Create `web/src/shared/components/toast/toast-context.tsx` with `ToastContextValue` interface
    - Create `web/src/shared/components/toast/toast.tsx` component with severity-based styling (success=green, error=red, warning=yellow, info=blue)
    - Implement auto-dismiss: success/info after 5000ms, error/warning require manual dismiss
    - Support stacking multiple toasts without overlapping
    - Integrate `ToastProvider` into root layout
    - _Requirements: 10.1, 10.2, 10.3, 10.4, 10.5, 10.6_

  - [x] 9.2 Write property test for toast auto-dismiss behavior
    - **Property 12: Toast Auto-Dismiss Behavior** — success/info auto-dismiss after 5s, error/warning stay until dismissed
    - **Validates: Requirements 10.3**
    - Test file: `web/__tests__/property/toast.property.test.ts`
    - Use `fast-check` library

  - [x] 9.3 Create form validation utilities
    - Create `web/src/shared/lib/validation.ts` with `ValidationRule` type, `validateField`, `validateForm`, `isFormValid` functions
    - Support rules: required, minLength, maxLength, pattern (RegExp), custom validator
    - Return descriptive error messages for each violation
    - Create `web/src/shared/components/form-field.tsx` component with inline error display
    - Implement submit button disabled state based on form validity
    - _Requirements: 11.1, 11.2, 11.3, 11.4, 11.5_

  - [x] 9.4 Write property tests for form validation
    - **Property 10: Form Validation Rejects Invalid Input** — For any invalid input, validation returns non-null error
    - **Property 11: Form Validation State Consistency** — Submit disabled iff any field has error; correcting clears error
    - **Validates: Requirements 11.1, 11.2, 11.3, 11.4, 11.5**
    - Test file: `web/__tests__/property/validation.property.test.ts`
    - Use `fast-check` library

  - [x] 9.5 Connect schemas page to real backend
    - Update `web/src/features/schemas/data/schema.repository-impl.ts` to call GET /admin/schemas/:service/versions
    - Update `web/src/app/(auth)/schemas/page.tsx` to fetch and display real schema version data
    - Add pagination component to schemas page
    - Show error toast on API failure, display empty state
    - _Requirements: 12.1, 12.5_

  - [x] 9.6 Connect audit page to real backend
    - Update `web/src/features/audit/data/audit.repository-impl.ts` to call GET /admin/audit with filter params
    - Update `web/src/app/(auth)/audit/page.tsx` to fetch and display real audit log data
    - Implement filter UI (tenant, view, date range, status) connected to query params
    - Add pagination component to audit page
    - Show error toast on API failure, display empty state
    - _Requirements: 12.2, 12.5_

  - [x] 9.7 Connect relations page to real backend (list + delete)
    - Update `web/src/features/relations/data/relation.repository-impl.ts` to call GET /admin/relations/cross-service and DELETE /admin/relations/:id
    - Update `web/src/app/(auth)/relations/page.tsx` to fetch and display real relations data
    - Implement delete button with confirmation, call DELETE endpoint, refresh list on success
    - Add pagination component to relations page
    - Show success toast on delete, error toast on failure
    - _Requirements: 12.3, 12.4, 12.5_

  - [x] 9.8 Add pagination to all list pages
    - Integrate pagination component into tenants page (`web/src/app/(auth)/tenants/page.tsx`)
    - Integrate pagination component into services page (`web/src/app/(auth)/services/page.tsx`)
    - Sync pagination state with URL query params across all pages
    - _Requirements: 6.6, 6.7_

- [x] 10. Final Checkpoint — Full integration validation
  - Ensure all tests pass, ask the user if questions arise.
  - Verify full flow: login → CRUD operations → pagination → logout
  - Verify permission-based access control works end-to-end
  - Verify toast notifications appear on success/error operations

## Notes

- Tasks marked with `*` are optional and can be skipped for faster MVP
- Each task references specific requirements for traceability
- Checkpoints ensure incremental validation between phases
- Property tests validate universal correctness properties using `pgregory.net/rapid` (Go) and `fast-check` (TypeScript)
- Unit tests validate specific examples and edge cases
- The `/sync` endpoint remains unprotected (used by API Sources for schema sync)
- JSend format is applied to ALL endpoints (existing + new) for consistency
- Pagination is applied to ALL list endpoints uniformly
