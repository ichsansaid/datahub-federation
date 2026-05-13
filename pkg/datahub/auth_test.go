package datahub

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAPIKeyAuthenticator_Authenticate(t *testing.T) {
	t.Run("returns tenant ID from header when no validate function", func(t *testing.T) {
		auth := NewAPIKeyAuthenticator("X-API-Key", nil)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-API-Key", "tenant-123")

		tenantID, err := auth.Authenticate(req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tenantID != "tenant-123" {
			t.Errorf("expected tenant ID %q, got %q", "tenant-123", tenantID)
		}
	})

	t.Run("returns error when header is missing", func(t *testing.T) {
		auth := NewAPIKeyAuthenticator("X-API-Key", nil)
		req := httptest.NewRequest(http.MethodGet, "/", nil)

		_, err := auth.Authenticate(req)
		if !errors.Is(err, ErrMissingAPIKey) {
			t.Errorf("expected ErrMissingAPIKey, got %v", err)
		}
	})

	t.Run("returns error when header is empty", func(t *testing.T) {
		auth := NewAPIKeyAuthenticator("X-API-Key", nil)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-API-Key", "")

		_, err := auth.Authenticate(req)
		if !errors.Is(err, ErrEmptyAPIKey) {
			t.Errorf("expected ErrEmptyAPIKey, got %v", err)
		}
	})

	t.Run("calls validate function and returns tenant ID", func(t *testing.T) {
		validateFn := func(key string) (string, error) {
			if key == "valid-key" {
				return "tenant-abc", nil
			}
			return "", errors.New("invalid key")
		}
		auth := NewAPIKeyAuthenticator("Authorization", validateFn)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "valid-key")

		tenantID, err := auth.Authenticate(req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tenantID != "tenant-abc" {
			t.Errorf("expected tenant ID %q, got %q", "tenant-abc", tenantID)
		}
	})

	t.Run("returns error from validate function on invalid key", func(t *testing.T) {
		validateFn := func(key string) (string, error) {
			return "", errors.New("authentication failed")
		}
		auth := NewAPIKeyAuthenticator("X-API-Key", validateFn)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-API-Key", "bad-key")

		_, err := auth.Authenticate(req)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if err.Error() != "authentication failed" {
			t.Errorf("expected error %q, got %q", "authentication failed", err.Error())
		}
	})

	t.Run("uses configurable header name", func(t *testing.T) {
		auth := NewAPIKeyAuthenticator("X-Custom-Header", nil)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Custom-Header", "tenant-xyz")

		tenantID, err := auth.Authenticate(req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if tenantID != "tenant-xyz" {
			t.Errorf("expected tenant ID %q, got %q", "tenant-xyz", tenantID)
		}
	})
}

func TestAPIKeyAuthenticator_ImplementsAuthenticator(t *testing.T) {
	// Compile-time check that APIKeyAuthenticator implements Authenticator
	var _ Authenticator = (*APIKeyAuthenticator)(nil)
}
