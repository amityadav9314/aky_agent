package tools

import (
	"context"
	"time"
)

type TimeTool struct{}

func (t *TimeTool) Description() string {
	return "Returns current system time in RFC3339 format"
}

func (t *TimeTool) Name() string {
	return "time"
}

func (t *TimeTool) Run(_ context.Context, _ string) (string, error) {
	return time.Now().Format(time.RFC3339), nil
}
