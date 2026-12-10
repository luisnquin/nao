package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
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

func BuildNew(log *zerolog.Logger, cfg *config.App, buf *data.Buffer) *cobra.Command {
	var editorFlag, from, tag string

	cmd := &cobra.Command{
		Use:               "new",
		Short:             "Creates a new nao file",
		Args:              cobra.MaximumNArgs(1),
		SilenceErrors:     true,
		SilenceUsage:      true,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			notesRepo := note.NewRepository(buf)

			if len(args) != 0 && tag == "" {
				tag = args[0]
			}

			if notesRepo.TagExists(tag) {
				if buf.Metadata.LastCreated.Tag == tag {
					return fmt.Errorf("recently created tag, try 'nao mod %s' or remove it", tag)
				}

				return fmt.Errorf("tag already exists, try 'nao mod %s'", tag)
			}

			if tag == "" {
				tag = autoname.Generate("-")
			}

			key := utils.GenerateKey()

			if piped, ok := cmd.InOrStdin().(*os.File); ok && !isTerminal(piped) {
				if from != "" {
					return errors.New("--from cannot be combined with piped input")
				}

				content, err := io.ReadAll(piped)
				if err != nil {
					return err
				}

				if strings.TrimSpace(string(content)) == "" {
					return errors.New("empty content, will not be saved")
				}

				if _, err := notesRepo.New(string(content), note.WithTag(tag), note.WithKey(key)); err != nil {
					return err
				}

				fmt.Fprintln(cmd.OutOrStdout(), key[:note.ShortKeySize])

				return nil
			}

			var initial string

			if from != "" {
				n, err := note.Search(buf, from)
				if err != nil {
					return err
				}

				initial = n.Content
			}

			editorName := resolveEditor(editorFlag, cfg)
			if editorName == internal.Builtin {
				return newWithBuiltin(cmd, cfg, notesRepo, key, tag, initial)
			}

			path, err := NewFileCached(cfg, key, initial)
			if err != nil {
				return err
			}

			defer os.Remove(path)

			start := time.Now()

			if err := RunEditor(cmd.Context(), editorName, path, cfg.Editor.ExtraArgs...); err != nil {
				return err
			}

			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}

			if len(content) == 0 {
				return fmt.Errorf("empty content, will not be saved")
			}

			_, err = notesRepo.New(string(content),
				note.WithSpentTime(time.Since(start)),
				note.WithTag(tag),
				note.WithKey(key),
			)
			if err != nil {
				return err
			}

			fmt.Fprintln(os.Stdout, key[:note.ShortKeySize])

			return nil
		},
	}

	log.Trace().Msg("the 'new' command has been created")

	flags := cmd.Flags()
	flags.StringVar(&editorFlag, "editor", "", "change the default code editor (ignoring configuration file)")
	flags.StringVarP(&from, "from", "f", "", "create a copy of another file by ID or tag to edit on it")
	flags.StringVarP(&tag, "tag", "t", "", "assigns a tag to the new file")

	return cmd
}

func newWithBuiltin(cmd *cobra.Command, cfg *config.App, notesRepo note.NotesRepository, key, tag, initial string) error {
	created, start := false, time.Now()

	err := editor.Run(cmd.Context(), editor.Options{
		Title:    tag,
		Content:  initial,
		ImageDir: filepath.Join(cfg.FS.GetDataDir(), "images"),
		Colors:   editorColors(cfg),
		Save: func(s string) error {
			if created {
				return notesRepo.Update(key, note.WithContent(s))
			}

			if s == "" {
				return errors.New("empty content, will not be saved")
			}

			if _, err := notesRepo.New(s, note.WithTag(tag), note.WithKey(key)); err != nil {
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

	fmt.Fprintln(os.Stdout, key[:note.ShortKeySize])

	return nil
}
