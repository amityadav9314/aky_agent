package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSafeFileName_ValidIDs(t *testing.T) {
	baseDir := t.TempDir()

	valid := []string{
		"AMIT",
		"user_123",
		"22d0d755-a990-4d3f-8b26-bf71d6088c9a",
		"alice@example.com",
		"user.name",
	}

	for _, id := range valid {
		got, err := SafeFileName(baseDir, id, ".md")
		if err != nil {
			t.Errorf("SafeFileName(%q) unexpected error: %v", id, err)
			continue
		}
		want := id + ".md"
		if got != want {
			t.Errorf("SafeFileName(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestSafeFileName_InvalidIDs(t *testing.T) {
	baseDir := t.TempDir()

	invalid := []string{
		"",
		"   ",
		".",
		"..",
		"../secret",
		"../../etc/passwd",
		"foo/../bar",
		"sub/file",
		`sub\file`,
		`..\secret`,
		"/etc/passwd",
		"bad\x00id",
		"a..b",
	}

	for _, id := range invalid {
		if got, err := SafeFileName(baseDir, id, ".json"); err == nil {
			t.Errorf("SafeFileName(%q) = %q, expected error", id, got)
		}
	}
}

func TestSafeFileName_SymlinkEscape(t *testing.T) {
	baseDir := t.TempDir()
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.md")
	if err := os.WriteFile(outsideFile, []byte("top secret"), 0o600); err != nil {
		t.Fatalf("failed to create outside file: %v", err)
	}

	linkPath := filepath.Join(baseDir, "evil.md")
	if err := os.Symlink(outsideFile, linkPath); err != nil {
		t.Fatalf("failed to create symlink: %v", err)
	}

	if _, err := SafeFileName(baseDir, "evil", ".md"); err == nil {
		t.Fatalf("expected symlink escape to be rejected")
	}
}
