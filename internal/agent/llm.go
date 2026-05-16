package agent

import (
	"context"

	"github.com/aky/aky_agent/internal/agent/llm"
)

type LLM interface {
	Chat(ctx context.Context, messages []llm.Message, tools []llm.Tool) (*llm.ResponseBody, error)
	StreamChat(ctx context.Context, messages []llm.Message, tools []llm.Tool) (<-chan *llm.StreamResponse, error)
}
