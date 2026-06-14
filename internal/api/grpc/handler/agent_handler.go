package handler

import (
	"context"

	"github.com/aky/aky_agent/gen/agent"
	"github.com/aky/aky_agent/internal/domain"
	"github.com/aky/aky_agent/internal/service"
	"github.com/amityadav9314/aky-go-common/logger"
)

// AgentHandler implements the gRPC AgentServiceServer interface.
type AgentHandler struct {
	agent.UnimplementedAgentServiceServer
	service service.AgentService
}

// NewAgentHandler creates a new instance of AgentHandler.
func NewAgentHandler(svc service.AgentService) *AgentHandler {
	return &AgentHandler{
		service: svc,
	}
}

// Execute handles a unary request to the agent.
func (h *AgentHandler) Execute(ctx context.Context, req *agent.ExecuteRequest) (*agent.ExecuteResponse, error) {
	logger.Info(ctx, "gRPC Execute received", req.Query, req.SessionId)
	// 1. Map gRPC Request -> Domain Request
	domainReq := domain.Request{
		Query:     req.Query,
		SessionId: req.SessionId,
		UserId:    req.UserId,
	}

	// 2. Call the Business Logic
	domainRes, err := h.service.Execute(ctx, domainReq)
	if err != nil {
		// Even on error, we might return partial data or structured errors
		return h.mapResponse(domainRes), nil
	}

	// 3. Map Domain Response -> gRPC Response
	return h.mapResponse(domainRes), nil
}

// Stream handles a streaming request from the agent.
func (h *AgentHandler) Stream(req *agent.ExecuteRequest, stream agent.AgentService_StreamServer) error {
	ctx := stream.Context()
	logger.Info(ctx, "gRPC Stream started", req, "")

	// 1. Map gRPC Request -> Domain Request
	domainReq := domain.Request{
		Query:     req.Query,
		SessionId: req.SessionId,
		UserId:    req.UserId,
	}

	// 2. Start the streaming service
	chunks, err := h.service.Stream(ctx, domainReq)
	if err != nil {
		return err
	}

	// 3. Relay chunks from the channel to the gRPC stream
	for chunk := range chunks {
		grpcChunk, err := h.mapStreamChunk(chunk)
		if err != nil {
			// If we fail to map a single chunk, we log it but maybe continue?
			// Here we stop the stream for safety.
			return err
		}

		if err := stream.Send(grpcChunk); err != nil {
			m := domain.GRPCFailed
			logger.Error(ctx, "gRPC Stream send failed", m.MetricName(ctx), nil, err)
			return err
		}
	}

	logger.Info(ctx, "gRPC Stream completed", "", "")
	return nil
}
