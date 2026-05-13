package port

import "github.com/gin-gonic/gin"

// RequestHandler handles incoming tenant requests to the Federation Engine.
type RequestHandler interface {
	HandleRequest(c *gin.Context)
}
