package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/luisnquin/nao/v3/internal"
	"github.com/luisnquin/nao/v3/internal/config"
	"github.com/luisnquin/nao/v3/internal/data"
	"github.com/luisnquin/nao/v3/internal/models"
	"github.com/luisnquin/nao/v3/internal/note"
	"github.com/luisnquin/nao/v3/internal/ui"
	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
)

func BuildGrep(log *zerolog.Logger, cfg *config.App, buf *data.Buffer) *cobra.Command {
	var ignoreCase bool

	cmd := &cobra.Command{
		Use:               "grep <pattern>",
		Short:             "Search the content of all files",
		Args:              cobra.ExactArgs(1),
		SilenceUsage:      true,
		SilenceErrors:     true,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			pattern := args[0]
			if ignoreCase {
				pattern = "(?i)" + pattern
			}

			re, err := regexp.Compile(pattern)
			if err != nil {
				return err
			}

			paintTag, paintLine := fmt.Sprint, fmt.Sprint
			if !internal.NoColor {
				paintTag, paintLine = ui.GetPrinter(cfg.Colors.Four).Sprint, ui.GetPrinter(cfg.Colors.Three).Sprint
			}

			if grepNotes(os.Stdout, note.NewRepository(buf).Slice(), re, paintTag, paintLine) == 0 {
				return errors.New("no matches")
			}

			return nil
		},
	}

	log.Trace().Msg("the 'grep' command has been created")

	cmd.Flags().BoolVarP(&ignoreCase, "ignore-case", "i", false, "ignore case distinctions")

	return cmd
}

// grepNotes prints every matching line as tag:line:text, ordered by tag, and returns the match count.
func grepNotes(w io.Writer, notes []models.Note, re *regexp.Regexp, paintTag, paintLine func(...any) string) int {
	slices.SortFunc(notes, func(a, b models.Note) int { return strings.Compare(a.Tag, b.Tag) })

	matches := 0

	for _, n := range notes {
		for i, line := range strings.Split(n.Content, "\n") {
			if re.MatchString(line) {
				fmt.Fprintf(w, "%s:%s:%s\n", paintTag(n.Tag), paintLine(i+1), line)
				matches++
			}
		}
	}

	return matches
}
