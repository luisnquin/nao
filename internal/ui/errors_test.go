package ui

import (
	"io"
	"os"
	"strings"
	"testing"
)

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	stderr := os.Stderr
	os.Stderr = w

	fn()

	os.Stderr = stderr
	w.Close()

	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}

	return string(out)
}

func TestMessagesArePrintedVerbatim(t *testing.T) {
	const message = "100% done"

	printers := map[string]func(){
		"Warn":    func() { Warn(message) },
		"Suggest": func() { Suggest{}.Suggest(message) },
		"Error":   func() { Error(message) },
	}

	for name, print := range printers {
		if out := captureStderr(t, print); !strings.Contains(out, message) {
			t.Errorf("%s printed %q", name, out)
		}
	}
}
