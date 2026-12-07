package config

import (
	"fmt"
	"os"
	"runtime"

	"github.com/ProtonMail/go-appdir"
	"github.com/luisnquin/nao/v3/internal"
	"github.com/luisnquin/nao/v3/internal/ui"
	"github.com/luisnquin/nao/v3/internal/utils"
	"github.com/rs/zerolog"
	"gopkg.in/yaml.v3"
)

type (
	App struct {
		Editor              EditorConfig   `json:"editor"             yaml:"editor"`
		Theme               string         `json:"theme"              yaml:"theme"`
		ReadOnlyOnConflict  bool           `json:"readOnlyOnConflict" yaml:"readOnlyOnConflict"`
		DiscordRichPresence bool           `json:"discordRichPresence" yaml:"discordRichPresence"`
		Command             CommandOptions `json:"-"                  yaml:"-"`
		FS                  FSConfig       `json:"-"                  yaml:"-"`
		Colors              ui.ColorScheme `json:"-"                  yaml:"-"` // ???

		log *zerolog.Logger
	}

	EditorConfig struct {
		Name      string   `json:"name"      yaml:"name"`
		ExtraArgs []string `json:"extraArgs" yaml:"extraArgs"`
	}

	CommandOptions struct {
		Version VersionConfig `yaml:"version"`
		Ls      LsConfig      `yaml:"ls"`
	}
)

type (
	VersionConfig struct {
		NoColor bool   `yaml:"noColor,omitempty"`
		Color   string `yaml:"color,omitempty"`
	}

	LsConfig struct {
		KeySize int  `yaml:"keyLength,omitempty"`
		NoColor bool `yaml:"noColor,omitempty"`
		Columns []string
	}
)

var systemConfigFile = "/etc/nao/config.yml"

func New(logger *zerolog.Logger) (*App, error) {
	config := App{log: logger}

	if err := config.load(); err != nil {
		logger.Err(err).Msg("an error occurred while loading configuration")

		return nil, err
	}

	logger.Trace().Msgf("loading '%s' theme or default", config.Theme)

	config.updateTheme(config.Theme)

	return &config, nil
}

func (c *App) load() error {
	c.FS.dirs = appdir.New(internal.AppName)

	var files []string

	if utils.Contains([]string{"linux", "darwin"}, runtime.GOOS) {
		files = append(files, systemConfigFile)
	}

	files = append(files, c.FS.GetConfigFile())

	c.log.Trace().Strs("target configuration files", files).Msg("reading...")

	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil {
			c.log.Err(err).Str("file", file).Msg("failed attempt to stat, skipping...")

			continue
		}

		if info.IsDir() {
			return fmt.Errorf("config file %s is a directory", file)
		}

		c.log.Trace().Str("file", file).Msg("loading configuration file...")

		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}

		if err := yaml.Unmarshal(data, c); err != nil {
			return fmt.Errorf("config file %s is not a valid yaml: %w", file, err)
		}

		c.log.Trace().Msg("file loaded into memory successfully")
	}

	return nil
}
