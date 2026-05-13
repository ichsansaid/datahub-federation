package property

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"pgregory.net/rapid"

	"github.com/datahub-federation/datahub-federation/internal/governance/adapter/auth"
	handler "github.com/datahub-federation/datahub-federation/internal/governance/adapter/http"
	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
	"github.com/datahub-federation/datahub-federation/tests/property/generators"
)

// **Validates: Requirements 5.4, 5.7, 5.8**
//
// Property 6: Authentication Gate
// For any request without valid JWT, system returns 401.
//
// Property 7: Authorization Enforcement
// For any user without required permission, system returns 403.
//
// Property 8: Login Credential Validation
// Login succeeds iff password matches bcrypt hash.

// --- Mock UserRepository for property tests ---

type mockUserRepo struct {
	users map[string]*domain.User
	roles map[string][]domain.Role
}

func newMockUserRepo() *mockUserRepo {
	return &mockUserRepo{
		users: make(map[string]*domain.User),
		roles: make(map[string][]domain.Role),
	}
}

func (m *mockUserRepo) GetByUsername(_ context.Context, username string) (*domain.User, error) {
	for _, u := range m.users {
		if u.Username == username {
			return u, nil
		}
	}
	return nil, nil
}

func (m *mockUserRepo) GetByID(_ context.Context, id string) (*domain.User, error) {
	u, ok := m.users[id]
	if !ok {
		return nil, nil
	}
	return u, nil
}

func (m *mockUserRepo) Create(_ context.Context, user *domain.User) error {
	m.users[user.ID] = user
	return nil
}

func (m *mockUserRepo) Update(_ context.Context, user *domain.User) error {
	m.users[user.ID] = user
	return nil
}

func (m *mockUserRepo) Delete(_ context.Context, id string) error {
	delete(m.users, id)
	return nil
}

func (m *mockUserRepo) List(_ context.Context, _ domain.PaginationParams) ([]domain.User, int, error) {
	var users []domain.User
	for _, u := range m.users {
		users = append(users, *u)
	}
	return users, len(users), nil
}

func (m *mockUserRepo) GetUserRoles(_ context.Context, userID string) ([]domain.Role, error) {
	return m.roles[userID], nil
}

func (m *mockUserRepo) AssignRole(_ context.Context, userID, roleID string) error {
	return nil
}

func (m *mockUserRepo) RemoveRole(_ context.Context, userID, roleID string) error {
	return nil
}

func (m *mockUserRepo) GetRoleByName(_ context.Context, name string) (*domain.Role, error) {
	for _, roles := range m.roles {
		for _, r := range roles {
			if r.Name == name {
				return &r, nil
			}
		}
	}
	return nil, nil
}

// Compile-time check that mockUserRepo implements usecase.UserRepository.
var _ usecase.UserRepository = (*mockUserRepo)(nil)

// --- Helper functions ---

// testSecret is the JWT signing secret used in property tests.
var testSecret = []byte("test-secret-for-property-tests-32bytes!")

// createValidToken creates a valid JWT token signed with testSecret.
func createValidToken(userID, username string, roles []string, permissions []domain.Permission, ttl time.Duration) string {
	header := map[string]string{"alg": "HS256", "typ": "JWT"}
	headerJSON, _ := json.Marshal(header)
	headerB64 := base64.RawURLEncoding.EncodeToString(headerJSON)

	permStrings := make([]string, len(permissions))
	for i, p := range permissions {
		permStrings[i] = string(p)
	}

	claims := map[string]interface{}{
		"sub":         userID,
		"username":    username,
		"roles":       roles,
		"permissions": permStrings,
		"iat":         time.Now().Unix(),
		"exp":         time.Now().Add(ttl).Unix(),
		"iss":         "datahub-federation",
	}
	claimsJSON, _ := json.Marshal(claims)
	claimsB64 := base64.RawURLEncoding.EncodeToString(claimsJSON)

	signingInput := headerB64 + "." + claimsB64
	mac := hmac.New(sha256.New, testSecret)
	mac.Write([]byte(signingInput))
	signature := mac.Sum(nil)
	signatureB64 := base64.RawURLEncoding.EncodeToString(signature)

	return signingInput + "." + signatureB64
}

