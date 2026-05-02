package tools

import (
	"context"
	"fmt"

	"github.com/aky/aky_agent/pkg/internetsearch/tavily"
)

type InternetSearchTool struct{}

func (t *InternetSearchTool) Description() string {
	return "Whenever a LLM think that it needs internet search option, then this tool MUST be called. This go to google and return a list of searched website for a given query"
}

func (t *InternetSearchTool) Name() string {
	return "internet_search"
}

func (t *InternetSearchTool) Run(ctx context.Context, input string) (string, error) {
	req := &tavily.SearchRequest{
		Query: input,
	}

	res, err := tavily.DoTavilySearch(ctx, req)
	if err != nil {
		return "", err
	}

	out := ""
	for _, r := range res.Results {
		out += fmt.Sprintf("- %s: %s\n", r.Title, r.Url)
	}

	return out, nil
}
