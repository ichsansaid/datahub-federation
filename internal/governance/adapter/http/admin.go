package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
	"github.com/datahub-federation/datahub-federation/internal/governance/usecase"
)

// AdminHandler handles admin API requests for managing tenants, views, services, and relations.
type AdminHandler struct {
	tenantPolicy     *usecase.TenantPolicyManager
	serviceDiscovery *usecase.ServiceDiscoveryManager
	schemaRegistry   *usecase.SchemaRegistry
	docGenerator     *usecase.DocGenerator
	serviceRepo      ServiceRepo
	auditRepo        usecase.AuditRepository
}

// ServiceRepo is the interface for service repository operations needed by the admin handler.
type ServiceRepo interface {
	CreateCrossServiceRelation(ctx context.Context, rel *domain.CrossServiceRelation) error
	ListServices(ctx context.Context) ([]domain.ServiceInfo, error)
	ListCrossServiceRelations(ctx context.Context) ([]domain.CrossServiceRelation, error)
	ListCrossServiceRelationsPaginated(ctx context.Context, params domain.PaginationParams) ([]domain.CrossServiceRelation, int, error)
	GetCrossServiceRelation(ctx context.Context, id string) (*domain.CrossServiceRelation, error)
	DeleteCrossServiceRelation(ctx context.Context, id string) error
}

// NewAdminHandler creates a new AdminHandler with the given use case dependencies.
func NewAdminHandler(
	tp *usecase.TenantPolicyManager,
	sd *usecase.ServiceDiscoveryManager,
	sr *usecase.SchemaRegistry,
	dg *usecase.DocGenerator,
	svcRepo ServiceRepo,
	auditRepo usecase.AuditRepository,
) *AdminHandler {
	return &AdminHandler{
		tenantPolicy:     tp,
		serviceDiscovery: sd,
		schemaRegistry:   sr,
		docGenerator:     dg,
		serviceRepo:      svcRepo,
		auditRepo:        auditRepo,
	}
}

// --- Request/Response types ---

type createTenantRequest struct {
	Name   string `json:"name"`
	APIKey string `json:"api_key"`
}

