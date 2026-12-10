package editor

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
	"github.com/luisnquin/nao/v3/internal/ui"
)

func typeText(b *buffer, s string) {
	for _, r := range s {
		kind := editType
		if r == ' ' {
			kind = editOther
		}

		b.checkpoint(kind)
		b.insert(string(r))
	}
}

func TestBufferEditing(t *testing.T) {
	b := newBuffer("one\r\ntwo")
	b.cur = pos{0, 3}
	b.insert("X\nY")

	if got := b.String(); got != "oneX\nY\ntwo" || b.cur != (pos{1, 1}) {
		t.Fatalf("insert: %q %v", got, b.cur)
	}

	b.cur = pos{1, 0}
	b.backspace()

	if got := b.String(); got != "oneXY\ntwo" || b.cur != (pos{0, 4}) {
		t.Fatalf("backspace join: %q %v", got, b.cur)
	}

	b.anchor, b.cur = &pos{0, 3}, pos{1, 1}
	if a, z, _ := b.selection(); b.text(a, z) != "XY\nt" {
		t.Fatalf("selection text: %q", b.text(a, z))
	}

	b.deleteSelection()

	if got := b.String(); got != "onewo" {
		t.Fatalf("delete selection: %q", got)
	}

	b = newBuffer("👍🏽x")
	b.end()
	b.left()
	b.left()

	if b.cur.col != 0 {
		t.Fatalf("left must skip a whole grapheme, col=%d", b.cur.col)
	}
}

func TestUndoGroupsWords(t *testing.T) {
	b := newBuffer("")
	typeText(b, "ab cd")

	for _, want := range []string{"ab ", "ab", ""} {
		b.undo()

		if got := b.String(); got != want {
			t.Fatalf("undo: got %q, want %q", got, want)
		}
	}

	b.redo()

	if got := b.String(); got != "ab" {
		t.Fatalf("redo: %q", got)
	}
}

func TestWordMoves(t *testing.T) {
	b := newBuffer("foo.bar_baz  qux")
	b.wordRight()

	if b.cur.col != 3 {
		t.Fatalf("wordRight: %d", b.cur.col)
	}

	b.wordRight()

	if b.cur.col != 11 {
		t.Fatalf("wordRight over underscore: %d", b.cur.col)
	}

	b.end()
	b.wordLeft()

	if b.cur.col != 13 {
		t.Fatalf("wordLeft: %d", b.cur.col)
	}

	b.deleteWordBack()

	if got := b.String(); got != "foo.qux" {
		t.Fatalf("deleteWordBack: %q", got)
	}
}

func TestWrapAndRows(t *testing.T) {
	segs := wrap("hello world foo", 8)
	want := [][2]int{{0, 6}, {6, 12}, {12, 15}}

	if len(segs) != len(want) {
		t.Fatalf("wrap: %v", segs)
	}

	for i := range want {
		if segs[i] != want[i] {
			t.Fatalf("wrap: %v", segs)
		}
	}

	img := placement{id: 16, cols: 2, rows: 2}
	rows := buildLayout([]string{"hello world foo", "ref", "z"}, 8, func(line string) []placement {
		if line == "ref" {
			return []placement{img}
		}

		return nil
	})

	if len(rows) != 7 || rows[4].img == nil || rows[6].line != 2 {
		t.Fatalf("layout: %+v", rows)
	}

	if i := rowOf(rows, pos{0, 6}); i != 1 {
		t.Fatalf("rowOf start of wrapped row: %d", i)
	}

	if i := rowOf(rows, pos{0, 15}); i != 2 {
		t.Fatalf("rowOf line end: %d", i)
	}

	if c := colAt([]string{"hello world foo"}, rows[0], 50); c != 5 {
		t.Fatalf("colAt past a wrapped row must stay on it: %d", c)
	}
}

