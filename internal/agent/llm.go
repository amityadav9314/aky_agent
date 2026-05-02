package agent

import "context"

type LLM interface {
	Complete(ctx context.Context, prompt string, toolsDesc string) (string, error)
}