type tenantResponse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	IsActive  bool   `json:"is_active"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type createViewRequest struct {
	Name             string                   `json:"name"`
	ResponseFormat   string                   `json:"response_format"`
	ResponseTemplate *domain.ResponseTemplate `json:"response_template,omitempty"`
	RestrictedFields []string                 `json:"restricted_fields,omitempty"`
}

type viewResponse struct {
	ID               string   `json:"id"`
	TenantID         string   `json:"tenant_id"`
	Name             string   `json:"name"`
	ResponseFormat   string   `json:"response_format"`
	RestrictedFields []string `json:"restricted_fields"`
	IsValid          bool     `json:"is_valid"`
	CreatedAt        string   `json:"created_at"`
	UpdatedAt        string   `json:"updated_at"`
}

type setBaseURLRequest struct {
	BaseURL string `json:"base_url"`
}

type setCompatibilityRequest struct {
	Mode string `json:"mode"`
}

type createCrossServiceRelationRequest struct {
	SourceServiceID string `json:"source_service_id"`
	SourceEntity    string `json:"source_entity"`
	SourceField     string `json:"source_field"`
	TargetServiceID string `json:"target_service_id"`
	TargetEntity    string `json:"target_entity"`
	TargetField     string `json:"target_field"`
}

// --- Tenant handlers ---

// HandleCreateTenant handles POST /admin/tenants.
func (h *AdminHandler) HandleCreateTenant(c *gin.Context) {
	var req createTenantRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"body": "invalid JSON request body"})
		return
	}

	if req.Name == "" || req.APIKey == "" {
		JSendFail(c, http.StatusBadRequest, gin.H{"name": "name and api_key are required"})
		return
	}

	tenant, err := h.tenantPolicy.CreateTenant(c.Request.Context(), req.Name, req.APIKey)
	if err != nil {
		if strings.Contains(err.Error(), "already exists") {
			JSendFail(c, http.StatusConflict, gin.H{"name": err.Error()})
			return
		}
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	JSendSuccess(c, http.StatusCreated, gin.H{"tenant": toTenantResponse(tenant)})
}

// HandleDeleteTenant handles DELETE /admin/tenants/:id.
func (h *AdminHandler) HandleDeleteTenant(c *gin.Context) {
	tenantID := c.Param("id")
	if tenantID == "" {
		JSendFail(c, http.StatusBadRequest, gin.H{"id": "tenant ID is required"})
		return
	}

	err := h.tenantPolicy.DeleteTenant(c.Request.Context(), tenantID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			JSendFail(c, http.StatusNotFound, gin.H{"tenant": err.Error()})
			return
		}
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	JSendSuccess(c, http.StatusOK, nil)
}

// HandleListTenants handles GET /admin/tenants.
func (h *AdminHandler) HandleListTenants(c *gin.Context) {
	params, err := domain.ParsePagination(c.Query("limit"), c.Query("offset"))
	if err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"pagination": err.Error()})
		return
	}

	tenants, err := h.tenantPolicy.ListTenants(c.Request.Context())
	if err != nil {
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	resp := make([]tenantResponse, 0, len(tenants))
	for i := range tenants {
		resp = append(resp, toTenantResponse(&tenants[i]))
	}

	paginated, meta := paginateSlice(resp, params)
	JSendSuccess(c, http.StatusOK, gin.H{"tenants": paginated, "pagination": meta})
}

// --- View handlers ---

// HandleCreateView handles POST /admin/tenants/:tenantID/views.
func (h *AdminHandler) HandleCreateView(c *gin.Context) {
	tenantID := c.Param("tenantID")

	var req createViewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"body": "invalid JSON request body"})
		return
	}

	if req.Name == "" {
		JSendFail(c, http.StatusBadRequest, gin.H{"name": "view name is required"})
		return
	}

	view := &domain.TenantView{
		Name:             req.Name,
		ResponseFormat:   domain.TransformMode(req.ResponseFormat),
		ResponseTemplate: req.ResponseTemplate,
		RestrictedFields: req.RestrictedFields,
	}

	created, err := h.tenantPolicy.CreateView(c.Request.Context(), tenantID, view)
	if err != nil {
		if strings.Contains(err.Error(), "already exists") {
			JSendFail(c, http.StatusConflict, gin.H{"name": err.Error()})
			return
		}
		if strings.Contains(err.Error(), "validation failed") {
			JSendFail(c, http.StatusBadRequest, gin.H{"view": err.Error()})
			return
		}
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	JSendSuccess(c, http.StatusCreated, gin.H{"view": toViewResponse(created)})
}

// HandleUpdateView handles PUT /admin/views/:viewID.
func (h *AdminHandler) HandleUpdateView(c *gin.Context) {
	viewID := c.Param("viewID")

	var req createViewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"body": "invalid JSON request body"})
		return
	}

	update := &domain.TenantView{
		ResponseFormat:   domain.TransformMode(req.ResponseFormat),
		ResponseTemplate: req.ResponseTemplate,
		RestrictedFields: req.RestrictedFields,
	}

	updated, err := h.tenantPolicy.UpdateView(c.Request.Context(), viewID, update)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			JSendFail(c, http.StatusNotFound, gin.H{"view": err.Error()})
			return
		}
		if strings.Contains(err.Error(), "validation failed") {
			JSendFail(c, http.StatusBadRequest, gin.H{"view": err.Error()})
			return
		}
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	JSendSuccess(c, http.StatusOK, gin.H{"view": toViewResponse(updated)})
}

// HandleDeleteView handles DELETE /admin/views/:viewID.
func (h *AdminHandler) HandleDeleteView(c *gin.Context) {
	viewID := c.Param("viewID")
	if viewID == "" {
		JSendFail(c, http.StatusBadRequest, gin.H{"id": "view ID is required"})
		return
	}

	err := h.tenantPolicy.DeleteView(c.Request.Context(), viewID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			JSendFail(c, http.StatusNotFound, gin.H{"view": err.Error()})
			return
		}
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	JSendSuccess(c, http.StatusOK, nil)
}

// HandleListViews handles GET /admin/tenants/:tenantID/views.
func (h *AdminHandler) HandleListViews(c *gin.Context) {
	tenantID := c.Param("tenantID")

	params, err := domain.ParsePagination(c.Query("limit"), c.Query("offset"))
	if err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"pagination": err.Error()})
		return
	}

	views, err := h.tenantPolicy.ListViews(c.Request.Context(), tenantID)
	if err != nil {
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	resp := make([]viewResponse, 0, len(views))
	for i := range views {
		resp = append(resp, toViewResponse(&views[i]))
	}

	paginated, meta := paginateSlice(resp, params)
	JSendSuccess(c, http.StatusOK, gin.H{"views": paginated, "pagination": meta})
}

// --- Service handlers ---

// HandleListServices handles GET /admin/services.
func (h *AdminHandler) HandleListServices(c *gin.Context) {
	params, err := domain.ParsePagination(c.Query("limit"), c.Query("offset"))
	if err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"pagination": err.Error()})
		return
	}

	services, err := h.serviceRepo.ListServices(c.Request.Context())
	if err != nil {
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	paginated, meta := paginateSlice(services, params)
	JSendSuccess(c, http.StatusOK, gin.H{"services": paginated, "pagination": meta})
}

// HandleSetBaseURL handles PUT /admin/services/:serviceName/base-url.
func (h *AdminHandler) HandleSetBaseURL(c *gin.Context) {
	serviceName := c.Param("serviceName")

	var req setBaseURLRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"body": "invalid JSON request body"})
		return
	}

	if req.BaseURL == "" {
		JSendFail(c, http.StatusBadRequest, gin.H{"base_url": "base_url is required"})
		return
	}

	err := h.serviceDiscovery.SetBaseURL(c.Request.Context(), serviceName, req.BaseURL)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			JSendFail(c, http.StatusNotFound, gin.H{"service": err.Error()})
			return
		}
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	JSendSuccess(c, http.StatusOK, gin.H{"message": "base URL updated"})
}

// HandleSetCompatibility handles PUT /admin/services/:serviceName/compatibility.
func (h *AdminHandler) HandleSetCompatibility(c *gin.Context) {
	serviceName := c.Param("serviceName")

	var req setCompatibilityRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"body": "invalid JSON request body"})
		return
	}

	if req.Mode == "" {
		JSendFail(c, http.StatusBadRequest, gin.H{"mode": "mode is required"})
		return
	}

	mode := domain.CompatibilityMode(strings.ToUpper(req.Mode))
	switch mode {
	case domain.CompatBackward, domain.CompatForward, domain.CompatFull, domain.CompatNone:
		// valid
	default:
		JSendFail(c, http.StatusBadRequest, gin.H{
			"mode": fmt.Sprintf("invalid compatibility mode: %s (valid: BACKWARD, FORWARD, FULL, NONE)", req.Mode),
		})
		return
	}

	err := h.schemaRegistry.SetCompatibilityMode(c.Request.Context(), serviceName, mode)
	if err != nil {
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	JSendSuccess(c, http.StatusOK, gin.H{"message": "compatibility mode updated"})
}

// --- Cross-service relation handler ---

// HandleCreateCrossServiceRelation handles POST /admin/relations/cross-service.
func (h *AdminHandler) HandleCreateCrossServiceRelation(c *gin.Context) {
	var req createCrossServiceRelationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"body": "invalid JSON request body"})
		return
	}

	if req.SourceServiceID == "" || req.SourceEntity == "" || req.SourceField == "" ||
		req.TargetServiceID == "" || req.TargetEntity == "" || req.TargetField == "" {
		JSendFail(c, http.StatusBadRequest, gin.H{
			"fields": "all fields are required: source_service_id, source_entity, source_field, target_service_id, target_entity, target_field",
		})
		return
	}

	rel := &domain.CrossServiceRelation{
		ID:              uuid.New().String(),
		SourceServiceID: req.SourceServiceID,
		SourceEntity:    req.SourceEntity,
		SourceField:     req.SourceField,
		TargetServiceID: req.TargetServiceID,
		TargetEntity:    req.TargetEntity,
		TargetField:     req.TargetField,
		CreatedAt:       time.Now(),
	}

	err := h.serviceRepo.CreateCrossServiceRelation(c.Request.Context(), rel)
	if err != nil {
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	JSendSuccess(c, http.StatusCreated, gin.H{"relation": gin.H{"id": rel.ID}})
}

// --- Documentation handler ---

// HandleGenerateDoc handles GET /admin/tenants/:tenantID/views/:viewName/docs.
func (h *AdminHandler) HandleGenerateDoc(c *gin.Context) {
	tenantID := c.Param("tenantID")
	viewName := c.Param("viewName")

	if h.docGenerator == nil {
		JSendError(c, http.StatusInternalServerError, "documentation generator not configured")
		return
	}

	spec, err := h.docGenerator.Generate(c.Request.Context(), tenantID, viewName)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			JSendFail(c, http.StatusNotFound, gin.H{"view": err.Error()})
			return
		}
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	// OpenAPI spec is returned as-is (not wrapped in JSend) since it's a standard format.
	writeOpenAPIJSON(c, http.StatusOK, spec)
}

// --- Helper functions ---

// writeOpenAPIJSON writes an OpenAPI spec as JSON response.
func writeOpenAPIJSON(c *gin.Context, statusCode int, spec *openapi3.T) {
	c.Header("Content-Type", "application/json")
	c.Status(statusCode)
	json.NewEncoder(c.Writer).Encode(spec)
}

// toTenantResponse converts a domain Tenant to a tenantResponse.
func toTenantResponse(t *domain.Tenant) tenantResponse {
	return tenantResponse{
		ID:        t.ID,
		Name:      t.Name,
		IsActive:  t.IsActive,
		CreatedAt: t.CreatedAt.Format(time.RFC3339),
		UpdatedAt: t.UpdatedAt.Format(time.RFC3339),
	}
}

// toViewResponse converts a domain TenantView to a viewResponse.
func toViewResponse(v *domain.TenantView) viewResponse {
	return viewResponse{
		ID:               v.ID,
		TenantID:         v.TenantID,
		Name:             v.Name,
		ResponseFormat:   string(v.ResponseFormat),
		RestrictedFields: v.RestrictedFields,
		IsValid:          v.IsValid,
		CreatedAt:        v.CreatedAt.Format(time.RFC3339),
		UpdatedAt:        v.UpdatedAt.Format(time.RFC3339),
	}
}

// --- Audit log handler ---

// HandleListAuditLogs handles GET /admin/audit.
// Query params: tenant, view, start_date, end_date, status, limit, offset
func (h *AdminHandler) HandleListAuditLogs(c *gin.Context) {
	params, err := domain.ParsePagination(c.Query("limit"), c.Query("offset"))
	if err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"pagination": err.Error()})
		return
	}

	// Validate date formats if provided
	startDate := c.Query("start_date")
	if startDate != "" {
		if _, err := time.Parse(time.RFC3339, startDate); err != nil {
			JSendFail(c, http.StatusBadRequest, gin.H{"start_date": "invalid RFC3339 date format"})
			return
		}
	}

	endDate := c.Query("end_date")
	if endDate != "" {
		if _, err := time.Parse(time.RFC3339, endDate); err != nil {
			JSendFail(c, http.StatusBadRequest, gin.H{"end_date": "invalid RFC3339 date format"})
			return
		}
	}

	filter := usecase.AuditFilter{
		TenantID:  c.Query("tenant"),
		ViewName:  c.Query("view"),
		StartDate: startDate,
		EndDate:   endDate,
		Status:    c.Query("status"),
	}

	logs, total, err := h.auditRepo.ListAuditLogs(c.Request.Context(), filter, params)
	if err != nil {
		if strings.Contains(err.Error(), "invalid") {
			JSendFail(c, http.StatusBadRequest, gin.H{"filter": err.Error()})
			return
		}
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	if logs == nil {
		logs = []usecase.AuditLogEntry{}
	}

	meta := domain.NewPaginationMetadata(params, total)
	JSendSuccess(c, http.StatusOK, gin.H{"audit_logs": logs, "pagination": meta})
}

// --- Schema version handler ---

// HandleListSchemaVersions handles GET /admin/schemas/:service/versions.
func (h *AdminHandler) HandleListSchemaVersions(c *gin.Context) {
	serviceName := c.Param("service")

	params, err := domain.ParsePagination(c.Query("limit"), c.Query("offset"))
	if err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"pagination": err.Error()})
		return
	}

	versions, total, err := h.schemaRegistry.ListSchemaVersions(c.Request.Context(), serviceName, params)
	if err != nil {
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	if versions == nil && total == 0 {
		JSendFail(c, http.StatusNotFound, gin.H{"service": fmt.Sprintf("service '%s' not found or has no schema versions", serviceName)})
		return
	}

	// Convert to response format
	type versionResponse struct {
		ID                string                `json:"id"`
		Version           int                   `json:"version"`
		Schema            domain.SchemaMetadata `json:"schema"`
		Changes           []domain.SchemaChange `json:"changes"`
		CompatibilityMode string                `json:"compatibility_mode"`
		CreatedAt         string                `json:"created_at"`
	}

	resp := make([]versionResponse, 0, len(versions))
	for _, v := range versions {
		resp = append(resp, versionResponse{
			ID:                v.ID,
			Version:           v.Version,
			Schema:            v.Schema,
			Changes:           v.Changes,
			CompatibilityMode: string(v.CompatibilityMode),
			CreatedAt:         v.CreatedAt.Format(time.RFC3339),
		})
	}

	meta := domain.NewPaginationMetadata(params, total)
	JSendSuccess(c, http.StatusOK, gin.H{"versions": resp, "pagination": meta})
}

// --- Cross-service relations list/delete handlers ---

// HandleListCrossServiceRelations handles GET /admin/relations/cross-service.
func (h *AdminHandler) HandleListCrossServiceRelations(c *gin.Context) {
	params, err := domain.ParsePagination(c.Query("limit"), c.Query("offset"))
	if err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"pagination": err.Error()})
		return
	}

	relations, total, err := h.serviceRepo.ListCrossServiceRelationsPaginated(c.Request.Context(), params)
	if err != nil {
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	if relations == nil {
		relations = []domain.CrossServiceRelation{}
	}

	meta := domain.NewPaginationMetadata(params, total)
	JSendSuccess(c, http.StatusOK, gin.H{"relations": relations, "pagination": meta})
}

// HandleDeleteCrossServiceRelation handles DELETE /admin/relations/:id.
func (h *AdminHandler) HandleDeleteCrossServiceRelation(c *gin.Context) {
	id := c.Param("id")

	// Check if relation exists
	rel, err := h.serviceRepo.GetCrossServiceRelation(c.Request.Context(), id)
	if err != nil {
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if rel == nil {
		JSendFail(c, http.StatusNotFound, gin.H{"relation": fmt.Sprintf("relation '%s' not found", id)})
		return
	}

	if err := h.serviceRepo.DeleteCrossServiceRelation(c.Request.Context(), id); err != nil {
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	JSendSuccess(c, http.StatusOK, nil)
}

// --- Views List handler ---

// HandleListAllViews handles GET /admin/views.
// Returns a paginated list of all views across all tenants with optional filters.
func (h *AdminHandler) HandleListAllViews(c *gin.Context) {
	params, err := domain.ParsePagination(c.Query("limit"), c.Query("offset"))
	if err != nil {
		JSendFail(c, http.StatusBadRequest, gin.H{"pagination": err.Error()})
		return
	}

	filter := usecase.ViewListFilter{
		Tenant: c.Query("tenant"),
		Status: c.Query("status"),
		Search: c.Query("search"),
	}

	views, total, err := h.tenantPolicy.ListAllViews(c.Request.Context(), filter, params)
	if err != nil {
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}

	if views == nil {
		views = []usecase.ViewListItem{}
	}

	meta := domain.NewPaginationMetadata(params, total)
	JSendSuccess(c, http.StatusOK, gin.H{"views": views, "pagination": meta})
}

// --- Entity LOV types ---

// entityResponse is the API response for a single entity.
type entityResponse struct {
	Name   string          `json:"name"`
	Fields []fieldResponse `json:"fields"`
}

// fieldResponse is the API response for a single field within an entity.
type fieldResponse struct {
	Name string `json:"name"`
	Type string `json:"type"`
	IsID bool   `json:"is_id"`
}

// HandleListServiceEntities handles GET /admin/services/:serviceName/entities.
// Extracts entities and fields from the latest schema version's metadata.
func (h *AdminHandler) HandleListServiceEntities(c *gin.Context) {
	serviceName := c.Param("serviceName")

	// Get latest schema version for this service
	latestVersion, err := h.schemaRegistry.GetLatest(c.Request.Context(), serviceName)
	if err != nil {
		JSendError(c, http.StatusInternalServerError, err.Error())
		return
	}
	if latestVersion == nil {
		JSendFail(c, http.StatusNotFound, gin.H{
			"service": fmt.Sprintf("service '%s' not found or has no schema versions", serviceName),
		})
		return
	}

	// Convert domain entities to response format
	entities := make([]entityResponse, 0, len(latestVersion.Schema.Entities))
	for _, e := range latestVersion.Schema.Entities {
		fields := make([]fieldResponse, 0, len(e.Fields))
		for _, f := range e.Fields {
			fields = append(fields, fieldResponse{
				Name: f.Name,
				Type: f.Type,
				IsID: f.IsID,
			})
		}
		entities = append(entities, entityResponse{
			Name:   e.Name,
			Fields: fields,
		})
	}

	// Sort entities alphabetically by name
	sort.Slice(entities, func(i, j int) bool { return entities[i].Name < entities[j].Name })

	JSendSuccess(c, http.StatusOK, gin.H{"entities": entities})
}
