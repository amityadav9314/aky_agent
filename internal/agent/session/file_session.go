package session

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/aky/aky_agent/internal/agent/llm"
	"github.com/aky/aky_agent/internal/config"
	"github.com/aky/aky_agent/pkg/file"
	"github.com/aky/aky_agent/pkg/logger"
)

type FileSession struct {
	dir         string
	fileHandler *file.Handler
}

func NewFileSession(c config.SessionConfig) (*FileSession, error) {
	var l file.Locker
	strategy := c.LockStrategy
	if strategy == config.LockStrategyPerFile {
		l = file.NewLockerPerFile()
	} else {
		l = file.NewLockerStriped()
	}
	fileHandler, err := file.NewFileHandler(c.Dir, l)
	if err != nil {
		return nil, fmt.Errorf("session: failed to init file handler: %w", err)
	}
	return &FileSession{
		dir:         c.Dir,
		fileHandler: fileHandler,
	}, nil
}

func (s *FileSession) fileName(sessionId string) string {
	return filepath.Clean(sessionId + ".json")
}

func (s *FileSession) Clear(ctx context.Context, sessionId string) error {
	return s.fileHandler.Clear(s.fileName(sessionId))
}

func (s *FileSession) Get(ctx context.Context, sessionId string) []llm.Message {
	var messages []llm.Message
	fileName := s.fileName(sessionId)

	fileBytes, err := s.fileHandler.Read(fileName)
	if err != nil {
		logger.Info(ctx, "session: read file error", fileName, err.Error())
		return messages
	}

	if err := json.Unmarshal(fileBytes, &messages); err != nil {
		logger.Info(ctx, "session: unmarshal error", fileName, err.Error())
		return []llm.Message{}
	}

	return messages
}

func (s *FileSession) Set(ctx context.Context, sessionId string, msg llm.Message) error {
	messages := s.Get(ctx, sessionId)
	messages = append(messages, msg)

	fileBytes, err := json.MarshalIndent(messages, "", "  ")
	if err != nil {
		return fmt.Errorf("session: marshal error: %w", err)
	}

	return s.fileHandler.Write(s.fileName(sessionId), fileBytes)
}

func (s *FileSession) SetMany(ctx context.Context, sessionId string, msgs []llm.Message) error {
	if len(msgs) == 0 {
		return nil
	}

	fileBytes, err := json.MarshalIndent(msgs, "", "  ")
	if err != nil {
		return fmt.Errorf("session: marshal error: %w", err)
	}

	return s.fileHandler.Write(s.fileName(sessionId), fileBytes)
}
