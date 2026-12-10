package cmd

import (
	"cmp"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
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
	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
	"github.com/xeonx/timeago"
)

func BuildLs(log *zerolog.Logger, cfg *config.App, buf *data.Buffer) *cobra.Command {
	var (
		quiet, long, asJSON, asCSV bool
		sortBy                     string
	)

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

			log.Trace().Str("by", sortBy).Msg("sorting notes")

			if err := sortNotes(notes, sortBy); err != nil {
				return err
			}

			if !long {
				for i := range notes {
					notes[i].Key = notes[i].Key[:note.ShortKeySize]
				}
			}

			if asCSV || asJSON {
				return printRecords(os.Stdout, notes, asCSV)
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
	flags.StringVarP(&sortBy, "sort", "s", "updated", "sort by updated, created, size, spent or tag")

	cmd.RegisterFlagCompletionFunc("sort", cobra.FixedCompletions(
		[]string{"updated", "created", "size", "spent", "tag"}, cobra.ShellCompDirectiveNoFileComp))

	return cmd
}

// sortNotes orders by tag ascending, everything else descending.
func sortNotes(notes []models.Note, by string) error {
	var order func(a, b models.Note) int

	switch by {
	case "updated":
		order = func(a, b models.Note) int { return b.LastUpdate.Compare(a.LastUpdate) }
	case "created":
		order = func(a, b models.Note) int { return b.CreatedAt.Compare(a.CreatedAt) }
	case "size":
		order = func(a, b models.Note) int { return cmp.Compare(b.Size(), a.Size()) }
	case "spent":
		order = func(a, b models.Note) int { return cmp.Compare(b.TimeSpent, a.TimeSpent) }
	case "tag":
		order = func(a, b models.Note) int { return strings.Compare(a.Tag, b.Tag) }
	default:
		return fmt.Errorf("unknown sort field %q", by)
	}

	slices.SortStableFunc(notes, order)

	return nil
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

type record struct {
	ID         string    `json:"id"`
	Tag        string    `json:"tag"`
	Size       int       `json:"size"`
	Lines      int       `json:"lines"`
	Words      int       `json:"words"`
	LastUpdate time.Time `json:"lastUpdate"`
	CreatedAt  time.Time `json:"createdAt,omitzero"`
	TimeSpent  int64     `json:"timeSpent"`
	Version    int       `json:"version"`
}

// printRecords writes notes for scripts: sizes in bytes, RFC3339 dates and time spent in seconds.
func printRecords(w io.Writer, notes []models.Note, asCSV bool) error {
	records := make([]record, len(notes))

	for i, n := range notes {
		lines := strings.Count(n.Content, "\n")
		if n.Content != "" && !strings.HasSuffix(n.Content, "\n") {
			lines++
		}

		records[i] = record{
			ID: n.Key, Tag: n.Tag, Size: n.Size(), Lines: lines, Words: len(strings.Fields(n.Content)),
			LastUpdate: n.LastUpdate, CreatedAt: n.CreatedAt,
			TimeSpent: int64(n.TimeSpent.Seconds()), Version: n.Version,
		}
	}

	if !asCSV {
		return json.NewEncoder(w).Encode(records)
	}

	csvWriter := csv.NewWriter(w)
	csvWriter.Write([]string{"id", "tag", "size", "lines", "words", "lastUpdate", "createdAt", "timeSpent", "version"})

	for _, r := range records {
		createdAt := ""
		if !r.CreatedAt.IsZero() {
			createdAt = r.CreatedAt.Format(time.RFC3339)
		}

		csvWriter.Write([]string{
			r.ID, r.Tag, strconv.Itoa(r.Size), strconv.Itoa(r.Lines), strconv.Itoa(r.Words),
			r.LastUpdate.Format(time.RFC3339), createdAt,
			strconv.FormatInt(r.TimeSpent, 10), strconv.Itoa(r.Version),
		})
	}

	csvWriter.Flush()

	return csvWriter.Error()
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
