package agent

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/aky/aky_agent/internal/agent/llm"
)

// Summarize return a summary of given list of turns of messages from a chat
func Summarize(ctx context.Context, messages []llm.Message, agent *Agent) (string, error) {

	stringifiedMsg, err := json.Marshal(messages)
	systemMsg := llm.Message{
		Role:    "system",
		Content: summaryPrompt + "\n" + string(stringifiedMsg),
	}
	messages = append([]llm.Message{systemMsg})

	res, err := agent.llm.Chat(ctx, messages, nil)

	if err != nil {
		return "", err
	}
	if len(res.Choices) > 0 {
		choices := res.Choices[0]
		summary := choices.Message.Content
		return summary, nil
	}
	return "", errors.New("LLM did not return any choices")
}
