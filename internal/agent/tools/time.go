package tools

import (
	"context"
	"time"

	"github.com/aky/aky_agent/internal/agent/llm"
)

type TimeTool struct{}

func (t *TimeTool) Name() string {
	return "time"
}

func (t *TimeTool) Run(_ context.Context, input string) (string, error) {
	return time.Now().Format(time.RFC3339), nil
}

func (t *TimeTool) ToolDefinition() llm.Tool {
	return llm.Tool{
		Type: "function",
		Function: llm.FunctionDescription{
			Name:        "time",
			Description: "Return the current time in ISO 8601 format.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
				"required":   []string{},
			},
		},
	}
}
