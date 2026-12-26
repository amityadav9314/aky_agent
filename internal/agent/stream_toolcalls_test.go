package agent

import (
	"context"
	"errors"
	"testing"

	"github.com/aky/aky_agent/internal/agent/llm"
	"github.com/aky/aky_agent/internal/domain"
)

func intPtr(i int) *int { return &i }

func TestToolCallAccumulator_InterleavedDeltas(t *testing.T) {
	var acc toolCallAccumulator
	acc.apply(llm.ToolCall{Id: "c0", Type: "function", Index: intPtr(0), Function: llm.FunctionCall{Name: "alpha", Arguments: `{"q":"he`}})
	acc.apply(llm.ToolCall{Id: "c1", Type: "function", Index: intPtr(1), Function: llm.FunctionCall{Name: "beta", Arguments: `{"x":`}})
	acc.apply(llm.ToolCall{Index: intPtr(0), Function: llm.FunctionCall{Arguments: `llo"}`}})
	acc.apply(llm.ToolCall{Index: intPtr(1), Function: llm.FunctionCall{Arguments: `1}`}})

	calls := acc.calls()
	if len(calls) != 2 {
		t.Fatalf("expected 2 calls, got %d: %+v", len(calls), calls)
	}
	if calls[0].Id != "c0" || calls[0].Function.Name != "alpha" || calls[0].Function.Arguments != `{"q":"hello"}` {
		t.Errorf("call 0 wrong: %+v", calls[0])
	}
	if calls[1].Id != "c1" || calls[1].Function.Name != "beta" || calls[1].Function.Arguments != `{"x":1}` {
		t.Errorf("call 1 wrong: %+v", calls[1])
	}
}

func TestToolCallAccumulator_SparseIndicesSorted(t *testing.T) {
	var acc toolCallAccumulator
	acc.apply(llm.ToolCall{Id: "c3", Index: intPtr(3), Function: llm.FunctionCall{Name: "third"}})
	acc.apply(llm.ToolCall{Id: "c1", Index: intPtr(1), Function: llm.FunctionCall{Name: "first"}})

	calls := acc.calls()
	if len(calls) != 2 || calls[0].Id != "c1" || calls[1].Id != "c3" {
		t.Fatalf("expected ascending index order [c1 c3], got %+v", calls)
	}
}

func TestToolCallAccumulator_NilAndNegativeIndexFallback(t *testing.T) {
	// No index seen yet: nil delta lands on index 0.
	var acc toolCallAccumulator
	acc.apply(llm.ToolCall{Function: llm.FunctionCall{Name: "alpha", Arguments: "a"}})
	acc.apply(llm.ToolCall{Function: llm.FunctionCall{Arguments: "b"}})
	if calls := acc.calls(); len(calls) != 1 || calls[0].Function.Arguments != "ab" {
		t.Fatalf("nil-index fallback to 0 failed: %+v", calls)
	}

	// After an indexed delta, nil/negative deltas append to the most recent.
	var acc2 toolCallAccumulator
	acc2.apply(llm.ToolCall{Id: "c2", Index: intPtr(2), Function: llm.FunctionCall{Name: "beta", Arguments: "x"}})
	acc2.apply(llm.ToolCall{Function: llm.FunctionCall{Arguments: "y"}})
	acc2.apply(llm.ToolCall{Index: intPtr(-1), Function: llm.FunctionCall{Arguments: "z"}})
	if calls := acc2.calls(); len(calls) != 1 || calls[0].Function.Arguments != "xyz" {
		t.Fatalf("nil/negative fallback to most recent failed: %+v", calls)
	}
}

func TestToolCallAccumulator_IdentityFilledOnlyWhenEmpty(t *testing.T) {
	var acc toolCallAccumulator
	acc.apply(llm.ToolCall{Index: intPtr(0), Function: llm.FunctionCall{Arguments: "a"}})
	acc.apply(llm.ToolCall{Id: "c0", Type: "function", Index: intPtr(0), Function: llm.FunctionCall{Name: "alpha", Arguments: "b"}})
	acc.apply(llm.ToolCall{Id: "cX", Index: intPtr(0), Function: llm.FunctionCall{Name: "other"}})

	calls := acc.calls()
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %+v", calls)
	}
	if calls[0].Id != "c0" || calls[0].Type != "function" || calls[0].Function.Name != "alpha" || calls[0].Function.Arguments != "ab" {
		t.Errorf("identity should be first non-empty, got %+v", calls[0])
	}
}

func TestToolCallAccumulator_Empty(t *testing.T) {
	var acc toolCallAccumulator
	if got := acc.calls(); len(got) != 0 {
		t.Errorf("empty accumulator should return no calls, got %+v", got)
	}
}

// --- Stream() integration fakes ---

func streamChunk(finishReason string, delta llm.Message) *llm.StreamResponse {
	var resp llm.StreamResponse
	resp.Choices = append(resp.Choices, struct {
		Delta        llm.Message `json:"delta"`
		FinishReason string      `json:"finish_reason,omitempty"`
	}{Delta: delta, FinishReason: finishReason})
	return &resp
}

