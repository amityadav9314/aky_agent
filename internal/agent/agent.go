package agent

import (
	"strings"

	"github.com/gin-gonic/gin"
)

type Agent struct {
	llm   LLM
	tools map[string]Tool
}

func NewAgent(llm LLM, tools []Tool) *Agent {
	tm := make(map[string]Tool)
	for _, t := range tools {
		tm[t.Name()] = t
	}

	return &Agent{
		llm:   llm,
		tools: tm,
	}
}

func (agent *Agent) Run(c *gin.Context, input string) (string, error) {
	prompt := input

	for i := 0; i < 5; i++ {
		out, err := agent.llm.Complete(c, prompt, agent.toolPrompt())
		if err != nil {
			return "", err
		}

		// check FINAL
		if strings.HasPrefix(out, "FINAL:") {
			return strings.TrimPrefix(out, "FINAL:"), nil
		}

		// check ACTION
		if strings.Contains(out, "ACTION:") {
			toolName := extract(out, "ACTION:")
			toolInput := extract(out, "INPUT:")

			tool, ok := agent.tools[toolName]
			if !ok {
				return "", nil
			}

			result, _ := tool.Run(toolInput)

			prompt = prompt + "\nTOOL RESULT:\n" + result + "\nNow give FINAL answer."
			continue
		}
	}

	return "no answer", nil
}

func (agent *Agent) toolPrompt() string {
	res := "Available tools:\n"
	for _, tool := range agent.tools {
		res += tool.Name() + ": " + tool.Description() + "\n"
	}
	return res
}

func extract(text, key string) string {
	lines := strings.Split(text, "\n")
	for _, l := range lines {
		if strings.HasPrefix(l, key) {
			return strings.TrimSpace(strings.TrimPrefix(l, key))
		}
	}
	return ""
}
