package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/aky/aky_agent/internal/agent"
	"github.com/aky/aky_agent/internal/agent/llm"
)

type Operation string

const (
	ADD    Operation = "ADD"
	DELETE Operation = "DELETE"
	UPDATE Operation = "UPDATE"
)

type memoryRequest struct {
	Operation Operation `json:"operation"`
	Memory    string    `json:"memory"`
}

type MemoryTool struct {
	memory agent.Memory
}

func NewMemoryTool(memory agent.Memory) *MemoryTool {
	return &MemoryTool{
		memory: memory,
	}
}

func (t *MemoryTool) Name() string {
	return "memory"
}

func (t *MemoryTool) Run(ctx context.Context, input string) (string, error) {
	var req memoryRequest
	if err := json.Unmarshal([]byte(input), &req); err != nil {
		return "INVALID input by LLM, retry", err
	}

	userID, ok := ctx.Value(agent.UserIDKey).(string)
	if !ok || userID == "" {
		return "", fmt.Errorf("memory tool: userId not found in context")
	}

	switch req.Operation {
	case ADD:
		if err := t.memory.Add(userID, req.Memory); err != nil {
			return "", err
		}
		return "Memory saved.", nil
	case DELETE:
		if err := t.memory.Delete(userID, req.Memory); err != nil {
			return "", err
		}
		return "Memory deleted.", nil
	case UPDATE:
		if err := t.memory.Update(userID, req.Memory); err != nil {
			return "", err
		}
		return "Memory updated.", nil
	default:
		return "", fmt.Errorf("unknown operation: %s", req.Operation)
	}
}

func (t *MemoryTool) ToolDefinition() llm.Tool {
	return llm.Tool{
		Type: "function",
		Function: llm.FunctionDescription{
			Name:        "memory",
			Description: "Save, update, or delete a fact about the user in long-term memory. Use when the user says 'remember this', 'dont forget', shares a personal preference, or tells you something about themselves. Do NOT use this tool to retrieve memories — they are already provided in the system prompt.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"operation": map[string]any{
						"type":        "string",
						"enum":        []string{"ADD", "DELETE", "UPDATE"},
						"description": "The operation to perform on user memory",
					},
					"memory": map[string]any{
						"type":        "string",
						"description": "A concise fact or preference about the user, e.g. 'User prefers dark mode' or 'User is learning Golang'",
					},
				},
				"required": []string{"operation", "memory"},
			},
		},
	}
}
