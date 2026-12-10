package editor

import (
	"regexp"
	"strings"
)

type span struct {
	start, end int
	sgr        string
}

type lineStyle struct {
	base  string
	spans []span
}

func (l lineStyle) at(col int) string {
	for _, s := range l.spans {
		if col >= s.start && col < s.end {
			return l.base + s.sgr
		}
	}

	return l.base
}

var (
	fenceRe   = regexp.MustCompile("^\\s*(```|~~~)")
	headingRe = regexp.MustCompile(`^#{1,6}\s`)
	ruleRe    = regexp.MustCompile(`^\s*([-*_])(\s*[-*_]){2,}\s*$`)
	quoteRe   = regexp.MustCompile(`^\s*>`)
	listRe    = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s(\[[ xX]\]\s)?`)
	inlineRe  = regexp.MustCompile("(`[^`]+`)|(\\*\\*[^*]+\\*\\*|__[^_]+__)|(~~[^~]+~~)|(\\*[^*\\s][^*]*\\*|\\b_[^_\\s][^_]*_\\b)|(!?\\[[^\\]]*\\]\\([^)\\s]*\\))|(https?://\\S+)|(\\[[^\\]]+\\])")
	codeRe    = regexp.MustCompile(`(//.*|#.*|--\s.*)|("(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|` + "`[^`]*`" + `)|\b(\d[\w.]*)\b|\b(func|function|fn|def|return|if|else|elif|for|while|do|switch|case|default|break|continue|import|from|package|var|let|const|class|struct|type|interface|enum|go|defer|select|range|true|false|nil|null|None|True|False|self|this|new|async|await|try|catch|except|finally|raise|throw|in|pub|use|impl|mut|match|and|or|not|then|fi|done|esac|local|export)\b`)
)

type theme struct{ heading, mark, code, link, str, num, keyword string }

func (m *model) theme() theme {
	c := m.opts.Colors

	return theme{
		heading: "\x1b[1m" + fg(c.One),
		mark:    fg(c.Two),
		code:    fg(c.Three),
		link:    "\x1b[4m" + fg(c.Four),
		str:     fg(c.Seven),
		num:     fg(c.Three),
		keyword: "\x1b[1m" + fg(c.Two),
	}
}

func highlight(lines []string, t theme) []lineStyle {
	out := make([]lineStyle, len(lines))
	fence := ""

	for i, line := range lines {
		if f := fenceRe.FindStringSubmatch(line); f != nil && (fence == "" || f[1] == fence && strings.TrimSpace(line) == fence) {
			if fence == "" {
				fence = f[1]
			} else {
				fence = ""
			}

			out[i] = lineStyle{base: "\x1b[2m"}

			continue
		}

		if fence != "" {
			out[i] = codeLine(line, t)

			continue
		}

		switch {
		case headingRe.MatchString(line):
			out[i] = lineStyle{base: t.heading}
		case ruleRe.MatchString(line):
			out[i] = lineStyle{base: "\x1b[2m"}
		case quoteRe.MatchString(line):
			out[i] = lineStyle{base: "\x1b[3m", spans: inline(line, 0, t)}
			out[i].spans = append([]span{{0, len(quoteRe.FindString(line)), t.mark}}, out[i].spans...)
		default:
			start := 0
			if l := listRe.FindStringSubmatchIndex(line); l != nil {
				start = l[1]
				out[i].spans = append(out[i].spans, span{0, l[1], t.mark})
			}

			out[i].spans = append(out[i].spans, inline(line, start, t)...)
		}
	}

	return out
}

func inline(line string, from int, t theme) []span {
	var out []span

	for _, g := range inlineRe.FindAllStringSubmatchIndex(line[from:], -1) {
		sgr := ""

		switch {
		case g[2] >= 0:
			sgr = t.code
		case g[4] >= 0:
			sgr = "\x1b[1m"
		case g[6] >= 0:
			sgr = "\x1b[9m"
		case g[8] >= 0:
			sgr = "\x1b[3m"
		case g[10] >= 0, g[12] >= 0:
			sgr = t.link
		case g[14] >= 0:
			sgr = t.mark
		}

		out = append(out, span{from + g[0], from + g[1], sgr})
	}

	return out
}

func codeLine(line string, t theme) lineStyle {
	var spans []span

	for _, g := range codeRe.FindAllStringSubmatchIndex(line, -1) {
		sgr := ""

		switch {
		case g[2] >= 0:
			sgr = "\x1b[2;3m"
		case g[4] >= 0:
			sgr = t.str
		case g[6] >= 0:
			sgr = t.num
		case g[8] >= 0:
			sgr = t.keyword
		}

		spans = append(spans, span{g[0], g[1], sgr})
	}

	return lineStyle{spans: spans}
}
