package service

import (
	"context"

	"github.com/aky/aky_agent/internal/agent"
	"github.com/aky/aky_agent/internal/domain"
	"github.com/amityadav9314/aky-go-common/logger"
)

type agentService struct {
	agent *agent.Agent
}

func (a *agentService) Execute(ctx context.Context, request domain.Request) (domain.Response, error) {
	res, err := a.agent.Run(ctx, request)
	if err != nil {
		// Use the predefined Metric template (The "Enum")
		m := domain.InternalErrorMetric

		// Create the standardized error and log it
		cError := m.ToError(err.Error())
		logger.Error(ctx, "agent execution failed", m.MetricName(ctx), request, nil)

		errors := []domain.Error{cError}
		return domain.Response{Errors: errors}, err
	}
	return domain.Response{
		Data:      res,
		SessionId: request.SessionId,
	}, nil
}

func (a *agentService) Stream(ctx context.Context, request domain.Request) (<-chan domain.StreamChunk, error) {
	return a.agent.Stream(ctx, request)
}

func NewAgentService(agent *agent.Agent) AgentService {
	return &agentService{agent: agent}
}
