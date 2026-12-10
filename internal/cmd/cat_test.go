package cmd

import (
	"context"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
)

func TestCatAndRmRequireTarget(t *testing.T) {
	_, buf, _ := newModEnv(t)
	logger := zerolog.Nop()

	for _, c := range []*cobra.Command{BuildCat(&logger, buf), BuildRm(&logger, buf)} {
		c.SetArgs([]string{})

		if err := c.ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "--latest") {
			t.Errorf("%s: expected a missing target error, got %v", c.Name(), err)
		}
	}

	rm := BuildRm(&logger, buf)
	rm.SetArgs([]string{"--latest", "-y"})

	if err := rm.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}

	if len(buf.Notes) != 0 {
		t.Errorf("rm --latest left %d notes", len(buf.Notes))
	}
}
