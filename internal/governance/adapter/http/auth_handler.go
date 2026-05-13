package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
)

// AuthHandler handles authentication endpoints using the configured provider.
type AuthHandler struct {
	provider domain.AuthProvider
}

// NewAuthHandler creates a new AuthHandler with the given auth provider.
func NewAuthHandler(provider domain.AuthProvider) *AuthHandler {
	return &AuthHandler{provider: provider}
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// HandleLogin handles POST /admin/auth/login.
func (h *AuthHandler) HandleLogin(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"body": "invalid JSON request body"})
		return
	}

	if req.Username == "" || req.Password == "" {
		JSendFail(c, http.StatusBadRequest, gin.H{"credentials": "username and password are required"})
		return
	}

	result, err := h.provider.Login(c.Request.Context(), domain.LoginCredentials{
		Username: req.Username,
		Password: req.Password,
	})
	if err != nil {
		switch err {
		case domain.ErrInvalidCredentials:
			JSendFail(c, http.StatusUnauthorized, gin.H{"credentials": "invalid username or password"})
		case domain.ErrUserInactive:
			JSendFail(c, http.StatusUnauthorized, gin.H{"credentials": "user account is inactive"})
		default:
			JSendError(c, http.StatusInternalServerError, "authentication failed")
		}
		return
	}

	// Build user profile for response
	profile := gin.H{
		"id":           result.Identity.UserID,
		"username":     result.Identity.Username,
		"roles":        result.Identity.Roles,
		"permissions":  result.Identity.Permissions,
	}

	// Fetch display_name from profile if available
	userProfile, err := h.provider.GetUserProfile(c.Request.Context(), result.Identity.UserID)
	if err == nil && userProfile != nil {
		profile["display_name"] = userProfile.DisplayName
	}

	JSendSuccess(c, http.StatusOK, gin.H{
		"token": result.Token,
		"user":  profile,
	})
}

// HandleLogout handles POST /admin/auth/logout.
func (h *AuthHandler) HandleLogout(c *gin.Context) {
	// Extract token from Authorization header
	authHeader := c.GetHeader("Authorization")
	token := ""
	if parts := strings.SplitN(authHeader, " ", 2); len(parts) == 2 {
		token = parts[1]
	}

	if err := h.provider.Logout(c.Request.Context(), token); err != nil {
		JSendError(c, http.StatusInternalServerError, "logout failed")
		return
	}

	JSendSuccess(c, http.StatusOK, nil)
}

// HandleMe handles GET /admin/auth/me.
func (h *AuthHandler) HandleMe(c *gin.Context) {
	identity := GetAuthIdentity(c)
	if identity == nil {
		JSendFail(c, http.StatusUnauthorized, gin.H{"auth": "authentication required"})
		return
	}

	profile, err := h.provider.GetUserProfile(c.Request.Context(), identity.UserID)
	if err != nil {
		if err == domain.ErrUserNotFound {
			JSendFail(c, http.StatusNotFound, gin.H{"user": "user not found"})
			return
		}
		JSendError(c, http.StatusInternalServerError, "failed to get user profile")
		return
	}

	JSendSuccess(c, http.StatusOK, profile)
}
