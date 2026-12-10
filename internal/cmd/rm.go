package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/luisnquin/nao/v3/internal/data"
	"github.com/luisnquin/nao/v3/internal/note"
	"github.com/luisnquin/nao/v3/internal/ui"
	"github.com/luisnquin/nao/v3/internal/utils"
	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
)

func BuildRm(log *zerolog.Logger, buf *data.Buffer) *cobra.Command {
	var yes, latest bool

	cmd := &cobra.Command{
		Use:               "rm [<id> | <tag>]...",
		Short:             "Removes a file",
		Args:              cobra.ArbitraryArgs,
		SilenceUsage:      true,
		SilenceErrors:     true,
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

			repo := note.NewRepository(buf)

			keys := make([]string, 0, len(args))
			tags := make([]string, 0, len(args))

			maxSize := 0

			for _, arg := range args {
				note, err := note.Search(buf, arg)
				if err != nil {
					return err
				}

				maxSize += note.Size()

				tags = append(tags, note.Tag)
				keys = append(keys, note.Key)
			}

			if !yes {
				if len(keys) == 1 {
					ui.YesOrNoPrompt(&yes, "Are you sure you want to delete this note %s(%s/%s)?", tags[0], keys[0][:note.ShortKeySize], utils.SizeToStorageUnits(maxSize))
				} else if len(keys) < 6 {
					ui.YesOrNoPrompt(&yes, "Are you sure you want to delete %d notes(%s) %v?", len(keys), utils.SizeToStorageUnits(maxSize), tags)
				} else {
					ui.YesOrNoPrompt(&yes, "Are you sure you want to delete %d notes(%s)?", len(keys), utils.SizeToStorageUnits(maxSize))
				}
			}

			if !yes {
				return nil
			}

			for _, key := range keys {
				if err := repo.Delete(key); err != nil {
					return err
				}

				fmt.Fprintln(os.Stdout, key)
			}

			return nil
		},
	}

	log.Trace().Msg("the 'rm' command has been created")

	flags := cmd.Flags()
	flags.BoolVarP(&yes, "yes", "y", false, "to pretend to be sure")
	flags.BoolVarP(&latest, "latest", "l", false, "remove the last accessed file")

	return cmd
}
