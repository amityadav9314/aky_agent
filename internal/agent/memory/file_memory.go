package memory

import (
	"fmt"

	"github.com/aky/aky_agent/internal/agent"
	"github.com/aky/aky_agent/internal/config"
	"github.com/amityadav9314/aky-go-common/file"
)

type FileMemory struct {
	dir         string
	fileHandler *file.Handler
}

func NewFileMemory(c config.MemoryConfig) (*FileMemory, error) {
	var l file.Locker
	strategy := c.LockStrategy
	if strategy == config.LockStrategyPerFile {
		l = file.NewLockerPerFile()
	} else {
		l = file.NewLockerStriped()
	}
	fileHandler, err := file.NewFileHandler(c.Dir, l)
	if err != nil {
		return nil, fmt.Errorf("memory: failed to init file handler: %w", err)
	}
	return &FileMemory{
		dir:         c.Dir,
		fileHandler: fileHandler,
	}, nil
}

func (fm *FileMemory) fileName(userId string) (string, error) {
	return agent.SafeFileName(fm.dir, userId, ".md")
}

func (fm *FileMemory) Get(userId string) (string, error) {
	fileName, err := fm.fileName(userId)
	if err != nil {
		return "", fmt.Errorf("memory: %w", err)
	}
	data, err := fm.fileHandler.Read(fileName)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (fm *FileMemory) Add(userId string, newMemory string) error {
	fileName, err := fm.fileName(userId)
	if err != nil {
		return fmt.Errorf("memory: %w", err)
	}
	entry := "\n" + newMemory + "\n"
	return fm.fileHandler.Append(fileName, []byte(entry))
}

func (fm *FileMemory) Update(userId string, newMemory string) error {
	fileName, err := fm.fileName(userId)
	if err != nil {
		return fmt.Errorf("memory: %w", err)
	}
	entry := "\n- " + newMemory + "\n"
	return fm.fileHandler.Append(fileName, []byte(entry))
}

func (fm *FileMemory) Delete(userId string, newMemory string) error {
	fileName, err := fm.fileName(userId)
	if err != nil {
		return fmt.Errorf("memory: %w", err)
	}
	// For now, clearing isn't trivial (would need to parse and remove a specific line).
	// Appending a "DELETED" marker is a simple approach for the file-based backend.
	entry := "\n- [DELETED] " + newMemory + "\n"
	return fm.fileHandler.Append(fileName, []byte(entry))
}

func (fm *FileMemory) FullClean(userId string) error {
	fileName, err := fm.fileName(userId)
	if err != nil {
		return fmt.Errorf("memory: %w", err)
	}
	return fm.fileHandler.Clear(fileName)
}
