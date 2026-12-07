package editor

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

const (
	wheelStep = 3
	hints     = "^S save  ^X exit  ^V paste  ^C copy"
)

type Options struct {
	Title    string
	Content  string
	ReadOnly bool
	ImageDir string
	Save     func(string) error
}

type picture struct {
	w, h, id   int
	path       string
	want, sent placement
}

type clipboardMsg struct {
	img  []byte
	text string
	err  error
}

type model struct {
	opts          Options
	buf           *buffer
	saved         string
	width, height int
	scroll        int
	goalX         int
	rows          []row
	status        string
	confirmQuit   bool
	dragging      bool
	graphics      bool
	// The renderer downsamples colors, and image IDs travel as 256-color foregrounds.
	idColors bool
	pics     map[string]*picture
	nextID   int
}

func newModel(opts Options) *model {
	m := &model{opts: opts, buf: newBuffer(opts.Content), goalX: -1, pics: map[string]*picture{}, nextID: firstID}
	m.saved = m.buf.String()

	return m
}

func Run(ctx context.Context, opts Options) error {
	_, err := tea.NewProgram(newModel(opts), tea.WithContext(ctx)).Run()

	return err
}

func (m *model) Init() tea.Cmd {
	return tea.Raw(graphicsQuery())
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.handle(msg)
	m.relayout()

	if _, ok := msg.(tea.MouseWheelMsg); !ok {
		m.ensureVisible()
	}

	m.scroll = max(0, min(m.scroll, len(m.rows)-m.textHeight()))

	return m, tea.Batch(cmd, m.syncImages())
}

func (m *model) handle(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.ColorProfileMsg:
		m.idColors = msg.Profile == colorprofile.TrueColor || msg.Profile == colorprofile.ANSI256
	case uv.KittyGraphicsEvent:
		if msg.Options.ID == queryID && string(msg.Payload) == "OK" {
			m.graphics = true
		}
	case tea.KeyPressMsg:
		return m.key(msg)
	case tea.PasteMsg:
		m.paste(msg.Content)
	case clipboardMsg:
		switch {
		case msg.err != nil:
			m.status = "clipboard: " + msg.err.Error()
		case len(msg.img) > 0:
			m.attach(msg.img)
		case msg.text != "":
			m.paste(msg.text)
		default:
			m.status = "clipboard is empty"
		}
	case tea.MouseClickMsg:
		p, ok := m.posAt(msg.X, msg.Y)
		if msg.Button != tea.MouseLeft || !ok {
			break
		}

		if msg.Mod.Contains(tea.ModShift) {
			m.buf.extend(true)
		} else {
			m.buf.anchor = &p
		}

		m.buf.cur, m.buf.lastEdit, m.goalX, m.dragging = p, editNone, -1, true
	case tea.MouseMotionMsg:
		if p, ok := m.posAt(msg.X, msg.Y); ok && m.dragging {
			m.buf.cur = p
		}
	case tea.MouseReleaseMsg:
		m.dragging = false

		return m.copySelection()
	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelUp:
			m.scroll -= wheelStep
		case tea.MouseWheelDown:
			m.scroll += wheelStep
		}
	}

	return nil
}

func (m *model) key(msg tea.KeyPressMsg) tea.Cmd {
	confirmQuit := m.confirmQuit
	m.confirmQuit, m.status = false, ""

	switch msg.Keystroke() {
	case "ctrl+s":
		m.save()
	case "ctrl+q":
		return m.quit(confirmQuit)
	case "ctrl+c":
		if _, _, ok := m.buf.selection(); ok {
			return m.copySelection()
		}

		return m.quit(confirmQuit)
	case "ctrl+x":
		if _, _, ok := m.buf.selection(); !ok {
			return m.quit(true)
		}

		cmd := m.copySelection()
		m.edit(editOther, func() { m.buf.deleteSelection() })

		return cmd
	case "ctrl+a":
		m.buf.selectAll()
	case "ctrl+z":
		m.edit(editNone, func() { m.buf.undo() })
	case "ctrl+y", "ctrl+shift+z":
		m.edit(editNone, func() { m.buf.redo() })
	case "ctrl+v":
		if m.opts.ReadOnly {
			m.status = "read-only"

			return nil
		}

		return func() tea.Msg {
			img, text, err := readClipboard()

			return clipboardMsg{img, text, err}
		}
	case "esc":
		m.buf.anchor = nil
	case "enter", "shift+enter":
		m.edit(editOther, m.buf.newline)
	case "backspace", "shift+backspace":
		m.edit(editDelete, m.buf.backspace)
	case "delete":
		m.edit(editDelete, m.buf.deleteForward)
	case "ctrl+w", "alt+backspace", "ctrl+backspace":
		m.edit(editOther, m.buf.deleteWordBack)
	case "tab":
		m.edit(editOther, func() { m.buf.insert("\t") })
	default:
		return m.navigate(msg)
	}

	return nil
}

