package llm

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/aky/aky_agent/internal/agent"
	"github.com/aky/aky_agent/pkg/httpclient"
	"github.com/aky/aky_agent/pkg/logger"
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

func (g *GroqLLM) Complete(ctx context.Context, prompt string, toolsDesc string) (string, error) {
	reqBody := requestBody{
		Model: os.Getenv("LLM_MODEL"),
		Messages: []message{
			{Role: "system", Content: agent.SystemPrompt + "\n" + toolsDesc},
			{Role: "user", Content: prompt},
		},
		Temperature:         0,
		MaxCompletionTokens: 2192,
	}

	logger.Info(ctx, "Calling LLM: "+g.provider, reqBody, nil)

	var res responseBody
	_, err := httpclient.GetClient().Do(ctx, &httpclient.RequestOptions{
		Method:        http.MethodPost,
		URL:           g.url,
		Headers:       map[string]string{"Authorization": "Bearer " + os.Getenv("LLM_API_KEY")},
		Body:          reqBody,
		ReadTimeout:   30 * time.Second,
		LogReqRes:     true,
		ResponseModel: &res,
	})
	if err != nil {
		return "", err
	}

	if len(res.Choices) == 0 {
		return "", fmt.Errorf("groq returned empty choices")
	}

	content := res.Choices[0].Message.Content
	logger.Info(ctx, "LLM response received", nil, content)
	return content, nil
}

