package data_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/luisnquin/nao/v3/internal/config"
	"github.com/luisnquin/nao/v3/internal/data"
	"github.com/luisnquin/nao/v3/internal/models"
	"github.com/rs/zerolog"
)

func newConfig(t *testing.T) *config.App {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "data"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))

	logger := zerolog.Nop()

	cfg, err := config.New(&logger)
	if err != nil {
		t.Fatal(err)
	}

	return cfg
}

func load(t *testing.T, cfg *config.App) *data.Buffer {
	t.Helper()

	logger := zerolog.Nop()

	b, err := data.Load(&logger, cfg)
	if err != nil {
		t.Fatal(err)
	}

	return b
}

func add(t *testing.T, b *data.Buffer, key string) {
	t.Helper()

	b.Notes[key] = models.Note{Tag: key, Content: key}

	if err := b.Commit(key); err != nil {
		t.Fatal(err)
	}
}

func TestSaveReplacesTheFileInsteadOfRewritingIt(t *testing.T) {
	cfg := newConfig(t)
	b := load(t, cfg)
	add(t, b, "x")

	dataFile := cfg.FS.GetDataFile()
	snapshot := filepath.Join(t.TempDir(), "snapshot.json")

	if err := os.Link(dataFile, snapshot); err != nil {
		t.Fatal(err)
	}

	before, err := os.ReadFile(snapshot)
	if err != nil {
		t.Fatal(err)
	}

	add(t, b, "y")

	after, err := os.ReadFile(snapshot)
	if err != nil {
		t.Fatal(err)
	}

	if string(before) != string(after) {
		t.Error("the data file was rewritten in place, a crash could truncate it")
	}

	if _, ok := load(t, cfg).Notes["y"]; !ok {
		t.Error("note y was not saved")
	}

	entries, err := os.ReadDir(cfg.FS.GetDataDir())
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".tmp" {
			t.Errorf("temporary file left behind: %s", e.Name())
		}
	}
}

func TestCommitDoesNotResurrectDeletedNotes(t *testing.T) {
	cfg := newConfig(t)
	a := load(t, cfg)
	add(t, a, "x")

	if err := load(t, cfg).Undo("x"); err != nil {
		t.Fatal(err)
	}

	add(t, a, "y")

	if _, ok := load(t, cfg).Notes["x"]; ok {
		t.Error("deleted note x came back")
	}
}
