package handler

import "github.com/gin-gonic/gin"

// JSendSuccess writes a success response following the JSend specification.
// status: "success", data: the response payload
func JSendSuccess(c *gin.Context, statusCode int, data interface{}) {
	c.JSON(statusCode, gin.H{
		"status": "success",
		"data":   data,
	})
}

// JSendFail writes a fail response (client error) following JSend.
// status: "fail", data: object explaining what went wrong (keyed by field names)
func JSendFail(c *gin.Context, statusCode int, data interface{}) {
	c.JSON(statusCode, gin.H{
		"status": "fail",
		"data":   data,
	})
}

// JSendError writes an error response (server error) following JSend.
// status: "error", message: human-readable error, code: HTTP status code
func JSendError(c *gin.Context, statusCode int, message string) {
	c.JSON(statusCode, gin.H{
		"status":  "error",
		"message": message,
		"code":    statusCode,
	})
}
