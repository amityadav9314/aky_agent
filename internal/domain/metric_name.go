package domain

import (
	"context"
	"fmt"
)

type ApiName string

const (
	AgentQueryApi ApiName = "AGENT_QUERY"
)

type contextKey string

const apiNameKey contextKey = "apiName"

func ContextWithApiName(ctx context.Context, name ApiName) context.Context {
	return context.WithValue(ctx, apiNameKey, name)
}

func GetApiName(ctx context.Context) ApiName {
	name, _ := ctx.Value(apiNameKey).(ApiName)
	return name
}

type Metric struct {
	HttpStatus  int
	ErrorCode   ErrorCode
	Description string
	Origin      Origin
}

func (m Metric) MetricName(ctx context.Context) string {
	apiName := GetApiName(ctx)
	if apiName == "" {
		apiName = "UNKNOWN_API"
	}
	return fmt.Sprintf("%s-%d-%s-%s", apiName, m.HttpStatus, m.ErrorCode, m.Origin)
}

func (m Metric) ToError(description string) Error {
	return Error{
		HttpStatus:  m.HttpStatus,
		ErrorCode:   m.ErrorCode,
		Description: description,
		Origin:      m.Origin,
	}
}

// Predefined Metrics (The "Enums" you wanted)
var (
	InternalErrorMetric = Metric{
		HttpStatus: 500,
		ErrorCode:  ErrInternal,
		Origin:     INT,
	}

	MarshalErrorMetric = Metric{
		HttpStatus: 500,
		ErrorCode:  ErrMarshal,
		Origin:     INT,
	}

	LLMFailedMetric = Metric{
		HttpStatus: 500,
		ErrorCode:  ErrLLM,
		Origin:     INT,
	}

	GRPCFailed = Metric{
		HttpStatus: 500,
		ErrorCode:  ErrGRPCFailed,
		Origin:     INT,
	}

	StreamEndWithoutFinishReason = Metric{
		HttpStatus: 500,
		ErrorCode:  ErrStreamFailedWithoutStopReason,
		Origin:     INT,
	}
)
