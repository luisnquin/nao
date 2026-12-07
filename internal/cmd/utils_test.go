package cmd

import (
	"os"
	"testing"
)

func TestNewFileCachedIsUniqueAndPrivate(t *testing.T) {
	cfg, _, key := newModEnv(t)

	first, err := NewFileCached(cfg, key, "a")
	if err != nil {
		t.Fatal(err)
	}

	second, err := NewFileCached(cfg, key, "b")
	if err != nil {
		t.Fatal(err)
	}

	if first == second {
		t.Fatal("two sessions on the same note share a temporary file")
	}

	info, err := os.Stat(first)
	if err != nil {
		t.Fatal(err)
	}

	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("temporary file is readable by others: %v", perm)
	}

	if content, _ := os.ReadFile(first); string(content) != "a" {
		t.Errorf("unexpected content %q", content)
	}
}
