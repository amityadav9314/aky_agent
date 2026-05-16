package app

import (
	"log"

	"github.com/aky/aky_agent/internal/agent"
	"github.com/aky/aky_agent/internal/agent/llm"
	"github.com/aky/aky_agent/internal/agent/memory"
	"github.com/aky/aky_agent/internal/agent/session"
	"github.com/aky/aky_agent/internal/agent/tools"
	grpcHandler "github.com/aky/aky_agent/internal/api/grpc/handler"
	httpHandler "github.com/aky/aky_agent/internal/api/http/handler"
	"github.com/aky/aky_agent/internal/config"
	"github.com/aky/aky_agent/internal/service"
	"github.com/aky/aky_agent/pkg/internetsearch/tavily"
)

type App struct {
	Config           *config.Config
	HTTPAgentHandler *httpHandler.AgentHandler
	GRPCAgentHandler *grpcHandler.AgentHandler
}

func New(cfg *config.Config) *App {
	model := newLLM(cfg)

	// Memory
	mem, err := memory.NewFileMemory(cfg.Memory)
	if err != nil {
		log.Fatalf("failed to init memory: %v", err)
	}

	// Tools
	tavilyClient := tavily.NewClient(cfg.Tavily.APIKey)
	registry := agent.NewToolRegistry()
	_ = registry.RegisterTool(&tools.TimeTool{})
	_ = registry.RegisterTool(tools.NewInternetSearchTool(tavilyClient))
	_ = registry.RegisterTool(tools.NewMemoryTool(mem))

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
	}
}

func newLLM(cfg *config.Config) agent.LLM {
	switch cfg.LLM.Active {
	case "groq":
		return llm.NewGroqLLM(cfg.LLM.URL, cfg.LLM.APIKey, cfg.LLM.Model)
	default:
		return llm.NewGemmaLLM(cfg.LLM.URL, cfg.LLM.APIKey, cfg.LLM.Model)
	}
}
