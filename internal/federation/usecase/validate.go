package usecase

import (
	"context"
	"fmt"
	"strings"

	"github.com/datahub-federation/datahub-federation/internal/federation/domain"
)

// SchemaRegistryClient defines the interface for retrieving entity schemas.
type SchemaRegistryClient interface {
	GetEntitySchema(ctx context.Context, entityName string) (*domain.EntitySchema, error)
}

// ValidationError represents a validation failure with HTTP status code and details.
type ValidationError struct {
	StatusCode int
	Message    string
	Details    []string
}

func (e *ValidationError) Error() string {
	if len(e.Details) == 0 {
		return e.Message
	}
	return fmt.Sprintf("%s: %s", e.Message, strings.Join(e.Details, "; "))
}

// RequestValidator validates incoming requests against the schema registry and view configuration.
type RequestValidator struct {
	schemaRegistry SchemaRegistryClient
}

// NewRequestValidator creates a new RequestValidator with the given schema registry client.
func NewRequestValidator(schemaRegistry SchemaRegistryClient) *RequestValidator {
	return &RequestValidator{
		schemaRegistry: schemaRegistry,
	}
}

// Validate performs all validation checks on the request before any outbound fetch.
// It validates:
// 1. Each requested entity exists in the schema registry
// 2. Each requested field exists in the entity's schema
// 3. The tenant's view has access to the requested entities/fields (check restricted fields)
//
// All checks are performed before returning, collecting all errors.
func (v *RequestValidator) Validate(
	ctx context.Context,
	viewConfig *domain.ViewConfig,
	requestedEntities []string,
	requestedFields map[string][]string,
) error {
	var unknownEntities []string
	var unknownFields []string
	var restrictedFields []string

	// Build a set of restricted fields for quick lookup
	restrictedSet := make(map[string]struct{}, len(viewConfig.RestrictedFields))
	for _, rf := range viewConfig.RestrictedFields {
		restrictedSet[rf] = struct{}{}
	}

	// Validate each requested entity
	for _, entityName := range requestedEntities {
		schema, err := v.schemaRegistry.GetEntitySchema(ctx, entityName)
		if err != nil || schema == nil {
			unknownEntities = append(unknownEntities, entityName)
			continue
		}

		// Build a set of valid field names for this entity
		validFields := make(map[string]struct{}, len(schema.Fields))
		for _, f := range schema.Fields {
			validFields[f.Name] = struct{}{}
		}

		// Validate fields for this entity
		fields := requestedFields[entityName]
		for _, fieldName := range fields {
			// Check if field exists in schema
			if _, exists := validFields[fieldName]; !exists {
				unknownFields = append(unknownFields, fmt.Sprintf("%s.%s", entityName, fieldName))
				continue
			}

			// Check if field is restricted for this view
			// Restricted fields can be specified as "entity.field" or just "field"
			qualifiedField := fmt.Sprintf("%s.%s", entityName, fieldName)
			if _, restricted := restrictedSet[qualifiedField]; restricted {
				restrictedFields = append(restrictedFields, qualifiedField)
			} else if _, restricted := restrictedSet[fieldName]; restricted {
				restrictedFields = append(restrictedFields, qualifiedField)
			}
		}
	}

	// Return 400 for unknown entities/fields first
	if len(unknownEntities) > 0 || len(unknownFields) > 0 {
		details := make([]string, 0, len(unknownEntities)+len(unknownFields))
		for _, e := range unknownEntities {
			details = append(details, fmt.Sprintf("unknown entity: %s", e))
		}
		for _, f := range unknownFields {
			details = append(details, fmt.Sprintf("unknown field: %s", f))
		}
		return &ValidationError{
			StatusCode: 400,
			Message:    "Request validation failed",
			Details:    details,
		}
	}

	// Return 403 for restricted field access
	if len(restrictedFields) > 0 {
		details := make([]string, 0, len(restrictedFields))
		for _, f := range restrictedFields {
			details = append(details, fmt.Sprintf("access denied for field: %s", f))
		}
		return &ValidationError{
			StatusCode: 403,
			Message:    "Insufficient access",
			Details:    details,
		}
	}

	return nil
}

// ValidateGraphQLQuery performs basic GraphQL syntax validation.
// It checks for balanced braces and valid basic structure.
func (v *RequestValidator) ValidateGraphQLQuery(query string) error {
	query = strings.TrimSpace(query)
	if query == "" {
		return &ValidationError{
			StatusCode: 400,
			Message:    "Invalid GraphQL query",
			Details:    []string{"query is empty"},
		}
	}

	// Check for balanced braces
	braceCount := 0
	parenCount := 0
	inString := false
	escaped := false

	for i, ch := range query {
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' && inString {
			escaped = true
			continue
		}
		if ch == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}

		switch ch {
		case '{':
			braceCount++
		case '}':
			braceCount--
			if braceCount < 0 {
				return &ValidationError{
					StatusCode: 400,
					Message:    "Invalid GraphQL query",
					Details:    []string{fmt.Sprintf("unexpected closing brace at position %d", i)},
				}
			}
		case '(':
			parenCount++
		case ')':
			parenCount--
			if parenCount < 0 {
				return &ValidationError{
					StatusCode: 400,
					Message:    "Invalid GraphQL query",
					Details:    []string{fmt.Sprintf("unexpected closing parenthesis at position %d", i)},
				}
			}
		}
	}

	if braceCount != 0 {
		return &ValidationError{
			StatusCode: 400,
			Message:    "Invalid GraphQL query",
			Details:    []string{"unbalanced braces"},
		}
	}

	if parenCount != 0 {
		return &ValidationError{
			StatusCode: 400,
			Message:    "Invalid GraphQL query",
			Details:    []string{"unbalanced parentheses"},
		}
	}

	// Check that query contains at least one opening brace (valid structure)
	if !strings.Contains(query, "{") {
		return &ValidationError{
			StatusCode: 400,
			Message:    "Invalid GraphQL query",
			Details:    []string{"query must contain a selection set"},
		}
	}

	// Check for valid query prefix (query, mutation, subscription, or shorthand)
	lowerQuery := strings.ToLower(query)
	hasValidPrefix := strings.HasPrefix(lowerQuery, "query") ||
		strings.HasPrefix(lowerQuery, "mutation") ||
		strings.HasPrefix(lowerQuery, "subscription") ||
		strings.HasPrefix(lowerQuery, "{") ||
		strings.HasPrefix(lowerQuery, "fragment")

	if !hasValidPrefix {
		return &ValidationError{
			StatusCode: 400,
			Message:    "Invalid GraphQL query",
			Details:    []string{"query must start with a valid operation type (query, mutation, subscription) or a shorthand selection set"},
		}
	}

	return nil
}
