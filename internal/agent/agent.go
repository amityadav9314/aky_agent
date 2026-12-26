package agent

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/aky/aky_agent/internal/agent/llm"
	"github.com/aky/aky_agent/internal/domain"
	"github.com/amityadav9314/aky-go-common/logger"
	"golang.org/x/sync/errgroup"
)

type AgentConfig struct {
	MaxTries       int
	SummarizeAfter int
}

type Agent struct {
	llm          LLM
	toolRegistry *ToolRegistry
	session      Session
	cfg          AgentConfig
	memory       Memory
}

func NewAgent(llm LLM, registry *ToolRegistry, session Session, memory Memory, cfg AgentConfig) *Agent {
	return &Agent{
		llm:          llm,
		toolRegistry: registry,
		session:      session,
		cfg:          cfg,
		memory:       memory,
	}
}

func (a *Agent) Run(ctx context.Context, agentRequest domain.Request) (string, error) {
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
		resp, err := a.llm.Chat(ctx, messages, a.toolRegistry.Definitions())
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

// toolCallAccumulator reassembles streamed tool-call deltas into complete
// tool calls. Providers emit one delta per fragment, keyed by the call's
// index; fragments of different calls may arrive interleaved, so deltas
// must be merged per index, not into a single slot.
type toolCallAccumulator struct {
	byIndex   map[int]*llm.ToolCall
	lastIndex int // index of the most recently applied delta; default 0
}

// apply merges one streamed delta into the accumulator. A delta with a
// non-negative Index targets that call and becomes the most recent one;
// a delta without an Index (or with a negative one) appends to the most
// recent call, preserving single-call behaviour for providers that do
// not send indices. Only Function.Arguments is concatenated on repeats —
// Id/Type/Function.Name are filled only while still empty, since the
// first delta carries the identity and later ones carry argument fragments.
func (acc *toolCallAccumulator) apply(tc llm.ToolCall) {
	idx := acc.lastIndex
	if tc.Index != nil && *tc.Index >= 0 {
		idx = *tc.Index
		acc.lastIndex = idx
	}
	if acc.byIndex == nil {
		acc.byIndex = make(map[int]*llm.ToolCall)
	}
	existing, ok := acc.byIndex[idx]
	if !ok {
		cp := tc
		acc.byIndex[idx] = &cp
		return
	}
	existing.Function.Arguments += tc.Function.Arguments
	if existing.Id == "" {
		existing.Id = tc.Id
	}
	if existing.Type == "" {
		existing.Type = tc.Type
	}
	if existing.Function.Name == "" {
		existing.Function.Name = tc.Function.Name
	}
}

// calls returns the reassembled tool calls in ascending index order.
func (acc *toolCallAccumulator) calls() []llm.ToolCall {
	keys := make([]int, 0, len(acc.byIndex))
	for idx := range acc.byIndex {
		keys = append(keys, idx)
	}
	sort.Ints(keys)
	out := make([]llm.ToolCall, 0, len(keys))
	for _, idx := range keys {
		out = append(out, *acc.byIndex[idx])
	}
	return out
}

func (a *Agent) Stream(ctx context.Context, agentRequest domain.Request) (<-chan domain.StreamChunk, error) {
	if agentRequest.UserId == "" {
		return nil, errors.New("userId is required")
	}

	ch := make(chan domain.StreamChunk)

	go func() {
		defer close(ch)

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
			stream, err := a.llm.StreamChat(ctx, messages, a.toolRegistry.Definitions())
			if err != nil {
				m := domain.LLMFailedMetric
				logger.Error(ctx, "agent stream: llm call failed", m.MetricName(ctx), nil, err)
				return
			}

			var assistantMsg llm.Message
			assistantMsg.Role = "assistant"
			var acc toolCallAccumulator
			var lastUsage *domain.TokenUsage
			var stopped bool
			var needToolTurn bool
			var finishReason string

			for chunk := range stream {
				// Track token usage (sent on the final SSE chunk by the LLM)
				if chunk.Usage.TotalTokens > 0 {
					lastUsage = &domain.TokenUsage{
						PromptTokens:     chunk.Usage.PromptTokens,
						CompletionTokens: chunk.Usage.CompletionTokens,
						TotalTokens:      chunk.Usage.TotalTokens,
					}
				}

				if len(chunk.Choices) == 0 {
					continue
				}
				choice := chunk.Choices[0]
				delta := choice.Delta

				// 1. Handle Content
				if delta.Content != "" {
					assistantMsg.Content += delta.Content
					select {
					case <-ctx.Done():
						return
					case ch <- domain.StreamChunk{SessionId: agentRequest.SessionId, Data: delta.Content}:
					}
				}

				// 2. Aggregate Tool Calls
				if len(delta.ToolCalls) > 0 {
					for _, tc := range delta.ToolCalls {
						// Streamed tool calls often come in parts; we don't
						// yield them to the user, but we track them per index.
						acc.apply(tc)
					}
				}

				if choice.FinishReason != "" {
					// We reached the end of this LLM turn
					if choice.FinishReason == "tool_calls" {
						// Finalize aggregated tool calls in index order.
						assistantMsg.ToolCalls = acc.calls()

						messages = append(messages, assistantMsg)

						// Yield "Thinking" signal while tools run
						select {
						case <-ctx.Done():
							return
						case ch <- domain.StreamChunk{SessionId: agentRequest.SessionId, IsThinking: true}:
						}

						messages = a.processToolCall(ctx, agentRequest, assistantMsg, messages)
						needToolTurn = true
						break // break inner for-range to start next turn
					}

					// Any non-tool-call finish reason is terminal ("stop", "length", "content_filter", etc.)
					finishReason = choice.FinishReason
					messages = append(messages, assistantMsg)
					a.session.Set(ctx, agentRequest.SessionId, messages)
					stopped = true
					// Don't return yet — the usage chunk arrives after the finish reason
				}
			}

			// Stream drained — send usage if we captured it
			if stopped {
				// If the LLM didn't finish normally, send a user-facing fallback message
				if finishReason != "stop" && assistantMsg.Content == "" {
					fallback := a.fallbackMessage(finishReason)
					select {
					case <-ctx.Done():
						return
					case ch <- domain.StreamChunk{SessionId: agentRequest.SessionId, Data: fallback}:
					}
				}
				if lastUsage != nil {
					select {
					case <-ctx.Done():
						return
					case ch <- domain.StreamChunk{SessionId: agentRequest.SessionId, Usage: lastUsage}:
					}
				}
				return
			}

			if needToolTurn {
				goto NextTurn
			}

			messages = append(messages, assistantMsg)
			a.session.Set(ctx, agentRequest.SessionId, messages)
			logger.Error(ctx, "Agent finished without any STOP reason", domain.StreamEndWithoutFinishReason.MetricName(ctx), nil, nil)

			if assistantMsg.Content == "" {
				select {
				case <-ctx.Done():
					return
				case ch <- domain.StreamChunk{SessionId: agentRequest.SessionId, Data: "Sorry, something went wrong. Please try again."}:
				}
			}
			return

		NextTurn:
			continue
		}
	}()

	return ch, nil
}

