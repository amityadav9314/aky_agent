package router

import (
	"github.com/aky/aky_agent/internal/http/handler"
	"github.com/gin-gonic/gin"
)

func registerAgentRoutes(rg *gin.RouterGroup, h *handler.AgentHandler) {
	rg.POST("/agent-query", h.Query)
}
