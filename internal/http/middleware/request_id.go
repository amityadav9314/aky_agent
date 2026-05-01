package middleware

import "github.com/gin-gonic/gin"
import "github.com/google/uuid"

const requestId = "crId"

func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := uuid.New().String()
		c.Set(requestId, id)
		c.Writer.Header().Set("X-Request-ID", id)

		c.Next()
	}
}
