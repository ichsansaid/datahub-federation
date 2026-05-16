package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/datahub-federation/datahub-federation/internal/governance/domain"
)

// NewRouter creates a gin.Engine that wires all governance routes together.
// It registers the Sync API and Admin API handlers on the appropriate paths.
func NewRouter(
	syncHandler *SyncHandler,
	adminHandler *AdminHandler,
	authHandler *AuthHandler,
	userHandler *UserHandler,
	authMiddleware *GovAuthMiddleware,
	playgroundHandler *PlaygroundHandler,
) *gin.Engine {
	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())
	router.Use(corsMiddleware())

	// Health check (unprotected) — used by Docker healthcheck and load balancers.
	router.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	// Sync API — receives schema sync from API Sources at startup (unprotected).
	router.POST("/sync", syncHandler.HandleSync)

	// Admin API
	admin := router.Group("/admin")
	{
		// Auth routes (outside auth middleware — login doesn't require token)
		admin.POST("/auth/login", authHandler.HandleLogin)

		// Protected routes (require valid JWT)
		protected := admin.Group("")
		protected.Use(authMiddleware.Authenticate())
		{
			// Auth endpoints (require authentication but no specific permission)
			protected.POST("/auth/logout", authHandler.HandleLogout)
			protected.GET("/auth/me", authHandler.HandleMe)

			// Tenant management (requires manage_tenants)
			protected.POST("/tenants", RequirePermission(domain.PermManageTenants), adminHandler.HandleCreateTenant)
			protected.GET("/tenants", RequirePermission(domain.PermManageTenants), adminHandler.HandleListTenants)
			protected.DELETE("/tenants/:id", RequirePermission(domain.PermManageTenants), adminHandler.HandleDeleteTenant)

			// View management (requires manage_views)
			protected.POST("/tenants/:tenantID/views", RequirePermission(domain.PermManageViews), adminHandler.HandleCreateView)
			protected.GET("/tenants/:tenantID/views", RequirePermission(domain.PermManageViews), adminHandler.HandleListViews)
			protected.GET("/tenants/:tenantID/views/:viewName/docs", RequirePermission(domain.PermManageViews), adminHandler.HandleGenerateDoc)
			protected.PUT("/views/:viewID", RequirePermission(domain.PermManageViews), adminHandler.HandleUpdateView)
			protected.DELETE("/views/:viewID", RequirePermission(domain.PermManageViews), adminHandler.HandleDeleteView)
			protected.GET("/views", RequirePermission(domain.PermManageViews), adminHandler.HandleListAllViews)

			// Service management (requires manage_services)
			protected.GET("/services", RequirePermission(domain.PermManageServices), adminHandler.HandleListServices)
			protected.PUT("/services/:serviceName/base-url", RequirePermission(domain.PermManageServices), adminHandler.HandleSetBaseURL)
			protected.PUT("/services/:serviceName/compatibility", RequirePermission(domain.PermManageServices), adminHandler.HandleSetCompatibility)

			// Entity LOV (requires manage_relations — needed for relation form)
			protected.GET("/services/:serviceName/entities", RequirePermission(domain.PermManageRelations), adminHandler.HandleListServiceEntities)

			// Cross-service relations (requires manage_relations)
			protected.POST("/relations/cross-service", RequirePermission(domain.PermManageRelations), adminHandler.HandleCreateCrossServiceRelation)
			protected.GET("/relations/cross-service", RequirePermission(domain.PermManageRelations), adminHandler.HandleListCrossServiceRelations)
			protected.DELETE("/relations/:id", RequirePermission(domain.PermManageRelations), adminHandler.HandleDeleteCrossServiceRelation)

			// Audit logs (requires view_audit)
			protected.GET("/audit", RequirePermission(domain.PermViewAudit), adminHandler.HandleListAuditLogs)

			// API Playground (requires view_audit — read-only query execution)
			protected.POST("/playground/query", RequirePermission(domain.PermViewAudit), playgroundHandler.HandlePlaygroundQuery)

			// Schema versions (requires manage_schemas)
			protected.GET("/schemas/:service/versions", RequirePermission(domain.PermManageSchemas), adminHandler.HandleListSchemaVersions)

			// User management (requires manage_users)
			protected.POST("/users", RequirePermission(domain.PermManageUsers), userHandler.HandleCreateUser)
			protected.GET("/users", RequirePermission(domain.PermManageUsers), userHandler.HandleListUsers)
			protected.PUT("/users/:id", RequirePermission(domain.PermManageUsers), userHandler.HandleUpdateUser)
			protected.DELETE("/users/:id", RequirePermission(domain.PermManageUsers), userHandler.HandleDeleteUser)
		}
	}

	return router
}

// corsMiddleware handles CORS preflight requests and adds appropriate headers.
func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization, X-API-Key")
		c.Header("Access-Control-Max-Age", "86400")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	}
}
