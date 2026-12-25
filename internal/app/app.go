package app

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aky/aky_agent/internal/agent"
	"github.com/aky/aky_agent/internal/agent/llm"
	"github.com/aky/aky_agent/internal/agent/memory"
	"github.com/aky/aky_agent/internal/agent/session"
	"github.com/aky/aky_agent/internal/agent/tools"
	grpcHandler "github.com/aky/aky_agent/internal/api/grpc/handler"
	httpHandler "github.com/aky/aky_agent/internal/api/http/handler"
	"github.com/aky/aky_agent/internal/config"
	"github.com/aky/aky_agent/internal/mcp"
	"github.com/aky/aky_agent/internal/service"
	"github.com/amityadav9314/aky-go-common/internetsearch/tavily"
)

type App struct {
	Config           *config.Config
	HTTPAgentHandler *httpHandler.AgentHandler
	GRPCAgentHandler *grpcHandler.AgentHandler
	MCPManager       *mcp.MCPManager
	DatabaseTool     *tools.DatabaseTool
}

func (a *App) Close() error {
	if a.DatabaseTool != nil {
		return a.DatabaseTool.Close()
	}
	return nil
}

func New(cfg *config.Config) *App {
	model := newLLM(cfg)

	// Memory
	mem, err := memory.NewFileMemory(cfg.Memory)
	if err != nil {
		log.Fatalf("failed to init memory: %v", err)
	}

	// Registry
	registry := agent.NewToolRegistry()

	// MCP Manager
	mcpManager := mcp.NewManager(registry)

	// Tools configuration & registration
	dbTool := registerTools(cfg, registry, mcpManager, mem)

	// Session
	agentSession, err := session.NewFileSession(cfg.Session)
	if err != nil {
		log.Fatalf("failed to init session: %v", err)
	}

	// Agent
	a := agent.NewAgent(model, registry, agentSession, mem, agent.AgentConfig{
		MaxTries:       cfg.LLM.MaxTries,
		SummarizeAfter: cfg.Session.SummarizeAfter,
	})

	as := service.NewAgentService(a)

	// Handlers
	agentHTTPHandler := httpHandler.NewAgentHandler(as)
	agentGRPCHandler := grpcHandler.NewAgentHandler(as)

	return &App{
		Config:           cfg,
		HTTPAgentHandler: agentHTTPHandler,
		GRPCAgentHandler: agentGRPCHandler,
		MCPManager:       mcpManager,
		DatabaseTool:     dbTool,
	}
}

func registerTools(cfg *config.Config, registry *agent.ToolRegistry, mcpManager *mcp.MCPManager, mem agent.Memory) *tools.DatabaseTool {
	tavilyClient := tavily.NewClient(cfg.Tavily.APIKey)
	_ = registry.RegisterTool(&tools.TimeTool{})
	_ = registry.RegisterTool(tools.NewMemoryTool(mem))
	_ = registry.RegisterTool(tools.NewShellTool())

	// Resolve the project root dynamically
	projectRoot, err := os.Getwd()
	if err != nil {
		panic("failed to get the current working directory")
	}
	fileTool := tools.NewFileTool(projectRoot)
	_ = registry.RegisterTool(fileTool)

	// Register Database Tool
	dbPath := filepath.Join(projectRoot, "database.sqlite")
	dbTool := tools.NewDatabaseTool(dbPath)
	_ = registry.RegisterTool(dbTool)

	//registerFileSystemTool(mcpManager)
	var hasTavilyMCP bool
	hasTavilyMCP = registerEnvMentionedMCP(cfg, mcpManager, hasTavilyMCP)

	// Fallback to local internet search tool if no Tavily MCP server was registered
	if !hasTavilyMCP && cfg.Tavily.APIKey != "" {
		log.Println("No Tavily MCP server active. Registering local internet search tool...")
		_ = registry.RegisterTool(tools.NewInternetSearchTool(tavilyClient))
	}

	return dbTool
}

// Register all configured MCP servers dynamically
func registerEnvMentionedMCP(cfg *config.Config, mcpManager *mcp.MCPManager, hasTavilyMCP bool) bool {
	for i, mcpConfig := range cfg.MPCServers {
		log.Printf("MCP server URL detected: %s. Attempting to register via HTTP/SSE...", mcpConfig.URL)
		sseClient := mcp.NewSSEClient(mcpConfig.URL)
		if mcpConfig.Token != "" {
			sseClient.SetHeader("Authorization", "Bearer "+mcpConfig.Token)
		}

		// Attempt registration in a fast timeout context
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		serverID := fmt.Sprintf("mcp-%d", i)
		if err := mcpManager.RegisterServer(ctx, serverID, sseClient); err != nil {
			log.Printf("Warning: failed to register MCP server at %s: %v", mcpConfig.URL, err)
		} else {
			log.Printf("MCP server at %s registered successfully!", mcpConfig.URL)
			if strings.Contains(strings.ToLower(mcpConfig.URL), "tavily") {
				hasTavilyMCP = true
			}
		}
		cancel()
	}
	return hasTavilyMCP
}

// 1. Register the local Filesystem MCP Server via Stdio
func registerFileSystemTool(mcpManager *mcp.MCPManager) {
	log.Println("Registering local Filesystem MCP Server via Stdio...")

	// We run 'npx -y @modelcontextprotocol/server-filesystem <allowed-path>'
	fsClient := mcp.NewStdioClient("/home/aky/.nvm/versions/node/v24.11.1/bin/npx", []string{
		"-y",
		"@modelcontextprotocol/server-filesystem",
		"/home/aky/GolandProjects/aky_agent", // Absolute path to your project folder
	})
	fsCtx, fsCancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := mcpManager.RegisterServer(fsCtx, "local-fs", fsClient); err != nil {
		log.Printf("Warning: failed to register Filesystem MCP: %v", err)
	} else {
		log.Println("Filesystem MCP server registered successfully!")
	}
	fsCancel()
}

func newLLM(cfg *config.Config) agent.LLM {
	switch cfg.LLM.Active {
	case "groq":
		return llm.NewGroqLLM(cfg.LLM.URL, cfg.LLM.APIKey, cfg.LLM.Model)
	default:
		return llm.NewGemmaLLM(cfg.LLM.URL, cfg.LLM.APIKey, cfg.LLM.Model)
	}
}
