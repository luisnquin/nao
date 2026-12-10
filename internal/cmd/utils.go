package cmd

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"

	"github.com/luisnquin/nao/v3/internal"
	"github.com/luisnquin/nao/v3/internal/config"
	"github.com/luisnquin/nao/v3/internal/data"
	"github.com/luisnquin/nao/v3/internal/note"
	"github.com/luisnquin/nao/v3/internal/ui"
	"github.com/spf13/cobra"
)

func editorColors(cfg *config.App) ui.ColorScheme {
	if internal.NoColor {
		return ui.ColorScheme{}
	}

	return cfg.Colors
}

func RunEditor(ctx context.Context, editor, filePath string, args ...string) error {
	_, err := exec.LookPath(editor)
	if err != nil {
		return fmt.Errorf("unable to start editor, reason: %s", err.Error())
	}

	_, err = os.Stat(filePath)
	if err != nil {
		return fmt.Errorf("unable to stat file: %w", err)
	}

	args = append(args, filePath)

	bin := exec.CommandContext(ctx, editor, args...)
	bin.Stderr = os.Stderr
	bin.Stdout = os.Stdout
	bin.Stdin = os.Stdin

	return bin.Run()
}

func NewFileCached(config *config.App, key, content string) (string, error) {
	cacheDirPath := config.FS.GetCacheDir()

	err := os.MkdirAll(cacheDirPath, 0o700)
	if err != nil {
		return "", err
	}

	f, err := os.CreateTemp(cacheDirPath, key+"-*.tmp")
	if err != nil {
		return "", err
	}

	_, err = f.WriteString(content)
	if err != nil {
		return "", err
	}

	return f.Name(), f.Close()
}

func KeyTagCompletions(data *data.Buffer) func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return note.SearchKeyTagsByPrefix(toComplete, data), cobra.ShellCompDirectiveNoFileComp
	}
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()

	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func getReadOnlyFlag(editor string) string {
	switch editor {
	case internal.Nano:
		return "-v"
	case internal.NVim, internal.Vim:
		return "-R"
	}
	return ""
}

func resolveEditor(flag string, cfg *config.App) string {
	return cmp.Or(flag, cfg.Editor.Name, internal.Builtin)
}
