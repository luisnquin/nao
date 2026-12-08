package cmd

import (
	"fmt"
	"os"

	"github.com/luisnquin/nao/v3/internal/data"
	"github.com/luisnquin/nao/v3/internal/note"
	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
)

func BuildCat(log *zerolog.Logger, buf *data.Buffer) *cobra.Command {
	log.Trace().Msg("the 'cat' command has been created")

	return &cobra.Command{
		Use:               "cat",
		Short:             "Displays the note in the standard output",
		Args:              cobra.MinimumNArgs(1),
		SilenceErrors:     true,
		SilenceUsage:      true,
		ValidArgsFunction: KeyTagCompletions(buf),
		RunE: func(cmd *cobra.Command, args []string) error {
			for i, arg := range args {
				log.Trace().Msgf("searching key or tag '%s', %d/%d", arg, i+1, len(args))

				nt, err := note.Search(buf, arg)
				if err != nil {
					log.Err(err).Msgf("an error occurred while searching key/tag '%s", arg)

					return err
				}

				log.Trace().Str("key", nt.Key).Str("tag", nt.Tag).Msg("sending note content to stdout...")

				fmt.Fprintln(os.Stdout, nt.Content)
			}

			return nil
		},
	}
}
