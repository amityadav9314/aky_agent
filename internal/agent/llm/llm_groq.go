package llm

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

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

func (g *GroqLLM) Complete(ctx context.Context, messages []Message, tools []Tool) (*ResponseBody, error) {
	reqBody := RequestBody{
		Model:               os.Getenv("LLM_MODEL"),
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
		Headers:       map[string]string{"Authorization": "Bearer " + os.Getenv("LLM_API_KEY")},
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

	content := res.Choices[0].Message.Content
	logger.Info(ctx, "LLM response received", nil, content)
	return &res, nil
}
