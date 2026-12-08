package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

type ModCmd struct {
	*cobra.Command

	log    *zerolog.Logger
	config *config.App
	data   *data.Buffer
	latest bool
	editor string
}

func BuildMod(log *zerolog.Logger, config *config.App, data *data.Buffer) ModCmd {
	c := ModCmd{
		Command: &cobra.Command{
			Use:               "mod [<id> | <tag>]",
			Short:             "Edit any file",
			Args:              cobra.MaximumNArgs(1),
			ValidArgsFunction: KeyTagCompletions(data),
			SilenceUsage:      true,
			SilenceErrors:     true,
		},
		config: config,
		data:   data,
		log:    log,
	}

	c.RunE = c.Main()
	log.Trace().Msg("the 'mod' command has been created")

	flags := c.Flags()
	if !c.latest {
		flags.BoolVarP(&c.latest, "latest", "l", false, "access the last modified file")
	}

	flags.StringVar(&c.editor, "editor", "", "change the default code editor (ignoring configuration file)")

	return c
}

func (c *ModCmd) Main() cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		notesRepo := note.NewRepository(c.data)

		var nt models.Note

		switch {
		case c.latest:
			var err error

			c.log.Trace().Msg("the last note accessed has been requested")

			nt, err = notesRepo.LastAccessed()
			if err != nil {
				c.log.Err(err).Msg("error encountered when trying to access the last accessed note")

				return err
			}

		case len(args) == 1:
			c.log.Trace().Str("key/tag provided", args[0]).Send()

			var err error

			nt, err = note.Search(c.data, args[0])
			if err != nil {
				c.log.Err(err).Str("arg", args[0]).Msg("error with the argument supplied")

				return err
			}

		default:
			c.log.Trace().Msg("no argument supplied, returning usage")

			return cmd.Usage()
		}

		editorName := c.getEditorName()

		var editorArgs []string

		readOnly := false

		unlock, err := data.Lock(filepath.Join(c.config.FS.GetCacheDir(), nt.Key+".lock"), false)

		switch {
		case err == nil:
			defer func() {
				if err := unlock(); err != nil {
					c.log.Err(err).Msg("unable to release note lock")
				}
			}()

		case errors.Is(err, data.ErrLocked) && c.config.ReadOnlyOnConflict:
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
			start := time.Now()

			err := editor.Run(cmd.Context(), editor.Options{
				Title:    nt.Tag,
				Content:  nt.Content,
				ReadOnly: readOnly,
				ImageDir: filepath.Join(c.config.FS.GetDataDir(), "images"),
				Colors:   editorColors(c.config),
				Save:     func(s string) error { return notesRepo.Update(nt.Key, note.WithContent(s)) },
			})
			if err != nil || readOnly {
				return err
			}

			return notesRepo.Update(nt.Key, note.WithSpentTime(time.Since(start)))
		}

		c.log.Trace().Msg("creating temporary file")

		filePath, err := NewFileCached(c.config, nt.Key, nt.Content)
		if err != nil {
			return err
		}

		c.log.Trace().Str("temporary file path", filePath).Send()

		defer func() {
			c.log.Trace().Msg("deleting temporary file")

			if err := os.Remove(filePath); err != nil {
				c.log.Trace().Msg("unexpected error trying to delete temporary file")

				ui.Error(err.Error())
			}
		}()

		start := time.Now()

		c.log.Trace().Str("editor", editorName).Strs("flags", editorArgs).Msg("running editor...")

		err = RunEditor(cmd.Context(), editorName, filePath, editorArgs...)
		if err != nil {
			c.log.Err(err).Msg("error running the editor")

			return err
		}

		if readOnly {
			return nil
		}

		c.log.Trace().Msg("reading content of temporary file...")

		content, err := os.ReadFile(filePath)
		if err != nil {
			c.log.Err(err).Msg("error reading content of temporary file")

			return err
		}

		modifiers := []note.ModifyOption{note.WithSpentTime(time.Since(start))}

		if string(content) != nt.Content {
			modifiers = append(modifiers, note.WithContent(string(content)))
		} else {
			c.log.Trace().Msg("no new content was written to the temporary file, note will not be updated")
		}

		return notesRepo.Update(nt.Key, modifiers...)
	}
}

func (c *ModCmd) getEditorName() string {
	if c.editor != "" {
		return c.editor
	}

	if c.config.Editor.Name != "" {
		return c.config.Editor.Name
	}

	return internal.Builtin
}
