package middleware

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const requestId = "crId"

func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := uuid.New().String()
		c.Writer.Header().Set("X-Request-ID", id)

		ctx := context.WithValue(c.Request.Context(), requestId, id)
		c.Request = c.Request.WithContext(ctx)

		c.Next()
	}
}
