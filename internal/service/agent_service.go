package service

import (
	"context"

	"github.com/aky/aky_agent/internal/domain"
)

type AgentService interface {
	Execute(ctx context.Context, request domain.Request) (domain.Response, error)
	Stream(ctx context.Context, request domain.Request) (<-chan domain.StreamChunk, error)
}
