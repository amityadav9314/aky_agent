package llm

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/aky/aky_agent/internal/agent"
	"github.com/aky/aky_agent/pkg/httpclient"
	"github.com/aky/aky_agent/pkg/logger"
	"github.com/gin-gonic/gin"
)

type GemmaLLM struct {
	provider string
	url      string
}

func NewGemmaLLM() *GemmaLLM {
	return &GemmaLLM{
		provider: "gemma",
		url:      os.Getenv("LLM_URL"),
	}
}

func (g *GemmaLLM) Complete(c *gin.Context, prompt string, toolsDesc string) (string, error) {
	reqBody := requestBody{
		Model: os.Getenv("LLM_MODEL"),
		Messages: []message{
			{Role: "system", Content: agent.SystemPrompt + "\n" + toolsDesc},
			{Role: "user", Content: prompt},
		},
		Temperature: 0,
		MaxTokens:   4000,
	}

	logger.Info(c, "Calling LLM: "+g.provider, reqBody, nil)

	var res responseBody
	_, err := httpclient.GetClient().Do(c, &httpclient.RequestOptions{
		Method:      http.MethodPost,
		URL:         g.url,
		Headers:     map[string]string{"Authorization": "Bearer " + os.Getenv("LLM_API_KEY")},
		Body:        reqBody,
		ReadTimeout: 30 * time.Second,
		LogReqRes:   true,
		ResponseModel: &res,
	})
	if err != nil {
		return "", err
	}

	if len(res.Choices) == 0 {
		return "", fmt.Errorf("gemma returned empty choices")
	}

	content := res.Choices[0].Message.Content
	logger.Info(c, "LLM response received", nil, content)
	return content, nil
}
