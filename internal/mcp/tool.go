package mcp

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/aky/aky_agent/internal/agent/llm"
)

// MCPTool wraps an MCP client tool definition and implements the agent.Tool interface.
type MCPTool struct {
	client Client
	def    MCPToolDefinition
}

// NewMCPTool creates a new agent.Tool wrapper for an MCP tool.
func NewMCPTool(client Client, def MCPToolDefinition) *MCPTool {
	return &MCPTool{
		client: client,
		def:    def,
	}
}

// Name returns the tool's name.
func (t *MCPTool) Name() string {
	return t.def.Name
}

// ToolDefinition returns the schema definition required by the LLM.
func (t *MCPTool) ToolDefinition() llm.Tool {
	properties := t.def.InputSchema.Properties
	if properties == nil {
		properties = map[string]any{}
	}

	required := t.def.InputSchema.Required
	if required == nil {
		required = []string{}
	}

	return llm.Tool{
		Type: "function",
		Function: llm.FunctionDescription{
			Name:        t.def.Name,
			Description: t.def.Description,
			Parameters: map[string]any{
				"type":       t.def.InputSchema.Type,
				"properties": properties,
				"required":   required,
			},
		},
	}
}

// Run parses the agent's input JSON and invokes the tool on the external MCP server.
func (t *MCPTool) Run(ctx context.Context, input string) (string, error) {
	// 1. Unmarshal JSON string arguments from the agent into map[string]any
	var args map[string]any
	if input != "" && input != "{}" {
		if err := json.Unmarshal([]byte(input), &args); err != nil {
			return "", fmt.Errorf("failed to parse tool arguments: %w", err)
		}
	}

	// 2. Call the tool on the MCP server
	res, err := t.client.CallTool(ctx, t.def.Name, args)
	if err != nil {
		return "", err
	}

	// 3. Process the response content blocks
	if len(res.Content) == 0 {
		return "", nil
	}

	var resultText string
	for _, item := range res.Content {
		if item.Type == "text" {
			if resultText != "" {
				resultText += "\n"
			}
			resultText += item.Text
		}
	}

	return resultText, nil
}
