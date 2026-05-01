package llm

type requestBody struct {
	Model                string    `json:"model"`
	Messages             []message `json:"messages"`
	Temperature          float64   `json:"temperature"`
	MaxTokens            int       `json:"max_tokens,omitempty"`
	MaxCompletionsTokens int       `json:"max_completion_tokens,omitempty"`
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseBody struct {
	Choices []struct {
		Message message `json:"message"`
	} `json:"choices"`
}
