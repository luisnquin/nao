package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/cip8/autoname"
	"github.com/luisnquin/nao/v3/internal"
	"github.com/luisnquin/nao/v3/internal/config"
	"github.com/luisnquin/nao/v3/internal/data"
	"github.com/luisnquin/nao/v3/internal/editor"
	"github.com/luisnquin/nao/v3/internal/note"
	"github.com/luisnquin/nao/v3/internal/utils"
	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
)

type NewCmd struct {
	*cobra.Command

	log    *zerolog.Logger
	config *config.App
	data   *data.Buffer
	editor string
	from   string
	tag    string
}

func BuildNew(log *zerolog.Logger, config *config.App, data *data.Buffer) NewCmd {
	c := NewCmd{
		Command: &cobra.Command{
			Use:               "new",
			Short:             "Creates a new nao file",
			Args:              cobra.MaximumNArgs(1),
			SilenceErrors:     true,
			SilenceUsage:      true,
			ValidArgsFunction: cobra.NoFileCompletions,
		},
		config: config,
		data:   data,
		log:    log,
	}

	c.RunE = c.Main()

	log.Trace().Msg("the 'new' command has been created")

	flags := c.Flags()
	flags.StringVar(&c.editor, "editor", "", "change the default code editor (ignoring configuration file)")
	flags.StringVarP(&c.from, "from", "f", "", "create a copy of another file by ID or tag to edit on it")
	flags.StringVarP(&c.tag, "tag", "t", "", "assigns a tag to the new file")

	return c
}

func (c *NewCmd) Main() cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		notesRepo := note.NewRepository(c.data)

		if len(args) != 0 && c.tag == "" {
			c.tag = args[0]
		}

		if notesRepo.TagExists(c.tag) {
			if c.data.Metadata.LastCreated.Tag == c.tag {
				return fmt.Errorf("recently created tag, try 'nao mod %s' or remove it", c.tag)
			}

			return fmt.Errorf("tag already exists, try 'nao mod %s'", c.tag)
		}

		key := utils.GenerateKey()

		var initial string

		if c.from != "" {
			n, err := note.Search(c.data, c.from)
			if err != nil {
				return err
			}

			initial = n.Content
		}

		if c.getEditorName() == internal.Builtin {
			return c.runBuiltin(cmd, notesRepo, key, initial)
		}

		path, err := NewFileCached(c.config, key, initial)
		if err != nil {
			return err
		}

		defer os.Remove(path)

		start := time.Now()

		err = RunEditor(cmd.Context(), c.getEditorName(), path)
		if err != nil {
			return err
		}

		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		if len(content) == 0 {
			return fmt.Errorf("empty content, will not be saved")
		}

		if c.tag == "" {
			c.tag = autoname.Generate("-")
		}

		_, err = notesRepo.New(string(content),
			note.WithSpentTime(time.Now().Sub(start)),
			note.WithTag(c.tag),
			note.WithKey(key),
		)
		if err != nil {
			return err
		}

		fmt.Fprintln(os.Stdout, key[:10])

		return nil
	}
}

func (c *NewCmd) runBuiltin(cmd *cobra.Command, notesRepo note.NotesRepository, key, initial string) error {
	if c.tag == "" {
		c.tag = autoname.Generate("-")
	}

	created, start := false, time.Now()

	err := editor.Run(cmd.Context(), editor.Options{
		Title:    c.tag,
		Content:  initial,
		ImageDir: filepath.Join(c.config.FS.GetDataDir(), "images"),
		Colors:   editorColors(c.config),
		Save: func(s string) error {
			if created {
				return notesRepo.Update(key, note.WithContent(s))
			}

			if s == "" {
				return errors.New("empty content, will not be saved")
			}

			if _, err := notesRepo.New(s, note.WithTag(c.tag), note.WithKey(key)); err != nil {
				return err
			}

			created = true

			return nil
		},
	})
	if err != nil || !created {
		return err
	}

	if err := notesRepo.Update(key, note.WithSpentTime(time.Since(start))); err != nil {
		return err
	}

	fmt.Fprintln(os.Stdout, key[:10])

	return nil
}

func (c *NewCmd) getEditorName() string {
	if c.editor != "" {
		return c.editor
	}

	if c.config.Editor.Name != "" {
		return c.config.Editor.Name
	}

	return internal.Builtin
}
