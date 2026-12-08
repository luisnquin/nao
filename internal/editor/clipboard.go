package editor

import (
	"bytes"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

var (
	imageTypes      = []string{"image/png", "image/jpeg", "image/gif"}
	errNoClipboard  = errors.New("no clipboard tool found")
	imageExtensions = []string{".png", ".jpg", ".jpeg", ".gif"}
)

func has(name string) bool {
	_, err := exec.LookPath(name)

	return err == nil
}

var openFile = func(path string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}

	cmd := exec.Command(name, path)
	if err := cmd.Start(); err != nil {
		return err
	}

	go cmd.Wait() //nolint:errcheck

	return nil
}

func run(args ...string) ([]byte, error) {
	return exec.Command(args[0], args[1:]...).Output()
}

func readClipboard() ([]byte, string, error) {
	switch {
	case runtime.GOOS == "darwin":
		if out, err := run("osascript", "-e", "the clipboard as «class PNGf»"); err == nil {
			if img, ok := parseAppleData(out); ok {
				return img, "", nil
			}
		}

		text, err := run("pbpaste")

		return nil, string(text), err
	case os.Getenv("WAYLAND_DISPLAY") != "" && has("wl-paste"):
		return readTyped([]string{"wl-paste", "--list-types"}, func(mime string) []string {
			if mime == "" {
				return []string{"wl-paste", "--no-newline"}
			}

			return []string{"wl-paste", "--no-newline", "--type", mime}
		})
	case os.Getenv("DISPLAY") != "":
		return readTyped([]string{"xclip", "-selection", "clipboard", "-t", "TARGETS", "-o"}, func(mime string) []string {
			if mime == "" {
				return []string{"xclip", "-selection", "clipboard", "-o"}
			}

			return []string{"xclip", "-selection", "clipboard", "-t", mime, "-o"}
		})
	}

	return nil, "", errNoClipboard
}

func readTyped(list []string, get func(mime string) []string) ([]byte, string, error) {
	types, err := run(list...)
	if err != nil {
		return nil, "", err
	}

	offered := strings.Fields(string(types))

	for _, t := range imageTypes {
		if slices.Contains(offered, t) {
			img, err := run(get(t)...)

			return img, "", err
		}
	}

	text, err := run(get("")...)

	return nil, string(text), err
}

func parseAppleData(out []byte) ([]byte, bool) {
	s := strings.TrimSpace(string(out))

	s, ok := strings.CutPrefix(s, "«data PNGf")
	if !ok {
		return nil, false
	}

	img, err := hex.DecodeString(strings.TrimSuffix(s, "»"))

	return img, err == nil && bytes.HasPrefix(img, []byte("\x89PNG"))
}

func writeClipboard(text string) error {
	var args []string

	switch {
	case runtime.GOOS == "darwin":
		args = []string{"pbcopy"}
	case os.Getenv("WAYLAND_DISPLAY") != "" && has("wl-copy"):
		args = []string{"wl-copy"}
	case os.Getenv("DISPLAY") != "":
		args = []string{"xclip", "-selection", "clipboard", "-i"}
	default:
		return errNoClipboard
	}

	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin = strings.NewReader(text)

	return cmd.Run()
}

func imagePathFromPaste(s string) (string, bool) {
	s = strings.Trim(strings.TrimSpace(s), `"'`)
	if strings.ContainsRune(s, '\n') {
		return "", false
	}

	if u, err := url.Parse(s); err == nil && u.Scheme == "file" {
		s = u.Path
	}

	s = strings.ReplaceAll(s, `\ `, " ")

	if !slices.Contains(imageExtensions, strings.ToLower(filepath.Ext(s))) {
		return "", false
	}

	fi, err := os.Stat(s)

	return s, err == nil && fi.Mode().IsRegular()
}
