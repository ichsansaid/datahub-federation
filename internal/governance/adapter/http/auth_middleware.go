package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
)

const authIdentityKey = "auth_identity"

// GovAuthMiddleware provides authentication and authorization middleware using a pluggable AuthProvider.
type GovAuthMiddleware struct {
	provider domain.AuthProvider
}

// NewGovAuthMiddleware creates a new auth middleware with the given provider.
func NewGovAuthMiddleware(provider domain.AuthProvider) *GovAuthMiddleware {
	return &GovAuthMiddleware{provider: provider}
}

// Authenticate returns a gin.HandlerFunc that validates the request via the provider.
// On success: injects AuthIdentity into gin context.
// On failure: returns 401 JSendFail.
func (m *GovAuthMiddleware) Authenticate() gin.HandlerFunc {
	return func(c *gin.Context) {
		identity, err := m.provider.Authenticate(c.Request.Context(), c.Request)
		if err != nil {
			JSendFail(c, http.StatusUnauthorized, gin.H{"auth": "invalid or expired token"})
			c.Abort()
			return
		}

		c.Set(authIdentityKey, identity)
		c.Next()
	}
}

// RequirePermission creates middleware that checks if the authenticated user
// has the specified permission. Returns 403 JSendFail if not.
func RequirePermission(perm domain.Permission) gin.HandlerFunc {
	return func(c *gin.Context) {
		identity := GetAuthIdentity(c)
		if identity == nil {
			JSendFail(c, http.StatusUnauthorized, gin.H{"auth": "authentication required"})
			c.Abort()
			return
		}

		if !identity.HasPermission(perm) {
			JSendFail(c, http.StatusForbidden, gin.H{
				"permission": "requires permission '" + string(perm) + "'",
			})
			c.Abort()
			return
		}

		c.Next()
	}
}

// GetAuthIdentity extracts the AuthIdentity from the gin context.
func GetAuthIdentity(c *gin.Context) *domain.AuthIdentity {
	val, exists := c.Get(authIdentityKey)
	if !exists {
		return nil
	}
	identity, ok := val.(*domain.AuthIdentity)
	if !ok {
		return nil
	}
	return identity
}