func (m *model) navigate(msg tea.KeyPressMsg) tea.Cmd {
	shift := msg.Mod.Contains(tea.ModShift)

	switch strings.Replace(msg.Keystroke(), "shift+", "", 1) {
	case "left":
		m.move(shift, m.buf.left)
	case "right":
		m.move(shift, m.buf.right)
	case "ctrl+left", "alt+left":
		m.move(shift, m.buf.wordLeft)
	case "ctrl+right", "alt+right":
		m.move(shift, m.buf.wordRight)
	case "home":
		m.move(shift, m.buf.home)
	case "end":
		m.move(shift, m.buf.end)
	case "ctrl+home":
		m.move(shift, m.buf.docStart)
	case "ctrl+end":
		m.move(shift, m.buf.docEnd)
	case "up":
		m.vertical(shift, -1)
	case "down":
		m.vertical(shift, 1)
	case "pgup":
		m.vertical(shift, -m.textHeight())
	case "pgdown":
		m.vertical(shift, m.textHeight())
	default:
		if msg.Text == "" || msg.Mod.Contains(tea.ModCtrl) || msg.Mod.Contains(tea.ModAlt) {
			return nil
		}

		kind := editType
		if msg.Text == " " {
			kind = editOther
		}

		m.edit(kind, func() { m.buf.insert(msg.Text) })
	}

	return nil
}

func (m *model) edit(kind editKind, f func()) {
	if m.opts.ReadOnly {
		m.status = "read-only"

		return
	}

	if kind != editNone {
		m.buf.checkpoint(kind)
	}

	f()

	m.goalX = -1
}

func (m *model) move(shift bool, f func()) {
	m.buf.extend(shift)
	f()

	m.buf.lastEdit, m.goalX = editNone, -1
}

func (m *model) vertical(shift bool, delta int) {
	if len(m.rows) == 0 {
		return
	}

	m.buf.extend(shift)
	m.buf.lastEdit = editNone

	i := rowOf(m.rows, m.buf.cur)
	if m.goalX < 0 {
		m.goalX = m.xOf(i)
	}

	step, target := 1, i
	if delta < 0 {
		step, delta = -1, -delta
	}

	for ; delta > 0; delta-- {
		j := target + step
		for j >= 0 && j < len(m.rows) && m.rows[j].img != nil {
			j += step
		}

		if j < 0 || j >= len(m.rows) {
			break
		}

		target = j
	}

	switch r := m.rows[target]; {
	case target != i:
		m.buf.cur = pos{r.line, colAt(m.buf.lines, r, m.goalX)}
	case step < 0:
		m.buf.docStart()
	default:
		m.buf.docEnd()
	}
}

func (m *model) save() {
	if m.opts.ReadOnly {
		m.status = "read-only"

		return
	}

	s := m.buf.String()
	if err := m.opts.Save(s); err != nil {
		m.status = "save failed: " + err.Error()

		return
	}

	m.saved, m.status = s, "saved"
}

func (m *model) dirty() bool { return m.buf.String() != m.saved }

func (m *model) quit(confirmed bool) tea.Cmd {
	if m.dirty() && !confirmed {
		m.confirmQuit, m.status = true, "unsaved changes, press again to quit"

		return nil
	}

	var sb strings.Builder

	for _, p := range m.pics {
		if p != nil && p.sent.id != 0 {
			sb.WriteString(deleteImage(p.id))
		}
	}

	return tea.Sequence(tea.Raw(sb.String()), tea.Quit)
}

func (m *model) copySelection() tea.Cmd {
	a, z, ok := m.buf.selection()
	if !ok {
		return nil
	}

	s := m.buf.text(a, z)
	m.status = "copied"

	return func() tea.Msg {
		if err := writeClipboard(s); err != nil {
			return tea.SetClipboard(s)()
		}

		return nil
	}
}

func (m *model) paste(s string) {
	if path, ok := imagePathFromPaste(s); ok && m.opts.ImageDir != "" {
		raw, err := os.ReadFile(path)
		if err == nil {
			m.attach(raw)

			return
		}
	}

	m.edit(editOther, func() { m.buf.insert(s) })
}

func (m *model) attach(raw []byte) {
	if m.opts.ImageDir == "" {
		m.status = "images are disabled"

		return
	}

	hash, err := storeImage(m.opts.ImageDir, raw)
	if err != nil {
		m.status = err.Error()

		return
	}

	m.edit(editOther, func() { m.buf.insertBlock(imageRef(hash)) })
}

