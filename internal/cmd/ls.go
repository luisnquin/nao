package cmd

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"time"

	"github.com/gookit/color"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
	"github.com/luisnquin/nao/v3/internal"
	"github.com/luisnquin/nao/v3/internal/config"
	"github.com/luisnquin/nao/v3/internal/data"
	"github.com/luisnquin/nao/v3/internal/models"
	"github.com/luisnquin/nao/v3/internal/note"
	"github.com/luisnquin/nao/v3/internal/ui"
	"github.com/luisnquin/nao/v3/internal/utils"
	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
	"github.com/xeonx/timeago"
)

func BuildLs(log *zerolog.Logger, cfg *config.App, buf *data.Buffer) *cobra.Command {
	var quiet, long, asJSON, asCSV bool

	cmd := &cobra.Command{
		Use:               "ls",
		Short:             "See a list of all available files",
		Args:              cobra.NoArgs,
		SilenceUsage:      true,
		SilenceErrors:     true,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			if asJSON && asCSV {
				log.Error().Msg("both json and csv formats were passed in the same call")

				return fmt.Errorf("only use a single format")
			}

			notesRepo := note.NewRepository(buf)

			if quiet {
				log.Trace().Msg("listing all the note keys in quiet mode...")

				return printKeys(notesRepo.AllKeys(), long, asJSON)
			}

			notes := notesRepo.Slice()

			log.Trace().Msg("sorting notes by last update")

			sort.SliceStable(notes, func(i, j int) bool {
				return notes[i].LastUpdate.After(notes[j].LastUpdate)
			})

			if !long {
				for i := range notes {
					notes[i].Key = notes[i].Key[:note.ShortKeySize]
				}
			}

			if asCSV || asJSON {
				return printRecords(notes, asCSV)
			}

			log.Trace().Msg("rendering table...")

			printTable(cfg, notes)

			return nil
		},
	}

	log.Trace().Msg("the 'ls' command has been created")

	flags := cmd.Flags()
	flags.BoolVarP(&long, "long", "l", false, "display the content as long as possible")
	flags.BoolVarP(&quiet, "quiet", "q", false, "only display file ID's")
	flags.BoolVar(&asCSV, "csv", false, "the displayed output will be in CSV format")
	flags.BoolVar(&asJSON, "json", false, "the displayed output will be in JSON format")

	return cmd
}

func printKeys(keys []string, long, asJSON bool) error {
	if !long {
		for i, key := range keys {
			keys[i] = key[:note.ShortKeySize]
		}
	}

	if asJSON {
		return json.NewEncoder(os.Stdout).Encode(keys)
	}

	for _, key := range keys {
		fmt.Fprintln(os.Stdout, key)
	}

	return nil
}

func printRecords(notes []models.Note, asCSV bool) error {
	header := []string{"ID", "TAG", "SIZE", "LAST UPDATE", "CREATION DATE", "TIME SPENT", "VERSION"}
	rows := make([][]string, len(notes))

	for i, n := range notes {
		rows[i] = []string{
			n.Key, n.Tag, n.ReadableSize(),
			timeago.English.Format(n.LastUpdate),
			timeago.English.Format(n.CreatedAt),
			n.TimeSpent.Round(time.Second).String(),
			strconv.Itoa(n.Version),
		}
	}

	if asCSV {
		for i, column := range header {
			header[i] = utils.ToPascalCase(column)
		}

		csvWriter := csv.NewWriter(os.Stdout)
		csvWriter.Comma = ';'

		csvWriter.Write(header)
		csvWriter.WriteAll(rows)
		csvWriter.Flush()

		return csvWriter.Error()
	}

	for i, column := range header {
		header[i] = utils.ToCamelCase(column)
	}

	content := make([]map[string]string, len(rows))

	for i := range content {
		content[i] = make(map[string]string, len(header))

		for j, column := range header {
			content[i][column] = rows[i][j]
		}
	}

	return json.NewEncoder(os.Stdout).Encode(content)
}

func printTable(cfg *config.App, notes []models.Note) {
	paint := func(code string) color.PrinterFace {
		if internal.NoColor {
			return color.Normal
		}

		return ui.GetPrinter(code)
	}

	headerPrinter, idPrinter, tagPrinter := paint(cfg.Colors.Two), paint(cfg.Colors.Three), paint(cfg.Colors.Four)
	sizePrinter, updatePrinter := paint(cfg.Colors.Five), paint(cfg.Colors.Six)
	spentPrinter, versionPrinter := paint(cfg.Colors.Eight), paint(cfg.Colors.Nine)

	rows := make([]table.Row, len(notes))

	for i, n := range notes {
		rows[i] = table.Row{
			idPrinter.Sprint(n.Key),
			tagPrinter.Sprint(n.Tag),
			updatePrinter.Sprint(timeago.English.Format(n.LastUpdate)),
			sizePrinter.Sprint(n.ReadableSize()),
			spentPrinter.Sprint(n.TimeSpent.Round(time.Second)),
			versionPrinter.Sprint(n.Version),
		}
	}

	header := table.Row{}
	for _, column := range []string{"ID", "TAG", "LAST UPDATE", "SIZE", "TIME SPENT", "VERSION"} {
		header = append(header, headerPrinter.Sprint(column))
	}

	t := table.NewWriter()
	t.SetOutputMirror(os.Stdout)
	t.AppendHeader(header)
	t.AppendRows(rows)
	t.SetStyle(table.Style{
		Box: table.StyleBoxDefault,
		Format: table.FormatOptions{
			Footer: text.FormatUpper,
			Header: text.FormatTitle,
			Row:    text.FormatDefault,
		},
		Options: table.OptionsNoBordersAndSeparators,
	})
	t.Render()
}
