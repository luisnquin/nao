package cmd

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/luisnquin/nao/v3/internal/config"
	"github.com/luisnquin/nao/v3/internal/data"
	"github.com/luisnquin/nao/v3/internal/note"
	"github.com/rs/zerolog"
)

const fakeEditor = "#!/bin/sh\nfor f; do :; done\necho edited >> \"$f\"\n"

func newModEnv(t *testing.T) (*config.App, *data.Buffer, string) {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("fake editors are shell scripts")
	}

	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))

	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"fakeed", "vim"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(fakeEditor), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	logger := zerolog.Nop()

	cfg, err := config.New(&logger)
	if err != nil {
		t.Fatal(err)
	}

	buf, err := data.Load(&logger, cfg)
	if err != nil {
		t.Fatal(err)
	}

	key, err := note.NewRepository(buf).New("original\n", note.WithTag("n"))
	if err != nil {
		t.Fatal(err)
	}

	buf, err = data.Load(&logger, cfg)
	if err != nil {
		t.Fatal(err)
	}

	return cfg, buf, key
}

func runMod(cfg *config.App, buf *data.Buffer, editor string) error {
	return runModArgs(cfg, buf, "n", "--editor", editor)
}

func runModArgs(cfg *config.App, buf *data.Buffer, args ...string) error {
	logger := zerolog.Nop()

	c := BuildMod(&logger, cfg, buf)
	c.SetArgs(args)

	return c.ExecuteContext(context.Background())
}

func lockNote(t *testing.T, cfg *config.App, key string) {
	t.Helper()

	unlock, err := data.Lock(filepath.Join(cfg.FS.GetCacheDir(), key+".lock"), false)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { unlock() })
}

func noteContent(t *testing.T, cfg *config.App, key string) string {
	t.Helper()

	logger := zerolog.Nop()

	buf, err := data.Load(&logger, cfg)
	if err != nil {
		t.Fatal(err)
	}

	return buf.Notes[key].Content
}

func TestModReleasesNoteLock(t *testing.T) {
	cfg, buf, key := newModEnv(t)

	for i := 0; i < 2; i++ {
		if err := runMod(cfg, buf, "fakeed"); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}

	if got := noteContent(t, cfg, key); got != "original\nedited\nedited\n" {
		t.Errorf("unexpected content %q", got)
	}
}

func TestModRefusesNoteOpenElsewhere(t *testing.T) {
	cfg, buf, key := newModEnv(t)
	lockNote(t, cfg, key)

	err := runMod(cfg, buf, "fakeed")
	if err == nil || !strings.Contains(err.Error(), "already open") {
		t.Fatalf("expected an already open error, got %v", err)
	}
}

func TestModReadOnlyNeedsEditorSupport(t *testing.T) {
	cfg, buf, key := newModEnv(t)
	cfg.ReadOnlyOnConflict = true
	lockNote(t, cfg, key)

	err := runMod(cfg, buf, "fakeed")
	if err == nil || !strings.Contains(err.Error(), "no read-only mode") {
		t.Fatalf("expected a read-only mode error, got %v", err)
	}
}

func TestModReadOnlySessionDoesNotSave(t *testing.T) {
	cfg, buf, key := newModEnv(t)
	cfg.ReadOnlyOnConflict = true
	lockNote(t, cfg, key)

	if err := runMod(cfg, buf, "vim"); err != nil {
		t.Fatal(err)
	}

	if got := noteContent(t, cfg, key); got != "original\n" {
		t.Errorf("read-only session overwrote the note with %q", got)
	}
}

func TestModLatestOpensLastModifiedNote(t *testing.T) {
	cfg, buf, key := newModEnv(t)

	other, err := note.NewRepository(buf).New("other\n", note.WithTag("m"))
	if err != nil {
		t.Fatal(err)
	}

	if err := runMod(cfg, buf, "fakeed"); err != nil {
		t.Fatal(err)
	}

	if err := runModArgs(cfg, buf, "--latest", "--editor", "fakeed"); err != nil {
		t.Fatal(err)
	}

	if got := noteContent(t, cfg, key); got != "original\nedited\nedited\n" {
		t.Errorf("--latest did not open the last modified note, got %q", got)
	}

	if got := noteContent(t, cfg, other); got != "other\n" {
		t.Errorf("--latest opened the last created note, got %q", got)
	}
}