func (m *model) picture(hash string) *picture {
	if p, ok := m.pics[hash]; ok {
		return p
	}

	var p *picture

	path := filepath.Join(m.opts.ImageDir, hash+".png")
	if f, err := os.Open(path); err == nil && m.nextID <= lastID {
		cfg, _, err := image.DecodeConfig(f)
		if err == nil && cfg.Width > 0 && cfg.Height > 0 {
			p = &picture{w: cfg.Width, h: cfg.Height, id: m.nextID, path: path}
			m.nextID++
		}

		f.Close()
	}

	m.pics[hash] = p

	return p
}

func (m *model) placements(line string) []placement {
	if !m.graphics || !m.idColors || m.opts.ImageDir == "" {
		return nil
	}

	var out []placement

	for _, match := range refRe.FindAllStringSubmatch(line, -1) {
		if p := m.picture(match[1]); p != nil {
			p.want = fit(p.id, p.w, p.h, m.width-1)
			out = append(out, p.want)
		}
	}

	return out
}

func (m *model) syncImages() tea.Cmd {
	var sb strings.Builder

	for _, p := range m.pics {
		if p == nil || p.want.id == 0 || p.want == p.sent {
			continue
		}

		if p.sent.id == 0 {
			raw, err := os.ReadFile(p.path)
			if err != nil {
				continue
			}

			sb.WriteString(transmit(p.want, raw))
		} else {
			sb.WriteString(place(p.want))
		}

		p.sent = p.want
	}

	if sb.Len() == 0 {
		return nil
	}

	return tea.Raw(sb.String())
}

func (m *model) textHeight() int { return max(m.height-1, 1) }

func (m *model) relayout() {
	if m.width > 0 {
		m.rows = buildLayout(m.buf.lines, m.width-1, m.placements)
	}
}

func (m *model) ensureVisible() {
	i := rowOf(m.rows, m.buf.cur)
	m.scroll = min(m.scroll, i)
	m.scroll = max(m.scroll, i-m.textHeight()+1)
}

func (m *model) xOf(i int) int {
	r := m.rows[i]

	return width(m.buf.lines[r.line][r.start:m.buf.cur.col])
}

func (m *model) posAt(x, y int) (pos, bool) {
	if len(m.rows) == 0 {
		return pos{}, false
	}

	i := m.scroll + max(0, min(y, m.textHeight()-1))
	if i >= len(m.rows) {
		last := len(m.buf.lines) - 1

		return pos{last, len(m.buf.lines[last])}, true
	}

	for m.rows[i].img != nil {
		i--
	}

	return pos{m.rows[i].line, colAt(m.buf.lines, m.rows[i], x)}, true
}

func (m *model) View() tea.View {
	v := tea.View{AltScreen: true, MouseMode: tea.MouseModeCellMotion, WindowTitle: m.opts.Title}
	if m.width == 0 || len(m.rows) == 0 {
		return v
	}

	var sb strings.Builder

	for y := range m.textHeight() {
		if i := m.scroll + y; i < len(m.rows) {
			m.drawRow(&sb, m.rows[i])
		}

		sb.WriteString("\n")
	}

	sb.WriteString(m.statusBar())
	v.Content = sb.String()

	if i := rowOf(m.rows, m.buf.cur); i >= m.scroll && i < m.scroll+m.textHeight() {
		v.Cursor = tea.NewCursor(m.xOf(i), i-m.scroll)
	}

	return v
}

func (m *model) drawRow(sb *strings.Builder, r row) {
	if r.img != nil {
		sb.WriteString(placeholderRow(*r.img, r.imgRow))

		return
	}

	a, z, sel := m.buf.selection()
	inside := func(col int) bool {
		p := pos{r.line, col}

		return sel && !p.before(a) && p.before(z)
	}

	s, on := m.buf.lines[r.line], false

	for c := r.start; c < r.end; {
		j := nextBoundary(s, c)

		if in := inside(c); in != on {
			sgr := "\x1b[27m"
			if in {
				sgr = "\x1b[7m"
			}

			sb.WriteString(sgr)
			on = in
		}

		sb.WriteString(display(s[c:j]))
		c = j
	}

	if r.last && inside(len(s)) {
		sb.WriteString("\x1b[7m \x1b[27m")
	} else if on {
		sb.WriteString("\x1b[27m")
	}
}

func (m *model) statusBar() string {
	left := " " + m.opts.Title
	if m.dirty() {
		left += " [+]"
	}

	if m.opts.ReadOnly {
		left += " [read-only]"
	}

	msg := m.status
	if msg == "" {
		msg = hints
	}

	cur := m.buf.cur
	right := fmt.Sprintf("%s  Ln %d, Col %d ", msg, cur.line+1, width(m.buf.lines[cur.line][:cur.col])+1)
	gap := max(1, m.width-ansi.StringWidth(left)-ansi.StringWidth(right))

	return "\x1b[7m" + ansi.Truncate(left+strings.Repeat(" ", gap)+right, m.width, "") + "\x1b[27m"
}
