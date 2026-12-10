package editor

import "testing"

func TestHighlight(t *testing.T) {
	th := theme{heading: "H", mark: "M", code: "C", link: "L", str: "S", num: "N", keyword: "K"}
	st := highlight([]string{
		"# title",
		"- [x] do **this** and `that`",
		"```go",
		"# not a heading",
		"return \"s\" // c",
		"```",
		"> quote",
		"see https://x.io",
		"a [note] and [link](u)",
	}, th)

	checks := []struct {
		line, col int
		want      string
	}{
		{0, 3, "H"},
		{1, 0, "M"},
		{1, 4, "M"},
		{1, 12, "\x1b[1m"},
		{1, 25, "C"},
		{2, 0, "\x1b[2m"},
		{3, 0, "\x1b[2;3m"},
		{4, 0, "K"},
		{4, 7, "S"},
		{4, 11, "\x1b[2;3m"},
		{5, 0, "\x1b[2m"},
		{6, 0, "\x1b[3mM"},
		{6, 3, "\x1b[3m"},
		{7, 5, "L"},
		{8, 4, "M"},
		{8, 15, "L"},
	}

	for _, c := range checks {
		if got := st[c.line].at(c.col); got != c.want {
			t.Errorf("line %d col %d: got %q, want %q", c.line, c.col, got, c.want)
		}
	}
}
