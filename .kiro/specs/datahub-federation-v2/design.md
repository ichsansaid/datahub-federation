# Design Document: Datahub Federation v2

## Overview

Dokumen ini mendeskripsikan desain teknis untuk Iteration 2 dari Datahub Federation, fokus pada Requirements 1, 2, 3, 5, 6, 10, 11, 12. Scope mencakup:

1. **Backend Governance Endpoints** — Endpoint baru untuk audit logs, schema versions, dan cross-service relations (GET/DELETE)
2. **RBAC System** — Autentikasi JWT, model User/Role/Permission, middleware authorization
3. **Pagination** — Generic pagination wrapper untuk semua list endpoints
4. **Frontend Improvements** — Login page, auth context, toast notifications, form validation, koneksi ke real backend

### Design Decisions & Rationale

| Decision | Rationale |
|----------|-----------|
| Pluggable AuthProvider interface | Memungkinkan swap auth strategy (JWT, LDAP, Kerberos, OAuth2) tanpa ubah handler/middleware. Sama pattern-nya dengan `datahub.Authenticator` di Federation Engine |
| JWT sebagai default provider | Sederhana untuk MVP, stateless, tidak perlu session store. Provider lain bisa ditambah nanti |
| bcrypt untuk password hashing | Industry standard, resistant terhadap brute-force |
| Predefined roles (bukan dynamic) | Scope RBAC cukup kecil (3 roles), tidak perlu role management UI yang kompleks |
| Generic pagination wrapper | Menghindari duplikasi logic pagination di setiap handler |
| Toast via React Context | Global state tanpa prop drilling, accessible dari mana saja |
| Offset-based pagination | Cocok untuk admin dashboard (bukan infinite scroll), mendukung bookmarkable URLs |
| JSend response format | Simpel, pragmatis, cocok untuk internal admin API. Lebih ringan dari JSON:API tapi tetap konsisten |

## Response Format Standard: JSend

