package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/aky/aky_agent/internal/agent/llm"
)

type FileRequest struct {
	Action  string `json:"action"`
	Path    string `json:"path"`
	Content string `json:"content"`
}

type FileTool struct {
	mu      sync.RWMutex
	BaseDir string
}

func NewFileTool(baseDir string) *FileTool {
	return &FileTool{BaseDir: baseDir}
}

func (ft *FileTool) Name() string {
	return "file_manager"
}

func (ft *FileTool) ToolDefinition() llm.Tool {
	return llm.Tool{
		Type: "function",
		Function: llm.FunctionDescription{
			Name:        "file_manager",
			Description: "Manage files within the workspace sandbox. Supported actions: 'create', 'write', 'append', 'read', 'delete'. Always uses absolute/relative path sanitization.\n\nHOW TO RUN ACTIONS:\n- Set 'action' to one of: 'create', 'write', 'append', 'read', 'delete'.\n- Set 'path' to the relative file path from the project root (e.g., 'internal/agent/agent.go').\n- For 'write' and 'append' actions, provide the payload in 'content'.\n- Examples:\n  * To read a file: action='read', path='internal/agent/agent.go'\n  * To write content to a file: action='write', path='config.json', content='{\"port\": 80}'\n  * To create an empty file: action='create', path='new_file.go'\n  * To append content: action='append', path='notes.txt', content='new note'\n\nHOW NOT TO RUN ACTIONS:\n- DO NOT use paths trying to traverse outside the workspace sandbox (e.g. NEVER use path='/etc/passwd' or path='../../etc/passwd').\n- DO NOT pass 'content' for 'read', 'create', or 'delete' actions.\n- DO NOT specify invalid actions other than 'create', 'write', 'append', 'read', 'delete'. After you have done with your changes, run command `make build` and `make test` to check if your written or changed code is good or not.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action": map[string]any{
						"type":        "string",
						"description": "The file operation to perform.",
						"enum":        []string{"create", "write", "append", "read", "delete"},
					},
					"path": map[string]any{
						"type":        "string",
						"description": "Relative path to the file inside the project directory (e.g. 'internal/app/app.go').",
					},
					"content": map[string]any{
						"type":        "string",
						"description": "Content to write or append to the file. Required for 'write' and 'append' actions.",
					},
				},
				"required": []string{"action", "path"},
			},
		},
	}
}

func (ft *FileTool) Run(ctx context.Context, input string) (string, error) {
	var req FileRequest
	if err := json.Unmarshal([]byte(input), &req); err != nil {
		return fmt.Sprintf("Error: invalid arguments: %v", err), nil
	}

	// 1. SECURITY: Sanitize and Validate the path (The Sandbox Guard with Symlink protection)
	safePath, err := ft.getSafePath(req.Path)
	if err != nil {
		return fmt.Sprintf("Error: security check failed: %v", err), nil
	}

	// 2. Execute the requested action
	switch strings.ToLower(req.Action) {
	case "create":
		res, err := ft.createFile(safePath)
		if err != nil {
			return fmt.Sprintf("Error: failed to create file: %v", err), nil
		}
		return res, nil
	case "write":
		res, err := ft.writeFile(safePath, req.Content)
		if err != nil {
			return fmt.Sprintf("Error: failed to write file: %v", err), nil
		}
		return res, nil
	case "append":
		res, err := ft.appendFile(safePath, req.Content)
		if err != nil {
			return fmt.Sprintf("Error: failed to append file: %v", err), nil
		}
		return res, nil
	case "read":
		res, err := ft.readFile(safePath)
		if err != nil {
			return fmt.Sprintf("Error: failed to read file: %v", err), nil
		}
		return res, nil
	case "delete":
		res, err := ft.deleteFile(safePath)
		if err != nil {
			return fmt.Sprintf("Error: failed to delete file: %v", err), nil
		}
		return res, nil
	default:
		return fmt.Sprintf("Error: unknown action: %s", req.Action), nil
	}
}

// getSafePath ensures the agent cannot escape the BaseDir (Prevents directory traversal and symlink bypasses)
func (ft *FileTool) getSafePath(userPath string) (string, error) {
	// 1. Resolve base directory symlinks
	resolvedBase, err := filepath.EvalSymlinks(ft.BaseDir)
	if err != nil {
		resolvedBase = filepath.Clean(ft.BaseDir)
	}
	resolvedBase, err = filepath.Abs(resolvedBase)
	if err != nil {
		return "", err
	}

	// 2. Resolve relative target path
	cleanPath := filepath.Clean(userPath)
	finalPath := filepath.Join(resolvedBase, cleanPath)

	// 3. Resolve symlinks of the target path (or its parent directory if the path does not exist yet)
	var evalPath string
	if _, err := os.Stat(finalPath); err == nil {
		evalPath = finalPath
	} else {
		evalPath = filepath.Dir(finalPath)
	}

	resolvedEvalPath, err := filepath.EvalSymlinks(evalPath)
	if err != nil {
		// Fallback to absolute clean path
		resolvedEvalPath = filepath.Clean(evalPath)
	}
	resolvedEvalPath, err = filepath.Abs(resolvedEvalPath)
	if err != nil {
		return "", err
	}

	// Check if the evaluated path lies within the resolvedBase sandbox
	rel, err := filepath.Rel(resolvedBase, resolvedEvalPath)
	if err != nil || strings.HasPrefix(rel, "..") || strings.HasPrefix(rel, "/") {
		return "", fmt.Errorf("access denied: path is outside the sandbox")
	}

	return finalPath, nil
}

// --- Implementation of individual actions ---
func (ft *FileTool) readFile(path string) (string, error) {
	ft.mu.RLock()
	defer ft.mu.RUnlock()

	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(content), nil
}

func (ft *FileTool) createFile(path string) (string, error) {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	// Ensure the directory exists
	err := os.MkdirAll(filepath.Dir(path), 0755)
	if err != nil {
		return "", err
	}
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return fmt.Sprintf("File created successfully at: %s", path), nil
}

func (ft *FileTool) writeFile(path string, content string) (string, error) {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	err := os.WriteFile(path, []byte(content), 0644)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("File written successfully: %s", path), nil
}

func (ft *FileTool) appendFile(path string, content string) (string, error) {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.WriteString(content + "\n"); err != nil {
		return "", err
	}
	return fmt.Sprintf("Content appended to: %s", path), nil
}

func (ft *FileTool) deleteFile(path string) (string, error) {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	//err := os.Remove(path)
	err := os.Rename(path, path+".deleted")
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("File deleted: %s", path), nil
}
