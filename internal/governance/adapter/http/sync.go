package handler

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
)

// syncRequest is the JSON payload received from the Base Contract Library's Sync function.
type syncRequest struct {
	RootPath string               `json:"root_path,omitempty"`
	Services []syncServicePayload `json:"services"`
}

// syncServicePayload represents a single service in the sync request.
type syncServicePayload struct {
	Name      string                `json:"name"`
	Path      string                `json:"path"`
	Entities  []syncEntityPayload   `json:"entities"`
	Relations []syncRelationPayload `json:"relations"`
}

// syncEntityPayload represents an entity in the sync request.
type syncEntityPayload struct {
	Name   string             `json:"name"`
	Fields []syncFieldPayload `json:"fields"`
}

// syncFieldPayload represents a field in the sync request.
type syncFieldPayload struct {
	Name string `json:"name"`
	Type string `json:"type"`
	IsID bool   `json:"is_id"`
}

// syncRelationPayload represents a relation in the sync request.
type syncRelationPayload struct {
	SourceEntity string `json:"source_entity"`
	SourceField  string `json:"source_field"`
	TargetEntity string `json:"target_entity"`
	TargetField  string `json:"target_field"`
}

// syncServiceStatusResult represents a service status in the sync response.
type syncServiceStatusResult struct {
	Name            string `json:"name"`
	SchemaVersionID string `json:"schema_version_id"`
	Status          string `json:"status"`
}

// SyncHandler handles POST /sync requests from API Sources.
type SyncHandler struct {
	schemaRegistry   *usecase.SchemaRegistry
	serviceDiscovery *usecase.ServiceDiscoveryManager
	viewValidator    *usecase.ViewValidator
}

// NewSyncHandler creates a new SyncHandler with the given use case dependencies.
func NewSyncHandler(sr *usecase.SchemaRegistry, sd *usecase.ServiceDiscoveryManager, vv *usecase.ViewValidator) *SyncHandler {
	return &SyncHandler{
		schemaRegistry:   sr,
		serviceDiscovery: sd,
		viewValidator:    vv,
	}
}

// HandleSync processes a schema sync request from an API Source.
// It validates the request, upserts services, checks schema compatibility,
// stores schemas, and returns schema version IDs.
func (h *SyncHandler) HandleSync(c *gin.Context) {
	var req syncRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"body": "invalid JSON request body"})
		return
	}

	// Validate request completeness.
	if validationErrors := validateSyncRequest(&req); len(validationErrors) > 0 {
		JSendFail(c, http.StatusBadRequest, gin.H{"metadata": fmt.Sprintf("invalid or incomplete metadata: %v", validationErrors)})
		return
	}

	ctx := c.Request.Context()
	var serviceStatuses []syncServiceStatusResult
	var lastVersionID string

	for _, svc := range req.Services {
		// 1. Extract entity names for service discovery.
		entityNames := make([]string, 0, len(svc.Entities))
		for _, e := range svc.Entities {
			entityNames = append(entityNames, e.Name)
		}

		// 2. Upsert service in Service Discovery.
		if err := h.serviceDiscovery.UpsertService(ctx, svc.Name, svc.Path, req.RootPath, entityNames); err != nil {
			JSendError(c, http.StatusInternalServerError, fmt.Sprintf("failed to upsert service %q: %s", svc.Name, err.Error()))
			return
		}

		// 3. Build SchemaMetadata from entities and relations.
		schema := buildSchemaMetadata(svc)

		// 4. Submit to Schema Registry (handles idempotence and compatibility).
		version, err := h.schemaRegistry.Submit(ctx, svc.Name, schema)
		if err != nil {
			// Check if it's a compatibility error.
			var compatErr *domain.CompatibilityError
			if errors.As(err, &compatErr) {
				violations := make([]string, 0, len(compatErr.Violations))
				for _, v := range compatErr.Violations {
					switch v.Type {
					case "removed":
						violations = append(violations, fmt.Sprintf("field %s.%s was removed", v.Entity, v.Field))
					case "type_changed":
						violations = append(violations, fmt.Sprintf("field %s.%s type changed from %s to %s", v.Entity, v.Field, v.OldValue, v.NewValue))
					case "added":
						violations = append(violations, fmt.Sprintf("required field %s.%s was added without default", v.Entity, v.Field))
					}
				}
				JSendFail(c, http.StatusConflict, gin.H{
					"compatibility": fmt.Sprintf("schema incompatible for service %q with mode %s", svc.Name, compatErr.Mode),
					"violations":    violations,
				})
				return
			}
			JSendError(c, http.StatusInternalServerError, fmt.Sprintf("failed to submit schema for service %q: %s", svc.Name, err.Error()))
			return
		}

		// 5. Determine status based on version.
		status := determineStatus(version)
		lastVersionID = version.ID

		serviceStatuses = append(serviceStatuses, syncServiceStatusResult{
			Name:            svc.Name,
			SchemaVersionID: version.ID,
			Status:          status,
		})

		// 6. Validate views against new schema (non-blocking, best-effort).
		if h.viewValidator != nil {
			_, _ = h.viewValidator.ValidateAgainstSchema(ctx, svc.Name, schema)
		}
	}

	// Return aggregated response.
	JSendSuccess(c, http.StatusOK, gin.H{
		"schema_version_id": lastVersionID,
		"services":          serviceStatuses,
	})
}

