package llm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/aky/aky_agent/internal/agent"
	"github.com/aky/aky_agent/pkg/logger"
	"github.com/gin-gonic/gin"
)

type GroqLLM struct {
	provider string
	url      string
}

func NewGroqLLM() *GroqLLM {
	return &GroqLLM{
		provider: "groq",
		url:      os.Getenv("LLM_URL"),
	}
}

func (g *GroqLLM) Complete(c *gin.Context, prompt string, toolsDesc string) (string, error) {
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
		Temperature:          0,
		MaxCompletionsTokens: 2192,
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

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("groq API error (status %d): %s", resp.StatusCode, string(body))
	}

	var res responseBody
	if err := json.Unmarshal(body, &res); err != nil {
		return "", err
	}
	if len(res.Choices) == 0 {
		return "", fmt.Errorf("groq returned empty choices: %s", string(body))
	}
	content := res.Choices[0].Message.Content
	logger.Info(c, "LLM response received", nil, content)
	return content, nil
}
