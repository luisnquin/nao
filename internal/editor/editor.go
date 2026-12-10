package editor

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/gookit/color"
	"github.com/luisnquin/nao/v3/internal/ui"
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
	Colors   ui.ColorScheme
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
	asking        bool
	styles        []lineStyle
	dragging      bool
	graphics      bool
	// The renderer downsamples colors, and image IDs travel as 256-color foregrounds.
	idColors bool
	pics     map[string]*picture
	nextID   int
	viewing  *picture
}

func newModel(opts Options) *model {
	m := &model{opts: opts, buf: newBuffer(opts.Content), goalX: -1, pics: map[string]*picture{}, nextID: firstID}
	m.saved = m.buf.String()

	return m
}

func Run(ctx context.Context, opts Options) error {
	_, err := tea.NewProgram(newModel(opts), tea.WithContext(ctx)).Run()

	// bubbletea skips the reset for a blinking block, assuming it is the terminal default.
	fmt.Fprint(os.Stdout, ansi.SetCursorStyle(0))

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
	if m.viewing != nil {
		switch msg.(type) {
		case tea.KeyPressMsg, tea.MouseClickMsg:
			m.viewing = nil

			return nil
		}
	}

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
		if pic := m.imageAt(msg.X, msg.Y); pic != nil && msg.Button == tea.MouseLeft {
			m.viewing = pic

			break
		}

		p, ok := m.posAt(msg.X, msg.Y)
		if msg.Button != tea.MouseLeft || !ok || m.openLink(p) {
			break
		}

		p.col = nearest(m.buf.lines[p.line], p.col)

		if msg.Mod.Contains(tea.ModShift) {
			m.buf.extend(true)
		} else {
			m.buf.anchor = &p
		}

		m.buf.cur, m.buf.lastEdit, m.goalX, m.dragging = p, editNone, -1, true
	case tea.MouseMotionMsg:
		if p, ok := m.posAt(msg.X, msg.Y); ok && m.dragging {
			m.buf.cur = pos{p.line, nearest(m.buf.lines[p.line], p.col)}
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
	if m.asking {
		return m.answer(msg.Keystroke())
	}

	m.status = ""

	switch msg.Keystroke() {
	case "ctrl+s":
		m.save()
	case "ctrl+q":
		return m.quit()
	case "ctrl+c":
		if _, _, ok := m.buf.selection(); ok {
			return m.copySelection()
		}

		return m.quit()
	case "ctrl+x":
		if _, _, ok := m.buf.selection(); !ok {
			return m.quit()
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
	case "enter", "shift+enter", "ctrl+j":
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
	case "ctrl+up":
		m.move(shift, func() { m.buf.paragraph(-1) })
	case "ctrl+down":
		m.move(shift, func() { m.buf.paragraph(1) })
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
		m.buf.cur = pos{r.line, nearest(m.buf.lines[r.line], colAt(m.buf.lines, r, m.goalX))}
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

func (m *model) quit() tea.Cmd {
	if m.dirty() {
		m.asking, m.status = true, "save changes? (y)es (n)o (esc) cancel"

		return nil
	}

	return m.exit()
}

func (m *model) answer(key string) tea.Cmd {
	switch key {
	case "y", "Y":
		m.asking = false
		if m.save(); m.dirty() {
			return nil
		}
	case "n", "N":
		m.asking = false
	case "esc", "ctrl+c":
		m.asking, m.status = false, ""

		return nil
	default:
		return nil
	}

	return m.exit()
}

func (m *model) exit() tea.Cmd {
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

func (m *model) inlineImages() bool {
	return m.graphics && m.idColors && m.opts.ImageDir != ""
}

func (m *model) placements(line string) []placement {
	if !m.inlineImages() {
		return nil
	}

	var out []placement

	for _, match := range refRe.FindAllStringSubmatch(line, -1) {
		if p := m.picture(match[1]); p != nil {
			p.want = fit(p.id, p.w, p.h, min(m.textWidth(), maxCols), maxRows, false)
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

func (m *model) textHeight() int { return max(m.height-2, 1) }

func (m *model) gutter() int { return len(strconv.Itoa(len(m.buf.lines))) + 2 }

func (m *model) textWidth() int { return max(m.width-m.gutter()-1, 1) }

func (m *model) relayout() {
	if m.width > 0 {
		m.rows = buildLayout(m.buf.lines, m.textWidth(), m.placements)
		m.styles = highlight(m.buf.lines, m.theme())
	}

	if p := m.viewing; p != nil {
		p.want = fit(p.id, p.w, p.h, m.width, m.height-1, true)
	}
}

func (m *model) imageAt(x, y int) *picture {
	i := m.scroll + y
	if y >= m.textHeight() || i >= len(m.rows) || m.rows[i].img == nil || x < m.gutter() || x >= m.gutter()+m.rows[i].img.cols {
		return nil
	}

	for _, p := range m.pics {
		if p != nil && p.id == m.rows[i].img.id {
			return p
		}
	}

	return nil
}

func (m *model) viewImage() string {
	p := m.viewing.want
	top := max(0, (m.height-1-p.rows)/2)
	pad := strings.Repeat(" ", max(0, (m.width-p.cols)/2))

	var sb strings.Builder

	sb.WriteString(strings.Repeat("\n", top))

	for r := range p.rows {
		sb.WriteString(pad + placeholderRow(p, r) + "\n")
	}

	sb.WriteString(strings.Repeat("\n", max(0, m.height-1-top-p.rows)))
	sb.WriteString(styled("\x1b[2m", fmt.Sprintf(" %dx%d  click or any key to close", m.viewing.w, m.viewing.h)))

	return sb.String()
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

	return pos{m.rows[i].line, colAt(m.buf.lines, m.rows[i], max(0, x-m.gutter()))}, true
}

func fg(c string) string {
	if c == "" {
		return ""
	}

	return "\x1b[" + ui.GetPrinter(c).String() + "m"
}

func styled(sgr, s string) string {
	if sgr == "" {
		return s
	}

	return sgr + s + "\x1b[0m"
}

func (m *model) selectionStyle() (string, string) {
	bg := m.opts.Colors.Two
	if !ui.IsHex(bg) {
		return "\x1b[7m", "\x1b[27m"
	}

	rgb := color.HexToRgb(bg)
	text := "\x1b[97m"

	if 299*rgb[0]+587*rgb[1]+114*rgb[2] > 150_000 {
		text = "\x1b[30m"
	}

	return "\x1b[" + color.HEX(bg, true).String() + "m" + text, "\x1b[49;39m"
}

func (m *model) View() tea.View {
	v := tea.View{AltScreen: true, MouseMode: tea.MouseModeCellMotion, WindowTitle: m.opts.Title}
	if m.width == 0 || len(m.rows) == 0 {
		return v
	}

	if m.viewing != nil {
		v.Content = m.viewImage()

		return v
	}

	var sb strings.Builder

	for y := range m.textHeight() {
		if i := m.scroll + y; i < len(m.rows) {
			m.drawRow(&sb, m.rows[i])
		}

		sb.WriteString("\n")
	}

	sb.WriteString(styled("\x1b[2m", strings.Repeat("─", m.width)) + "\n")
	sb.WriteString(m.statusBar())
	v.Content = sb.String()

	if i := rowOf(m.rows, m.buf.cur); i >= m.scroll && i < m.scroll+m.textHeight() {
		v.Cursor = tea.NewCursor(m.gutter()+m.xOf(i), i-m.scroll)
	}

	return v
}

func (m *model) drawRow(sb *strings.Builder, r row) {
	g := m.gutter()

	switch {
	case r.img != nil || r.start > 0:
		sb.WriteString(strings.Repeat(" ", g))
	case r.line == m.buf.cur.line:
		sb.WriteString(styled("\x1b[1m"+fg(m.opts.Colors.One), fmt.Sprintf("%*d ", g-1, r.line+1)))
	default:
		sb.WriteString(styled("\x1b[2m", fmt.Sprintf("%*d ", g-1, r.line+1)))
	}

	if r.img != nil {
		sb.WriteString(placeholderRow(*r.img, r.imgRow))

		return
	}

	a, z, sel := m.buf.selection()
	inside := func(col int) bool {
		p := pos{r.line, col}

		return sel && !p.before(a) && p.before(z)
	}

	s := m.buf.lines[r.line]
	refs := m.links(s)
	link := func(col int) bool {
		for _, ref := range refs {
			if col >= ref[0] && col < ref[1] {
				return true
			}
		}

		return false
	}

	selOn, _ := m.selectionStyle()
	linkOn := "\x1b[4m" + fg(m.opts.Colors.Four)
	state := ""

	for c := r.start; c < r.end; {
		j := nextBoundary(s, c)

		next := m.styles[r.line].at(c)
		if link(c) {
			next += linkOn
		}

		if inside(c) {
			next += selOn
		}

		if next != state {
			sb.WriteString("\x1b[0m" + next)
			state = next
		}

		sb.WriteString(display(s[c:j]))
		c = j
	}

	if state != "" {
		sb.WriteString("\x1b[0m")
	}

	if r.last && inside(len(s)) {
		sb.WriteString(selOn + " \x1b[0m")
	}
}

func (m *model) links(line string) [][]int {
	if m.opts.ImageDir == "" || m.inlineImages() {
		return nil
	}

	return refRe.FindAllStringSubmatchIndex(line, -1)
}

func (m *model) openLink(p pos) bool {
	for _, ref := range m.links(m.buf.lines[p.line]) {
		if p.col < ref[0] || p.col >= ref[1] {
			continue
		}

		path := filepath.Join(m.opts.ImageDir, m.buf.lines[p.line][ref[2]:ref[3]]+".png")
		if _, err := os.Stat(path); err != nil {
			m.status = "image not found"
		} else if err := openFile(path); err != nil {
			m.status = "open: " + err.Error()
		}

		return true
	}

	return false
}

func (m *model) statusBar() string {
	c := m.opts.Colors

	left := " " + styled("\x1b[1m"+fg(c.One), m.opts.Title)
	if m.dirty() {
		left += " " + styled(fg(c.Seven), "[+]")
	}

	if m.opts.ReadOnly {
		left += " " + styled(fg(c.Three), "[read-only]")
	}

	msg := styled("\x1b[2m", hints)
	if m.status != "" {
		msg = styled(fg(c.Two), m.status)
	}

	cur := m.buf.cur
	right := msg + "  " + styled(fg(c.Four), fmt.Sprintf("Ln %d, Col %d", cur.line+1, width(m.buf.lines[cur.line][:cur.col])+1)) + " "
	gap := max(1, m.width-ansi.StringWidth(left)-ansi.StringWidth(right))

	return ansi.Truncate(left+strings.Repeat(" ", gap)+right, m.width, "")
}
