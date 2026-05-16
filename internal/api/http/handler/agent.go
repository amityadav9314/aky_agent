package handler

import (
	"errors"
	"net/http"

	"github.com/aky/aky_agent/internal/domain"
	"github.com/aky/aky_agent/internal/service"
	"github.com/gin-gonic/gin"
)

type AgentHandler struct {
	agentService service.AgentService
}

func NewAgentHandler(agentService service.AgentService) *AgentHandler {
	return &AgentHandler{agentService: agentService}
}

func (h *AgentHandler) Query(c *gin.Context) {
	var req domain.Request
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.SessionId == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": errors.New("SessionId is required").Error()})
		return
	}
	ctx := domain.ContextWithApiName(c.Request.Context(), domain.AgentQueryApi)
	out, err := h.agentService.Execute(ctx, req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"response": out})
}
