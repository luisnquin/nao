package cmd

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/rs/zerolog"
)

func TestNewReadsPipedStdin(t *testing.T) {
	cfg, buf, _ := newModEnv(t)

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	w.WriteString("from pipe\n")
	w.Close()

	logger := zerolog.Nop()
	c := BuildNew(&logger, cfg, buf)
	c.SetIn(r)
	c.SetOut(new(bytes.Buffer))
	c.SetArgs([]string{"-t", "piped"})

	if err := c.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}

	for key, n := range buf.Notes {
		if n.Tag == "piped" {
			if got := noteContent(t, cfg, key); got != "from pipe\n" {
				t.Errorf("unexpected content %q", got)
			}

			return
		}
	}

	t.Fatal("piped note was not created")
}

func TestNewRejectsBlankPipedStdin(t *testing.T) {
	cfg, buf, _ := newModEnv(t)

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	w.WriteString(" \n\t\n")
	w.Close()

	logger := zerolog.Nop()
	c := BuildNew(&logger, cfg, buf)
	c.SetIn(r)
	c.SetArgs([]string{"-t", "blank"})

	if err := c.ExecuteContext(context.Background()); err == nil {
		t.Fatal("expected blank input to be rejected")
	}
}
