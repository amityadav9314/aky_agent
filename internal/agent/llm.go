package agent

import (
	"context"

	"github.com/aky/aky_agent/internal/agent/llm"
)

type LLM interface {
	Complete(ctx context.Context, messages []llm.Message, tools []llm.Tool) (*llm.ResponseBody, error)
}
