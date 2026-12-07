package data_test

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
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

func TestConcurrentCommitsKeepAllNotes(t *testing.T) {
	cfg := newConfig(t)

	const n = 32

	var wg sync.WaitGroup

	errs := make(chan error, n)

	for i := 0; i < n; i++ {
		b := load(t, cfg)
		key := strconv.Itoa(i)

		wg.Add(1)

		go func() {
			defer wg.Done()

			b.Notes[key] = models.Note{Tag: key}
			errs <- b.Commit(key)
		}()
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	if got := len(load(t, cfg).Notes); got != n {
		t.Errorf("expected %d notes, got %d", n, got)
	}
}

func TestLockIsExclusive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")

	unlock, err := data.Lock(path, false)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := data.Lock(path, false); !errors.Is(err, data.ErrLocked) {
		t.Fatalf("expected ErrLocked, got %v", err)
	}

	if err := unlock(); err != nil {
		t.Fatal(err)
	}

	unlock, err = data.Lock(path, false)
	if err != nil {
		t.Fatalf("lock was not released: %v", err)
	}

	unlock()
}
