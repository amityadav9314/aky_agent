package llm

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"

	"github.com/aky/aky_agent/internal/agent"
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
			{
				Role:    "system",
				Content: agent.SystemPrompt + "\n" + toolsDesc,
			},
			{
				Role:    "user",
				Content: prompt,
			},
		},
		Temperature: 0,
		MaxTokens:   4000,
	}

	jsonData, _ := json.Marshal(reqBody)
	req, err := http.NewRequest("POST", g.url, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", err
	}
	logger.Info(c, "Calling LLM: "+g.provider, jsonData, nil)

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+os.Getenv("LLM_API_KEY"))

	resp, err := http.DefaultClient.Do(req)

	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var res responseBody
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", err
	}
	content := res.Choices[0].Message.Content
	logger.Info(c, "LLM response received", nil, content)
	return content, nil
}
