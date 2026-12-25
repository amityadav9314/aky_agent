package agent

import (
	"fmt"
	"path/filepath"
	"strings"
)

// SafeFileName validates an identifier and returns a safe file name (id + ext)
// guaranteed to reside directly inside baseDir without path traversal or symlink escape.
func SafeFileName(baseDir, id, ext string) (string, error) {
	if strings.TrimSpace(id) == "" {
		return "", fmt.Errorf("invalid identifier: must not be empty")
	}
	if strings.ContainsRune(id, 0) {
		return "", fmt.Errorf("invalid identifier: contains null byte")
	}
	if id == "." || id == ".." || strings.Contains(id, "..") {
		return "", fmt.Errorf("invalid identifier: path traversal not allowed")
	}
	if strings.ContainsAny(id, `/\`) || filepath.VolumeName(id) != "" {
		return "", fmt.Errorf("invalid identifier: path separators not allowed")
	}

	fileName := id + ext
	if filepath.Base(fileName) != fileName || filepath.Clean(fileName) != fileName {
		return "", fmt.Errorf("invalid identifier: unsafe file name")
	}

	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", fmt.Errorf("failed to resolve base directory: %w", err)
	}
	resolvedBase := absBase
	if evalBase, err := filepath.EvalSymlinks(absBase); err == nil {
		resolvedBase = evalBase
	}

	targetPath := filepath.Join(resolvedBase, fileName)
	rel, err := filepath.Rel(resolvedBase, targetPath)
	if err != nil || rel != fileName {
		return "", fmt.Errorf("invalid identifier: path escapes base directory")
	}

	// If the target already exists (e.g. as a symlink), ensure it still resolves inside baseDir.
	if evalTarget, err := filepath.EvalSymlinks(targetPath); err == nil {
		evalRel, err := filepath.Rel(resolvedBase, evalTarget)
		if err != nil || evalRel == ".." || strings.HasPrefix(evalRel, ".."+string(filepath.Separator)) || filepath.IsAbs(evalRel) {
			return "", fmt.Errorf("invalid identifier: symlink escapes base directory")
		}
	}

	return fileName, nil
}
