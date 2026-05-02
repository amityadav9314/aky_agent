package app

import (
	"os"

	"github.com/aky/aky_agent/internal/agent"
	"github.com/aky/aky_agent/internal/agent/llm"
	"github.com/aky/aky_agent/internal/agent/tools"
	"github.com/aky/aky_agent/internal/http/handler"
)

type App struct {
	AgentHandler *handler.AgentHandler
}

func New() *App {
	activeLLM := os.Getenv("LLM_ACTIVE")
	var model agent.LLM
	if activeLLM == "groq" {
		model = llm.NewGroqLLM()
	} else {
		model = llm.NewGemmaLLM()
	}

	timeTool := &tools.TimeTool{}
	internetSearchTool := &tools.InternetSearchTool{}

	// agent
	a := agent.NewAgent(model, []agent.Tool{
		timeTool, internetSearchTool,
	})

	// handler
	agentHandler := handler.NewAgentHandler(a)

	return &App{
		AgentHandler: agentHandler,
	}
}
