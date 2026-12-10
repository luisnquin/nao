package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/luisnquin/nao/v3/internal/data"
	"github.com/luisnquin/nao/v3/internal/note"
	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
)

func BuildCat(log *zerolog.Logger, buf *data.Buffer) *cobra.Command {
	var latest bool

	cmd := &cobra.Command{
		Use:               "cat [<id> | <tag>]...",
		Short:             "Displays the note in the standard output",
		Args:              cobra.ArbitraryArgs,
		SilenceErrors:     true,
		SilenceUsage:      true,
		ValidArgsFunction: KeyTagCompletions(buf),
		RunE: func(cmd *cobra.Command, args []string) error {
			if latest {
				nt, err := note.NewRepository(buf).LastAccessed()
				if err != nil {
					return err
				}

				args = append(args, nt.Key)
			}

			if len(args) == 0 {
				return errors.New("requires at least one id or tag, or --latest")
			}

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

	log.Trace().Msg("the 'cat' command has been created")

	cmd.Flags().BoolVarP(&latest, "latest", "l", false, "display the last accessed file")

	return cmd
}
