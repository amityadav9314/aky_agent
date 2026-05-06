package agent

import (
	"context"

	"github.com/aky/aky_agent/internal/agent/llm"
)

type Session interface {
	Get(ctx context.Context, sessionId string) []llm.Message
	Set(ctx context.Context, sessionId string, msg llm.Message) error
}
