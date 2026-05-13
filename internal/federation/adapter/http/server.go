package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/datahub-federation/datahub-federation/internal/federation/domain"
	"github.com/datahub-federation/datahub-federation/internal/federation/port"
	"github.com/datahub-federation/datahub-federation/internal/federation/usecase"
)

// Server is the main HTTP server for the Federation Engine.
// It wires together the orchestrator, transformer, filter, and audit logger
// into the request pipeline.
type Server struct {
	tenantPolicy port.TenantPolicyClient
	orchestrator *usecase.RequestOrchestrator
	validator    *usecase.RequestValidator
	transformer  *usecase.DynamicTransformer
	filter       *usecase.FieldFilter
	auditLogger  *usecase.AuditLogger
}

// NewServer creates a new Federation Engine HTTP server with all dependencies.
func NewServer(
	tenantPolicy port.TenantPolicyClient,
	orchestrator *usecase.RequestOrchestrator,
	validator *usecase.RequestValidator,
	transformer *usecase.DynamicTransformer,
	filter *usecase.FieldFilter,
	auditLogger *usecase.AuditLogger,
) *Server {
	return &Server{
		tenantPolicy: tenantPolicy,
		orchestrator: orchestrator,
		validator:    validator,
		transformer:  transformer,
		filter:       filter,
		auditLogger:  auditLogger,
	}
}

// HandleRequest handles incoming tenant requests to the Federation Engine.
// It resolves the view, validates the request, orchestrates data fetching,
// transforms the response, filters restricted fields, and logs the audit entry.
func (s *Server) HandleRequest(c *gin.Context) {
	start := time.Now()

	// Extract tenant ID from context (set by AuthMiddleware)
	tenantID, ok := GetTenantID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, errorResponse{
			Error:   http.StatusText(http.StatusUnauthorized),
			Message: "tenant not authenticated",
		})
		return
	}

	// Extract view name from path parameter or query
	viewName := c.Param("view")
	if viewName == "" {
		viewName = c.Query("view")
	}
	if viewName == "" {
		c.JSON(http.StatusBadRequest, errorResponse{
			Error:   http.StatusText(http.StatusBadRequest),
			Message: "view name is required",
		})
		return
	}

	// Resolve Tenant_View from request
	viewConfig, err := s.tenantPolicy.GetViewConfig(c.Request.Context(), tenantID, viewName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, errorResponse{
			Error:   http.StatusText(http.StatusInternalServerError),
			Message: "failed to resolve view",
		})
		return
	}
	if viewConfig == nil {
		c.JSON(http.StatusNotFound, errorResponse{
			Error:   http.StatusText(http.StatusNotFound),
			Message: "view not found or not assigned to tenant",
		})
		return
	}

	// Parse requested entities from query parameters
	requestedEntities := c.QueryArray("entity")
	if len(requestedEntities) == 0 {
		c.JSON(http.StatusBadRequest, errorResponse{
			Error:   http.StatusText(http.StatusBadRequest),
			Message: "at least one entity is required",
		})
		return
	}

	// Parse requested fields (optional, per entity)
	requestedFields := make(map[string][]string)
	for _, entity := range requestedEntities {
		fields := c.QueryArray("fields." + entity)
		if len(fields) > 0 {
			requestedFields[entity] = fields
		}
	}

	// Validate request
	if err := s.validator.Validate(c.Request.Context(), viewConfig, requestedEntities, requestedFields); err != nil {
		if valErr, ok := err.(*usecase.ValidationError); ok {
			c.JSON(valErr.StatusCode, errorResponse{
				Error:   http.StatusText(valErr.StatusCode),
				Message: valErr.Error(),
			})
		} else {
			c.JSON(http.StatusBadRequest, errorResponse{
				Error:   http.StatusText(http.StatusBadRequest),
				Message: err.Error(),
			})
		}
		s.logAudit(tenantID, viewName, requestedEntities, http.StatusBadRequest, start)
		return
	}

	// Orchestrate data fetching
	result, err := s.orchestrator.Process(c.Request.Context(), viewConfig, requestedEntities)
	if err != nil {
		c.JSON(http.StatusInternalServerError, errorResponse{
			Error:   http.StatusText(http.StatusInternalServerError),
			Message: "orchestration failed",
		})
		s.logAudit(tenantID, viewName, requestedEntities, http.StatusInternalServerError, start)
		return
	}

	// Transform response
	transformed, warnings := s.transformer.Transform(
		viewConfig.ResponseFormat,
		result.Data,
		viewConfig.ResponseTemplate,
	)

	// Filter restricted fields
	filtered := s.filter.Filter(transformed, viewConfig.RestrictedFields)

	// Build response
	response := bundleHTTPResponse{
		Data:       filtered,
		StatusCode: result.StatusCode,
		Warnings:   warnings,
	}

	if len(result.Errors) > 0 {
		response.Errors = make([]bundleErrorResponse, 0, len(result.Errors))
		for _, e := range result.Errors {
			response.Errors = append(response.Errors, bundleErrorResponse{
				Service: e.ServiceName,
				Type:    e.ErrorType,
				Message: e.Message,
			})
		}
	}

	// Write response
	c.JSON(result.StatusCode, response)

	// Log audit entry
	s.logAudit(tenantID, viewName, requestedEntities, result.StatusCode, start)
}

// logAudit creates and logs an audit entry.
func (s *Server) logAudit(tenantID, viewName string, entities []string, status int, start time.Time) {
	if s.auditLogger == nil {
		return
	}

	entry := &usecase.AuditEntry{
		TenantID:   tenantID,
		ViewName:   viewName,
		Entities:   entities,
		Timestamp:  start,
		Status:     status,
		DurationMs: time.Since(start).Milliseconds(),
	}
	s.auditLogger.Log(entry)
}

// HandleHealth returns a simple health check response.
func (s *Server) HandleHealth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

// bundleHTTPResponse is the JSON response structure for federation requests.
type bundleHTTPResponse struct {
	Data       interface{}           `json:"data"`
	StatusCode int                   `json:"status_code"`
	Errors     []bundleErrorResponse `json:"errors,omitempty"`
	Warnings   []string              `json:"warnings,omitempty"`
}

// bundleErrorResponse represents an error from a specific service.
type bundleErrorResponse struct {
	Service string `json:"service"`
	Type    string `json:"type"`
	Message string `json:"message"`
}

// Compile-time check that Server implements port.RequestHandler.
var _ port.RequestHandler = (*Server)(nil)

// RelationProvider is an interface for fetching relations needed by the transformer.
type RelationProvider interface {
	GetIntraRelations(c *gin.Context) ([]domain.IntraRelation, error)
	GetCrossRelations(c *gin.Context) ([]domain.CrossRelation, error)
}
