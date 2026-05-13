package domain

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// AuthProvider defines the pluggable authentication interface.
// Implementations can use JWT, LDAP, Basic Auth, Kerberos, OAuth2, SAML, etc.
type AuthProvider interface {
	// Authenticate validates the credentials from an HTTP request and returns
	// the authenticated identity.
	Authenticate(ctx context.Context, r *http.Request) (*AuthIdentity, error)

	// Login handles credential-based login (username/password).
	// Returns a session token/JWT and the authenticated identity.
	Login(ctx context.Context, credentials LoginCredentials) (*LoginResult, error)

	// Logout invalidates the session/token if applicable.
	// Stateless providers (JWT) may no-op this.
	Logout(ctx context.Context, token string) error

	// GetUserProfile returns the full user profile with roles and permissions.
	GetUserProfile(ctx context.Context, userID string) (*UserProfile, error)

	// ProviderName returns the name of this auth provider (e.g., "jwt", "ldap").
	ProviderName() string
}

// AuthIdentity represents the authenticated user identity extracted from a request.
type AuthIdentity struct {
	UserID      string
	Username    string
	Roles       []string
	Permissions []Permission
}

// HasPermission checks if the identity has the specified permission.
func (a *AuthIdentity) HasPermission(perm Permission) bool {
	for _, p := range a.Permissions {
		if p == perm {
			return true
		}
	}
	return false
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
	Token     string
	Identity  AuthIdentity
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
	ErrUserNotFound       = errors.New("user not found")
	ErrUserInactive       = errors.New("user account is inactive")
)
