package cmd

import (
	"fmt"

	"github.com/luisnquin/nao/v3/internal/data"
	"github.com/luisnquin/nao/v3/internal/note"
	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
)

func BuildTag(log *zerolog.Logger, buf *data.Buffer) *cobra.Command {
	log.Trace().Msg("the 'tag' command has been created")

	return &cobra.Command{
		Use:               "tag <old> <new>",
		Short:             "Rename the tag of any file",
		Args:              cobra.ExactArgs(2),
		SilenceUsage:      true,
		SilenceErrors:     true,
		ValidArgsFunction: KeyTagCompletions(buf),
		RunE: func(cmd *cobra.Command, args []string) error {
			notesRepo := note.NewRepository(buf)

			if err := notesRepo.ValidateNewTag(args[1]); err != nil {
				return fmt.Errorf("tag %s is not valid: %w", args[1], err)
			}

			nt, err := note.Search(buf, args[0])
			if err != nil {
				return err
			}

			return notesRepo.Update(nt.Key, note.WithTag(args[1]))
		},
	}
}
