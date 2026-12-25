package memory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aky/aky_agent/internal/config"
)

func newTestFileMemory(t *testing.T) (*FileMemory, string) {
	t.Helper()
	dir := t.TempDir()
	fm, err := NewFileMemory(config.MemoryConfig{
		Dir:          dir,
		LockStrategy: config.LockStrategyPerFile,
	})
	if err != nil {
		t.Fatalf("NewFileMemory failed: %v", err)
	}
	return fm, dir
}

func TestFileMemory_RejectsPathTraversal(t *testing.T) {
	fm, dir := newTestFileMemory(t)
	outsidePath := filepath.Join(filepath.Dir(dir), "outside_secret.md")
	if err := os.WriteFile(outsidePath, []byte("secret"), 0o600); err != nil {
		t.Fatalf("failed to write outside file: %v", err)
	}
	defer os.Remove(outsidePath)

	badIDs := []string{
		"",
		"..",
		"../outside_secret",
		"sub/user",
		`..\outside_secret`,
		"/etc/passwd",
		"user\x00name",
	}

	for _, id := range badIDs {
		if _, err := fm.Get(id); err == nil {
			t.Errorf("Get(%q) expected error", id)
		}
		if err := fm.Add(id, "entry"); err == nil {
			t.Errorf("Add(%q) expected error", id)
		}
		if err := fm.Update(id, "entry"); err == nil {
			t.Errorf("Update(%q) expected error", id)
		}
		if err := fm.Delete(id, "entry"); err == nil {
			t.Errorf("Delete(%q) expected error", id)
		}
		if err := fm.FullClean(id); err == nil {
			t.Errorf("FullClean(%q) expected error", id)
		}
	}
}

func TestFileMemory_ValidUserRoundTrip(t *testing.T) {
	fm, _ := newTestFileMemory(t)

	if err := fm.Add("AMIT", "likes Go"); err != nil {
		t.Fatalf("Add failed: %v", err)
	}
	got, err := fm.Get("AMIT")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if !strings.Contains(got, "likes Go") {
		t.Fatalf("expected memory to contain 'likes Go', got %q", got)
	}
}