// setupAuthRouter creates a gin router with auth middleware and a test endpoint.
func setupAuthRouter(provider domain.AuthProvider, requiredPerm domain.Permission) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	middleware := handler.NewGovAuthMiddleware(provider)

	protected := r.Group("/test")
	protected.Use(middleware.Authenticate())
	protected.GET("/resource", handler.RequirePermission(requiredPerm), func(c *gin.Context) {
		handler.JSendSuccess(c, http.StatusOK, gin.H{"message": "access granted"})
	})

	return r
}

// --- Property 6: Authentication Gate ---

// TestProperty6_AuthenticationGate_NoToken verifies that requests without any
// Authorization header are rejected with 401.
func TestProperty6_AuthenticationGate_NoToken(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		repo := newMockUserRepo()
		provider := auth.NewJWTProvider(repo, testSecret, 24*time.Hour)
		perm := generators.PermissionGen(t, "perm")
		router := setupAuthRouter(provider, perm)

		// Make request without Authorization header
		req := httptest.NewRequest(http.MethodGet, "/test/resource", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		// Property: system returns 401 for missing token
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for request without token, got %d", w.Code)
		}

		// Verify JSend fail format
		var resp map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to parse response: %v", err)
		}
		if resp["status"] != "fail" {
			t.Fatalf("expected status 'fail', got %q", resp["status"])
		}
	})
}

// TestProperty6_AuthenticationGate_InvalidToken verifies that requests with
// malformed or invalid JWT tokens are rejected with 401.
func TestProperty6_AuthenticationGate_InvalidToken(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		repo := newMockUserRepo()
		provider := auth.NewJWTProvider(repo, testSecret, 24*time.Hour)
		perm := generators.PermissionGen(t, "perm")
		router := setupAuthRouter(provider, perm)

		// Generate various invalid token formats
		scenario := rapid.IntRange(0, 4).Draw(t, "scenario")
		var tokenValue string
		switch scenario {
		case 0:
			// Random garbage string
			tokenValue = rapid.StringMatching(`[a-zA-Z0-9]{10,50}`).Draw(t, "garbage")
		case 1:
			// Two-part token (missing signature)
			tokenValue = rapid.StringMatching(`[a-zA-Z0-9_-]{10,30}`).Draw(t, "part1") + "." +
				rapid.StringMatching(`[a-zA-Z0-9_-]{10,30}`).Draw(t, "part2")
		case 2:
			// Three-part token with wrong signature
			tokenValue = rapid.StringMatching(`[a-zA-Z0-9_-]{10,30}`).Draw(t, "p1") + "." +
				rapid.StringMatching(`[a-zA-Z0-9_-]{10,30}`).Draw(t, "p2") + "." +
				rapid.StringMatching(`[a-zA-Z0-9_-]{10,30}`).Draw(t, "p3")
		case 3:
			// Empty token
			tokenValue = ""
		case 4:
			// Token signed with wrong secret
			wrongSecret := []byte("wrong-secret-key-different-from-test")
			header := map[string]string{"alg": "HS256", "typ": "JWT"}
			headerJSON, _ := json.Marshal(header)
			headerB64 := base64.RawURLEncoding.EncodeToString(headerJSON)
			claims := map[string]interface{}{
				"sub": "user-id",
				"exp": time.Now().Add(time.Hour).Unix(),
			}
			claimsJSON, _ := json.Marshal(claims)
			claimsB64 := base64.RawURLEncoding.EncodeToString(claimsJSON)
			signingInput := headerB64 + "." + claimsB64
			mac := hmac.New(sha256.New, wrongSecret)
			mac.Write([]byte(signingInput))
			sig := mac.Sum(nil)
			tokenValue = signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
		}

		req := httptest.NewRequest(http.MethodGet, "/test/resource", nil)
		req.Header.Set("Authorization", "Bearer "+tokenValue)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		// Property: system returns 401 for any invalid token
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for invalid token (scenario=%d), got %d", scenario, w.Code)
		}
	})
}

