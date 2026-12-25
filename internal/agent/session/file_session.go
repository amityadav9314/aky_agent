package session

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/aky/aky_agent/internal/agent"
	"github.com/aky/aky_agent/internal/agent/llm"
	"github.com/aky/aky_agent/internal/config"
	"github.com/amityadav9314/aky-go-common/file"
	"github.com/amityadav9314/aky-go-common/logger"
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

func (s *FileSession) fileName(sessionId string) (string, error) {
	return agent.SafeFileName(s.dir, sessionId, ".json")
}

func (s *FileSession) backupName(sessionId string) (string, error) {
	return agent.SafeFileName(s.dir, sessionId, ".json.backup")
}

func (s *FileSession) Clear(ctx context.Context, sessionId string) error {
	fileName, err := s.fileName(sessionId)
	if err != nil {
		return fmt.Errorf("session: %w", err)
	}
	return s.fileHandler.Clear(fileName)
}

func (s *FileSession) Get(ctx context.Context, sessionId string) []llm.Message {
	var messages []llm.Message
	fileName, err := s.fileName(sessionId)
	if err != nil {
		logger.Info(ctx, "session: invalid session id", sessionId, err.Error())
		return messages
	}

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

func (s *FileSession) Set(ctx context.Context, sessionId string, msgs []llm.Message) error {
	fileName, err := s.fileName(sessionId)
	if err != nil {
		return fmt.Errorf("session: %w", err)
	}

	backupName, err := s.backupName(sessionId)
	if err != nil {
		return fmt.Errorf("session: %w", err)
	}

	if err := s.backup(fileName, backupName); err != nil {
		return fmt.Errorf("session: backup failed: %w", err)
	}

	fileBytes, err := json.MarshalIndent(msgs, "", "  ")
	if err != nil {
		return fmt.Errorf("session: marshal error: %w", err)
	}

	if err := s.fileHandler.Write(fileName, fileBytes); err != nil {
		logger.Info(ctx, "session: write failed, restoring backup", sessionId, err.Error())
		if restoreErr := s.restore(fileName, backupName); restoreErr != nil {
			return fmt.Errorf("session: write failed AND restore failed: write=%w, restore=%v", err, restoreErr)
		}
		return fmt.Errorf("session: write failed (restored from backup): %w", err)
	}

	//s.deleteBackup(sessionId)
	return nil
}

func (s *FileSession) backup(fileName, backupName string) error {
	return s.fileHandler.Copy(fileName, s.dir, backupName)
}

func (s *FileSession) restore(fileName, backupName string) error {
	backupData, err := s.fileHandler.Read(backupName)
	if err != nil {
		return fmt.Errorf("session: could not read backup: %w", err)
	}
	if err := s.fileHandler.Write(fileName, backupData); err != nil {
		return fmt.Errorf("session: could not write restored data: %w", err)
	}
	return nil
}

func (s *FileSession) deleteBackup(sessionId string) {
	backupName, err := s.backupName(sessionId)
	if err != nil {
		return
	}
	s.fileHandler.Delete(backupName)
}
