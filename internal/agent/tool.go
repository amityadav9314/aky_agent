package agent

import (
	"context"

	"github.com/aky/aky_agent/internal/agent/llm"
)

type Tool interface {
	Name() string
	ToolDefinition() llm.Tool
	Run(ctx context.Context, input string) (string, error)
}