// TestProperty6_AuthenticationGate_ExpiredToken verifies that requests with
// expired JWT tokens are rejected with 401.
func TestProperty6_AuthenticationGate_ExpiredToken(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		repo := newMockUserRepo()
		provider := auth.NewJWTProvider(repo, testSecret, 24*time.Hour)
		perm := generators.PermissionGen(t, "perm")
		router := setupAuthRouter(provider, perm)

		identity := generators.AuthIdentityGen(t, "identity")

		// Create a token that expired in the past
		header := map[string]string{"alg": "HS256", "typ": "JWT"}
		headerJSON, _ := json.Marshal(header)
		headerB64 := base64.RawURLEncoding.EncodeToString(headerJSON)

		expiredSeconds := rapid.IntRange(1, 86400).Draw(t, "expiredSeconds")
		claims := map[string]interface{}{
			"sub":         identity.UserID,
			"username":    identity.Username,
			"roles":       identity.Roles,
			"permissions": []string{},
			"iat":         time.Now().Add(-2 * time.Hour).Unix(),
			"exp":         time.Now().Add(-time.Duration(expiredSeconds) * time.Second).Unix(),
			"iss":         "datahub-federation",
		}
		claimsJSON, _ := json.Marshal(claims)
		claimsB64 := base64.RawURLEncoding.EncodeToString(claimsJSON)

		signingInput := headerB64 + "." + claimsB64
		mac := hmac.New(sha256.New, testSecret)
		mac.Write([]byte(signingInput))
		sig := mac.Sum(nil)
		tokenValue := signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)

		req := httptest.NewRequest(http.MethodGet, "/test/resource", nil)
		req.Header.Set("Authorization", "Bearer "+tokenValue)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		// Property: system returns 401 for expired token
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for expired token (expired %ds ago), got %d", expiredSeconds, w.Code)
		}
	})
}

// TestProperty6_AuthenticationGate_MalformedAuthHeader verifies that requests with
// malformed Authorization headers (not "Bearer <token>") are rejected with 401.
func TestProperty6_AuthenticationGate_MalformedAuthHeader(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		repo := newMockUserRepo()
		provider := auth.NewJWTProvider(repo, testSecret, 24*time.Hour)
		perm := generators.PermissionGen(t, "perm")
		router := setupAuthRouter(provider, perm)

		// Generate various malformed Authorization header values
		scenario := rapid.IntRange(0, 2).Draw(t, "scenario")
		var authHeader string
		switch scenario {
		case 0:
			// Missing "Bearer" prefix
			authHeader = rapid.StringMatching(`[a-zA-Z0-9]{10,40}`).Draw(t, "noBearer")
		case 1:
			// Wrong scheme (Basic instead of Bearer)
			authHeader = "Basic " + rapid.StringMatching(`[a-zA-Z0-9+/=]{10,40}`).Draw(t, "basicAuth")
		case 2:
			// Just the word "Bearer" with no token
			authHeader = "Bearer"
		}

		req := httptest.NewRequest(http.MethodGet, "/test/resource", nil)
		req.Header.Set("Authorization", authHeader)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		// Property: system returns 401 for malformed auth header
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for malformed auth header (scenario=%d, header=%q), got %d",
				scenario, authHeader, w.Code)
		}
	})
}

// --- Property 7: Authorization Enforcement ---