// fallbackMessage returns a user-readable message for non-"stop" LLM finish reasons.
func (a *Agent) fallbackMessage(finishReason string) string {
	switch finishReason {
	case "length":
		return "My response was cut short due to length limits. Could you try a more specific question?"
	case "content_filter":
		return "I'm unable to respond to that due to content restrictions. Please rephrase your question."
	default:
		return "Sorry, something went wrong while generating a response. Please try again."
	}
}

func (a *Agent) recreateSession(
	ctx context.Context,
	agentRequest domain.Request,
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
	agentRequest domain.Request,
	assistantMsg llm.Message,
	messages []llm.Message,
) []llm.Message {
	g, groupCtx := errgroup.WithContext(ctx)
	var mu sync.Mutex
	newMessages := make([]llm.Message, 0)

	for _, tc := range assistantMsg.ToolCalls {
		tc := tc // shadow loop variable
		g.Go(func() error {
			tool, found := a.toolRegistry.Get(tc.Function.Name)
			if !found {
				mu.Lock()
				newMessages = append(newMessages, llm.Message{
					Role:       "tool",
					ToolCallID: tc.Id,
					Content:    fmt.Sprintf("Tool %q not found.", tc.Function.Name),
					Name:       tc.Function.Name,
				})
				mu.Unlock()
				return nil
			}

			if err := ValidateToolArguments(tool, tc.Function.Arguments); err != nil {
				mu.Lock()
				newMessages = append(newMessages, llm.Message{
					Role:       "tool",
					ToolCallID: tc.Id,
					Content:    fmt.Sprintf("Invalid arguments for tool %q: %v. Please fix the arguments to match the tool schema and try again.", tc.Function.Name, err),
					Name:       tc.Function.Name,
				})
				mu.Unlock()
				return nil
			}

			logger.Info(groupCtx, "Calling tool: "+tool.Name(), tc.Function.Arguments, nil)
			result, err := tool.Run(groupCtx, tc.Function.Arguments)
			if err != nil {
				result = fmt.Sprintf("Tool error: %v", err)
			}
			logger.Info(groupCtx, "Tool execution completed: "+tool.Name(), nil, result)

			toolResult := llm.Message{
				Role:       "tool",
				ToolCallID: tc.Id,
				Content:    "Tool result: " + result,
				Name:       tc.Function.Name,
			}

			mu.Lock()
			newMessages = append(newMessages, toolResult)
			mu.Unlock()
			return nil
		})
	}

	if err := g.Wait(); err != nil {
		logger.Error(ctx, "tool execution group failed", "", err.Error(), nil)
	}

	return append(messages, newMessages...)
}

func (a *Agent) getOldSession(ctx context.Context, agentRequest domain.Request) []llm.Message {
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
	if summary == "" {
		// If failed, then return the original and wait for next turn
		return filtered
	}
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
