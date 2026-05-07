package llm

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/aky/aky_agent/pkg/httpclient"
	"github.com/aky/aky_agent/pkg/logger"
)

type GroqLLM struct {
	provider string
	url      string
	apiKey   string
	model    string
}

func NewGroqLLM(url, apiKey, model string) *GroqLLM {
	return &GroqLLM{
		provider: "groq",
		url:      url,
		apiKey:   apiKey,
		model:    model,
	}
}

func (g *GroqLLM) Chat(ctx context.Context, messages []Message, tools []Tool) (*ResponseBody, error) {
	reqBody := RequestBody{
		Model:               g.model,
		Messages:            messages,
		Temperature:         0,
		MaxCompletionTokens: 500,
	}
	if len(tools) > 0 {
		reqBody.Tools = tools
	}

	logger.Info(ctx, "Calling LLM: "+g.provider, reqBody, nil)

	var res ResponseBody
	_, err := httpclient.GetClient().Do(ctx, &httpclient.RequestOptions{
		Method:        http.MethodPost,
		URL:           g.url,
		Headers:       map[string]string{"Authorization": "Bearer " + g.apiKey},
		Body:          reqBody,
		ReadTimeout:   30 * time.Second,
		LogReqRes:     true,
		ResponseModel: &res,
	})
	if err != nil {
		return nil, err
	}

	if len(res.Choices) == 0 {
		return nil, fmt.Errorf("groq returned empty choices")
	}

	logger.Info(ctx, "LLM response received", nil, res.Choices[0].Message.Content)
	return &res, nil
}
