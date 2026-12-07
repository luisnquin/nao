package data

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/goccy/go-json"
	"github.com/luisnquin/nao/v3/internal/models"
)

func (b *Buffer) save() error {
	data, err := json.MarshalIndent(b, "", "\t")
	if err != nil {
		return fmt.Errorf("unexpected error, can't format data buffer to json: %w", err)
	}

	return WriteFileAtomic(b.config.FS.GetDataFile(), data)
}

// WriteFileAtomic writes to a temporary file in the same directory and renames it over name,
// so a crash never leaves a truncated file behind.
func WriteFileAtomic(name string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(name), filepath.Base(name)+".*.tmp")
	if err != nil {
		return err
	}

	defer os.Remove(f.Name())

	if _, err := f.Write(data); err != nil {
		f.Close()

		return err
	}

	if err := f.Sync(); err != nil {
		f.Close()

		return err
	}

	if err := f.Close(); err != nil {
		return err
	}

	return os.Rename(f.Name(), name)
}

// Replaces the in-memory state with the content of the data file. A missing
// file is an empty one.
func (b *Buffer) loadData() error {
	dataDir := b.config.FS.GetDataDir()

	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		if isHomelessShelterError(err) { // NixOS
			return ErrRunningOnHomelessShelter
		}

		return fmt.Errorf("unable to create directory '%s': %w", dataDir, err)
	}

	content, err := os.ReadFile(b.config.FS.GetDataFile())
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("unable to read data file: %w", err)
	}

	b.Notes, b.Metadata = nil, Metadata{}

	if len(content) > 0 {
		if err := json.Unmarshal(content, b); err != nil {
			return fmt.Errorf("unreadable json file: %w", err)
		}
	}

	if b.Notes == nil {
		b.Notes = make(map[string]models.Note)
	}

	for k, n := range b.Notes {
		n.Key = k
		b.Notes[k] = n
	}

	b.log.Trace().Msg("data file has been loaded")

	return nil
}
