package tools

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestShellTool_Run_CleanupArgs(t *testing.T) {
	tool := NewShellTool()
	ctx := context.Background()

	// Capture current directory to restore later
	origWd, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get current working directory: %v", err)
	}

	// 1. Test "cd" with args matching command: {"command": "cd", "args": ["cd", "."]}
	// If the cleanup works, it will strip "cd" and resolve to ".", which should succeed.
	input := `{"command": "cd", "args": ["cd", "."]}`
	res, err := tool.Run(ctx, input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res, "Changed directory to") {
		t.Errorf("expected directory change success, got output: %q", res)
	}

	// 2. Test "cd" with args not matching command but a valid sub-dir/relative path: {"command": "cd", "args": ["."]}
	inputNormal := `{"command": "cd", "args": ["."]}`
	res, err = tool.Run(ctx, inputNormal)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res, "Changed directory to") {
		t.Errorf("expected directory change success, got output: %q", res)
	}

	// 3. Test "cd" with nonexistent directory to verify it fails correctly
	inputInvalid := `{"command": "cd", "args": ["nonexistent_directory_xyz"]}`
	res, err = tool.Run(ctx, inputInvalid)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res, "Error: directory") {
		t.Errorf("expected directory not exist error, got output: %q", res)
	}

	// Restore original working dir in tool state just in case
	tool.workingDir = origWd
}
