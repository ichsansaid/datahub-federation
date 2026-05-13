package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
)

// mockAuthProvider implements domain.AuthProvider for testing.
type mockAuthProvider struct {
	authenticateResult *domain.AuthIdentity
	authenticateErr    error
	loginResult        *domain.LoginResult
	loginErr           error
	profileResult      *domain.UserProfile
	profileErr         error
}

func (m *mockAuthProvider) Authenticate(_ context.Context, _ *http.Request) (*domain.AuthIdentity, error) {
	return m.authenticateResult, m.authenticateErr
}

func (m *mockAuthProvider) Login(_ context.Context, _ domain.LoginCredentials) (*domain.LoginResult, error) {
	return m.loginResult, m.loginErr
}

func (m *mockAuthProvider) Logout(_ context.Context, _ string) error {
	return nil
}

func (m *mockAuthProvider) GetUserProfile(_ context.Context, _ string) (*domain.UserProfile, error) {
	return m.profileResult, m.profileErr
}

func (m *mockAuthProvider) ProviderName() string {
	return "mock"
}

func TestAuthMiddleware_Authenticate_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)

	provider := &mockAuthProvider{
		authenticateResult: &domain.AuthIdentity{
			UserID:      "user-1",
			Username:    "admin",
			Roles:       []string{"admin"},
			Permissions: []domain.Permission{domain.PermManageTenants},
		},
	}

	middleware := NewGovAuthMiddleware(provider)

	router := gin.New()
	router.GET("/test", middleware.Authenticate(), func(c *gin.Context) {
		identity := GetAuthIdentity(c)
		if identity == nil {
			c.JSON(500, gin.H{"error": "no identity"})
			return
		}
		c.JSON(200, gin.H{"user": identity.Username})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer valid-token")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestAuthMiddleware_Authenticate_Failure(t *testing.T) {
	gin.SetMode(gin.TestMode)

	provider := &mockAuthProvider{
		authenticateErr: domain.ErrTokenInvalid,
	}

	middleware := NewGovAuthMiddleware(provider)

	router := gin.New()
	router.GET("/test", middleware.Authenticate(), func(c *gin.Context) {
		c.JSON(200, gin.H{"should": "not reach"})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestRequirePermission_HasPermission(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/test", func(c *gin.Context) {
		// Simulate authenticated user
		c.Set(authIdentityKey, &domain.AuthIdentity{
			UserID:      "user-1",
			Permissions: []domain.Permission{domain.PermManageTenants, domain.PermViewAudit},
		})
		c.Next()
	}, RequirePermission(domain.PermManageTenants), func(c *gin.Context) {
		c.JSON(200, gin.H{"ok": true})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestRequirePermission_MissingPermission(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/test", func(c *gin.Context) {
		// Simulate authenticated user without the required permission
		c.Set(authIdentityKey, &domain.AuthIdentity{
			UserID:      "user-1",
			Permissions: []domain.Permission{domain.PermViewAudit},
		})
		c.Next()
	}, RequirePermission(domain.PermManageTenants), func(c *gin.Context) {
		c.JSON(200, gin.H{"should": "not reach"})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestRequirePermission_NoIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/test", RequirePermission(domain.PermManageTenants), func(c *gin.Context) {
		c.JSON(200, gin.H{"should": "not reach"})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestGetAuthIdentity_NotSet(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.GET("/test", func(c *gin.Context) {
		identity := GetAuthIdentity(c)
		if identity != nil {
			c.JSON(500, gin.H{"error": "expected nil identity"})
			return
		}
		c.JSON(200, gin.H{"ok": true})
	})

	req := httptest.NewRequest("GET", "/test", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}
}