// validateSyncRequest validates the sync request for completeness.
// Returns a list of validation error messages, or nil if valid.
func validateSyncRequest(req *syncRequest) []string {
	var errs []string

	if len(req.Services) == 0 {
		errs = append(errs, "at least one service is required")
		return errs
	}

	for i, svc := range req.Services {
		prefix := fmt.Sprintf("services[%d]", i)

		if svc.Name == "" {
			errs = append(errs, fmt.Sprintf("%s: service name is required", prefix))
		}
		if svc.Path == "" {
			errs = append(errs, fmt.Sprintf("%s: service path is required", prefix))
		}
		if len(svc.Entities) == 0 {
			errs = append(errs, fmt.Sprintf("%s: at least one entity is required", prefix))
		}

		for j, entity := range svc.Entities {
			entityPrefix := fmt.Sprintf("%s.entities[%d]", prefix, j)
			if entity.Name == "" {
				errs = append(errs, fmt.Sprintf("%s: entity name is required", entityPrefix))
			}
			if len(entity.Fields) == 0 {
				errs = append(errs, fmt.Sprintf("%s: at least one field is required", entityPrefix))
			}
			for k, field := range entity.Fields {
				fieldPrefix := fmt.Sprintf("%s.fields[%d]", entityPrefix, k)
				if field.Name == "" {
					errs = append(errs, fmt.Sprintf("%s: field name is required", fieldPrefix))
				}
				if field.Type == "" {
					errs = append(errs, fmt.Sprintf("%s: field type is required", fieldPrefix))
				}
			}
		}

		for j, rel := range svc.Relations {
			relPrefix := fmt.Sprintf("%s.relations[%d]", prefix, j)
			if rel.SourceEntity == "" {
				errs = append(errs, fmt.Sprintf("%s: source_entity is required", relPrefix))
			}
			if rel.SourceField == "" {
				errs = append(errs, fmt.Sprintf("%s: source_field is required", relPrefix))
			}
			if rel.TargetEntity == "" {
				errs = append(errs, fmt.Sprintf("%s: target_entity is required", relPrefix))
			}
			if rel.TargetField == "" {
				errs = append(errs, fmt.Sprintf("%s: target_field is required", relPrefix))
			}
		}
	}

	return errs
}

// buildSchemaMetadata converts the sync request payload into a domain SchemaMetadata.
func buildSchemaMetadata(svc syncServicePayload) domain.SchemaMetadata {
	entities := make([]domain.EntitySchema, 0, len(svc.Entities))
	for _, e := range svc.Entities {
		fields := make([]domain.FieldSchema, 0, len(e.Fields))
		for _, f := range e.Fields {
			fields = append(fields, domain.FieldSchema{
				Name: f.Name,
				Type: f.Type,
				IsID: f.IsID,
			})
		}
		entities = append(entities, domain.EntitySchema{
			Name:   e.Name,
			Fields: fields,
		})
	}

	relations := make([]domain.StoredRelation, 0, len(svc.Relations))
	for _, rel := range svc.Relations {
		relations = append(relations, domain.StoredRelation{
			SourceEntity: rel.SourceEntity,
			SourceField:  rel.SourceField,
			TargetEntity: rel.TargetEntity,
			TargetField:  rel.TargetField,
		})
	}

	return domain.SchemaMetadata{
		Entities:  entities,
		Relations: relations,
	}
}

// determineStatus determines the sync status for a service based on the schema version.
func determineStatus(version *domain.SchemaVersion) string {
	if version.Version == 1 {
		return "created"
	}
	return "updated"
}
