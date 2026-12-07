package data

import (
	"maps"

	"github.com/luisnquin/nao/v3/internal/config"
	"github.com/luisnquin/nao/v3/internal/models"
	"github.com/rs/zerolog"
)

type (
	Buffer struct {
		Notes    map[string]models.Note `json:"notes"`
		Metadata Metadata               `json:"metadata"`
		log      *zerolog.Logger
		config   *config.App
	}

	Metadata struct {
		// The key of the last accessed note.
		LastCreated KeyTag `json:"lastCreated,omitempty"`
		// The key of the last accessed/modified note.
		LastAccess KeyTag `json:"lastAccess,omitempty"`
	}

	KeyTag struct {
		Key string `json:"key"`
		Tag string `json:"tag"`
	}
)

func Load(logger *zerolog.Logger, config *config.App) (*Buffer, error) {
	data := Buffer{log: logger, config: config}

	if err := data.loadData(); err != nil {
		return nil, err
	}

	return &data, nil
}

func (b *Buffer) Undo(keys ...string) error {
	if err := b.loadData(); err != nil {
		return err
	}

	for _, key := range keys {
		delete(b.Notes, key)
	}

	return b.save()
}

// Saves the in-memory state of the given notes and the metadata on top of
// the latest content of the data file.
func (b *Buffer) Commit(keys ...string) error {
	notes := make(map[string]models.Note, len(keys))

	for _, key := range keys {
		if n, ok := b.Notes[key]; ok {
			notes[key] = n
		}
	}

	metadata := b.Metadata

	if err := b.loadData(); err != nil {
		return err
	}

	maps.Copy(b.Notes, notes)
	b.Metadata = metadata

	return b.save()
}