type scriptedLLM struct {
	streams [][]*llm.StreamResponse
	turn    int
}

func (s *scriptedLLM) Chat(context.Context, []llm.Message, []llm.Tool) (*llm.ResponseBody, error) {
	return nil, errors.New("Chat not used in Stream tests")
}

func (s *scriptedLLM) StreamChat(context.Context, []llm.Message, []llm.Tool) (<-chan *llm.StreamResponse, error) {
	ch := make(chan *llm.StreamResponse)
	go func() {
		defer close(ch)
		if s.turn >= len(s.streams) {
			ch <- streamChunk("stop", llm.Message{Role: "assistant", Content: "done"})
			return
		}
		for _, r := range s.streams[s.turn] {
			ch <- r
		}
		s.turn++
	}()
	return ch, nil
}

type recordingSession struct {
	last []llm.Message
}

func (s *recordingSession) Clear(context.Context, string) error { return nil }
func (s *recordingSession) Get(context.Context, string) []llm.Message {
	return nil
}
func (s *recordingSession) Set(_ context.Context, _ string, msgs []llm.Message) error {
	s.last = append([]llm.Message(nil), msgs...)
	return nil
}

type stubMemory struct{}

func (stubMemory) Get(string) (string, error)  { return "", nil }
func (stubMemory) Add(string, string) error    { return nil }
func (stubMemory) Update(string, string) error { return nil }
func (stubMemory) Delete(string, string) error { return nil }
func (stubMemory) FullClean(string) error      { return nil }

func TestStream_MultiToolCallDeltasMergedByIndex(t *testing.T) {
	alpha := &fakeTool{def: llm.Tool{
		Type: "function",
		Function: llm.FunctionDescription{
			Name: "alpha",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{"q": map[string]any{"type": "string"}},
				"required":   []string{"q"},
			},
		},
	}, runOut: "alpha-ok"}
	beta := &fakeTool{def: llm.Tool{
		Type: "function",
		Function: llm.FunctionDescription{
			Name: "beta",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{"x": map[string]any{"type": "integer"}},
				"required":   []string{"x"},
			},
		},
	}, runOut: "beta-ok"}

	reg := NewToolRegistry()
	if err := reg.RegisterTool(alpha); err != nil {
		t.Fatal(err)
	}
	if err := reg.RegisterTool(beta); err != nil {
		t.Fatal(err)
	}

	llmFake := &scriptedLLM{streams: [][]*llm.StreamResponse{
		{
			streamChunk("", llm.Message{ToolCalls: []llm.ToolCall{
				{Id: "c0", Type: "function", Index: intPtr(0), Function: llm.FunctionCall{Name: "alpha", Arguments: `{"q":"he`}},
			}}),
			streamChunk("", llm.Message{ToolCalls: []llm.ToolCall{
				{Id: "c1", Type: "function", Index: intPtr(1), Function: llm.FunctionCall{Name: "beta", Arguments: `{"x":`}},
			}}),
			streamChunk("", llm.Message{ToolCalls: []llm.ToolCall{
				{Index: intPtr(0), Function: llm.FunctionCall{Arguments: `llo"}`}},
			}}),
			streamChunk("", llm.Message{ToolCalls: []llm.ToolCall{
				{Index: intPtr(1), Function: llm.FunctionCall{Arguments: `1}`}},
			}}),
			streamChunk("tool_calls", llm.Message{}),
		},
		{
			streamChunk("stop", llm.Message{Role: "assistant", Content: "done"}),
		},
	}}

	session := &recordingSession{}
	a := &Agent{
		llm:          llmFake,
		toolRegistry: reg,
		session:      session,
		memory:       stubMemory{},
		cfg:          AgentConfig{MaxTries: 2, SummarizeAfter: 0},
	}

	ch, err := a.Stream(context.Background(), domain.Request{UserId: "u1", SessionId: "s1", Query: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	var gotData string
	for chunk := range ch {
		if s, ok := chunk.Data.(string); ok {
			gotData += s
		}
	}
	if gotData != "done" {
		t.Fatalf("expected final content %q, got %q", "done", gotData)
	}

	if !alpha.ran || alpha.lastIn != `{"q":"hello"}` {
		t.Errorf("alpha should run once with reassembled args, ran=%v lastIn=%q", alpha.ran, alpha.lastIn)
	}
	if !beta.ran || beta.lastIn != `{"x":1}` {
		t.Errorf("beta should run once with reassembled args, ran=%v lastIn=%q", beta.ran, beta.lastIn)
	}

	var assistantToolCalls []llm.ToolCall
	for _, m := range session.last {
		if m.Role == "assistant" && len(m.ToolCalls) > 0 {
			assistantToolCalls = m.ToolCalls
		}
	}
	if len(assistantToolCalls) != 2 ||
		assistantToolCalls[0].Id != "c0" || assistantToolCalls[0].Function.Name != "alpha" ||
		assistantToolCalls[1].Id != "c1" || assistantToolCalls[1].Function.Name != "beta" {
		t.Fatalf("persisted assistant message should list tool calls in index order [c0/alpha c1/beta], got %+v", assistantToolCalls)
	}
}
