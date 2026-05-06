package session

import (
	"context"
	"encoding/json"
	"path/filepath"

	"github.com/aky/aky_agent/internal/agent/llm"
	"github.com/aky/aky_agent/pkg/file"
	"github.com/bytedance/gopkg/util/logger"
)

type FileSession struct {
	dir         string
	fileHandler *file.Handler
}

func NewFileSession() *FileSession {
	dir := "data/session"
	fileHandler, _ := file.NewFileHandler(dir)
	return &FileSession{
		dir:         dir,
		fileHandler: fileHandler,
	}
}

func (s *FileSession) fileName(sessionId string) string {
	return filepath.Clean(sessionId + ".json")
}

func (s *FileSession) Clear(ctx context.Context, sessionId string) error {
	fileName := s.fileName(sessionId)
	err := s.fileHandler.Clear(fileName)
	return err
}

func (s *FileSession) Get(ctx context.Context, sessionId string) []llm.Message {
	var messages []llm.Message
	fileName := s.fileName(sessionId)
	fileBytes, err := s.fileHandler.Read(fileName)
	if err != nil {
		// Empty messages []
		logger.Errorf("read file %s error: %v", fileName, err)
		return messages
	}

	err = json.Unmarshal(fileBytes, &messages)
	if err != nil {
		logger.Errorf("unmarshal bytes %s error: %v", fileName, err)
		return []llm.Message{}
	}

	return messages
}

func (s *FileSession) Set(ctx context.Context, sessionId string, msg llm.Message) error {
	var messages []llm.Message = s.Get(ctx, sessionId)

	messages = append(messages, msg)
	fileBytes, err := json.MarshalIndent(messages, "", "  ")
	if err != nil {
		logger.Errorf("marshal data.error: %v", err)
		return err
	}

	return s.fileHandler.Write(s.fileName(sessionId), fileBytes)
}

func (s *FileSession) SetMany(ctx context.Context, sessionId string, msg []llm.Message) error {
	for _, msg := range msg {
		s.Set(ctx, sessionId, msg)
	}
	return nil
}
