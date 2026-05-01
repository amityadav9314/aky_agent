package agent

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"

	"github.com/aky/aky_agent/pkg/logger"
	"github.com/gin-gonic/gin"
)

type GemmaLLM struct {
	url string
}

func NewGemmaLLM() *GemmaLLM {
	return &GemmaLLM{
		url: os.Getenv("LLM_URL"),
	}
}

type requestBody struct {
	Model       string    `json:"model"`
	Messages    []message `json:"messages"`
	Temperature float64   `json:"temperature"`
	MaxTokens   int       `json:"max_tokens"`
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseBody struct {
	Choices []struct {
		Message message `json:"message"`
	} `json:"choices"`
}

func (g *GemmaLLM) Complete(c *gin.Context, prompt string, toolsDesc string) (string, error) {
	reqBody := requestBody{
		Model: "google/gemma-4-9B-it",
		Messages: []message{
			{
				Role:    "system",
				Content: SystemPrompt + "\n" + toolsDesc,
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
	logger.Info(c, "Calling LLM", jsonData, nil)
	resp, err := http.Post(g.url, "application/json", bytes.NewBuffer(jsonData))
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
