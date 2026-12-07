package editor

type row struct {
	line       int
	start, end int
	last       bool
	img        *placement
	imgRow     int
}

func wrap(s string, width int) [][2]int {
	width = max(width, 1)

	var segments [][2]int

	for start := 0; ; {
		w, i, brk := 0, start, -1

		for i < len(s) {
			j := nextBoundary(s, i)

			gw := graphemeWidth(s[i:j])
			if w+gw > width && i > start {
				break
			}

			w += gw
			i = j

			if s[i-1] == ' ' || s[i-1] == '\t' {
				brk = i
			}
		}

		if i >= len(s) {
			return append(segments, [2]int{start, len(s)})
		}

		end := i
		if brk > start {
			end = brk
		}

		segments = append(segments, [2]int{start, end})
		start = end
	}
}

func buildLayout(lines []string, width int, images func(line string) []placement) []row {
	var rows []row

	for n, line := range lines {
		segments := wrap(line, width)

		for i, seg := range segments {
			rows = append(rows, row{line: n, start: seg[0], end: seg[1], last: i == len(segments)-1})
		}

		for _, p := range images(line) {
			for r := range p.rows {
				rows = append(rows, row{line: n, img: &p, imgRow: r})
			}
		}
	}

	return rows
}

func rowOf(rows []row, p pos) int {
	found := 0

	for i, r := range rows {
		if r.line < p.line || r.img != nil {
			continue
		}

		if r.line > p.line {
			break
		}

		found = i
		if p.col < r.end {
			return i
		}
	}

	return found
}

func colAt(lines []string, r row, x int) int {
	s := lines[r.line]
	col, w := r.start, 0

	for col < r.end {
		j := nextBoundary(s, col)

		gw := graphemeWidth(s[col:j])
		if w+gw > x {
			break
		}

		w += gw
		col = j
	}

	if col == r.end && !r.last {
		col = prevBoundary(s, r.end)
	}

	return col
}
