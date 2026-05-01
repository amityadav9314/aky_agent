package app

import (
	"github.com/aky/aky_agent/internal/agent"
	"github.com/aky/aky_agent/internal/agent/tools"
	"github.com/aky/aky_agent/internal/http/handler"
)

type App struct {
	AgentHandler *handler.AgentHandler
}

func New() *App {
	// agent
	llm := agent.NewGemmaLLM()
	timeTool := &tools.TimeTool{}

	a := agent.NewAgent(llm, []agent.Tool{
		timeTool,
	})

	// handler
	agentHandler := handler.NewAgentHandler(a)

	return &App{
		AgentHandler: agentHandler,
	}
}