// TestProperty7_AuthorizationEnforcement_MissingPermission verifies that for any
// authenticated user without the required permission, system returns 403.
func TestProperty7_AuthorizationEnforcement_MissingPermission(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		repo := newMockUserRepo()
		provider := auth.NewJWTProvider(repo, testSecret, 24*time.Hour)

		// Pick a required permission
		requiredPerm := generators.PermissionGen(t, "requiredPerm")

		// Generate an identity that does NOT have the required permission
		identity := generators.AuthIdentityGen(t, "identity")

		// Remove the required permission from the identity if present
		filteredPerms := make([]domain.Permission, 0)
		for _, p := range identity.Permissions {
			if p != requiredPerm {
				filteredPerms = append(filteredPerms, p)
			}
		}

		router := setupAuthRouter(provider, requiredPerm)

		// Create a valid token WITHOUT the required permission
		token := createValidToken(identity.UserID, identity.Username, identity.Roles, filteredPerms, time.Hour)

		req := httptest.NewRequest(http.MethodGet, "/test/resource", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		// Property: system returns 403 for user without required permission
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for user without permission %q (user perms: %v), got %d",
				requiredPerm, filteredPerms, w.Code)
		}

		// Verify JSend fail format with permission info
		var resp map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to parse response: %v", err)
		}
		if resp["status"] != "fail" {
			t.Fatalf("expected status 'fail', got %q", resp["status"])
		}
	})
}

// TestProperty7_AuthorizationEnforcement_WithPermission verifies that for any
// authenticated user WITH the required permission, system grants access (200).
func TestProperty7_AuthorizationEnforcement_WithPermission(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		repo := newMockUserRepo()
		provider := auth.NewJWTProvider(repo, testSecret, 24*time.Hour)

		// Pick a required permission
		requiredPerm := generators.PermissionGen(t, "requiredPerm")

		// Generate an identity and ensure it HAS the required permission
		identity := generators.AuthIdentityGen(t, "identity")
		permsWithRequired := append(identity.Permissions, requiredPerm)

		// Deduplicate permissions
		permSet := make(map[domain.Permission]bool)
		uniquePerms := make([]domain.Permission, 0)
		for _, p := range permsWithRequired {
			if !permSet[p] {
				permSet[p] = true
				uniquePerms = append(uniquePerms, p)
			}
		}

		router := setupAuthRouter(provider, requiredPerm)

		// Create a valid token WITH the required permission
		token := createValidToken(identity.UserID, identity.Username, identity.Roles, uniquePerms, time.Hour)

		req := httptest.NewRequest(http.MethodGet, "/test/resource", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)

		// Property: system returns 200 for user with required permission
		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 for user with permission %q (user perms: %v), got %d",
				requiredPerm, uniquePerms, w.Code)
		}
	})
}

// --- Property 8: Login Credential Validation ---

// TestProperty8_LoginCredentialValidation_CorrectPassword verifies that login
// succeeds when the password matches the bcrypt hash.
func TestProperty8_LoginCredentialValidation_CorrectPassword(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		repo := newMockUserRepo()

		// Generate credentials
		creds := generators.CredentialsGen(t, "creds")

		// Hash the password with bcrypt
		hash, err := bcrypt.GenerateFromPassword([]byte(creds.Password), bcrypt.MinCost)
		if err != nil {
			t.Fatalf("failed to hash password: %v", err)
		}

		// Create user in repo with the hashed password
		user := &domain.User{
			ID:           fmt.Sprintf("user-%s", creds.Username),
			Username:     creds.Username,
			PasswordHash: string(hash),
			DisplayName:  "Test User",
			IsActive:     true,
			CreatedAt:    time.Now(),
			UpdatedAt:    time.Now(),
		}
		repo.users[user.ID] = user

		// Assign a role so the login result has permissions
		role := generators.RoleGen(t, "role")
		repo.roles[user.ID] = []domain.Role{role}

		provider := auth.NewJWTProvider(repo, testSecret, 24*time.Hour)

		// Attempt login with correct password
		result, err := provider.Login(context.Background(), creds)

		// Property: login succeeds when password matches hash
		if err != nil {
			t.Fatalf("expected login to succeed with correct password, got error: %v", err)
		}
		if result == nil {
			t.Fatal("expected non-nil login result")
		}
		if result.Token == "" {
			t.Fatal("expected non-empty token in login result")
		}
		if result.Identity.UserID != user.ID {
			t.Fatalf("expected identity user ID %q, got %q", user.ID, result.Identity.UserID)
		}
		if result.Identity.Username != user.Username {
			t.Fatalf("expected identity username %q, got %q", user.Username, result.Identity.Username)
		}
	})
}

