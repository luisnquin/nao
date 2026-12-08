package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/luisnquin/nao/v3/internal"
	"github.com/luisnquin/nao/v3/internal/config"
	"github.com/luisnquin/nao/v3/internal/data"
	"github.com/luisnquin/nao/v3/internal/editor"
	"github.com/luisnquin/nao/v3/internal/models"
	"github.com/luisnquin/nao/v3/internal/note"
	"github.com/luisnquin/nao/v3/internal/ui"
	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
)

func BuildMod(log *zerolog.Logger, cfg *config.App, buf *data.Buffer) *cobra.Command {
	var (
		latest     bool
		editorFlag string
	)

	cmd := &cobra.Command{
		Use:               "mod [<id> | <tag>]",
		Short:             "Edit any file",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: KeyTagCompletions(buf),
		SilenceUsage:      true,
		SilenceErrors:     true,
		RunE: func(cmd *cobra.Command, args []string) error {
			notesRepo := note.NewRepository(buf)

			var nt models.Note

			switch {
			case latest:
				var err error

				log.Trace().Msg("the last note accessed has been requested")

				nt, err = notesRepo.LastAccessed()
				if err != nil {
					log.Err(err).Msg("error encountered when trying to access the last accessed note")

					return err
				}

			case len(args) == 1:
				log.Trace().Str("key/tag provided", args[0]).Send()

				var err error

				nt, err = note.Search(buf, args[0])
				if err != nil {
					log.Err(err).Str("arg", args[0]).Msg("error with the argument supplied")

					return err
				}

			default:
				log.Trace().Msg("no argument supplied, returning usage")

				return cmd.Usage()
			}

			editorName := resolveEditor(editorFlag, cfg)

			editorArgs := slices.Clone(cfg.Editor.ExtraArgs)

			readOnly := false

			unlock, err := data.Lock(filepath.Join(cfg.FS.GetCacheDir(), nt.Key+".lock"), false)

			switch {
			case err == nil:
				defer func() {
					if err := unlock(); err != nil {
						log.Err(err).Msg("unable to release note lock")
					}
				}()

			case errors.Is(err, data.ErrLocked) && cfg.ReadOnlyOnConflict:
				flag := getReadOnlyFlag(editorName)
				if flag == "" && editorName != internal.Builtin {
					return fmt.Errorf("note '%s' is already open and %s has no read-only mode", nt.Tag, editorName)
				}

				readOnly = true

				if flag != "" {
					editorArgs = append(editorArgs, flag)
				}

			case errors.Is(err, data.ErrLocked):
				return fmt.Errorf("note '%s' is already open", nt.Tag)

			default:
				return err
			}

			if editorName == internal.Builtin {
				return modWithBuiltin(cmd, cfg, notesRepo, nt, readOnly)
			}

			log.Trace().Msg("creating temporary file")

			filePath, err := NewFileCached(cfg, nt.Key, nt.Content)
			if err != nil {
				return err
			}

			log.Trace().Str("temporary file path", filePath).Send()

			defer func() {
				log.Trace().Msg("deleting temporary file")

				if err := os.Remove(filePath); err != nil {
					log.Trace().Msg("unexpected error trying to delete temporary file")

					ui.Error(err.Error())
				}
			}()

			start := time.Now()

			log.Trace().Str("editor", editorName).Strs("flags", editorArgs).Msg("running editor...")

			err = RunEditor(cmd.Context(), editorName, filePath, editorArgs...)
			if err != nil {
				log.Err(err).Msg("error running the editor")

				return err
			}

			if readOnly {
				return nil
			}

			log.Trace().Msg("reading content of temporary file...")

			content, err := os.ReadFile(filePath)
			if err != nil {
				log.Err(err).Msg("error reading content of temporary file")

				return err
			}

			modifiers := []note.ModifyOption{note.WithSpentTime(time.Since(start))}

			if string(content) != nt.Content {
				modifiers = append(modifiers, note.WithContent(string(content)))
			} else {
				log.Trace().Msg("no new content was written to the temporary file, note will not be updated")
			}

			return notesRepo.Update(nt.Key, modifiers...)
		},
	}

	log.Trace().Msg("the 'mod' command has been created")

	flags := cmd.Flags()
	flags.BoolVarP(&latest, "latest", "l", false, "access the last modified file")
	flags.StringVar(&editorFlag, "editor", "", "change the default code editor (ignoring configuration file)")

	return cmd
}

func modWithBuiltin(cmd *cobra.Command, cfg *config.App, notesRepo note.NotesRepository, nt models.Note, readOnly bool) error {
	start := time.Now()

	err := editor.Run(cmd.Context(), editor.Options{
		Title:    nt.Tag,
		Content:  nt.Content,
		ReadOnly: readOnly,
		ImageDir: filepath.Join(cfg.FS.GetDataDir(), "images"),
		Colors:   editorColors(cfg),
		Save:     func(s string) error { return notesRepo.Update(nt.Key, note.WithContent(s)) },
	})
	if err != nil || readOnly {
		return err
	}

	return notesRepo.Update(nt.Key, note.WithSpentTime(time.Since(start)))
}
