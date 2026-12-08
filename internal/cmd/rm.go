package cmd

import (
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
	var yes bool

	cmd := &cobra.Command{
		Use:               "rm [<id> | <tag>]...",
		Short:             "Removes a file",
		Args:              cobra.MinimumNArgs(1),
		SilenceUsage:      true,
		SilenceErrors:     true,
		ValidArgsFunction: KeyTagCompletions(buf),
		RunE: func(cmd *cobra.Command, args []string) error {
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

	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "to pretend to be sure")

	return cmd
}
