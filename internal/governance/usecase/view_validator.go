package usecase

import (
	"context"
	"fmt"
	"strings"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
)

// InvalidView represents a view that references entities or fields no longer present in the schema.
type InvalidView struct {
	ViewID          string
	TenantID        string
	ViewName        string
	MissingEntities []string
	MissingFields   []string
}

// ViewValidator validates tenant views against schema changes and flags invalid views.
type ViewValidator struct {
	tenantRepo TenantRepository
}

// NewViewValidator creates a new ViewValidator with the given tenant repository.
func NewViewValidator(tenantRepo TenantRepository) *ViewValidator {
	return &ViewValidator{tenantRepo: tenantRepo}
}

// ValidateAgainstSchema validates all existing Tenant_Views that reference entities or fields
// from the given service against the new schema. It checks each view's ResponseTemplate nodes
// and RestrictedFields for references to entities/fields that no longer exist in the new schema.
// Views with missing references are flagged as invalid (IsValid=false).
//
// The newSchema parameter represents the complete set of entities and fields the service now provides.
// Any entity or field that a view references but is not present in newSchema is considered missing.
//
// Requirements: 7.11, 7.12
func (vv *ViewValidator) ValidateAgainstSchema(ctx context.Context, serviceName string, newSchema domain.SchemaMetadata) ([]InvalidView, error) {
	if serviceName == "" {
		return nil, fmt.Errorf("service name must not be empty")
	}

	// Build lookup maps from the new schema.
	entityFields := buildEntityFieldMap(newSchema)

	// Get all tenants.
	tenants, err := vv.tenantRepo.ListTenants(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to list tenants: %w", err)
	}

	var invalidViews []InvalidView

	for _, tenant := range tenants {
		views, err := vv.tenantRepo.ListViews(ctx, tenant.ID)
		if err != nil {
			return nil, fmt.Errorf("failed to list views for tenant %q: %w", tenant.ID, err)
		}

		for i := range views {
			view := &views[i]
			invalid := validateViewAgainstSchema(view, entityFields)
			if invalid != nil {
				// Flag the view as invalid.
				view.IsValid = false
				if err := vv.tenantRepo.UpdateView(ctx, view); err != nil {
					return nil, fmt.Errorf("failed to flag view %q as invalid: %w", view.ID, err)
				}
				invalidViews = append(invalidViews, *invalid)
			}
		}
	}

	return invalidViews, nil
}

// GetInvalidViews returns all currently invalid views across all tenants.
func (vv *ViewValidator) GetInvalidViews(ctx context.Context) ([]InvalidView, error) {
	tenants, err := vv.tenantRepo.ListTenants(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to list tenants: %w", err)
	}

	var invalidViews []InvalidView

	for _, tenant := range tenants {
		views, err := vv.tenantRepo.ListViews(ctx, tenant.ID)
		if err != nil {
			return nil, fmt.Errorf("failed to list views for tenant %q: %w", tenant.ID, err)
		}

		for _, view := range views {
			if !view.IsValid {
				invalidViews = append(invalidViews, InvalidView{
					ViewID:   view.ID,
					TenantID: view.TenantID,
					ViewName: view.Name,
				})
			}
		}
	}

	return invalidViews, nil
}

// validateViewAgainstSchema checks a single view against the schema's entity/field map.
// It returns an InvalidView if the view references missing entities or fields, nil otherwise.
//
// A view references entities through:
//   - ResponseTemplate nodes (entity names)
//   - RestrictedFields (format: "EntityName.field_name")
func validateViewAgainstSchema(view *domain.TenantView, entityFields map[string]map[string]bool) *InvalidView {
	// Collect all entity names referenced in the view's ResponseTemplate.
	var referencedEntities []string
	if view.ResponseTemplate != nil {
		referencedEntities = collectEntities(&view.ResponseTemplate.Root)
	}

	// Collect entity.field pairs from restricted fields.
	var restrictedRefs []entityFieldRef
	for _, rf := range view.RestrictedFields {
		parts := strings.SplitN(rf, ".", 2)
		if len(parts) == 2 {
			restrictedRefs = append(restrictedRefs, entityFieldRef{
				Entity: parts[0],
				Field:  parts[1],
			})
			referencedEntities = append(referencedEntities, parts[0])
		}
	}

	// Deduplicate entities.
	entitySet := make(map[string]bool)
	for _, e := range referencedEntities {
		entitySet[e] = true
	}

	var missingEntities []string
	var missingFields []string

	// Check for missing entities: entities referenced by the view that do not exist
	// in the schema's entity list.
	for entity := range entitySet {
		if _, exists := entityFields[entity]; !exists {
			missingEntities = append(missingEntities, entity)
		}
	}

	// Check for missing fields in restricted field references.
	// Only check fields for entities that still exist (missing entities are already flagged).
	for _, ref := range restrictedRefs {
		fields, entityExists := entityFields[ref.Entity]
		if !entityExists {
			// Entity is already flagged as missing — no need to also flag the field.
			continue
		}
		if !fields[ref.Field] {
			missingFields = append(missingFields, fmt.Sprintf("%s.%s", ref.Entity, ref.Field))
		}
	}

	if len(missingEntities) > 0 || len(missingFields) > 0 {
		return &InvalidView{
			ViewID:          view.ID,
			TenantID:        view.TenantID,
			ViewName:        view.Name,
			MissingEntities: missingEntities,
			MissingFields:   missingFields,
		}
	}

	return nil
}

// buildEntityFieldMap creates a map of entity name → set of field names from a schema.
func buildEntityFieldMap(schema domain.SchemaMetadata) map[string]map[string]bool {
	result := make(map[string]map[string]bool)
	for _, entity := range schema.Entities {
		fields := make(map[string]bool)
		for _, field := range entity.Fields {
			fields[field.Name] = true
		}
		result[entity.Name] = fields
	}
	return result
}
