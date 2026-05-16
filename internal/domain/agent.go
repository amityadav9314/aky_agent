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

type StreamChunk struct {
	SessionId  string `json:"sessionId"`
	Data       any    `json:"data"`
	IsThinking bool   `json:"isThinking"`
}
