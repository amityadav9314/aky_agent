package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestFileTool_BasicActions(t *testing.T) {
	// Create temporary sandbox directory inside current directory (workspace)
	tempDir, err := os.MkdirTemp("", "agent_sandbox_test_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	tool := NewFileTool(tempDir)
	ctx := context.Background()

	// 1. Create file
	createRes, err := tool.Run(ctx, `{"action": "create", "path": "nested/hello.txt"}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(createRes, "created successfully") {
		t.Errorf("expected creation success message, got: %q", createRes)
	}

	// 2. Write file
	writeRes, err := tool.Run(ctx, `{"action": "write", "path": "nested/hello.txt", "content": "hello world"}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(writeRes, "written successfully") {
		t.Errorf("expected write success message, got: %q", writeRes)
	}

	// 3. Read file
	readRes, err := tool.Run(ctx, `{"action": "read", "path": "nested/hello.txt"}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if readRes != "hello world" {
		t.Errorf("expected 'hello world', got: %q", readRes)
	}

	// 4. Append file
	appendRes, err := tool.Run(ctx, `{"action": "append", "path": "nested/hello.txt", "content": "again"}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(appendRes, "appended") {
		t.Errorf("expected append success message, got: %q", appendRes)
	}

	// 5. Read again (verify append added content with a newline)
	readRes2, err := tool.Run(ctx, `{"action": "read", "path": "nested/hello.txt"}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if readRes2 != "hello worldagain\n" {
		t.Errorf("expected 'hello worldagain\\n', got: %q", readRes2)
	}

	// 6. Delete file
	deleteRes, err := tool.Run(ctx, `{"action": "delete", "path": "nested/hello.txt"}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(deleteRes, "deleted") {
		t.Errorf("expected delete success message, got: %q", deleteRes)
	}
}

func TestFileTool_Sandboxing(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "agent_sandbox_test_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	tool := NewFileTool(tempDir)
	ctx := context.Background()

	// Try to traverse outside the sandbox
	res, err := tool.Run(ctx, `{"action": "create", "path": "../outside.txt"}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res, "security check failed") {
		t.Errorf("expected traversal escape to fail with security error, got: %q", res)
	}
}

func TestFileTool_SymlinkBypass(t *testing.T) {
	// Create a base sandbox directory
	sandboxDir, err := os.MkdirTemp("", "agent_sandbox_base_*")
	if err != nil {
		t.Fatalf("failed to create temp sandbox: %v", err)
	}
	defer os.RemoveAll(sandboxDir)

	// Create an outside directory
	outsideDir, err := os.MkdirTemp("", "agent_sandbox_outside_*")
	if err != nil {
		t.Fatalf("failed to create temp outside: %v", err)
	}
	defer os.RemoveAll(outsideDir)

	// Create a symlink inside the sandbox pointing to the outside directory
	symlinkPath := filepath.Join(sandboxDir, "ext_link")
	err = os.Symlink(outsideDir, symlinkPath)
	if err != nil {
		// If OS permissions do not allow symlink creation, skip the test
		t.Skip("skipping symlink test due to symlink creation restriction")
		return
	}

	tool := NewFileTool(sandboxDir)
	ctx := context.Background()

	// Attempting to write a file in the outside directory through the symlink
	// e.g. path="ext_link/secret.txt" should be blocked because the resolved target path
	// evaluates to outsideDir/secret.txt which is outside sandboxDir.
	res, err := tool.Run(ctx, `{"action": "write", "path": "ext_link/secret.txt", "content": "bypass"}`)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res, "security check failed") {
		t.Errorf("expected symlink escape attempt to be blocked, got result: %q", res)
	}
}

func TestFileTool_Concurrency(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "agent_sandbox_test_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	tool := NewFileTool(tempDir)
	ctx := context.Background()

	// Perform concurrent write and append operations to verify no panics/data races occur
	var wg sync.WaitGroup
	workers := 10
	wg.Add(workers)

	for i := 0; i < workers; i++ {
		go func(id int) {
			defer wg.Done()
			_, _ = tool.Run(ctx, fmt.Sprintf(`{"action": "write", "path": "shared.txt", "content": "worker %d"}`, id))
			_, _ = tool.Run(ctx, fmt.Sprintf(`{"action": "append", "path": "shared.txt", "content": "append %d"}`, id))
			_, _ = tool.Run(ctx, `{"action": "read", "path": "shared.txt"}`)
		}(i)
	}

	wg.Wait()
}
