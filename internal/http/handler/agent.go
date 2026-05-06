package handler

import (
	"errors"
	"net/http"

	"github.com/aky/aky_agent/internal/agent"
	"github.com/gin-gonic/gin"
)

type AgentHandler struct {
	agent *agent.Agent
}

func NewAgentHandler(agent *agent.Agent) *AgentHandler {
	return &AgentHandler{agent: agent}
}

func (h *AgentHandler) Query(c *gin.Context) {
	var req agent.Request
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.SessionId == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": errors.New("SessionId is required").Error()})
		return
	}
	out, err := h.agent.Run(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"response": out})
}