// TestProperty8_LoginCredentialValidation_WrongPassword verifies that login
// fails when the password does NOT match the bcrypt hash.
func TestProperty8_LoginCredentialValidation_WrongPassword(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		repo := newMockUserRepo()

		// Generate credentials for the user
		creds := generators.CredentialsGen(t, "creds")

		// Hash the correct password
		hash, err := bcrypt.GenerateFromPassword([]byte(creds.Password), bcrypt.MinCost)
		if err != nil {
			t.Fatalf("failed to hash password: %v", err)
		}

		// Create user in repo
		user := &domain.User{
			ID:           fmt.Sprintf("user-%s", creds.Username),
			Username:     creds.Username,
			PasswordHash: string(hash),
			DisplayName:  "Test User",
			IsActive:     true,
			CreatedAt:    time.Now(),
			UpdatedAt:    time.Now(),
		}
		repo.users[user.ID] = user

		// Generate a different password that doesn't match
		wrongPassword := rapid.StringMatching(`[a-zA-Z0-9!@#$%]{8,20}`).Draw(t, "wrongPassword")
		// Ensure it's actually different from the correct password
		if wrongPassword == creds.Password {
			wrongPassword = wrongPassword + "X"
		}

		provider := auth.NewJWTProvider(repo, testSecret, 24*time.Hour)

		// Attempt login with wrong password
		wrongCreds := domain.LoginCredentials{
			Username: creds.Username,
			Password: wrongPassword,
		}
		result, err := provider.Login(context.Background(), wrongCreds)

		// Property: login fails when password doesn't match hash
		if err == nil {
			t.Fatalf("expected login to fail with wrong password, but got success (result: %+v)", result)
		}
		if result != nil {
			t.Fatal("expected nil result on failed login")
		}
	})
}

// TestProperty8_LoginCredentialValidation_NonexistentUser verifies that login
// fails when the username doesn't exist.
func TestProperty8_LoginCredentialValidation_NonexistentUser(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		repo := newMockUserRepo()
		provider := auth.NewJWTProvider(repo, testSecret, 24*time.Hour)

		// Generate credentials for a user that doesn't exist in the repo
		creds := generators.CredentialsGen(t, "creds")

		// Attempt login with nonexistent user
		result, err := provider.Login(context.Background(), creds)

		// Property: login fails for nonexistent user
		if err == nil {
			t.Fatalf("expected login to fail for nonexistent user %q, but got success", creds.Username)
		}
		if result != nil {
			t.Fatal("expected nil result for nonexistent user login")
		}
	})
}

// TestProperty8_LoginCredentialValidation_InactiveUser verifies that login
// fails when the user account is inactive, even with correct password.
func TestProperty8_LoginCredentialValidation_InactiveUser(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		repo := newMockUserRepo()

		// Generate credentials
		creds := generators.CredentialsGen(t, "creds")

		// Hash the password
		hash, err := bcrypt.GenerateFromPassword([]byte(creds.Password), bcrypt.MinCost)
		if err != nil {
			t.Fatalf("failed to hash password: %v", err)
		}

		// Create INACTIVE user in repo
		user := &domain.User{
			ID:           fmt.Sprintf("user-%s", creds.Username),
			Username:     creds.Username,
			PasswordHash: string(hash),
			DisplayName:  "Inactive User",
			IsActive:     false, // inactive
			CreatedAt:    time.Now(),
			UpdatedAt:    time.Now(),
		}
		repo.users[user.ID] = user

		provider := auth.NewJWTProvider(repo, testSecret, 24*time.Hour)

		// Attempt login with correct password but inactive account
		result, err := provider.Login(context.Background(), creds)

		// Property: login fails for inactive user even with correct password
		if err == nil {
			t.Fatalf("expected login to fail for inactive user, but got success")
		}
		if result != nil {
			t.Fatal("expected nil result for inactive user login")
		}
	})
}
