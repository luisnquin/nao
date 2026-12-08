package cmd

import (
	"encoding/json"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/luisnquin/nao/v3/internal"
	"github.com/luisnquin/nao/v3/internal/config"
	"github.com/luisnquin/nao/v3/internal/ui"
	"github.com/rs/zerolog"
	"github.com/spf13/cobra"
)

type githubTagInfo struct {
	Name string `json:"name"`
}

var tagsUrl = "https://api.github.com/repos/luisnquin/nao/tags"

func versionFilePath(cfg *config.App) string {
	return path.Join(cfg.FS.GetCacheDir(), "version_info.json")
}

func BuildVersion(log *zerolog.Logger, cfg *config.App) *cobra.Command {
	log.Trace().Msg("the 'version' command has been created")

	return &cobra.Command{
		Use:               "version",
		Short:             "Print the nao version number",
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		PreRunE:           ensureVersionFile(log, cfg),
		RunE: func(cmd *cobra.Command, args []string) error {
			var b strings.Builder

			b.WriteString("nao (")
			b.WriteString(internal.Kind)
			b.WriteString(") ")
			b.WriteString(internal.Version)

			log.Trace().Msgf("'%s' but should be better, loading version info file...", b.String())

			b.WriteString(", ")

			f, err := os.Open(versionFilePath(cfg))
			if err == nil {
				var tag githubTagInfo

				log.Trace().Msg("decoding version info file...")

				err = json.NewDecoder(f).Decode(&tag)
				if err != nil {
					log.Err(err).Msg("error decoding latest version in version info file")

					return err
				}

				log.Trace().Msg("parsing remote version...")

				remoteVersion, err := semver.NewVersion(tag.Name)
				if err != nil {
					return err
				}

				log.Trace().Msg("parsing binary version...")

				b.WriteString(versionStatus(remoteVersion, semver.MustParse(internal.Version)))
			} else {
				log.Err(err).Msg("there was an error loading version file")

				b.WriteString("bleak...")
			}

			log.Trace().Msg("rendering current version...")

			ui.GetPrinter(cfg.Colors.One).Println(b.String())

			return nil
		},
	}
}

func versionStatus(remote, binary *semver.Version) string {
	switch {
	case binary.GreaterThan(remote):
		return "unstable!"
	case !remote.GreaterThan(binary):
		return "updated!"
	}

	diffPrinter, diffLabel, diff := ui.GetPrinter("#7925c2"), "?", 0

	if majorDiff := remote.Major() - binary.Major(); majorDiff > 0 {
		diffPrinter, diffLabel, diff = ui.GetPrinter("#b32d3a"), "major", int(majorDiff)
	} else if minorDiff := remote.Minor() - binary.Minor(); minorDiff > 0 {
		diffPrinter, diffLabel, diff = ui.GetPrinter("#ded55b"), "minor", int(minorDiff)
	} else if patchDiff := remote.Patch() - binary.Patch(); patchDiff > 0 {
		diffPrinter, diffLabel, diff = ui.GetPrinter("#8a8a8a"), "patch", int(patchDiff)
	}

	if diff > 1 && diffLabel == "patch" {
		diffLabel += "es"
	} else if diff > 1 {
		diffLabel += "s"
	}

	return "outdated " + diffPrinter.Sprintf("(↓%d %s)", diff, diffLabel)
}

func ensureVersionFile(log *zerolog.Logger, cfg *config.App) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		client := http.Client{Timeout: time.Second}
		hoursToDeemItObsolete := time.Hour * 12

		filePath := versionFilePath(cfg)

		log.Trace().
			Str("http client timeout", client.Timeout.String()).
			Str("version file path", filePath).
			Str("hours to consider it obsolete", hoursToDeemItObsolete.String()).
			Send()

		info, err := os.Stat(filePath)
		if err != nil && !os.IsNotExist(err) {
			log.Err(err).Msg("unexpected error in stat")

			return err
		}

		if info != nil {
			if info.IsDir() {
				log.Trace().Msg("wait what, why is the file a directory? Whatever, it will be erased")

				if err = os.RemoveAll(filePath); err != nil {
					log.Err(err).Msg("damn, unexpected error removing directory")

					return err
				}
			}

			// The minimum time that should be passed before to
			// not consider the file obsolete
			minTime := time.Now().Add(-hoursToDeemItObsolete)

			if info.Size() != 0 && !info.ModTime().Before(minTime) {
				log.Trace().Msg("version file not obsolete yet")

				return nil
			}

			log.Trace().Msg("version file is obsolete")
		} else {
			log.Trace().Msg("a new version file will be created")
		}

		log.Trace().Msg("creating request...")

		req, err := http.NewRequestWithContext(cmd.Context(), http.MethodGet, tagsUrl, http.NoBody)
		if err != nil {
			log.Err(err).Msg("there was an error creating the request, but it's not important")

			return nil
		}

		req.Header.Set("Accept", "application/vnd.github+json")
		req.URL.RawQuery = "per_page=1"

		log.Trace().Msgf("sending request to '%s' to bring the last version...", tagsUrl)

		res, err := client.Do(req)
		if err != nil {
			log.Err(err).Msg("there was an error sending the request, but it's not important")

			return nil
		}

		defer res.Body.Close()

		if res.StatusCode != http.StatusOK {
			log.Warn().Int("status", res.StatusCode).Msg("unexpected response status, skipping version check")

			return nil
		}

		var tags []githubTagInfo

		if err := json.NewDecoder(res.Body).Decode(&tags); err != nil || len(tags) == 0 {
			log.Warn().Err(err).Int("tags", len(tags)).Msg("unable to read the latest version, skipping version check")

			return nil
		}

		log.Trace().Interface("last version", tags[0]).Send()

		content, err := json.Marshal(tags[0])
		if err != nil {
			return err
		}

		if err := os.MkdirAll(cfg.FS.GetCacheDir(), 0o700); err != nil {
			log.Err(err).Msg("unable to create cache directory")

			return nil
		}

		if err := os.WriteFile(filePath, content, internal.PermReadWrite); err != nil {
			log.Err(err).Msg("there was an error creating/updating the version file")
		}

		return nil
	}
}