func TestImageRefsAndPlaceholders(t *testing.T) {
	ref := imageRef("0123456789abcdef")
	if m := refRe.FindStringSubmatch("see " + ref + " here"); m == nil || m[1] != "0123456789abcdef" {
		t.Fatalf("ref regex: %v", m)
	}

	row := placeholderRow(placement{id: 20, cols: 2, rows: 1}, 1)
	cell := string([]rune{kitty.Placeholder, kitty.Diacritic(1), kitty.Diacritic(1)})

	if !strings.HasPrefix(row, "\x1b[38;5;20m") || !strings.Contains(row, cell) {
		t.Fatalf("placeholder row: %q", row)
	}

	if p := fit(16, 4000, 100, 80, maxRows, false); p.cols != 80 || p.rows != 1 {
		t.Fatalf("fit wide: %+v", p)
	}

	if p := fit(16, 100, 4000, 80, maxRows, false); p.rows != maxRows {
		t.Fatalf("fit tall: %+v", p)
	}
}

func testImage(t *testing.T, enc func(*bytes.Buffer, image.Image) error) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 30, 40))
	img.Set(1, 1, color.RGBA{255, 0, 0, 255})

	var buf bytes.Buffer
	if err := enc(&buf, img); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

func pngBytes(t *testing.T) []byte {
	return testImage(t, func(b *bytes.Buffer, i image.Image) error { return png.Encode(b, i) })
}

func TestStoreImage(t *testing.T) {
	dir := t.TempDir()
	raw := pngBytes(t)

	h1, err := storeImage(dir, raw)
	if err != nil {
		t.Fatal(err)
	}

	h2, _ := storeImage(dir, raw)
	if h1 != h2 || len(h1) != 16 {
		t.Fatalf("hash not stable: %s %s", h1, h2)
	}

	jpg := testImage(t, func(b *bytes.Buffer, i image.Image) error { return jpeg.Encode(b, i, nil) })

	h3, err := storeImage(dir, jpg)
	if err != nil {
		t.Fatal(err)
	}

	stored, _ := os.ReadFile(filepath.Join(dir, h3+".png"))
	if _, format, err := image.DecodeConfig(bytes.NewReader(stored)); err != nil || format != "png" {
		t.Fatalf("jpeg not converted: %s %v", format, err)
	}

	if _, err := storeImage(dir, []byte("not an image")); err == nil {
		t.Fatal("garbage accepted")
	}
}

func TestPasteDetection(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "my shot.PNG")

	if err := os.WriteFile(path, pngBytes(t), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, in := range []string{path, "'" + path + "'", strings.ReplaceAll(path, " ", `\ `), "file://" + strings.ReplaceAll(path, " ", "%20") + "\n"} {
		if got, ok := imagePathFromPaste(in); !ok || got != path {
			t.Fatalf("%q: got %q %v", in, got, ok)
		}
	}

	for _, in := range []string{"hello", filepath.Join(dir, "missing.png"), path + "\nmore"} {
		if _, ok := imagePathFromPaste(in); ok {
			t.Fatalf("%q detected as image", in)
		}
	}

	img, ok := parseAppleData([]byte("«data PNGf89504E470D0A»\n"))
	if !ok || !bytes.Equal(img, []byte("\x89PNG\r\n")) {
		t.Fatalf("apple data: %q %v", img, ok)
	}
}

func press(m *model, keystroke string) tea.Cmd {
	k := tea.KeyPressMsg{}

	for _, part := range strings.Split(keystroke, "+") {
		switch part {
		case "ctrl":
			k.Mod |= tea.ModCtrl
		case "shift":
			k.Mod |= tea.ModShift
		default:
			k.Code = []rune(part)[0]
		}
	}

	_, cmd := m.Update(k)

	return cmd
}

