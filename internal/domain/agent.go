package domain

type Request struct {
	Query     string `json:"query"`
	SessionId string `json:"sessionId"`
	UserId    string `json:"userId"`
}

type Response struct {
	SessionId string  `json:"sessionId"`
	Data      any     `json:"data"`
	Errors    []Error `json:"errors"`
}

type TokenUsage struct {
	PromptTokens     int `json:"promptTokens"`
	CompletionTokens int `json:"completionTokens"`
	TotalTokens      int `json:"totalTokens"`
}

type StreamChunk struct {
	SessionId  string      `json:"sessionId"`
	Data       any         `json:"data"`
	IsThinking bool        `json:"isThinking"`
	Usage      *TokenUsage `json:"usage,omitempty"`
}
