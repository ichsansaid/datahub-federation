package usecase

import (
	"context"
	"fmt"
	"strings"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/getkin/kin-openapi/openapi3"
)

// DocGenerator generates OpenAPI 3.0 documentation per tenant view.
// It produces specs that include only accessible fields (excluding restricted fields),
// with field descriptions, data types, and example values.
type DocGenerator struct {
	schemaRepo SchemaRepository
	tenantRepo TenantRepository
}

// NewDocGenerator creates a new DocGenerator with the given repositories.
func NewDocGenerator(schemaRepo SchemaRepository, tenantRepo TenantRepository) *DocGenerator {
	return &DocGenerator{
		schemaRepo: schemaRepo,
		tenantRepo: tenantRepo,
	}
}

// Generate produces an OpenAPI 3.0 spec for the given tenant's view.
// It includes only fields accessible to the view (excludes restricted fields),
// with field descriptions, data types, and example values.
//
// Requirements: 10.1, 10.3, 10.4, 10.5
func (dg *DocGenerator) Generate(ctx context.Context, tenantID, viewName string) (*openapi3.T, error) {
	if tenantID == "" {
		return nil, fmt.Errorf("tenant ID must not be empty")
	}
	if viewName == "" {
		return nil, fmt.Errorf("view name must not be empty")
	}

	// 1. Get the view configuration from the tenant repository.
	view, err := dg.tenantRepo.GetView(ctx, tenantID, viewName)
	if err != nil {
		return nil, fmt.Errorf("failed to get view: %w", err)
	}
	if view == nil {
		return nil, fmt.Errorf("view %q not found for tenant %q", viewName, tenantID)
	}

	// 2. Collect entity names referenced by the view.
	var entityNames []string
	if view.ResponseTemplate != nil {
		entityNames = collectDocEntities(&view.ResponseTemplate.Root)
	}

	// Deduplicate entity names.
	entityNames = deduplicateStrings(entityNames)

	// Build a set of restricted fields for quick lookup.
	restrictedSet := make(map[string]bool)
	for _, rf := range view.RestrictedFields {
		restrictedSet[rf] = true
	}

	// 3. Get schema metadata for each referenced entity and build OpenAPI properties.
	entitySchemas := make(openapi3.Schemas)
	for _, entityName := range entityNames {
		schemaVersion, err := dg.schemaRepo.GetLatestVersion(ctx, entityName)
		if err != nil {
			continue // Skip entities we can't find schema for.
		}
		if schemaVersion == nil {
			continue
		}

		// Find the entity in the schema metadata.
		for _, entity := range schemaVersion.Schema.Entities {
			if entity.Name == entityName {
				schema := buildEntityOpenAPISchema(entity, entityName, restrictedSet)
				if schema != nil {
					entitySchemas[entityName] = &openapi3.SchemaRef{
						Value: schema,
					}
				}
				break
			}
		}
	}

	// 4. Build the OpenAPI 3.0 spec.
	spec := buildOpenAPISpec(viewName, entitySchemas)

	return spec, nil
}

// collectDocEntities recursively collects entity names from a template node tree.
func collectDocEntities(node *domain.TemplateNode) []string {
	if node == nil {
		return nil
	}
	var entities []string
	if node.Entity != "" {
		entities = append(entities, node.Entity)
	}
	for i := range node.Children {
		entities = append(entities, collectDocEntities(&node.Children[i])...)
	}
	return entities
}

// deduplicateStrings removes duplicate strings while preserving order.
func deduplicateStrings(input []string) []string {
	seen := make(map[string]bool)
	var result []string
	for _, s := range input {
		if !seen[s] {
			seen[s] = true
			result = append(result, s)
		}
	}
	return result
}

// buildEntityOpenAPISchema builds an OpenAPI schema for an entity, excluding restricted fields.
func buildEntityOpenAPISchema(entity domain.EntitySchema, entityName string, restrictedSet map[string]bool) *openapi3.Schema {
	properties := make(openapi3.Schemas)

	for _, field := range entity.Fields {
		// Check if this field is restricted for the view.
		qualifiedName := fmt.Sprintf("%s.%s", entityName, field.Name)
		if restrictedSet[qualifiedName] {
			continue
		}

		openAPIType := mapGoTypeToOpenAPI(field.Type)
		fieldSchema := &openapi3.Schema{
			Type:        &openapi3.Types{openAPIType},
			Description: field.Name,
			Example:     exampleValueForType(openAPIType),
		}

		properties[field.Name] = &openapi3.SchemaRef{
			Value: fieldSchema,
		}
	}

	if len(properties) == 0 {
		return nil
	}

	return &openapi3.Schema{
		Type:       &openapi3.Types{"object"},
		Properties: properties,
	}
}

// buildOpenAPISpec constructs the full OpenAPI 3.0 spec document.
func buildOpenAPISpec(viewName string, entitySchemas openapi3.Schemas) *openapi3.T {
	// Build the response schema with all entity schemas as properties.
	responseProperties := make(openapi3.Schemas)
	for name, schema := range entitySchemas {
		// Each entity is represented as an array of objects in the response.
		responseProperties[name] = &openapi3.SchemaRef{
			Value: &openapi3.Schema{
				Type: &openapi3.Types{"array"},
				Items: &openapi3.SchemaRef{
					Value: schema.Value,
				},
			},
		}
	}

	responseSchema := &openapi3.SchemaRef{
		Value: &openapi3.Schema{
			Type:       &openapi3.Types{"object"},
			Properties: responseProperties,
		},
	}

	spec := &openapi3.T{
		OpenAPI: "3.0.3",
		Info: &openapi3.Info{
			Title:   viewName,
			Version: "1.0.0",
		},
		Paths: &openapi3.Paths{},
	}

	// Add a single path /data with GET operation.
	pathItem := &openapi3.PathItem{
		Get: &openapi3.Operation{
			Summary:     fmt.Sprintf("Get data for view: %s", viewName),
			OperationID: "getData",
			Responses:   &openapi3.Responses{},
		},
	}

	description := "Successful response"
	response := &openapi3.Response{
		Description: &description,
		Content: openapi3.Content{
			"application/json": &openapi3.MediaType{
				Schema: responseSchema,
			},
		},
	}

	pathItem.Get.Responses.Set("200", &openapi3.ResponseRef{
		Value: response,
	})

	spec.Paths.Set("/data", pathItem)

	return spec
}

// mapGoTypeToOpenAPI maps Go type strings to OpenAPI type strings.
func mapGoTypeToOpenAPI(goType string) string {
	switch strings.ToLower(goType) {
	case "string":
		return "string"
	case "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64":
		return "integer"
	case "float32", "float64":
		return "number"
	case "bool":
		return "boolean"
	default:
		return "string"
	}
}

// exampleValueForType returns an example value for the given OpenAPI type.
func exampleValueForType(openAPIType string) interface{} {
	switch openAPIType {
	case "string":
		return "example_value"
	case "integer":
		return 0
	case "number":
		return 0.0
	case "boolean":
		return true
	default:
		return "example_value"
	}
}
