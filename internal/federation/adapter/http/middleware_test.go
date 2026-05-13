package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/datahub-federation/datahub-federation/pkg/datahub"
)

// mockAuthenticator is a test double for datahub.Authenticator.
type mockAuthenticator struct {
	tenantID string
	err      error
}

func (m *mockAuthenticator) Authenticate(r *http.Request) (string, error) {
	return m.tenantID, m.err
}

func TestAuthMiddleware_Success(t *testing.T) {
	gin.SetMode(gin.TestMode)

	auth := &mockAuthenticator{tenantID: "tenant-123", err: nil}
	middleware := NewAuthMiddleware(auth)

	var capturedTenantID string
	router := gin.New()
	router.Use(middleware.Handler())
	router.GET("/test", func(c *gin.Context) {
		id, ok := GetTenantID(c)
		if !ok {
			t.Fatal("expected tenant ID in context")
		}
		capturedTenantID = id
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("X-API-Key", "valid-key")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", rec.Code)
	}
	if capturedTenantID != "tenant-123" {
		t.Errorf("expected tenant ID 'tenant-123', got %q", capturedTenantID)
	}
}

func TestAuthMiddleware_MissingAPIKey(t *testing.T) {
	gin.SetMode(gin.TestMode)

	auth := &mockAuthenticator{tenantID: "", err: datahub.ErrMissingAPIKey}
	middleware := NewAuthMiddleware(auth)

	router := gin.New()
	router.Use(middleware.Handler())
	router.GET("/test", func(c *gin.Context) {
		t.Fatal("next handler should not be called")
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", rec.Code)
	}
}

func TestAuthMiddleware_EmptyAPIKey(t *testing.T) {
	gin.SetMode(gin.TestMode)

	auth := &mockAuthenticator{tenantID: "", err: datahub.ErrEmptyAPIKey}
	middleware := NewAuthMiddleware(auth)

	router := gin.New()
	router.Use(middleware.Handler())
	router.GET("/test", func(c *gin.Context) {
		t.Fatal("next handler should not be called")
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401, got %d", rec.Code)
	}
}

func TestAuthMiddleware_CustomError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	auth := &mockAuthenticator{tenantID: "", err: errors.New("invalid key")}
	middleware := NewAuthMiddleware(auth)

	router := gin.New()
	router.Use(middleware.Handler())
	router.GET("/test", func(c *gin.Context) {
		t.Fatal("next handler should not be called")
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected status 403, got %d", rec.Code)
	}
}

func TestGetTenantID_NotSet(t *testing.T) {
	gin.SetMode(gin.TestMode)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/test", nil)

	_, ok := GetTenantID(c)
	if ok {
		t.Error("expected tenant ID to not be set")
	}
}

func TestAuthMiddleware_ResponseBody(t *testing.T) {
	gin.SetMode(gin.TestMode)

	auth := &mockAuthenticator{tenantID: "", err: datahub.ErrMissingAPIKey}
	middleware := NewAuthMiddleware(auth)

	router := gin.New()
	router.Use(middleware.Handler())
	router.GET("/test", func(c *gin.Context) {
		t.Fatal("next handler should not be called")
	})

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	var resp errorResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if resp.Message != "missing API key" {
		t.Errorf("expected message 'missing API key', got %q", resp.Message)
	}
}
