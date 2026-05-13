package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/datahub-federation/datahub-federation/pkg/datahub"
)

const (
	// tenantIDKey is the gin context key for the authenticated tenant ID.
	tenantIDKey = "tenant_id"
)

// GetTenantID extracts the tenant ID from the gin context.
func GetTenantID(c *gin.Context) (string, bool) {
	id, exists := c.Get(tenantIDKey)
	if !exists {
		return "", false
	}
	tenantID, ok := id.(string)
	return tenantID, ok && tenantID != ""
}

// AuthMiddleware invokes a configured Authenticator for every incoming request.
// On success, it stores the tenant ID in the gin context.
// On failure, it aborts with the appropriate HTTP status and error message.
type AuthMiddleware struct {
	authenticator datahub.Authenticator
}

// NewAuthMiddleware creates a new AuthMiddleware with the given authenticator.
func NewAuthMiddleware(authenticator datahub.Authenticator) *AuthMiddleware {
	return &AuthMiddleware{
		authenticator: authenticator,
	}
}

// Handler returns a gin.HandlerFunc that authenticates requests.
func (m *AuthMiddleware) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, err := m.authenticator.Authenticate(c.Request)
		if err != nil {
			statusCode := http.StatusUnauthorized
			message := err.Error()

			switch err {
			case datahub.ErrMissingAPIKey:
				statusCode = http.StatusUnauthorized
				message = "missing API key"
			case datahub.ErrEmptyAPIKey:
				statusCode = http.StatusUnauthorized
				message = "empty API key"
			default:
				statusCode = http.StatusForbidden
				message = "authentication failed: " + err.Error()
			}

			c.AbortWithStatusJSON(statusCode, errorResponse{
				Error:   http.StatusText(statusCode),
				Message: message,
			})
			return
		}

		// Store tenant ID in gin context and proceed
		c.Set(tenantIDKey, tenantID)
		c.Next()
	}
}

// errorResponse represents an error response body.
type errorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}
