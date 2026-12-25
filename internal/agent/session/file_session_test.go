package session

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/aky/aky_agent/internal/agent/llm"
	"github.com/aky/aky_agent/internal/config"
)

func newTestFileSession(t *testing.T) (*FileSession, string) {
	t.Helper()
	dir := t.TempDir()
	fs, err := NewFileSession(config.SessionConfig{
		Dir:          dir,
		LockStrategy: config.LockStrategyPerFile,
	})
	if err != nil {
		t.Fatalf("NewFileSession failed: %v", err)
	}
	return fs, dir
}

func TestFileSession_RejectsPathTraversal(t *testing.T) {
	ctx := context.Background()
	fs, dir := newTestFileSession(t)
	outsidePath := filepath.Join(filepath.Dir(dir), "outside_session.json")
	if err := os.WriteFile(outsidePath, []byte(`[{"role":"user","content":"secret"}]`), 0o600); err != nil {
		t.Fatalf("failed to write outside file: %v", err)
	}
	defer os.Remove(outsidePath)

	badIDs := []string{
		"",
		"..",
		"../outside_session",
		"sub/session",
		`..\outside_session`,
		"/etc/passwd",
		"sess\x00id",
	}

	msgs := []llm.Message{{Role: "user", Content: "hi"}}
	for _, id := range badIDs {
		if err := fs.Clear(ctx, id); err == nil {
			t.Errorf("Clear(%q) expected error", id)
		}
		if err := fs.Set(ctx, id, msgs); err == nil {
			t.Errorf("Set(%q) expected error", id)
		}
		if got := fs.Get(ctx, id); len(got) != 0 {
			t.Errorf("Get(%q) expected empty messages, got %d", id, len(got))
		}
	}
}

func TestFileSession_ValidSessionRoundTrip(t *testing.T) {
	ctx := context.Background()
	fs, _ := newTestFileSession(t)

	id := "22d0d755-a990-4d3f-8b26-bf71d6088c9a"
	msgs := []llm.Message{{Role: "user", Content: "hello"}}
	if err := fs.Set(ctx, id, msgs); err != nil {
		t.Fatalf("Set failed: %v", err)
	}
	got := fs.Get(ctx, id)
	if len(got) != 1 || got[0].Content != "hello" {
		t.Fatalf("Get(%q) = %+v, want single 'hello' message", id, got)
	}
}