func typeKeys(m *model, s string) {
	for _, r := range s {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func TestModelSaveAndQuitGuard(t *testing.T) {
	var saved string

	m := newModel(Options{Title: "t", Content: "x", Save: func(s string) error { saved = s; return nil }})
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	typeKeys(m, "ab")

	if press(m, "ctrl+q") != nil || !m.asking {
		t.Fatal("dirty quit must ask first")
	}

	if press(m, "x") != nil || func() tea.Cmd { _, c := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape}); return c }() != nil || m.asking || m.buf.String() != "abx" {
		t.Fatal("esc must cancel the prompt and keep the buffer")
	}

	press(m, "ctrl+s")

	if saved != "abx" || m.dirty() {
		t.Fatalf("save: %q dirty=%v", saved, m.dirty())
	}

	if press(m, "ctrl+q") == nil {
		t.Fatal("clean quit must quit")
	}

	typeKeys(m, "c")

	if press(m, "ctrl+x") != nil || !m.asking {
		t.Fatal("dirty ctrl+x must ask first")
	}

	if press(m, "y") == nil || saved != "abcx" {
		t.Fatalf("y must save and quit, saved %q", saved)
	}

	typeKeys(m, "d")
	press(m, "ctrl+x")

	if press(m, "n") == nil || saved != "abcx" {
		t.Fatal("n must quit without saving")
	}

	fail := newModel(Options{Save: func(string) error { return os.ErrPermission }})
	fail.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	typeKeys(fail, "z")
	press(fail, "ctrl+x")

	if press(fail, "y") != nil || !strings.HasPrefix(fail.status, "save failed") {
		t.Fatal("a failed save must keep the editor open")
	}

	if !strings.Contains(ansi.Strip(m.View().Content), " t ") {
		t.Fatal("status bar missing title")
	}
}

func TestCtrlJInsertsNewline(t *testing.T) {
	m := newModel(Options{})
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	typeKeys(m, "a")
	press(m, "ctrl+j")
	typeKeys(m, "b")

	if got := m.buf.String(); got != "a\nb" {
		t.Fatalf("got %q", got)
	}
}

func TestParagraphJump(t *testing.T) {
	m := newModel(Options{Content: "a\nb\n\nc\nd\n\n\ne"})
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})

	for _, want := range []int{3, 7, 7} {
		m.Update(tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModCtrl})

		if m.buf.cur != (pos{want, 0}) {
			t.Fatalf("ctrl+down: got %v, want line %d", m.buf.cur, want)
		}
	}

	for _, want := range []int{3, 0} {
		m.Update(tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModCtrl})

		if m.buf.cur != (pos{want, 0}) {
			t.Fatalf("ctrl+up: got %v, want line %d", m.buf.cur, want)
		}
	}
}

func TestModelReadOnly(t *testing.T) {
	m := newModel(Options{Content: "keep", ReadOnly: true, Save: func(string) error { t.Fatal("saved"); return nil }})
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	typeKeys(m, "zz")
	press(m, "ctrl+s")

	if m.buf.String() != "keep" || m.status != "read-only" {
		t.Fatalf("read-only edited: %q %q", m.buf.String(), m.status)
	}
}

func TestRendererKeepsPlaceholders(t *testing.T) {
	dir := t.TempDir()

	hash, err := storeImage(dir, pngBytes(t))
	if err != nil {
		t.Fatal(err)
	}

	cell := string([]rune{kitty.Placeholder, kitty.Diacritic(0), kitty.Diacritic(0)})

	for _, profile := range []colorprofile.Profile{colorprofile.TrueColor, colorprofile.ANSI256} {
		m := newModel(Options{Content: "a\n" + imageRef(hash), ImageDir: dir, Save: func(string) error { return nil }})
		m.graphics = true

		var out bytes.Buffer

		p := tea.NewProgram(m, tea.WithInput(nil), tea.WithOutput(&out), tea.WithWindowSize(40, 10), tea.WithColorProfile(profile))

		go func() {
			time.Sleep(300 * time.Millisecond)
			p.Quit()
		}()

		if _, err := p.Run(); err != nil {
			t.Fatal(err)
		}

		if s := out.String(); !strings.Contains(s, "38;5;16m") || !strings.Contains(s, cell) || !strings.Contains(s, "a=T") {
			t.Fatalf("%v: placeholders lost in render: %q", profile, s)
		}
	}
}

func TestViewUsesTheme(t *testing.T) {
	m := newModel(Options{Title: "t", Content: "hello\nworld", Colors: ui.Theme("rose-pine"), Save: func(string) error { return nil }})
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	m.buf.anchor, m.buf.cur = &pos{0, 0}, pos{0, 3}

	v := m.View()
	if !strings.Contains(v.Content, "38;2;235;188;186") || !strings.Contains(v.Content, "48;2;156;207;216") {
		t.Fatalf("theme colors missing: %q", v.Content)
	}

	if strings.Contains(v.Content, "\x1b[7m") {
		t.Fatal("reverse video with a hex theme")
	}

	if v.Cursor.X != m.gutter()+3 {
		t.Fatalf("cursor x=%d", v.Cursor.X)
	}

	if p, _ := m.posAt(m.gutter(), 1); p != (pos{1, 0}) {
		t.Fatalf("click maps to %v", p)
	}
}

