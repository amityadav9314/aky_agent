package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/aky/aky_agent/internal/agent/llm"
	"github.com/amityadav9314/aky-go-common/internetsearch/tavily"
	"github.com/amityadav9314/aky-go-common/utils"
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
	// The LLM sends input as JSON like: {"query":"who killed rasputin"}
	// We need to extract the actual query string from it.
	var args struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal([]byte(input), &args); err != nil {
		// Fallback: treat the raw input as the query itself
		args.Query = input
	}

	req := &tavily.SearchRequest{
		Query:          args.Query,
		TopicVal:       utils.Ptr(tavily.TopicGeneral),
		SearchDepthVal: utils.Ptr(tavily.SearchDepthBasic),
		MaxResults:     utils.Ptr(5),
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
