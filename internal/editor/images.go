package editor

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
	"github.com/luisnquin/nao/v3/internal/data"
)

const (
	cellW     = 10
	cellH     = 20
	maxRows   = 16
	maxCols   = 200
	maxPixels = 50_000_000
	queryID   = 31
	// IDs travel as 256-color foregrounds; 0-15 could be rewritten to basic SGR colors.
	firstID = 16
	lastID  = 255
)

var refRe = regexp.MustCompile(`!\[[^\]\n]*\]\(nao:([0-9a-f]{16})\.png\)`)

type placement struct{ id, cols, rows int }

func imageRef(hash string) string { return "![image](nao:" + hash + ".png)" }

func storeImage(dir string, raw []byte) (string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("unsupported image: %w", err)
	}

	if cfg.Width*cfg.Height > maxPixels {
		return "", errors.New("image too large")
	}

	if format != "png" {
		img, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			return "", fmt.Errorf("unreadable image: %w", err)
		}

		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return "", err
		}

		raw = buf.Bytes()
	}

	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:8])
	path := filepath.Join(dir, hash+".png")

	if _, err := os.Stat(path); err == nil {
		return hash, nil
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}

	return hash, data.WriteFileAtomic(path, raw)
}

func fit(id, w, h, cols, rows int, grow bool) placement {
	cols, rows = max(cols, 1), max(rows, 1)

	scale := min(float64(cols*cellW)/float64(w), float64(rows*cellH)/float64(h))
	if !grow {
		scale = min(scale, 1)
	}

	return placement{
		id:   id,
		cols: min(cols, max(1, int(math.Ceil(float64(w)*scale/cellW)))),
		rows: min(rows, max(1, int(math.Ceil(float64(h)*scale/cellH)))),
	}
}

func placementOpts(p placement) []string {
	return []string{"U=1", "i=" + strconv.Itoa(p.id), "p=1", "c=" + strconv.Itoa(p.cols), "r=" + strconv.Itoa(p.rows), "q=2"}
}

func transmit(p placement, raw []byte) string {
	payload := base64.StdEncoding.EncodeToString(raw)

	var sb strings.Builder

	for i := 0; i < len(payload); i += kitty.MaxChunkSize {
		end := min(i+kitty.MaxChunkSize, len(payload))

		opts := []string{"q=2", "m=0"}
		if end < len(payload) {
			opts[1] = "m=1"
		}

		if i == 0 {
			opts = append(append([]string{"a=T", "f=100"}, placementOpts(p)...), opts[1])
		}

		sb.WriteString(kittyGraphics([]byte(payload[i:end]), opts...))
	}

	return sb.String()
}

func place(p placement) string {
	return kittyGraphics(nil, append([]string{"a=p"}, placementOpts(p)...)...)
}

func deleteImage(id int) string {
	return kittyGraphics(nil, "a=d", "d=I", "i="+strconv.Itoa(id), "q=2")
}

// tmux drops APC sequences unless wrapped in its DCS passthrough (needs allow-passthrough on).
func kittyGraphics(payload []byte, opts ...string) string {
	seq := ansi.KittyGraphics(payload, opts...)
	if os.Getenv("TMUX") != "" {
		return ansi.TmuxPassthrough(seq)
	}

	return seq
}

func graphicsQuery() string {
	return kittyGraphics([]byte("AAAA"), "i="+strconv.Itoa(queryID), "s=1", "v=1", "a=q", "t=d", "f=24")
}

func placeholderRow(p placement, row int) string {
	var sb strings.Builder

	fmt.Fprintf(&sb, "\x1b[38;5;%dm", p.id)

	for c := range p.cols {
		sb.WriteRune(kitty.Placeholder)
		sb.WriteRune(kitty.Diacritic(row))
		sb.WriteRune(kitty.Diacritic(c))
	}

	sb.WriteString("\x1b[39m")

	return sb.String()
}
