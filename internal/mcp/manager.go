package mcp

import (
	"context"
	"fmt"
	"sync"

	"github.com/aky/aky_agent/internal/agent"
)

// MCPManager coordinates active MCP servers and manages tool registration in the agent.
type MCPManager struct {
	registry *agent.ToolRegistry

	mu          sync.Mutex
	servers     map[string]Client
	serverTools map[string][]string
}

// NewManager creates a new instance of MCPManager.
func NewManager(registry *agent.ToolRegistry) *MCPManager {
	return &MCPManager{
		registry:    registry,
		servers:     make(map[string]Client),
		serverTools: make(map[string][]string),
	}
}

// RegisterServer starts an MCP server process, lists its tools, and adds them to the ToolRegistry.
func (m *MCPManager) RegisterServer(ctx context.Context, id string, client Client) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// 1. Check if server is already registered
	if _, exists := m.servers[id]; exists {
		return fmt.Errorf("mcp server %q is already registered", id)
	}

	// 2. Initialize and start the MCP Client
	if err := client.Start(ctx); err != nil {
		return fmt.Errorf("failed to start mcp client %q: %w", id, err)
	}

	// 3. Fetch tool list from the server
	toolsList, err := client.ListTools(ctx)
	if err != nil {
		client.Close()
		return fmt.Errorf("failed to list tools from mcp server %q: %w", id, err)
	}

	// 4. Register each tool in the agent's ToolRegistry
	registeredNames := make([]string, 0, len(toolsList))
	for _, toolDef := range toolsList {
		mcpTool := NewMCPTool(client, toolDef)
		if err := m.registry.RegisterTool(mcpTool); err != nil {
			// Clean up already registered tools of this server on failure
			for _, name := range registeredNames {
				m.registry.UnregisterTool(name)
			}
			client.Close()
			return fmt.Errorf("failed to register tool %q: %w", toolDef.Name, err)
		}
		registeredNames = append(registeredNames, toolDef.Name)
	}

	// 5. Store client and tool list mappings
	m.servers[id] = client
	m.serverTools[id] = registeredNames

	return nil
}

// UnregisterServer stops the MCP server process and removes its tools from the ToolRegistry.
func (m *MCPManager) UnregisterServer(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// 1. Check if server exists
	client, exists := m.servers[id]
	if !exists {
		return fmt.Errorf("mcp server %q not found", id)
	}

	// 2. Remove all its tools from the agent's ToolRegistry
	toolNames := m.serverTools[id]
	for _, name := range toolNames {
		m.registry.UnregisterTool(name)
	}

	// 3. Gracefully stop the client process
	if err := client.Close(); err != nil {
		return fmt.Errorf("failed to cleanly close client %q: %w", id, err)
	}

	// 4. Delete mappings
	delete(m.servers, id)
	delete(m.serverTools, id)

	return nil
}

// CloseAll stops all active MCP servers (useful on shutdown).
func (m *MCPManager) CloseAll() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for id, client := range m.servers {
		toolNames := m.serverTools[id]
		for _, name := range toolNames {
			m.registry.UnregisterTool(name)
		}
		client.Close()
		delete(m.servers, id)
		delete(m.serverTools, id)
	}
}
