package router

import (
	"github.com/aky/aky_agent/internal/api/http/handler"
	"github.com/gin-gonic/gin"
)

func registerHealthRoutes(r *gin.Engine) {
	r.GET("/health", handler.Health)
}
