package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/aky/aky_agent/internal/agent/llm"
)

type Agent struct {
	llm      LLM
	registry *ToolRegistry
	maxTries int
}

func NewAgent(llm LLM, registry *ToolRegistry) *Agent {
	tries := 5
	if n, err := strconv.Atoi(os.Getenv("LLM_TRY_COUNT")); err == nil && n > 0 {
		tries = n
	}
	return &Agent{
		llm:      llm,
		registry: registry,
		maxTries: tries,
	}
}

func (a *Agent) Run(ctx context.Context, userInput string) (string, error) {
	messages := []llm.Message{
		{Role: "system", Content: SystemPrompt},
		{Role: "user", Content: userInput},
	}

	for i := 0; i < a.maxTries; i++ {
		resp, err := a.llm.Complete(ctx, messages, a.registry.Definitions())
		if err != nil {
			return "", fmt.Errorf("llm chat failed: %w", err)
		}

		if len(resp.Choices) == 0 {
			return "", errors.New("no choices returned")
		}

		choice := resp.Choices[0]
		assistantMsg := choice.Message
		messages = append(messages, assistantMsg)

		// If the model stops, we have a final answer (or refusal – but you can handle that)
		if choice.FinishReason == "stop" {
			return assistantMsg.Content, nil
		}

		// The model requested one or more tool calls
		if len(assistantMsg.ToolCalls) > 0 {
			for _, tc := range assistantMsg.ToolCalls {
				tool, found := a.registry.Get(tc.Function.Name)
				if !found {
					// Let the model know the tool doesn't exist
					messages = append(messages, llm.Message{
						Role:       "tool",
						ToolCallID: tc.Id,
						Content:    fmt.Sprintf("Tool %q not found.", tc.Function.Name),
					})
					continue
				}

				// Execute the tool. Arguments is a JSON string or object; convert if needed.
				result, err := tool.Run(ctx, tc.Function.Arguments)
				if err != nil {
					result = fmt.Sprintf("Tool error: %v", err)
				}

				// Append the tool result with the correct tool_call_id
				messages = append(messages, llm.Message{
					Role:       "tool",
					ToolCallID: tc.Id,
					Content:    result,
				})
			}
			// Continue the loop – the model will see the results and decide next step
			continue
		}

		// If we reach here, the finish reason is something unexpected (e.g., length)
		return assistantMsg.Content, nil
	}

	return "I was unable to complete the request after several attempts.", nil
}
