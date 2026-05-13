package handler

import "github.com/gin-gonic/gin"

// NewRouter creates a gin.Engine that wires all federation routes together.
// It applies the auth middleware and registers the federation request handler.
func NewRouter(server *Server, authMiddleware *AuthMiddleware) *gin.Engine {
	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())

	// Health check endpoint (no auth required)
	router.GET("/health", server.HandleHealth)

	// Federation data endpoints (auth required)
	v1 := router.Group("/v1")
	v1.Use(authMiddleware.Handler())
	{
		// GET /v1/data/:view?entity=X&entity=Y
		v1.GET("/data/:view", server.HandleRequest)

		// Also support query-param based view resolution
		// GET /v1/data?view=myview&entity=X
		v1.GET("/data", server.HandleRequest)
	}

	return router
}
