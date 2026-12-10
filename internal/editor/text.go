package editor

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rivo/uniseg"
)

const (
	tabWidth = 4
	maxUndo  = 1000
)

type pos struct{ line, col int }

func (p pos) before(q pos) bool {
	return p.line < q.line || p.line == q.line && p.col < q.col
}

type editKind int

const (
	editNone editKind = iota
	editType
	editDelete
	editOther
)

type snapshot struct {
	lines []string
	cur   pos
}

type buffer struct {
	lines    []string
	cur      pos
	anchor   *pos
	undos    []snapshot
	redos    []snapshot
	lastEdit editKind
}

func newBuffer(content string) *buffer {
	return &buffer{lines: strings.Split(normalize(content), "\n")}
}

func normalize(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

func (b *buffer) String() string {
	return strings.Join(b.lines, "\n")
}

func nextBoundary(s string, i int) int {
	if i >= len(s) {
		return len(s)
	}

	g, _, _, _ := uniseg.FirstGraphemeClusterInString(s[i:], -1)

	return i + len(g)
}

func prevBoundary(s string, i int) int {
	prev := 0

	for j := 0; j < i; j = nextBoundary(s, j) {
		prev = j
	}

	return prev
}

func isControl(g string) bool {
	for _, r := range g {
		if r < 0x20 || r >= 0x7f && r < 0xa0 {
			return true
		}
	}

	return false
}

func graphemeWidth(g string) int {
	switch {
	case g == "\t":
		return tabWidth
	case isControl(g):
		return 1
	}

	return uniseg.StringWidth(g)
}

func display(g string) string {
	switch {
	case g == "\t":
		return strings.Repeat(" ", tabWidth)
	case isControl(g):
		return "\uFFFD"
	}

	return g
}

func width(s string) int {
	w := 0

	for i := 0; i < len(s); {
		j := nextBoundary(s, i)
		w += graphemeWidth(s[i:j])
		i = j
	}

	return w
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_'
}

func (b *buffer) checkpoint(kind editKind) {
	if kind == editType && b.lastEdit == editType || kind == editDelete && b.lastEdit == editDelete {
		return
	}

	b.undos = append(b.undos, snapshot{slices.Clone(b.lines), b.cur})
	if len(b.undos) > maxUndo {
		b.undos = b.undos[1:]
	}

	b.redos = nil
	b.lastEdit = kind
}

func (b *buffer) undo() bool {
	if len(b.undos) == 0 {
		return false
	}

	s := b.undos[len(b.undos)-1]
	b.undos = b.undos[:len(b.undos)-1]
	b.redos = append(b.redos, snapshot{b.lines, b.cur})
	b.lines, b.cur, b.anchor, b.lastEdit = s.lines, s.cur, nil, editNone

	return true
}

func (b *buffer) redo() bool {
	if len(b.redos) == 0 {
		return false
	}

	s := b.redos[len(b.redos)-1]
	b.redos = b.redos[:len(b.redos)-1]
	b.undos = append(b.undos, snapshot{b.lines, b.cur})
	b.lines, b.cur, b.anchor, b.lastEdit = s.lines, s.cur, nil, editNone

	return true
}

func (b *buffer) selection() (pos, pos, bool) {
	if b.anchor == nil || *b.anchor == b.cur {
		return pos{}, pos{}, false
	}

	a, z := *b.anchor, b.cur
	if z.before(a) {
		a, z = z, a
	}

	return a, z, true
}

func (b *buffer) extend(shift bool) {
	switch {
	case !shift:
		b.anchor = nil
	case b.anchor == nil:
		a := b.cur
		b.anchor = &a
	}
}

func (b *buffer) selectAll() {
	b.anchor = &pos{}
	b.docEnd()
}

func (b *buffer) text(a, z pos) string {
	if a.line == z.line {
		return b.lines[a.line][a.col:z.col]
	}

	parts := []string{b.lines[a.line][a.col:]}
	parts = append(parts, b.lines[a.line+1:z.line]...)
	parts = append(parts, b.lines[z.line][:z.col])

	return strings.Join(parts, "\n")
}

func (b *buffer) deleteRange(a, z pos) {
	joined := b.lines[a.line][:a.col] + b.lines[z.line][z.col:]
	b.lines = slices.Replace(b.lines, a.line, z.line+1, joined)
	b.cur = a
}

func (b *buffer) deleteSelection() bool {
	a, z, ok := b.selection()
	b.anchor = nil

	if ok {
		b.deleteRange(a, z)
	}

	return ok
}

func (b *buffer) insert(s string) {
	b.deleteSelection()

	line := b.lines[b.cur.line]
	head, tail := line[:b.cur.col], line[b.cur.col:]
	parts := strings.Split(normalize(s), "\n")
	last := parts[len(parts)-1]

	if len(parts) == 1 {
		b.lines[b.cur.line] = head + s + tail
		b.cur.col += len(s)

		return
	}

	added := make([]string, 0, len(parts))
	added = append(added, head+parts[0])
	added = append(added, parts[1:len(parts)-1]...)
	added = append(added, last+tail)

	b.lines = slices.Replace(b.lines, b.cur.line, b.cur.line+1, added...)
	b.cur = pos{b.cur.line + len(parts) - 1, len(last)}
}

func (b *buffer) insertBlock(s string) {
	b.deleteSelection()

	if b.cur.col > 0 {
		s = "\n" + s
	}

	if b.cur.col < len(b.lines[b.cur.line]) {
		s += "\n"
	}

	b.insert(s)
}

func (b *buffer) newline() {
	line := b.lines[b.cur.line]
	indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
	b.insert("\n" + indent[:min(len(indent), b.cur.col)])
}

func (b *buffer) backspace() {
	if b.deleteSelection() {
		return
	}

	end := b.cur
	b.left()
	b.deleteRange(b.cur, end)
}

func (b *buffer) deleteForward() {
	if b.deleteSelection() {
		return
	}

	start := b.cur
	b.right()
	b.deleteRange(start, b.cur)
}

func (b *buffer) deleteWordBack() {
	if b.deleteSelection() {
		return
	}

	end := b.cur
	b.wordLeft()
	b.deleteRange(b.cur, end)
}

func snap(s string, col int, forward bool) int {
	for _, r := range refRe.FindAllStringIndex(s, -1) {
		if r[0] < col && col < r[1] {
			if forward {
				return r[1]
			}

			return r[0]
		}
	}

	return col
}

func nearest(s string, col int) int {
	if a := snap(s, col, false); col-a <= snap(s, col, true)-col {
		return a
	}

	return snap(s, col, true)
}

func (b *buffer) left() {
	switch {
	case b.cur.col > 0:
		b.cur.col = snap(b.lines[b.cur.line], prevBoundary(b.lines[b.cur.line], b.cur.col), false)
	case b.cur.line > 0:
		b.cur.line--
		b.cur.col = len(b.lines[b.cur.line])
	}
}

func (b *buffer) right() {
	switch line := b.lines[b.cur.line]; {
	case b.cur.col < len(line):
		b.cur.col = snap(line, nextBoundary(line, b.cur.col), true)
	case b.cur.line < len(b.lines)-1:
		b.cur = pos{b.cur.line + 1, 0}
	}
}

func (b *buffer) wordLeft() {
	if b.cur.col == 0 {
		b.left()

		return
	}

	line, col := b.lines[b.cur.line], b.cur.col

	for word := false; col > 0; {
		r, size := utf8.DecodeLastRuneInString(line[:col])
		if word && !isWordRune(r) {
			break
		}

		word = word || isWordRune(r)
		col -= size
	}

	b.cur.col = snap(line, col, false)
}

func (b *buffer) wordRight() {
	line := b.lines[b.cur.line]
	if b.cur.col == len(line) {
		b.right()

		return
	}

	col := b.cur.col

	for word := false; col < len(line); {
		r, size := utf8.DecodeRuneInString(line[col:])
		if word && !isWordRune(r) {
			break
		}

		word = word || isWordRune(r)
		col += size
	}

	b.cur.col = snap(line, col, true)
}

func (b *buffer) home() { b.cur.col = 0 }

func (b *buffer) paragraph(dir int) {
	blank := func(i int) bool { return strings.TrimSpace(b.lines[i]) == "" }

	i := max(0, min(b.cur.line+dir, len(b.lines)-1))
	for i > 0 && i < len(b.lines)-1 && (blank(i) || !blank(i-1)) {
		i += dir
	}

	b.cur = pos{i, 0}
}

func (b *buffer) end() { b.cur.col = len(b.lines[b.cur.line]) }

func (b *buffer) docStart() { b.cur = pos{} }

func (b *buffer) docEnd() {
	b.cur = pos{len(b.lines) - 1, len(b.lines[len(b.lines)-1])}
}