Semua API responses (existing + new) mengikuti [JSend specification](https://github.com/omniti-labs/jsend). Ini berlaku untuk seluruh Governance Admin API.

### Response Types

#### Success — Operasi berhasil

```json
// Single resource
{
  "status": "success",
  "data": {
    "tenant": { "id": "uuid", "name": "acme", "is_active": true, "created_at": "..." }
  }
}

// Collection with pagination
{
  "status": "success",
  "data": {
    "tenants": [
      { "id": "uuid", "name": "acme", "is_active": true, "created_at": "..." }
    ],
    "pagination": {
      "total": 50,
      "limit": 20,
      "offset": 0,
      "has_next": true
    }
  }
}

// Delete (no data)
{
  "status": "success",
  "data": null
}
```

#### Fail — Client error (validation, not found, forbidden)

```json
// Validation error (400)
{
  "status": "fail",
  "data": {
    "name": "name is required",
    "api_key": "api_key is required"
  }
}

// Not found (404)
{
  "status": "fail",
  "data": {
    "tenant": "tenant 'xyz' not found"
  }
}

// Forbidden (403)
{
  "status": "fail",
  "data": {
    "permission": "requires permission 'manage_tenants'"
  }
}

// Unauthorized (401)
{
  "status": "fail",
  "data": {
    "auth": "invalid or expired token"
  }
}
```

#### Error — Server error (500, unexpected)

```json
{
  "status": "error",
  "message": "Unable to communicate with database",
  "code": 500
}
```

### HTTP Status Code Mapping

| JSend Status | HTTP Status Codes |
|-------------|-------------------|
| `success` | 200 (OK), 201 (Created) |
| `fail` | 400 (Bad Request), 401 (Unauthorized), 403 (Forbidden), 404 (Not Found), 409 (Conflict) |
| `error` | 500 (Internal Server Error), 502 (Bad Gateway) |

### Backend Implementation

```go
// internal/governance/adapter/http/jsend.go

// JSendSuccess writes a success response.
func JSendSuccess(c *gin.Context, statusCode int, data interface{}) {
    c.JSON(statusCode, gin.H{
        "status": "success",
        "data":   data,
    })
}

// JSendFail writes a fail response (client error).
func JSendFail(c *gin.Context, statusCode int, data interface{}) {
    c.JSON(statusCode, gin.H{
        "status": "fail",
        "data":   data,
    })
}

// JSendError writes an error response (server error).
func JSendError(c *gin.Context, statusCode int, message string) {
    c.JSON(statusCode, gin.H{
        "status":  "error",
        "message": message,
        "code":    statusCode,
    })
}
```

### Frontend HTTP Client Adaptation

```typescript
// web/src/shared/lib/http-client.ts

interface JSendSuccess<T> {
  status: "success";
  data: T;
}

interface JSendFail {
  status: "fail";
  data: Record<string, string>;
}

interface JSendError {
  status: "error";
  message: string;
  code?: number;
}

type JSendResponse<T> = JSendSuccess<T> | JSendFail | JSendError;

// The HTTP client unwraps JSend responses:
// - On "success": returns data
// - On "fail": throws ValidationError with field errors
// - On "error": throws ServerError with message
```

### Endpoint Response Examples (All Endpoints)

#### GET /admin/tenants

```json
{
  "status": "success",
  "data": {
    "tenants": [
      { "id": "uuid", "name": "acme", "is_active": true, "created_at": "2024-01-15T10:30:00Z", "updated_at": "2024-01-15T10:30:00Z" }
    ],
    "pagination": { "total": 3, "limit": 20, "offset": 0, "has_next": false }
  }
}
```

#### POST /admin/tenants

```json
// Request
{ "name": "acme", "api_key": "pk_test_123" }

// Response (201)
{
  "status": "success",
  "data": {
    "tenant": { "id": "uuid", "name": "acme", "is_active": true, "created_at": "..." }
  }
}

// Response (400 - validation fail)
{
  "status": "fail",
  "data": { "name": "name is required" }
}

// Response (409 - conflict)
{
  "status": "fail",
  "data": { "name": "tenant with name 'acme' already exists" }
}
```

#### GET /admin/services

```json
{
  "status": "success",
  "data": {
    "services": [
      { "ID": "uuid", "Name": "merchant-service", "BaseURL": "https://...", "Entities": ["Merchant", "Product"], "CompatMode": "BACKWARD", ... }
    ],
    "pagination": { "total": 2, "limit": 20, "offset": 0, "has_next": false }
  }
}
```

#### GET /admin/audit

```json
{
  "status": "success",
  "data": {
    "audit_logs": [
      { "id": "uuid", "tenant_id": "uuid", "view_name": "orders", "entities": ["Order", "Customer"], "status": 200, "duration_ms": 45, "created_at": "..." }
    ],
    "pagination": { "total": 150, "limit": 20, "offset": 0, "has_next": true }
  }
}
```

#### GET /admin/schemas/:service/versions

```json
{
  "status": "success",
  "data": {
    "versions": [
      { "id": "uuid", "version": 3, "schema": {...}, "changes": [...], "compatibility_mode": "BACKWARD", "created_at": "..." }
    ],
    "pagination": { "total": 3, "limit": 20, "offset": 0, "has_next": false }
  }
}
```

#### GET /admin/relations/cross-service

```json
{
  "status": "success",
  "data": {
    "relations": [
      { "id": "uuid", "source_service_id": "uuid", "source_entity": "Order", "source_field": "customer_id", "target_service_id": "uuid", "target_entity": "Customer", "target_field": "customer_id", "created_at": "..." }
    ],
    "pagination": { "total": 5, "limit": 20, "offset": 0, "has_next": false }
  }
}
```

#### POST /admin/auth/login

```json
// Request
{ "username": "admin", "password": "admin123" }

// Response (200)
{
  "status": "success",
  "data": {
    "token": "eyJhbGciOiJIUzI1NiIs...",
    "user": { "id": "uuid", "username": "admin", "display_name": "Administrator", "roles": ["admin"], "permissions": ["manage_tenants", ...] }
  }
}

// Response (401)
{
  "status": "fail",
  "data": { "credentials": "invalid username or password" }
}
```

#### DELETE /admin/relations/:id

```json
// Response (200)
{
  "status": "success",
  "data": null
}

// Response (404)
{
  "status": "fail",
  "data": { "relation": "relation 'uuid' not found" }
}
```

## Architecture

### System Context (Iteration 2 Additions)

```mermaid
graph TB
    subgraph "Governance Dashboard (Next.js)"
        LP[Login Page]
        AC[Auth Context + Guard]
        TP[Toast Provider]
        FV[Form Validation Utils]
        Pages[Protected Pages]
    end

    subgraph "Governance Registry (Go/Gin)"
        AM[Auth Middleware]
        AH[Auth Handler]
        ADH[Admin Handler - Extended]
        PW[Pagination Wrapper]
        
        subgraph "Use Cases"
            UC_Auth[AuthManager]
            UC_Audit[AuditManager]
            UC_Schema[SchemaRegistry - Extended]
            UC_Relation[RelationManager]
        end
        
        subgraph "Ports"
            UserRepo[UserRepository]
            AuditRepo[AuditRepository - Extended]
            RelationRepo[RelationRepository - Extended]
        end
    end

    subgraph "PostgreSQL"
        DB_Users[users table]
        DB_Roles[roles table]
        DB_UserRoles[user_roles table]
        DB_Audit[audit_logs table]
        DB_Schema[schema_versions table]
        DB_Relations[cross_service_relations table]
    end

    LP -->|POST /admin/auth/login| AH
    AC -->|GET /admin/auth/me| AH
    Pages -->|JWT Bearer| AM
    AM --> ADH
    ADH --> PW
    PW --> UC_Audit
    PW --> UC_Schema
    PW --> UC_Relation
    UC_Auth --> UserRepo
    UserRepo --> DB_Users
    UserRepo --> DB_Roles
    UserRepo --> DB_UserRoles
    AuditRepo --> DB_Audit
    UC_Schema --> DB_Schema
    UC_Relation --> DB_Relations
```

### Request Flow dengan RBAC

```mermaid
sequenceDiagram
    participant D as Dashboard
    participant M as Auth Middleware
    participant H as Handler
    participant UC as Use Case
    participant DB as PostgreSQL

    D->>M: GET /admin/audit (Bearer JWT)
    M->>M: Validate JWT signature & expiry
    M->>M: Extract user claims (id, roles, permissions)
    alt Token invalid/expired
        M-->>D: 401 Unauthorized
    end
    M->>H: Pass request + user context
    H->>H: Check permission (view_audit)
    alt Permission denied
        H-->>D: 403 Forbidden
    end
    H->>UC: ListAuditLogs(filters, pagination)
    UC->>DB: SELECT with filters + LIMIT/OFFSET
    DB-->>UC: rows + total count
    UC-->>H: PaginatedResult
    H-->>D: 200 {data: [...], pagination: {...}}
```

## Components and Interfaces

### Backend — New Domain Types

```go
// internal/governance/domain/user.go

// User represents a dashboard user account.
type User struct {
    ID           string
    Username     string
    PasswordHash string
    DisplayName  string
    IsActive     bool
    CreatedAt    time.Time
    UpdatedAt    time.Time
}

// Role represents a predefined role with a set of permissions.
type Role struct {
    ID          string
    Name        string // "admin", "operator", "viewer"
    Permissions []Permission
}

// Permission represents a granular access right.
type Permission string

const (
    PermManageTenants  Permission = "manage_tenants"
    PermManageViews    Permission = "manage_views"
    PermManageServices Permission = "manage_services"
    PermManageRelations Permission = "manage_relations"
    PermViewAudit      Permission = "view_audit"
    PermManageSchemas  Permission = "manage_schemas"
    PermManageUsers    Permission = "manage_users"
)

// UserRole represents the assignment of a role to a user.
type UserRole struct {
    UserID string
    RoleID string
}
```

### Backend — Pagination Types

```go
// internal/governance/domain/pagination.go

// PaginationParams holds the pagination input parameters.
type PaginationParams struct {
    Limit  int
    Offset int
}

// PaginatedResult wraps a list response with pagination metadata.
type PaginatedResult[T any] struct {
    Data       []T                `json:"data"`
    Pagination PaginationMetadata `json:"pagination"`
}

// PaginationMetadata contains pagination state information.
type PaginationMetadata struct {
    Total   int  `json:"total"`
    Limit   int  `json:"limit"`
    Offset  int  `json:"offset"`
    HasNext bool `json:"has_next"`
}

// DefaultLimit is the default page size when not specified.
const DefaultLimit = 20

// MaxLimit is the maximum allowed page size.
const MaxLimit = 100

// ParsePagination extracts and validates pagination params from query string.
func ParsePagination(limitStr, offsetStr string) (PaginationParams, error) {
    // Parse limit (default 20, max 100)
    // Parse offset (default 0, must be >= 0)
    // Return error if invalid
}
```

### Backend — Port Interfaces (Extended)

```go
// internal/governance/usecase/ports.go

// UserRepository is the port interface for user/role persistence.
type UserRepository interface {
    GetByUsername(ctx context.Context, username string) (*domain.User, error)
    GetByID(ctx context.Context, id string) (*domain.User, error)
    Create(ctx context.Context, user *domain.User) error
    Update(ctx context.Context, user *domain.User) error
    Delete(ctx context.Context, id string) error
    List(ctx context.Context, params domain.PaginationParams) (*domain.PaginatedResult[domain.User], error)
    GetUserRoles(ctx context.Context, userID string) ([]domain.Role, error)
    AssignRole(ctx context.Context, userID, roleID string) error
    RemoveRole(ctx context.Context, userID, roleID string) error
}

// AuditRepository is the extended port interface for audit log queries.
type AuditRepository interface {
    ListAuditLogs(ctx context.Context, filter AuditFilter, params domain.PaginationParams) (*domain.PaginatedResult[domain.AuditLog], error)
}

// AuditFilter holds the filter criteria for audit log queries.
type AuditFilter struct {
    TenantID  string
    ViewName  string
    StartDate *time.Time
    EndDate   *time.Time
    Status    *int
}

// RelationRepository is the extended port interface for relation operations.
type RelationRepository interface {
    CreateCrossServiceRelation(ctx context.Context, rel *domain.CrossServiceRelation) error
    ListCrossServiceRelations(ctx context.Context, params domain.PaginationParams) (*domain.PaginatedResult[domain.CrossServiceRelation], error)
    DeleteCrossServiceRelation(ctx context.Context, id string) error
    GetCrossServiceRelation(ctx context.Context, id string) (*domain.CrossServiceRelation, error)
}
```

### Backend — Auth Provider Interface (Pluggable)

```go
// internal/governance/domain/auth.go

// AuthProvider defines the pluggable authentication interface.
// Implementations can use JWT, LDAP, Basic Auth, Kerberos, OAuth2, SAML, etc.
// The Governance Registry can be configured with any provider at initialization time.
type AuthProvider interface {
    // Authenticate validates the credentials from an HTTP request and returns
    // the authenticated identity. The implementation decides how to extract
    // credentials (Bearer token, Basic auth header, cookie, etc.)
    Authenticate(ctx context.Context, r *http.Request) (*AuthIdentity, error)

    // Login handles credential-based login (username/password).
    // Returns a session token/JWT and the authenticated identity.
    // Providers that don't support direct login (e.g., LDAP with SSO) can
    // return ErrLoginNotSupported.
    Login(ctx context.Context, credentials LoginCredentials) (*LoginResult, error)

    // Logout invalidates the session/token if applicable.
    // Stateless providers (JWT) may no-op this.
    Logout(ctx context.Context, token string) error

    // GetUserProfile returns the full user profile with roles and permissions.
    GetUserProfile(ctx context.Context, userID string) (*UserProfile, error)

    // ProviderName returns the name of this auth provider (e.g., "jwt", "ldap", "kerberos").
    ProviderName() string
}

// AuthIdentity represents the authenticated user identity extracted from a request.
type AuthIdentity struct {
    UserID      string
    Username    string
    Roles       []string
    Permissions []Permission
}

// LoginCredentials holds the input for Login().
type LoginCredentials struct {
    Username string
    Password string
    // Extra fields for providers that need more (e.g., LDAP domain, Kerberos realm)
    Extra map[string]string
}

// LoginResult holds the output of a successful Login().
type LoginResult struct {
    Token    string       // JWT token, session ID, or provider-specific token
    Identity AuthIdentity
    ExpiresAt time.Time
}

// UserProfile is the full user profile returned by GetUserProfile.
type UserProfile struct {
    ID          string       `json:"id"`
    Username    string       `json:"username"`
    DisplayName string       `json:"display_name"`
    Roles       []string     `json:"roles"`
    Permissions []Permission `json:"permissions"`
}

// Sentinel errors for auth providers.
var (
    ErrInvalidCredentials = errors.New("invalid credentials")
    ErrTokenExpired       = errors.New("token expired")
    ErrTokenInvalid       = errors.New("token invalid")
    ErrLoginNotSupported  = errors.New("login not supported by this provider")
    ErrUserNotFound       = errors.New("user not found")
    ErrUserInactive       = errors.New("user account is inactive")
)
```

### Backend — JWT Auth Provider (Default Implementation)

```go
// internal/governance/adapter/auth/jwt_provider.go

// JWTProvider implements domain.AuthProvider using JWT tokens with bcrypt passwords.
// This is the default auth provider for the Governance Registry.
type JWTProvider struct {
    userRepo  usecase.UserRepository
    secret    []byte
    tokenTTL  time.Duration
    issuer    string
}

// Compile-time check
var _ domain.AuthProvider = (*JWTProvider)(nil)

// NewJWTProvider creates a new JWT auth provider.
func NewJWTProvider(userRepo usecase.UserRepository, secret []byte, tokenTTL time.Duration) *JWTProvider

// Authenticate extracts and validates the Bearer token from the Authorization header.
func (p *JWTProvider) Authenticate(ctx context.Context, r *http.Request) (*domain.AuthIdentity, error)

// Login validates username/password against bcrypt hash, returns JWT token.
func (p *JWTProvider) Login(ctx context.Context, creds domain.LoginCredentials) (*domain.LoginResult, error)

// Logout is a no-op for stateless JWT (token expires naturally).
func (p *JWTProvider) Logout(ctx context.Context, token string) error { return nil }

// GetUserProfile fetches user with roles and permissions from the database.
func (p *JWTProvider) GetUserProfile(ctx context.Context, userID string) (*domain.UserProfile, error)

// ProviderName returns "jwt".
func (p *JWTProvider) ProviderName() string { return "jwt" }
```

### Backend — Auth Middleware (Provider-Agnostic)

```go
// internal/governance/adapter/http/auth_middleware.go

// AuthMiddleware uses the configured AuthProvider to authenticate requests.
// It is provider-agnostic — works with JWT, LDAP, Kerberos, etc.
type AuthMiddleware struct {
    provider domain.AuthProvider
}

// NewAuthMiddleware creates middleware with the given auth provider.
// The provider can be swapped at initialization time.
func NewAuthMiddleware(provider domain.AuthProvider) *AuthMiddleware

// Authenticate is a Gin middleware that validates the request via the provider.
// On success: injects AuthIdentity into context.
// On failure: returns 401 with provider's error message.
func (m *AuthMiddleware) Authenticate() gin.HandlerFunc

// RequirePermission creates middleware that checks if the authenticated user
// has the specified permission. Returns 403 if not.
func RequirePermission(perm domain.Permission) gin.HandlerFunc
```

### Backend — Auth Handler (Provider-Agnostic)

```go
// internal/governance/adapter/http/auth_handler.go

// AuthHandler handles authentication endpoints using the configured provider.
type AuthHandler struct {
    provider domain.AuthProvider
}

// HandleLogin handles POST /admin/auth/login
// Delegates to provider.Login()
func (h *AuthHandler) HandleLogin(c *gin.Context)

// HandleLogout handles POST /admin/auth/logout
// Delegates to provider.Logout()
func (h *AuthHandler) HandleLogout(c *gin.Context)

// HandleMe handles GET /admin/auth/me
// Uses identity from context (set by middleware), delegates to provider.GetUserProfile()
func (h *AuthHandler) HandleMe(c *gin.Context)
```

### Backend — Future Provider Examples (Not Implemented Yet)

```go
// Example: LDAP Provider (future)
// internal/governance/adapter/auth/ldap_provider.go
type LDAPProvider struct {
    ldapURL    string
    baseDN     string
    userRepo   usecase.UserRepository // for role mapping
}

// Example: Kerberos Provider (future)
// internal/governance/adapter/auth/kerberos_provider.go
type KerberosProvider struct {
    realm      string
    keytabPath string
    userRepo   usecase.UserRepository
}

// Example: OAuth2 Provider (future)
// internal/governance/adapter/auth/oauth2_provider.go
type OAuth2Provider struct {
    clientID     string
    clientSecret string
    tokenURL     string
    userInfoURL  string
    userRepo     usecase.UserRepository
}
```

### Backend — Provider Configuration

```go
// Provider selection via environment variable:
// AUTH_PROVIDER=jwt (default)
// AUTH_PROVIDER=ldap (future)
// AUTH_PROVIDER=kerberos (future)
// AUTH_PROVIDER=oauth2 (future)

// cmd/governance/main.go
func initAuthProvider(cfg config, userRepo usecase.UserRepository) domain.AuthProvider {
    switch cfg.AuthProvider {
    case "jwt":
        return auth.NewJWTProvider(userRepo, []byte(cfg.JWTSecret), cfg.TokenTTL)
    // case "ldap":
    //     return auth.NewLDAPProvider(cfg.LDAPConfig, userRepo)
    // case "kerberos":
    //     return auth.NewKerberosProvider(cfg.KerberosConfig, userRepo)
    default:
        return auth.NewJWTProvider(userRepo, []byte(cfg.JWTSecret), cfg.TokenTTL)
    }
}
```

### Backend — New HTTP Handlers

```go
// internal/governance/adapter/http/admin_handler.go (extended)

// HandleListAuditLogs handles GET /admin/audit
// HandleListSchemaVersions handles GET /admin/schemas/:service/versions
// HandleListCrossServiceRelations handles GET /admin/relations/cross-service
// HandleDeleteCrossServiceRelation handles DELETE /admin/relations/:id
```

### Backend — New Admin Handler Methods

```go
// Added to AdminHandler:

// HandleListAuditLogs handles GET /admin/audit
// Query params: tenant, view, start_date, end_date, status, limit, offset
func (h *AdminHandler) HandleListAuditLogs(c *gin.Context)

// HandleListSchemaVersions handles GET /admin/schemas/:service/versions
// Query params: limit, offset
func (h *AdminHandler) HandleListSchemaVersions(c *gin.Context)

// HandleListCrossServiceRelations handles GET /admin/relations/cross-service
// Query params: limit, offset
func (h *AdminHandler) HandleListCrossServiceRelations(c *gin.Context)

// HandleDeleteCrossServiceRelation handles DELETE /admin/relations/:id
func (h *AdminHandler) HandleDeleteCrossServiceRelation(c *gin.Context)
```

### Backend — Updated Routes

```go
// Updated routes.go additions:
admin.POST("/auth/login", authHandler.HandleLogin)
admin.POST("/auth/logout", authHandler.HandleLogout)

// Protected routes (require JWT)
protected := admin.Group("")
protected.Use(JWTAuthMiddleware(authManager))
{
    protected.GET("/auth/me", authHandler.HandleMe)
    
    // Existing endpoints + new ones with permission checks
    protected.GET("/audit", RequirePermission(PermViewAudit), adminHandler.HandleListAuditLogs)
    protected.GET("/schemas/:service/versions", RequirePermission(PermManageSchemas), adminHandler.HandleListSchemaVersions)
    protected.GET("/relations/cross-service", RequirePermission(PermManageRelations), adminHandler.HandleListCrossServiceRelations)
    protected.DELETE("/relations/:id", RequirePermission(PermManageRelations), adminHandler.HandleDeleteCrossServiceRelation)
    
    // Existing endpoints wrapped with permissions...
    protected.POST("/tenants", RequirePermission(PermManageTenants), adminHandler.HandleCreateTenant)
    // ... etc
}
```

### Frontend — Component Hierarchy

```mermaid
graph TB
    subgraph "App Shell"
        RootLayout[Root Layout]
        ToastProvider[ToastProvider Context]
        AuthProvider[AuthProvider Context]
    end

    subgraph "Auth Flow"
        LoginPage[Login Page]
        AuthGuard[AuthGuard Component]
    end

    subgraph "Protected Pages"
        AuthLayout[Auth Layout + Sidebar]
        ServicesPage[Services Page]
        TenantsPage[Tenants Page]
        SchemasPage[Schemas Page - Connected]
        AuditPage[Audit Page - Connected]
        RelationsPage[Relations Page - Connected]
    end

    subgraph "Shared Components"
        Pagination[Pagination Component]
        Toast[Toast Component]
        FormField[FormField + Validation]
    end

    RootLayout --> ToastProvider
    ToastProvider --> AuthProvider
    AuthProvider --> LoginPage
    AuthProvider --> AuthGuard
    AuthGuard --> AuthLayout
    AuthLayout --> ServicesPage
    AuthLayout --> TenantsPage
    AuthLayout --> SchemasPage
    AuthLayout --> AuditPage
    AuthLayout --> RelationsPage
    SchemasPage --> Pagination
    AuditPage --> Pagination
    RelationsPage --> Pagination
```

### Frontend — Auth Context Interface

```typescript
// web/src/features/auth/context/auth-context.tsx

interface AuthContextValue {
  user: User | null;
  token: string | null;
  loading: boolean;
  error: string | null;
  login: (username: string, password: string) => Promise<void>;
  logout: () => void;
  hasPermission: (permission: Permission) => boolean;
}

type Permission =
  | "manage_tenants"
  | "manage_views"
  | "manage_services"
  | "manage_relations"
  | "view_audit"
  | "manage_schemas"
  | "manage_users";

interface User {
  id: string;
  username: string;
  display_name: string;
  roles: string[];
  permissions: Permission[];
}
```

### Frontend — Toast System Interface

```typescript
// web/src/shared/components/toast/toast-context.tsx

type ToastSeverity = "success" | "error" | "warning" | "info";

interface Toast {
  id: string;
  message: string;
  severity: ToastSeverity;
  duration?: number; // ms, undefined = manual dismiss
}

interface ToastContextValue {
  toasts: Toast[];
  addToast: (message: string, severity: ToastSeverity) => void;
  removeToast: (id: string) => void;
}

// Auto-dismiss: success/info = 5000ms, error/warning = manual
```

### Frontend — Pagination Component Interface

```typescript
// web/src/components/ui/pagination.tsx

interface PaginationProps {
  total: number;
  limit: number;
  offset: number;
  onPageChange: (offset: number) => void;
  onLimitChange: (limit: number) => void;
  pageSizeOptions?: number[]; // default [10, 20, 50]
}
```

### Frontend — Form Validation Interface

```typescript
// web/src/shared/lib/validation.ts

type ValidationRule = {
  required?: boolean;
  minLength?: number;
  maxLength?: number;
  pattern?: RegExp;
  custom?: (value: string) => string | null; // return error message or null
};

type FieldErrors = Record<string, string | null>;

function validateField(value: string, rules: ValidationRule): string | null;
function validateForm(values: Record<string, string>, schema: Record<string, ValidationRule>): FieldErrors;
function isFormValid(errors: FieldErrors): boolean;
```

## Data Models

### Database Schema Changes (Migration 002)

```sql
-- 002_rbac.sql
-- RBAC tables for user authentication and authorization

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username VARCHAR(100) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    display_name VARCHAR(255) NOT NULL,
    is_active BOOLEAN DEFAULT TRUE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(50) UNIQUE NOT NULL,
    description VARCHAR(255),
    permissions JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE user_roles (
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    role_id UUID REFERENCES roles(id) ON DELETE CASCADE,
    assigned_at TIMESTAMPTZ DEFAULT NOW(),
    PRIMARY KEY (user_id, role_id)
);

-- Indexes
CREATE INDEX idx_users_username ON users(username);
CREATE INDEX idx_user_roles_user ON user_roles(user_id);
CREATE INDEX idx_user_roles_role ON user_roles(role_id);

-- Seed predefined roles
INSERT INTO roles (id, name, description, permissions) VALUES
    (gen_random_uuid(), 'admin', 'Full system access', '["manage_tenants","manage_views","manage_services","manage_relations","view_audit","manage_schemas","manage_users"]'),
    (gen_random_uuid(), 'operator', 'Manage tenants, views, and relations', '["manage_tenants","manage_views","manage_relations","view_audit"]'),
    (gen_random_uuid(), 'viewer', 'Read-only access', '["view_audit"]');

-- Seed default admin user (password: "admin123" - must be changed on first login)
-- Password hash generated with bcrypt cost 12
INSERT INTO users (id, username, password_hash, display_name, is_active) VALUES
    (gen_random_uuid(), 'admin', '$2a$12$placeholder_hash_replace_on_deploy', 'System Administrator', TRUE);
```

### API Endpoint Specifications

#### POST /admin/auth/login

**Request:**
```json
{
  "username": "admin",
  "password": "admin123"
}
```

**Response (200):**
```json
{
  "token": "eyJhbGciOiJIUzI1NiIs...",
  "user": {
    "id": "uuid",
    "username": "admin",
    "display_name": "System Administrator",
    "roles": ["admin"],
    "permissions": ["manage_tenants", "manage_views", "manage_services", "manage_relations", "view_audit", "manage_schemas", "manage_users"]
  }
}
```

**Response (401):**
```json
{
  "error": "invalid credentials"
}
```

#### GET /admin/auth/me

**Headers:** `Authorization: Bearer <jwt_token>`

**Response (200):**
```json
{
  "id": "uuid",
  "username": "admin",
  "display_name": "System Administrator",
  "roles": ["admin"],
  "permissions": ["manage_tenants", "manage_views", "manage_services", "manage_relations", "view_audit", "manage_schemas", "manage_users"]
}
```

#### GET /admin/audit

**Headers:** `Authorization: Bearer <jwt_token>`

**Query Parameters:**
| Param | Type | Required | Description |
|-------|------|----------|-------------|
| tenant | string | No | Filter by tenant ID |
| view | string | No | Filter by view name |
| start_date | string (RFC3339) | No | Filter start date (inclusive) |
| end_date | string (RFC3339) | No | Filter end date (inclusive) |
| status | string | No | Filter by status code or category (2xx, 4xx, 5xx) |
| limit | int | No | Page size (default 20, max 100) |
| offset | int | No | Offset (default 0) |

**Response (200):**
```json
{
  "data": [
    {
      "id": "uuid",
      "tenant_id": "uuid",
      "view_name": "customer-view",
      "entities": ["Customer", "Order"],
      "status": 200,
      "duration_ms": 45,
      "request_path": "/api/v1/customer-view",
      "created_at": "2024-01-15T10:30:00Z"
    }
  ],
  "pagination": {
    "total": 150,
    "limit": 20,
    "offset": 0,
    "has_next": true
  }
}
```

**Response (400) — Invalid date format:**
```json
{
  "error": "invalid start_date format, expected RFC3339 (e.g., 2024-01-15T00:00:00Z)"
}
```

#### GET /admin/schemas/:service/versions

**Headers:** `Authorization: Bearer <jwt_token>`

**Query Parameters:**
| Param | Type | Required | Description |
|-------|------|----------|-------------|
| limit | int | No | Page size (default 20, max 100) |
| offset | int | No | Offset (default 0) |

**Response (200):**
```json
{
  "data": [
    {
      "id": "uuid",
      "version": 3,
      "schema": {
        "entities": [...],
        "relations": [...]
      },
      "changes": [
        {"type": "added", "entity": "Order", "field": "discount", "old_value": "", "new_value": "float64"}
      ],
      "compatibility_mode": "BACKWARD",
      "created_at": "2024-01-15T10:30:00Z"
    }
  ],
  "pagination": {
    "total": 3,
    "limit": 20,
    "offset": 0,
    "has_next": false
  }
}
```

**Response (404):**
```json
{
  "error": "service 'unknown-service' not found"
}
```

#### GET /admin/relations/cross-service

**Headers:** `Authorization: Bearer <jwt_token>`

**Query Parameters:**
| Param | Type | Required | Description |
|-------|------|----------|-------------|
| limit | int | No | Page size (default 20, max 100) |
| offset | int | No | Offset (default 0) |

**Response (200):**
```json
{
  "data": [
    {
      "id": "uuid",
      "source_service_id": "uuid",
      "source_entity": "Order",
      "source_field": "customer_id",
      "target_service_id": "uuid",
      "target_entity": "Customer",
      "target_field": "id",
      "created_at": "2024-01-15T10:30:00Z"
    }
  ],
  "pagination": {
    "total": 5,
    "limit": 20,
    "offset": 0,
    "has_next": false
  }
}
```

#### DELETE /admin/relations/:id

**Headers:** `Authorization: Bearer <jwt_token>`

**Response (204):** No content

**Response (404):**
```json
{
  "error": "relation 'uuid' not found"
}
```

### JWT Token Structure

```json
{
  "sub": "user-uuid",
  "username": "admin",
  "roles": ["admin"],
  "permissions": ["manage_tenants", "manage_views", ...],
  "iat": 1705312200,
  "exp": 1705398600
}
```

- **Algorithm:** HS256
- **TTL:** 24 hours
- **Secret:** Configured via `JWT_SECRET` environment variable

## Correctness Properties

*A property is a characteristic or behavior that should hold true across all valid executions of a system—essentially, a formal statement about what the system should do. Properties serve as the bridge between human-readable specifications and machine-verifiable correctness guarantees.*

### Property 1: Audit Filter Correctness

*For any* set of audit log entries and *for any* single filter parameter (tenant, view, status, or date range), the returned results SHALL contain only entries that match the specified filter criterion.

**Validates: Requirements 1.2, 1.3, 1.4, 1.5**

### Property 2: Audit Filter Composition (AND Logic)

*For any* set of audit log entries and *for any* combination of two or more filter parameters applied simultaneously, the returned result set SHALL equal the intersection of applying each filter individually.

**Validates: Requirements 1.6**

### Property 3: Schema Version Ordering

*For any* service with multiple schema versions, the GET /admin/schemas/:service/versions endpoint SHALL return versions sorted by creation date descending (newest first), such that for all consecutive pairs (v[i], v[i+1]) in the result, v[i].created_at >= v[i+1].created_at.

**Validates: Requirements 2.2**

### Property 4: Pagination Correctness

*For any* list endpoint and *for any* valid limit and offset values, the response SHALL contain at most `limit` items in the data array, the pagination.offset SHALL equal the requested offset, pagination.has_next SHALL be true if and only if (offset + limit) < total, and pagination.total SHALL equal the total count of items matching the query.

**Validates: Requirements 6.1, 6.3**

### Property 5: Pagination Limit Cap

*For any* list endpoint request where the `limit` parameter exceeds 100, the system SHALL proceed with limit=100 and the response pagination.limit SHALL be 100.

**Validates: Requirements 6.4**

### Property 6: Authentication Gate

*For any* request to a protected Admin_API endpoint that does not include a valid JWT token (missing, malformed, or expired), the system SHALL reject the request with HTTP status 401 without processing the request body.

**Validates: Requirements 5.7**

### Property 7: Authorization Enforcement

*For any* authenticated user whose assigned roles do not include the permission required by a specific endpoint, the system SHALL reject the request with HTTP status 403.

**Validates: Requirements 5.8**

### Property 8: Login Credential Validation

*For any* user account with a stored bcrypt password hash, the POST /admin/auth/login endpoint SHALL return a valid JWT token if and only if the provided password matches the stored hash (bcrypt.CompareHashAndPassword succeeds).

**Validates: Requirements 5.4**

### Property 9: Delete Relation Removes from List

*For any* existing cross-service relation, after a successful DELETE /admin/relations/:id call, the relation SHALL no longer appear in subsequent GET /admin/relations/cross-service responses.

**Validates: Requirements 3.3, 3.4**

### Property 10: Form Validation Rejects Invalid Input

*For any* form field with defined validation rules and *for any* input value that violates those rules (empty required field, invalid format), the validation function SHALL return a non-null error message describing the violation.

**Validates: Requirements 11.1, 11.2, 11.3**

### Property 11: Form Validation State Consistency

*For any* form with multiple fields, the submit button SHALL be disabled if and only if at least one field has a non-null validation error. Correcting a field value to a valid state SHALL immediately clear its error.

**Validates: Requirements 11.4, 11.5**

### Property 12: Toast Auto-Dismiss Behavior

*For any* toast notification, if its severity is "success" or "info" then it SHALL auto-dismiss after 5 seconds, and if its severity is "error" or "warning" then it SHALL remain visible until manually dismissed.

**Validates: Requirements 10.3**

## Error Handling

### Backend Error Responses

Semua error responses mengikuti format konsisten:

```json
{
  "error": "descriptive error message"
}
```

| Scenario | HTTP Status | Error Message Pattern |
|----------|-------------|----------------------|
| Invalid JSON body | 400 | "invalid JSON request body" |
| Missing required field | 400 | "{field} is required" |
| Invalid date format | 400 | "invalid {param} format, expected RFC3339 (e.g., 2024-01-15T00:00:00Z)" |
| Invalid pagination params | 400 | "limit must be >= 1" / "offset must be >= 0" |
| No/invalid JWT token | 401 | "unauthorized" |
| Insufficient permissions | 403 | "forbidden: requires permission '{permission}'" |
| Resource not found | 404 | "{resource} '{id}' not found" |
| Duplicate resource | 409 | "{resource} with name '{name}' already exists" |
| Internal error | 500 | "internal server error" (log details server-side) |

### Frontend Error Handling Strategy

1. **HTTP 401** → Redirect ke login page, clear stored token
2. **HTTP 403** → Toast error "You don't have permission for this action"
3. **HTTP 400** → Toast error dengan pesan dari API response
4. **HTTP 404** → Toast error "Resource not found"
5. **HTTP 500** → Toast error "Server error, please try again"
6. **Network error** → Toast error "Network error, check your connection"

### Auth Token Lifecycle

```mermaid
stateDiagram-v2
    [*] --> NoToken: App Start
    NoToken --> Authenticating: User submits login
    Authenticating --> Authenticated: Login success (store JWT)
    Authenticating --> NoToken: Login failed (show error)
    Authenticated --> NoToken: Logout / Token expired / 401 response
    Authenticated --> Authenticated: API calls with Bearer token
```

## Testing Strategy

### Property-Based Testing (Backend - Go)

**Library:** `pgregory.net/rapid` (sudah digunakan di Iteration 1)

**Configuration:** Minimum 100 iterations per property test.

**Tag format:** `Feature: datahub-federation-v2, Property {number}: {property_text}`

Property tests yang akan diimplementasi:

| Property | Test File | What's Generated |
|----------|-----------|-----------------|
| 1: Audit Filter Correctness | `tests/property/audit_filter_property_test.go` | Random audit logs, random filter params |
| 2: Audit Filter Composition | `tests/property/audit_filter_property_test.go` | Random audit logs, random multi-filter combinations |
| 3: Schema Version Ordering | `tests/property/schema_version_property_test.go` | Random schema versions with random timestamps |
| 4: Pagination Correctness | `tests/property/pagination_property_test.go` | Random data sets, random limit/offset values |
| 5: Pagination Limit Cap | `tests/property/pagination_property_test.go` | Random limit values > 100 |
| 6: Authentication Gate | `tests/property/auth_property_test.go` | Random requests with invalid/missing tokens |
| 7: Authorization Enforcement | `tests/property/auth_property_test.go` | Random users with limited permissions, random endpoints |
| 8: Login Credential Validation | `tests/property/auth_property_test.go` | Random usernames/passwords, correct and incorrect |
| 9: Delete Relation Removes | `tests/property/relation_crud_property_test.go` | Random relations, create then delete |
| 10: Form Validation Rejects | `web/__tests__/property/validation.property.test.ts` | Random form values against rules |
| 11: Form Validation State | `web/__tests__/property/validation.property.test.ts` | Random form states |
| 12: Toast Auto-Dismiss | `web/__tests__/property/toast.property.test.ts` | Random toast severities |

### Frontend Property-Based Testing

**Library:** `fast-check` (untuk TypeScript/JavaScript property testing)

Properties 10, 11, 12 akan diimplementasi di frontend menggunakan `fast-check` karena mereka menguji pure logic (validation functions, toast behavior logic).

### Unit Tests (Example-Based)

| Area | Test Focus |
|------|-----------|
| Auth Handler | Login success/failure, token generation, /me endpoint |
| Pagination Parser | Default values, boundary values, invalid inputs |
| Audit Handler | Date format validation, status category parsing |
| Schema Handler | Service not found (404) |
| Relation Handler | Delete non-existent (404) |
| Frontend Auth Context | Login flow, logout, token storage |
| Frontend Pagination Component | Render, navigation, page size change |
| Frontend Toast Component | Render, dismiss, stacking |

### Integration Tests

| Scenario | What's Tested |
|----------|--------------|
| Full auth flow | Login → access protected endpoint → logout → verify rejected |
| Audit with real DB | Insert audit logs → query with filters → verify results |
| Schema versions with real DB | Sync schemas → query versions → verify ordering |
| Relations CRUD | Create → list → delete → verify removed |
| Frontend ↔ Backend | Dashboard pages fetch from real API endpoints |

### Test Generators (Rapid)

Generators baru yang perlu dibuat:

```go
// tests/property/generators/user_gen.go
func UserGen() *rapid.Generator[domain.User]
func RoleGen() *rapid.Generator[domain.Role]
func CredentialsGen() *rapid.Generator[LoginRequest]

// tests/property/generators/audit_gen.go (extend existing)
func AuditLogGen() *rapid.Generator[domain.AuditLog]
func AuditFilterGen() *rapid.Generator[usecase.AuditFilter]

// tests/property/generators/pagination_gen.go
func PaginationParamsGen() *rapid.Generator[domain.PaginationParams]
func InvalidPaginationGen() *rapid.Generator[domain.PaginationParams]
```

