package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/aky/aky_agent/internal/agent/llm"
	"github.com/aky/aky_agent/internal/domain"
)

type fakeTool struct {
	def    llm.Tool
	ran    bool
	lastIn string
	runErr error
	runOut string
}

func (f *fakeTool) Name() string { return f.def.Function.Name }
func (f *fakeTool) ToolDefinition() llm.Tool {
	return f.def
}
func (f *fakeTool) Run(_ context.Context, input string) (string, error) {
	f.ran = true
	f.lastIn = input
	return f.runOut, f.runErr
}

func fileLikeTool() *fakeTool {
	return &fakeTool{def: llm.Tool{
		Type: "function",
		Function: llm.FunctionDescription{
			Name:        "file_manager",
			Description: "test",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action": map[string]any{
						"type": "string",
						"enum": []string{"create", "write", "append", "read", "delete"},
					},
					"path":    map[string]any{"type": "string"},
					"content": map[string]any{"type": "string"},
				},
				"required": []string{"action", "path"},
			},
		},
	}, runOut: "ok"}
}

func TestValidateToolArguments_Valid(t *testing.T) {
	tool := fileLikeTool()
	for _, args := range []string{
		`{"action":"read","path":"a.go"}`,
		`{"action":"write","path":"a.go","content":"hi"}`,
		`{"action":"read","path":"a.go","extra":"allowed when additionalProperties unset"}`,
	} {
		if err := ValidateToolArguments(tool, args); err != nil {
			t.Errorf("args %s: unexpected error: %v", args, err)
		}
	}
}

func TestValidateToolArguments_EmptyArgsNoRequired(t *testing.T) {
	tool := &fakeTool{def: llm.Tool{
		Type: "function",
		Function: llm.FunctionDescription{
			Name: "time",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
				"required":   []string{},
			},
		},
	}}
	if err := ValidateToolArguments(tool, ""); err != nil {
		t.Errorf("empty args for no-required tool: %v", err)
	}
	if err := ValidateToolArguments(tool, "{}"); err != nil {
		t.Errorf("empty object: %v", err)
	}
}

func TestValidateToolArguments_Invalid(t *testing.T) {
	tool := fileLikeTool()
	cases := []struct {
		name string
		args string
		want string
	}{
		{"not JSON", `{"action":`, "not valid JSON"},
		{"trailing data", `{"action":"read","path":"a.go"} {"x":1}`, "single JSON object"},
		{"array not object", `["read","a.go"]`, "cannot unmarshal"},
		{"null", `null`, "got null"},
		{"missing required path", `{"action":"read"}`, `missing required parameter "path"`},
		{"wrong type for path", `{"action":"read","path":42}`, `$.path: expected type "string", got number`},
		{"enum violation", `{"action":"explode","path":"a.go"}`, `not one of`},
		{"wrong type for action", `{"action":1,"path":"a.go"}`, `$.action: expected type "string"`},
		{"empty args with required", ``, `missing required parameter`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateToolArguments(tool, tc.args)
			if err == nil {
				t.Fatalf("args %s: expected error, got nil", tc.args)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("args %s: error %q does not contain %q", tc.args, err.Error(), tc.want)
			}
		})
	}
}

func TestValidateToolArguments_NestedAndArrays(t *testing.T) {
	tool := &fakeTool{def: llm.Tool{
		Type: "function",
		Function: llm.FunctionDescription{
			Name: "db",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"args": map[string]any{
						"type":  "array",
						"items": map[string]any{"type": "string"},
					},
					"params": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"sql": map[string]any{"type": "string"},
						},
						"required": []string{"sql"},
					},
					"count": map[string]any{"type": "integer", "minimum": 1, "maximum": 10},
				},
				"required": []string{"args", "params"},
			},
		},
	}}
	if err := ValidateToolArguments(tool, `{"args":["-la"],"params":{"sql":"SELECT 1"},"count":3}`); err != nil {
		t.Errorf("valid nested: %v", err)
	}
	invalid := []struct{ args, want string }{
		{`{"args":[42],"params":{"sql":"SELECT 1"}}`, `$.args[0]: expected type "string"`},
		{`{"args":[],"params":{}}`, `$.params: missing required parameter "sql"`},
		{`{"args":[],"params":{"sql":"SELECT 1"},"count":0}`, `below minimum`},
		{`{"args":[],"params":{"sql":"SELECT 1"},"count":11}`, `exceeds maximum`},
		{`{"args":[],"params":{"sql":"SELECT 1"},"count":1.5}`, `expected type "integer"`},
	}
	for _, tc := range invalid {
		err := ValidateToolArguments(tool, tc.args)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("args %s: got %v, want error containing %q", tc.args, err, tc.want)
		}
	}
}

func TestValidateToolArguments_AdditionalPropertiesFalse(t *testing.T) {
	tool := &fakeTool{def: llm.Tool{
		Type: "function",
		Function: llm.FunctionDescription{
			Name: "strict",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string"},
				},
				"required":             []string{"query"},
				"additionalProperties": false,
			},
		},
	}}
	if err := ValidateToolArguments(tool, `{"query":"x"}`); err != nil {
		t.Errorf("valid: %v", err)
	}
	err := ValidateToolArguments(tool, `{"query":"x","bogus":1}`)
	if err == nil || !strings.Contains(err.Error(), `unexpected parameter "bogus"`) {
		t.Errorf("got %v, want unexpected parameter error", err)
	}
}

func TestProcessToolCall_InvalidArgumentsDoNotExecute(t *testing.T) {
	tool := fileLikeTool()
	reg := NewToolRegistry()
	if err := reg.RegisterTool(tool); err != nil {
		t.Fatal(err)
	}
	a := &Agent{toolRegistry: reg}

	msgs := a.processToolCall(context.Background(), domain.Request{UserId: "u1"}, llm.Message{
		Role: "assistant",
		ToolCalls: []llm.ToolCall{{
			Id:       "call-1",
			Function: llm.FunctionCall{Name: "file_manager", Arguments: `{"action":"read"}`}, // missing path
		}},
	}, nil)

	if tool.ran {
		t.Fatal("tool.Run must not be called when validation fails")
	}
	if len(msgs) != 1 || !strings.Contains(msgs[0].Content, `Invalid arguments for tool "file_manager"`) ||
		!strings.Contains(msgs[0].Content, `missing required parameter "path"`) {
		t.Fatalf("unexpected tool messages: %+v", msgs)
	}
	if msgs[0].ToolCallID != "call-1" {
		t.Errorf("tool message should carry the call id, got %q", msgs[0].ToolCallID)
	}
}

func TestProcessToolCall_ValidArgumentsExecute(t *testing.T) {
	tool := fileLikeTool()
	reg := NewToolRegistry()
	if err := reg.RegisterTool(tool); err != nil {
		t.Fatal(err)
	}
	a := &Agent{toolRegistry: reg}

	msgs := a.processToolCall(context.Background(), domain.Request{UserId: "u1"}, llm.Message{
		Role: "assistant",
		ToolCalls: []llm.ToolCall{{
			Id:       "call-2",
			Function: llm.FunctionCall{Name: "file_manager", Arguments: `{"action":"read","path":"a.go"}`},
		}},
	}, nil)

	if !tool.ran || tool.lastIn != `{"action":"read","path":"a.go"}` {
		t.Fatalf("tool should run with raw arguments, ran=%v lastIn=%q", tool.ran, tool.lastIn)
	}
	if len(msgs) != 1 || !strings.Contains(msgs[0].Content, "Tool result: ok") {
		t.Fatalf("unexpected tool messages: %+v", msgs)
	}
}
