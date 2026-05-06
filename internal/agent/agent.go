package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/aky/aky_agent/internal/agent/llm"
	"github.com/aky/aky_agent/internal/agent/session"
	"github.com/aky/aky_agent/pkg/logger"
)

type Agent struct {
	llm      LLM
	registry *ToolRegistry
	session  Session
	maxTries int
}

type Request struct {
	Query     string `json:"query"`
	SessionId string `json:"sessionId"`
}

func NewAgent(llm LLM, registry *ToolRegistry, agentSession *session.FileSession) *Agent {
	tries := 5
	if n, err := strconv.Atoi(os.Getenv("LLM_TRY_COUNT")); err == nil && n > 0 {
		tries = n
	}
	return &Agent{
		llm:      llm,
		registry: registry,
		maxTries: tries,
		session:  agentSession,
	}
}

func (a *Agent) Run(ctx context.Context, agentRequest Request) (string, error) {
	oldSession := a.GetOldSession(ctx, agentRequest)

	sysMsg := llm.Message{Role: "system", Content: SystemPrompt}
	usrMsg := llm.Message{Role: "user", Content: agentRequest.Query}

	a.recreateSession(ctx, agentRequest, sysMsg, oldSession, usrMsg)

	messages := []llm.Message{sysMsg, usrMsg}
	messages = append(oldSession, messages...)

	for i := 0; i < a.maxTries; i++ {
		resp, err := a.llm.Chat(ctx, messages, a.registry.Definitions())
		if err != nil {
			return "", fmt.Errorf("llm chat failed: %w", err)
		}

		if len(resp.Choices) == 0 {
			return "", errors.New("no choices returned")
		}

		choice := resp.Choices[0]
		assistantMsg := choice.Message
		if assistantMsg.Content != "" {
			messages = append(messages, assistantMsg)
			a.session.Set(ctx, agentRequest.SessionId, assistantMsg)
		}

		// If the model stops, we have a final answer (or refusal – but you can handle that)
		if choice.FinishReason == "stop" {
			return assistantMsg.Content, nil
		}

		// The model requested one or more tool calls
		if len(assistantMsg.ToolCalls) > 0 {
			messages = a.processToolCall(ctx, agentRequest, assistantMsg, messages)
			// Continue the loop – the model will see the results and decide next step
			continue
		}

		return assistantMsg.Content, nil
	}

	return "I was unable to complete the request after several attempts.", nil
}

func (a *Agent) recreateSession(
	ctx context.Context,
	agentRequest Request,
	sysMsg llm.Message,
	oldSession []llm.Message,
	usrMsg llm.Message,
) {
	// Setting the user request
	a.session.Clear(ctx, agentRequest.SessionId)
	a.session.Set(ctx, agentRequest.SessionId, sysMsg)
	a.session.SetMany(ctx, agentRequest.SessionId, oldSession)
	a.session.Set(ctx, agentRequest.SessionId, usrMsg)
}

func (a *Agent) processToolCall(
	ctx context.Context,
	agentRequest Request,
	assistantMsg llm.Message,
	messages []llm.Message,
) []llm.Message {
	for _, tc := range assistantMsg.ToolCalls {
		tool, found := a.registry.Get(tc.Function.Name)
		if !found {
			// Let the model know the tool doesn't exist
			// No need to add this in session????
			toolNotFoundMsg := llm.Message{
				Role:       "tool",
				ToolCallID: tc.Id,
				Content:    fmt.Sprintf("Tool %q not found.", tc.Function.Name),
				Name:       tc.Function.Name,
			}
			messages = append(messages, toolNotFoundMsg)
			continue
		}

		// Execute the tool. Arguments is a JSON string or object; convert if needed.
		result, err := tool.Run(ctx, tc.Function.Arguments)
		if err != nil {
			result = fmt.Sprintf("Tool error: %v", err)
		}

		// Append the tool result with the correct tool_call_id
		toolResult := llm.Message{
			Role:       "tool",
			ToolCallID: tc.Id,
			Content:    "Tool result: " + result,
			Name:       tc.Function.Name,
		}
		messages = append(messages, toolResult)
		//a.session.Set(ctx, agentRequest.SessionId, toolResult)
	}
	return messages
}

func (a *Agent) GetOldSession(ctx context.Context, agentRequest Request) []llm.Message {
	oldSession := a.session.Get(ctx, agentRequest.SessionId)
	// Remove system role type element
	filtered := make([]llm.Message, 0)

	for _, msg := range oldSession {
		if msg.Role != "system" {
			filtered = append(filtered, msg)
		}
	}

	turnsTillNow := len(filtered) / 2 // because user and assistant makes 1 turn
	var summarizeAtTurn int = 0
	if n, err := strconv.Atoi(os.Getenv("SUMMARIZE_AFTER_TURN")); err == nil && n > 0 {
		summarizeAtTurn = n
	}
	if turnsTillNow == 0 || summarizeAtTurn > turnsTillNow {
		// Dont GetOldSession
		return filtered
	}

	// Summarize
	logger.Info(ctx, "Summary triggered", "", "")
	summary, _ := Summarize(ctx, filtered, a)
	return []llm.Message{
		{Role: "assistant", Content: "Summary till now:\n" + summary},
	}
}
