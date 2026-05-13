package datahub

import (
	"errors"
	"net/http"
)

// ErrMissingAPIKey is returned when the configured header is not present in the request.
var ErrMissingAPIKey = errors.New("datahub: missing API key")

// ErrEmptyAPIKey is returned when the configured header is present but empty.
var ErrEmptyAPIKey = errors.New("datahub: empty API key")

// Authenticator defines a pluggable authentication mechanism that accepts an
// HTTP request and returns the tenant identifier. Implementations can use
// API keys, OAuth2, LDAP, Kerberos, or any custom authentication strategy.
//
// Validates: Requirements 2.1, 2.7
type Authenticator interface {
	// Authenticate inspects the HTTP request and returns the tenant identifier
	// associated with the caller. Returns an error if authentication fails.
	Authenticate(r *http.Request) (tenantID string, err error)
}

// APIKeyAuthenticator is the default authenticator that reads the tenant
// identifier from a configurable HTTP header. It delegates key validation
// to a caller-provided function.
//
// Validates: Requirement 2.6
type APIKeyAuthenticator struct {
	// HeaderName is the HTTP header name to read the API key from (e.g., "X-API-Key").
	HeaderName string

	// ValidateFn is a function that validates the API key and returns the
	// associated tenant identifier. If nil, the raw key value is returned
	// as the tenant ID.
	ValidateFn func(key string) (tenantID string, err error)
}

// NewAPIKeyAuthenticator creates a new APIKeyAuthenticator with the given
// header name and validation function.
func NewAPIKeyAuthenticator(headerName string, validateFn func(string) (string, error)) *APIKeyAuthenticator {
	return &APIKeyAuthenticator{
		HeaderName: headerName,
		ValidateFn: validateFn,
	}
}

// Authenticate reads the API key from the configured header and validates it.
// Returns the tenant identifier on success, or an error if the header is missing,
// empty, or validation fails.
func (a *APIKeyAuthenticator) Authenticate(r *http.Request) (string, error) {
	key := r.Header.Get(a.HeaderName)
	if key == "" {
		// Distinguish between missing header and empty value
		if r.Header.Values(a.HeaderName) == nil {
			return "", ErrMissingAPIKey
		}
		return "", ErrEmptyAPIKey
	}

	if a.ValidateFn == nil {
		// No validation function provided; use the raw key as tenant ID
		return key, nil
	}

	return a.ValidateFn(key)
}
