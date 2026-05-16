package agent

import (
	"context"
	"errors"
	"fmt"

	"github.com/aky/aky_agent/internal/agent/llm"
	"github.com/aky/aky_agent/pkg/logger"
)

type AgentConfig struct {
	MaxTries       int
	SummarizeAfter int
}

type Agent struct {
	llm      LLM
	registry *ToolRegistry
	session  Session
	cfg      AgentConfig
	memory   Memory
}

type Request struct {
	Query     string `json:"query"`
	SessionId string `json:"sessionId"`
	UserId    string `json:"userId"`
}

func NewAgent(llm LLM, registry *ToolRegistry, session Session, memory Memory, cfg AgentConfig) *Agent {
	return &Agent{
		llm:      llm,
		registry: registry,
		session:  session,
		cfg:      cfg,
		memory:   memory,
	}
}

func (a *Agent) Run(ctx context.Context, agentRequest Request) (string, error) {
	logger.Info(ctx, "Starting agent query for: "+agentRequest.Query, "", "")
	if agentRequest.UserId == "" {
		panic("userId is empty")
	}

	ctx = ContextWithUserID(ctx, agentRequest.UserId)
	oldSession := a.getOldSession(ctx, agentRequest)

	var sysPrompt string = SystemPrompt
	memory, err := a.memory.Get(agentRequest.UserId)
	if err == nil && memory != "" {
		sysPrompt = SystemPrompt + "\n" + "User Memory: " + memory
	}
	sysMsg := llm.Message{Role: "system", Content: sysPrompt}
	usrMsg := llm.Message{Role: "user", Content: agentRequest.Query}

	a.recreateSession(ctx, agentRequest, sysMsg, oldSession, usrMsg)

	messages := []llm.Message{sysMsg}
	messages = append(messages, oldSession...)
	messages = append(messages, usrMsg)

	for i := 0; i < a.cfg.MaxTries; i++ {
		resp, err := a.llm.Chat(ctx, messages, a.registry.Definitions())
		if err != nil {
			return "", fmt.Errorf("llm chat failed: %w", err)
		}

		if len(resp.Choices) == 0 {
			return "", errors.New("no choices returned")
		}

		choice := resp.Choices[0]
		assistantMsg := choice.Message

		messages = append(messages, assistantMsg)

		if choice.FinishReason == "stop" {
			a.session.Set(ctx, agentRequest.SessionId, messages)
			return assistantMsg.Content, nil
		}

		if len(assistantMsg.ToolCalls) > 0 {
			messages = a.processToolCall(ctx, agentRequest, assistantMsg, messages)
			continue
		}

		a.session.Set(ctx, agentRequest.SessionId, messages)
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

	a.session.Clear(ctx, agentRequest.SessionId)
	msgs := make([]llm.Message, 0)
	msgs = append(msgs, sysMsg)
	msgs = append(msgs, oldSession...)
	msgs = append(msgs, usrMsg)
	a.session.Set(ctx, agentRequest.SessionId, msgs)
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
			toolNotFoundMsg := llm.Message{
				Role:       "tool",
				ToolCallID: tc.Id,
				Content:    fmt.Sprintf("Tool %q not found.", tc.Function.Name),
				Name:       tc.Function.Name,
			}
			messages = append(messages, toolNotFoundMsg)
			continue
		}

		result, err := tool.Run(ctx, tc.Function.Arguments)
		if err != nil {
			result = fmt.Sprintf("Tool error: %v", err)
		}

		toolResult := llm.Message{
			Role:       "tool",
			ToolCallID: tc.Id,
			Content:    "Tool result: " + result,
			Name:       tc.Function.Name,
		}
		messages = append(messages, toolResult)
	}
	return messages
}

func (a *Agent) getOldSession(ctx context.Context, agentRequest Request) []llm.Message {
	oldSession := a.session.Get(ctx, agentRequest.SessionId)

	filtered := make([]llm.Message, 0, len(oldSession))
	for _, msg := range oldSession {
		if msg.Role != "system" {
			filtered = append(filtered, msg)
		}
	}

	turnsTillNow := len(filtered) / 2
	if turnsTillNow == 0 || a.cfg.SummarizeAfter == 0 || a.cfg.SummarizeAfter > turnsTillNow {
		return filtered
	}

	logger.Info(ctx, "Summary triggered", "", "")
	summary, _ := Summarize(ctx, filtered, a)
	go a.cleanMemory(agentRequest.UserId)
	return []llm.Message{
		{Role: "assistant", Content: "Summary till now:\n" + summary},
	}
}

// cleanMemory calls LLM to deduplicate, remove [DELETED] entries, and consolidate the memory file.
// Runs async (fire-and-forget) so it doesn't add latency to the main agent loop.
func (a *Agent) cleanMemory(userID string) {
	ctx := context.Background()

	mem, err := a.memory.Get(userID)
	if err != nil || mem == "" {
		return
	}

	systemMsg := llm.Message{
		Role:    "system",
		Content: memoryCleanPrompt + "\nMemory:\n" + mem,
	}
	messages := []llm.Message{systemMsg}

	res, err := a.llm.Chat(ctx, messages, nil)
	if err != nil {
		logger.Info(ctx, "cleanMemory: llm chat failed", "", err.Error())
		return
	}

	if len(res.Choices) == 0 {
		return
	}

	newMem := res.Choices[0].Message.Content
	if newMem == "" {
		return
	}

	a.memory.FullClean(userID)
	a.memory.Add(userID, newMem)
}
