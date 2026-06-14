package llm

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/aky/aky_agent/internal/domain"
	"github.com/amityadav9314/aky-go-common/httpclient"
	"github.com/amityadav9314/aky-go-common/logger"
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
		MaxCompletionTokens: 2048,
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

func (g *GroqLLM) StreamChat(ctx context.Context, messages []Message, tools []Tool) (<-chan *StreamResponse, error) {
	reqBody := RequestBody{
		Model:               g.model,
		Messages:            messages,
		Temperature:         0,
		MaxCompletionTokens: 2048,
		Stream:              true,
	}
	if len(tools) > 0 {
		reqBody.Tools = tools
	}

	body, _, err := httpclient.GetClient().DoStream(ctx, &httpclient.RequestOptions{
		Method:  http.MethodPost,
		URL:     g.url,
		Headers: map[string]string{"Authorization": "Bearer " + g.apiKey},
		Body:    reqBody,
	})
	if err != nil {
		return nil, err
	}

	ch := make(chan *StreamResponse)

	go func() {
		defer body.Close()
		defer close(ch)

		scanner := bufio.NewScanner(body)
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" || !strings.HasPrefix(line, "data: ") {
				continue
			}

			data := strings.TrimPrefix(line, "data: ")
			if data == "[DONE]" {
				break
			}

			var streamRes StreamResponse
			if err := json.Unmarshal([]byte(data), &streamRes); err != nil {
				m := domain.MarshalErrorMetric
				logger.Error(ctx, "failed to unmarshal stream chunk", m.MetricName(ctx), data, err)
				continue
			}

			select {
			case <-ctx.Done():
				return
			case ch <- &streamRes:
			}
		}
	}()

	return ch, nil
}
