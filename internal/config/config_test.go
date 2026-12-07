package config

import (
	"os"
	"path/filepath"
	"runtime"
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

func TestUserConfigOverridesSystemConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no system config file on windows")
	}

	userFile := newConfigDir(t)
	if err := os.WriteFile(userFile, []byte("editor:\n  name: nvim\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	systemFile := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(systemFile, []byte("theme: nord\neditor:\n  name: vim\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	defaultFile := systemConfigFile
	systemConfigFile = systemFile

	t.Cleanup(func() { systemConfigFile = defaultFile })

	logger := zerolog.Nop()

	cfg, err := New(&logger)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Editor.Name != "nvim" {
		t.Errorf("expected the user editor, got %q", cfg.Editor.Name)
	}

	if cfg.Theme != "nord" {
		t.Errorf("expected the system theme, got %q", cfg.Theme)
	}
}
