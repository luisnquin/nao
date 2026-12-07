package data

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/luisnquin/nao/v3/internal"
)

var ErrLocked = errors.New("locked by another process")

// The lock is released by the returned function or when the process exits.
func Lock(path string, blocking bool) (func() error, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, internal.PermReadWrite)
	if err != nil {
		return nil, err
	}

	if err := lockFile(f, blocking); err != nil {
		f.Close()

		return nil, err
	}

	return f.Close, nil
}