func TestImageViewer(t *testing.T) {
	dir := t.TempDir()

	hash, err := storeImage(dir, pngBytes(t))
	if err != nil {
		t.Fatal(err)
	}

	m := newModel(Options{Content: imageRef(hash), ImageDir: dir, Save: func(string) error { return nil }})
	m.graphics, m.idColors = true, true
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	inline := *m.rows[1].img
	m.Update(tea.MouseClickMsg{X: m.gutter(), Y: 1, Button: tea.MouseLeft})

	if m.viewing == nil || m.viewing.want.rows != 23 || m.viewing.want.cols != 35 {
		t.Fatalf("viewer placement: %+v", m.viewing)
	}

	if s := m.View().Content; !strings.Contains(s, placeholderRow(m.viewing.want, 22)) {
		t.Fatalf("viewer rows missing: %q", s)
	}

	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})

	if m.viewing != nil || m.pics[hash].want != inline {
		t.Fatalf("viewer did not close: %+v", m.pics[hash])
	}
}

func TestImageLinkFallback(t *testing.T) {
	dir := t.TempDir()

	hash, err := storeImage(dir, pngBytes(t))
	if err != nil {
		t.Fatal(err)
	}

	var opened string

	orig := openFile
	openFile = func(path string) error { opened = path; return nil }

	t.Cleanup(func() { openFile = orig })

	m := newModel(Options{Content: "x " + imageRef(hash), ImageDir: dir, Save: func(string) error { return nil }})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 10})

	if !strings.Contains(m.View().Content, "\x1b[4m") {
		t.Fatal("image ref not underlined without inline graphics")
	}

	m.Update(tea.MouseClickMsg{X: m.gutter(), Y: 0, Button: tea.MouseLeft})

	if opened != "" {
		t.Fatalf("click outside the ref opened %q", opened)
	}

	m.Update(tea.MouseClickMsg{X: m.gutter() + 4, Y: 0, Button: tea.MouseLeft})

	if opened != filepath.Join(dir, hash+".png") {
		t.Fatalf("opened %q", opened)
	}
}

func TestImageRefIsAtomic(t *testing.T) {
	ref := imageRef("0123456789abcdef")
	z := 1 + len(ref)

	b := newBuffer("a" + ref + "b")
	b.cur = pos{0, 1}
	b.right()

	if b.cur.col != z {
		t.Fatalf("right must jump over the ref: %d", b.cur.col)
	}

	b.left()

	if b.cur.col != 1 {
		t.Fatalf("left must jump over the ref: %d", b.cur.col)
	}

	b.deleteForward()

	if got := b.String(); got != "ab" {
		t.Fatalf("delete forward: %q", got)
	}

	b = newBuffer("a" + ref + "b")
	b.cur = pos{0, z}
	b.backspace()

	if got := b.String(); got != "ab" {
		t.Fatalf("backspace: %q", got)
	}

	b = newBuffer("a" + ref + "b")
	b.cur = pos{0, z}
	b.deleteWordBack()

	if got := b.String(); got != "ab" {
		t.Fatalf("delete word back: %q", got)
	}

	if c := nearest("a"+ref, 3); c != 1 {
		t.Fatalf("nearest start: %d", c)
	}

	if c := nearest("a"+ref, z-2); c != z {
		t.Fatalf("nearest end: %d", c)
	}
}

func TestGraphicsTmuxPassthrough(t *testing.T) {
	t.Setenv("TMUX", "")

	if q := graphicsQuery(); !strings.HasPrefix(q, "\x1b_G") {
		t.Fatalf("bare query = %q", q)
	}

	t.Setenv("TMUX", "/tmp/tmux-1000/default,1,0")

	if q := graphicsQuery(); !strings.HasPrefix(q, "\x1bPtmux;\x1b\x1b_G") || !strings.HasSuffix(q, "\x1b\x1b\\\x1b\\") {
		t.Fatalf("tmux query = %q", q)
	}
}
