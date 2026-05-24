package agent

import (
	"fmt"
	"sync"

	"github.com/aky/aky_agent/internal/agent/llm"
)

type ToolRegistry struct {
	mu    sync.RWMutex
	tools map[string]Tool
	defs  []llm.Tool
	dirty bool
}

func NewToolRegistry() *ToolRegistry {
	return &ToolRegistry{
		tools: make(map[string]Tool),
	}
}

func (r *ToolRegistry) RegisterTool(tool Tool) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	name := tool.Name()
	if _, exists := r.tools[name]; exists {
		return fmt.Errorf("tool %q already registered", name)
	}
	r.tools[name] = tool
	r.dirty = true
	return nil
}

func (r *ToolRegistry) UnregisterTool(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.tools, name)
	r.dirty = true
}

func (r *ToolRegistry) Get(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	return t, ok
}

// Definitions returns all registered tool definitions for the LLM.
func (r *ToolRegistry) Definitions() []llm.Tool {
	r.mu.RLock()
	if !r.dirty {
		defer r.mu.RUnlock()
		return r.defs
	}
	r.mu.RUnlock()

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.dirty {
		defs := make([]llm.Tool, 0, len(r.tools))
		for _, t := range r.tools {
			defs = append(defs, t.ToolDefinition())
		}
		r.defs = defs
		r.dirty = false
	}
	return r.defs
}
