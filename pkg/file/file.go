package file

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/bytedance/gopkg/util/logger"
)

type Handler struct {
	BaseDir string
}

func NewFileHandler(baseDir string) (*Handler, error) {
	if baseDir == "" {
		return nil, errors.New("baseDir is empty")
	}
	logger.Infof("baseDir: %s", baseDir)

	err := os.MkdirAll(baseDir, 0755)
	if err != nil {
		return nil, err
	}

	return &Handler{
		BaseDir: baseDir,
	}, nil
}

func (f *Handler) Path(fileName string) string {
	path := filepath.Join(f.BaseDir, fileName)
	logger.Infof("path: %s", path)
	return path
}

func (f *Handler) Exists(fileName string) bool {
	_, err := os.Stat(f.Path(fileName))
	return err == nil
}

func (f *Handler) CreateIfNotExists(fileName string) error {
	path := f.Path(fileName)

	_, err := os.Stat(path)
	if err == nil {
		return nil
	}

	if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}

	return file.Close()
}

func (f *Handler) Write(fileName string, data []byte) error {
	path := f.Path(fileName)

	return os.WriteFile(path, data, 0644)
}

func (f *Handler) Append(fileName string, data []byte) error {
	path := f.Path(fileName)

	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer file.Close()

	_, err = file.Write(data)
	return err
}

func (f *Handler) Read(fileName string) ([]byte, error) {
	path := f.Path(fileName)
	logger.Infof("Reading file %s", path)

	return os.ReadFile(path)
}

func (f *Handler) Delete(fileName string) error {
	path := f.Path(fileName)

	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return err
}

func (f *Handler) Clear(fileName string) error {
	path := f.Path(fileName)

	file, err := os.OpenFile(
		path,
		os.O_TRUNC|os.O_WRONLY|os.O_CREATE,
		0644,
	)
	if err != nil {
		return err
	}

	return file.Close()
}
