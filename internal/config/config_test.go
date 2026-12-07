package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rs/zerolog"
)

func newConfigDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	if err := os.Mkdir(filepath.Join(dir, "nao"), 0o700); err != nil {
		t.Fatal(err)
	}

	return filepath.Join(dir, "nao", "config.yml")
}

func TestBadConfigFilesReturnErrors(t *testing.T) {
	cases := map[string]func(path string) error{
		"invalid yaml": func(path string) error { return os.WriteFile(path, []byte("editor: ["), 0o600) },
		"directory":    func(path string) error { return os.Mkdir(path, 0o700) },
	}

	for name, create := range cases {
		t.Run(name, func(t *testing.T) {
			if err := create(newConfigDir(t)); err != nil {
				t.Fatal(err)
			}

			logger := zerolog.Nop()

			if _, err := New(&logger); err == nil {
				t.Error("expected an error")
			}
		})
	}
}
