package handler

import (
	"github.com/aky/aky_agent/gen/agent"
	"github.com/aky/aky_agent/internal/domain"
	"google.golang.org/protobuf/types/known/structpb"
)

// --- Helpers: Mapping Functions ---

func (h *AgentHandler) mapResponse(res domain.Response) *agent.ExecuteResponse {
	data, _ := structpb.NewValue(res.Data)

	return &agent.ExecuteResponse{
		SessionId: res.SessionId,
		Data:      data,
		Errors:    h.mapErrors(res.Errors),
	}
}

func (h *AgentHandler) mapStreamChunk(chunk domain.StreamChunk) (*agent.StreamChunk, error) {
	grpcChunk := &agent.StreamChunk{
		SessionId: chunk.SessionId,
	}

	// Handle the 'oneof' field based on the chunk content
	if chunk.Usage != nil {
		grpcChunk.Data = &agent.StreamChunk_Usage{
			Usage: &agent.UsageInfo{
				PromptTokens:     int32(chunk.Usage.PromptTokens),
				CompletionTokens: int32(chunk.Usage.CompletionTokens),
				TotalTokens:      int32(chunk.Usage.TotalTokens),
			},
		}
	} else if chunk.IsThinking {
		grpcChunk.Data = &agent.StreamChunk_IsThinking{
			IsThinking: true,
		}
	} else if chunk.Data != nil {
		val, err := structpb.NewValue(chunk.Data)
		if err != nil {
			return nil, err
		}
		grpcChunk.Data = &agent.StreamChunk_Message{
			Message: val,
		}
	}

	return grpcChunk, nil
}

func (h *AgentHandler) mapErrors(domainErrors []domain.Error) []*agent.Error {
	var grpcErrors []*agent.Error
	for _, e := range domainErrors {
		grpcErrors = append(grpcErrors, &agent.Error{
			HttpStatus:  int32(e.HttpStatus),
			ErrorCode:   string(e.ErrorCode),
			Description: e.Description,
			Origin:      string(e.Origin),
		})
	}
	return grpcErrors
}
