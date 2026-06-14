package memory

import (
	"fmt"
	"path/filepath"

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

func (fm *FileMemory) fileName(userId string) string {
	return filepath.Clean(userId + ".md")
}

func (fm *FileMemory) Get(userId string) (string, error) {
	data, err := fm.fileHandler.Read(fm.fileName(userId))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (fm *FileMemory) Add(userId string, newMemory string) error {
	entry := "\n" + newMemory + "\n"
	return fm.fileHandler.Append(fm.fileName(userId), []byte(entry))
}

func (fm *FileMemory) Update(userId string, newMemory string) error {
	entry := "\n- " + newMemory + "\n"
	return fm.fileHandler.Append(fm.fileName(userId), []byte(entry))
}

func (fm *FileMemory) Delete(userId string, newMemory string) error {
	// For now, clearing isn't trivial (would need to parse and remove a specific line).
	// Appending a "DELETED" marker is a simple approach for the file-based backend.
	entry := "\n- [DELETED] " + newMemory + "\n"
	return fm.fileHandler.Append(fm.fileName(userId), []byte(entry))
}

func (fm *FileMemory) FullClean(userId string) error {
	return fm.fileHandler.Clear(fm.fileName(userId))
}
