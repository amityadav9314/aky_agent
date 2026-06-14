package session

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"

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

func (s *FileSession) Set(ctx context.Context, sessionId string, msgs []llm.Message) error {
	if err := s.backup(ctx, sessionId); err != nil {
		return fmt.Errorf("session: backup failed: %w", err)
	}

	fileBytes, err := json.MarshalIndent(msgs, "", "  ")
	if err != nil {
		return fmt.Errorf("session: marshal error: %w", err)
	}

	if err := s.fileHandler.Write(s.fileName(sessionId), fileBytes); err != nil {
		logger.Info(ctx, "session: write failed, restoring backup", sessionId, err.Error())
		if restoreErr := s.restore(ctx, sessionId); restoreErr != nil {
			return fmt.Errorf("session: write failed AND restore failed: write=%w, restore=%v", err, restoreErr)
		}
		return fmt.Errorf("session: write failed (restored from backup): %w", err)
	}

	//s.deleteBackup(sessionId)
	return nil
}

func (s *FileSession) backupName(sessionId string) string {
	return s.fileName(sessionId) + ".backup"
}

func (s *FileSession) backup(ctx context.Context, sessionId string) error {
	fileName := s.fileName(sessionId)
	return s.fileHandler.Copy(fileName, s.dir, s.backupName(sessionId))
}

func (s *FileSession) restore(ctx context.Context, sessionId string) error {
	backupName := s.backupName(sessionId)
	backupData, err := s.fileHandler.Read(backupName)
	if err != nil {
		return fmt.Errorf("session: could not read backup: %w", err)
	}
	if err := s.fileHandler.Write(s.fileName(sessionId), backupData); err != nil {
		return fmt.Errorf("session: could not write restored data: %w", err)
	}
	return nil
}

func (s *FileSession) deleteBackup(sessionId string) {
	s.fileHandler.Delete(s.backupName(sessionId))
}
