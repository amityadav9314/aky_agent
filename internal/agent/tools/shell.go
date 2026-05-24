package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/aky/aky_agent/internal/agent/llm"
)

// ShellTool enables safe, whitelisted command execution (ls, git, cd) within a stateful working directory.
type ShellTool struct {
	allowedCommands map[string]bool
	mu              sync.Mutex
	workingDir      string
}

// NewShellTool initializes a new ShellTool with the process's current working directory.
func NewShellTool() *ShellTool {
	wd, err := os.Getwd()
	if err != nil {
		wd = "."
	}
	return &ShellTool{
		allowedCommands: map[string]bool{
			"cd":     true,
			"ls":     true,
			"git":    true,
			"pwd":    true,
			"cat":    true,
			"make":   true,
			"go":     true,
			"python": true,
			"sed":    true,
			"awk":    true,
			"grep":   true,
			"rg":     true,
		},
		workingDir: wd,
	}
}

// Name returns the name of the tool as exposed to the agent.
func (t *ShellTool) Name() string {
	return "execute_linux_terminal_command"
}

// ToolDefinition returns the JSON-schema expected by LLM providers.
func (t *ShellTool) ToolDefinition() llm.Tool {
	return llm.Tool{
		Type: "function",
		Function: llm.FunctionDescription{
			Name:        "execute_linux_terminal_command",
			Description: "Run safe, whitelisted linux terminal/shell commands (pwd, ls, git, cd) within a stateful working directory. Always ask user the dir in which the commands must be run. This is very IMPORTANT.\n\nHOW TO RUN COMMANDS:\n- Set 'command' to the base command name (e.g., 'git', 'ls', 'cd', 'pwd').\n- Set 'args' to the list of arguments without including the base command name itself.\n- Examples:\n  * To run `ls -la`: command='ls', args=['-la']\n  * To run `git commit -m \"fix\"`: command='git', args=['commit', '-m', 'fix']\n  * To run `cd internal/agent`: command='cd', args=['internal/agent']\n  * To run `pwd`: command='pwd', args=[]\n\nHOW NOT TO RUN COMMANDS:\n- DO NOT include the base command name as the first element of 'args' (e.g. NEVER use command='cd', args=['cd', 'internal/agent'] or command='git', args=['git', 'status']).\n- DO NOT pass multiple commands or shell operators like '|', '&&', ';'.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"command": map[string]any{
						"type":        "string",
						"description": "The base command to run. Must be exactly 'go', 'python', 'sed', 'awk', 'grep', 'ripgrep', 'rg', 'make', 'cat', 'pwd', 'ls', 'git', or 'cd'.",
						"enum":        []string{"pwd", "ls", "git", "cd", "cat", "make", "go", "python", "sed", "awk", "grep", "rg"},
					},
					"args": map[string]any{
						"type":        "array",
						"description": "Arguments to pass to the base command. DO NOT include the base command name in this array. Examples: for 'ls -la' -> command='ls', args=['-la']; for 'git status' -> command='git', args=['status']; for 'cd internal' -> command='cd', args=['internal'].",
						"items": map[string]any{
							"type": "string",
						},
					},
				},
				"required": []string{"command", "args"},
			},
		},
	}
}

// Run executes the command or intercepts "cd" to update the working directory state.
func (t *ShellTool) Run(ctx context.Context, input string) (string, error) {
	var params struct {
		Command string   `json:"command"`
		Args    []string `json:"args"`
	}

	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("failed to parse shell arguments: %w", err)
	}

	cmdName := strings.TrimSpace(params.Command)
	if !t.allowedCommands[cmdName] {
		return fmt.Sprintf("Error: Command %q is not whitelisted. Only 'ls', 'git', and 'cd' are allowed.", cmdName), nil
	}

	// Clean up arguments: if the LLM passed the command name as the first argument, strip it out.
	if len(params.Args) > 0 && params.Args[0] == cmdName {
		params.Args = params.Args[1:]
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	// Special case: "cd" is stateful and handled inside the tool state instead of a subprocess
	if cmdName == "cd" {
		if len(params.Args) == 0 {
			return fmt.Sprintf("Current working directory: %s", t.workingDir), nil
		}
		targetDir := params.Args[0]

		var fullPath string
		if filepath.IsAbs(targetDir) {
			fullPath = targetDir
		} else {
			fullPath = filepath.Join(t.workingDir, targetDir)
		}

		info, err := os.Stat(fullPath)
		if err != nil {
			return fmt.Sprintf("Error: directory %q does not exist: %v", targetDir, err), nil
		}
		if !info.IsDir() {
			return fmt.Sprintf("Error: %q is not a directory", targetDir), nil
		}

		t.workingDir = filepath.Clean(fullPath)
		return fmt.Sprintf("Changed directory to: %s", t.workingDir), nil
	}

	// For other commands (ls, git), run as a subprocess in our stateful working directory
	cmd := exec.CommandContext(ctx, cmdName, params.Args...)
	cmd.Dir = t.workingDir

	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("Command failed with error: %v\nOutput: %s", err, string(output)), nil
	}

	return string(output), nil
}
