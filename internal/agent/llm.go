package agent

import "github.com/gin-gonic/gin"

type LLM interface {
	Complete(c *gin.Context, prompt string, toolsDesc string) (string, error)
}
