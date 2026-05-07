package tools

import (
	"context"
	"fmt"

	"github.com/aky/aky_agent/internal/agent/llm"
	"github.com/aky/aky_agent/pkg/internetsearch/tavily"
	"github.com/aky/aky_agent/pkg/utils"
)

type InternetSearchTool struct {
	tavily *tavily.Client
}

func NewInternetSearchTool(tavilyClient *tavily.Client) *InternetSearchTool {
	return &InternetSearchTool{tavily: tavilyClient}
}

func (t *InternetSearchTool) Name() string {
	return "internet_search"
}

func (t *InternetSearchTool) Run(ctx context.Context, input string) (string, error) {
	req := &tavily.SearchRequest{
		Query:          input,
		TopicVal:       utils.Ptr(tavily.TopicFinance),
		SearchDepthVal: utils.Ptr(tavily.SearchDepthAdvanced),
		MaxResults:     utils.Ptr(10),
	}

	res, err := t.tavily.Search(ctx, req)
	if err != nil {
		return "", err
	}

	out := ""
	for _, r := range res.Results {
		out += fmt.Sprintf("- %s: %s\n", r.Title, r.Url)
	}

	return out, nil
}

func (t *InternetSearchTool) ToolDefinition() llm.Tool {
	return llm.Tool{
		Type: "function",
		Function: llm.FunctionDescription{
			Name:        t.Name(),
			Description: "A tool to search internet",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "The search query to look up on the internet",
					},
				},
				"required": []string{"query"},
			},
		},
	}
}
