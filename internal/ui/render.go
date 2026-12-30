package ui

import (
	"fmt"
	"math"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/dfornika/phylo-tui/internal/tree"
)

// Render is the whole screen as styled text.
func (m Model) Render() string {
	if m.width < 40 || m.height < 8 {
		return m.tooSmall()
	}
	lines := make([]string, 0, m.height)
	lines = append(lines, m.titleLine())
	h := m.bodyH()
	if m.ov != noOverlay {
		lines = append(lines, m.overlayView(h)...)
	} else {
		lines = append(lines, m.body(h)...)
	}
	lines = append(lines, m.statusLine())
	for i, l := range lines {
		a, _ := rowPadding(i)
		lines[i] = padR(l, m.width-1) + a
	}
	return strings.Join(lines, "\n")
}

func (m Model) titleLine() string {
	parts := []string{title.Render("phylo-tui")}
	if m.o.Source != "" {
		parts = append(parts, m.o.Source)
	}
	parts = append(parts, plural(len(m.names), "leaf", "leaves"))
	if t := m.o.Table; t != nil {
		parts = append(parts, fmt.Sprintf("%s: %s", strings.Join(t.Files, ", "), plural(len(t.Columns)-1, "column", "columns")))
		if p := m.problems(); p != "" {
			parts = append(parts, accentSty.Render(p+" (u)"))
		}
	}
	return strings.Join(parts, dim.Render(" · "))
}

// problems sums up the join's mismatches, or "".
func (m Model) problems() string {
	j := m.join
	if j == nil {
		return ""
	}
	var ps []string
	if n := len(j.NoRow); n > 0 {
		ps = append(ps, fmt.Sprintf("%d without metadata", n))
	}
	if n := len(j.NoLeaf); n > 0 {
		ps = append(ps, fmt.Sprintf("%s not in the tree", plural(n, "row", "rows")))
	}
	if n := len(j.Near); n > 0 {
		ps = append(ps, fmt.Sprintf("%d near %s", n, pick(n, "match", "matches")))
	}
	return strings.Join(ps, ", ")
}

func plural(n int, one, many string) string { return fmt.Sprintf("%d %s", n, pick(n, one, many)) }

func pick(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// body is the headings and the leaf rows: tree, divider, table.
func (m Model) body(h int) []string {
	tw := m.treeW()
	rows := min(h, len(m.names)-m.top)
	band := m.lay.Band(m.t, m.x, m.top, max(0, rows), m.pan, tw)
	out := make([]string, 0, h+1)

	head := m.scaleBar(tw)
	if m.cols != nil {
		head = padR(head, tw) + borderSty.Render("│") + " " + m.tableHead(m.tableW())
	}
	out = append(out, head)

	for k := range h {
		r := m.top + k
		var line string
		if k < rows {
			line = m.treeRow(r, band[k], tw)
		}
		if m.cols != nil {
			_, b := rowPadding(k)
			cells := ""
			if k < rows {
				cells = m.tableRow(r, m.tableW())
			}
			line = padR(line, tw) + borderSty.Render("│") + b + cells
		}
		if k < rows && r == m.cursor {
			line = onSelection(padR(line, m.width-1))
		}
		out = append(out, line)
	}
	return out
}

// treeRow draws leaf row r: branches, the leaf's marker, its name.
func (m Model) treeRow(r int, cells []uint8, w int) string {
	leaf := m.lay.Order[r]
	at := m.x[leaf] - m.pan // the marker's column on screen
	var b strings.Builder
	for c := 0; c < min(max(at, 0), w); c++ {
		b.WriteRune(tree.Glyph(cells[c]))
	}
	branches := b.String()
	if at >= w { // the leaf is right of the pane
		return string([]rune(branches)[:max(0, w-1)]) + dim.Render("›")
	}
	marker := accentSty.Render("●")
	if m.join != nil && m.join.Row[r] < 0 {
		marker = dim.Render("○")
	}
	name := m.names[r]
	if at < 0 { // scrolled past the leaf: its name at the left edge
		return padR(dim.Render("‹ ")+midTrunc(name, w-2), w)
	}
	room := w - at - 2
	label := ""
	if room > 0 {
		label = " " + midTrunc(name, room)
	}
	return branches + marker + label
}

// scaleBar is the axis over the tree: distances at "nice" steps, from the
// root or, with s, back from the tips.
func (m Model) scaleBar(w int) string {
	if m.lay.Cladogram {
		return dim.Render("no branch lengths: drawn by topology")
	}
	if m.scale <= 0 || m.lay.MaxDepth <= 0 {
		return ""
	}
	cell := 1 / m.scale // distance per cell
	// steps far enough apart for their labels
	step := niceStep(cell * 4)
	for range 4 {
		widest := len(num(step))
		for v := step; v <= m.lay.MaxDepth; v += step {
			widest = max(widest, len(num(v)))
		}
		if float64(widest+2)*cell <= step {
			break
		}
		step = niceStep(step * 1.01)
	}
	line := []rune(strings.Repeat("─", max(0, w)))
	free := 0 // first column a label may start in
	put := func(v float64, d float64) {
		col := int(math.Round(d*m.scale)) - m.pan
		label := []rune(num(v))
		if col < free || col < 0 || col+len(label) > w {
			return
		}
		copy(line[col:], label)
		free = col + len(label) + 2
	}
	type tick struct{ v, d float64 }
	var ticks []tick
	for i := 0; ; i++ {
		v := float64(i) * step
		if v > m.lay.MaxDepth*1.0001 {
			break
		}
		if m.tips { // v back from the deepest leaf
			ticks = append([]tick{{v, m.lay.MaxDepth - v}}, ticks...)
		} else {
			ticks = append(ticks, tick{v, v})
		}
	}
	for _, t := range ticks { // left to right
		put(t.v, t.d)
	}
	return dim.Render(string(line))
}

// niceStep is the smallest of 1, 2 and 5 times a power of ten at least v.
func niceStep(v float64) float64 {
	if v <= 0 {
		return 1
	}
	p := math.Pow(10, math.Floor(math.Log10(v)))
	for _, f := range []float64{1, 2, 5, 10} {
		if f*p >= v {
			return f * p
		}
	}
	return 10 * p
}

// shownCols are the table columns on screen: the ID column, then from
// colOff on, as many as fit in w.
func (m Model) shownCols(w int) []int {
	if m.cols == nil {
		return nil
	}
	if s := m.fitCols(w); s[len(s)-1] == len(m.cols)-1 {
		return s
	}
	return m.fitCols(w - 2) // room for the › that says there are more
}

func (m Model) fitCols(w int) []int {
	shown := []int{0}
	used := m.cols[0].w
	for i := 1 + m.colOff; i < len(m.cols); i++ {
		if used+1+m.cols[i].w > w && len(shown) > 1 {
			break
		}
		shown = append(shown, i)
		used += 1 + m.cols[i].w
	}
	return shown
}

func (m Model) tableHead(w int) string {
	sty := head
	if m.focus == tablePane {
		sty = headOn
	}
	var parts []string
	for _, i := range m.shownCols(w) {
		c := m.cols[i]
		name := midTrunc(c.name, c.w)
		if c.numeric {
			parts = append(parts, sty.Render(padL(name, c.w)))
		} else {
			parts = append(parts, sty.Render(padR(name, c.w)))
		}
	}
	gap := " "
	if m.colOff > 0 { // columns hidden on the left, in the gap after the ID
		gap = dim.Render("‹")
	}
	s := parts[0]
	if len(parts) > 1 {
		s += gap + strings.Join(parts[1:], " ")
	}
	if shown := m.shownCols(w); shown[len(shown)-1] < len(m.cols)-1 {
		s = padR(s, w-1) + dim.Render("›")
	}
	return s
}

func (m Model) tableRow(r, w int) string {
	row := -1
	if m.join != nil {
		row = m.join.Row[r]
	}
	var parts []string
	for _, i := range m.shownCols(w) {
		c := m.cols[i]
		var v string
		switch {
		case i == 0:
			v = midTrunc(m.names[r], c.w)
			if row < 0 {
				v = dim.Render(v)
			}
		case row < 0:
			v = dim.Render("–")
		default:
			v = midTrunc(m.o.Table.Rows[row][i], c.w)
		}
		if c.numeric {
			parts = append(parts, padL(v, c.w))
		} else {
			parts = append(parts, padR(v, c.w))
		}
	}
	return strings.Join(parts, " ")
}

func (m Model) statusLine() string {
	leaf := m.lay.Order[m.cursor]
	nd := m.t.Nodes[leaf]
	parts := []string{bold.Render(m.names[m.cursor])}
	if m.lay.Cladogram {
		parts = append(parts, fmt.Sprintf("%s from the root", plural(int(m.lay.Depth[leaf]), "branch", "branches")))
	} else {
		parts = append(parts, "from root "+num(m.lay.Depth[leaf]))
		if nd.HasLength {
			parts = append(parts, "branch "+num(nd.Length))
		}
	}
	if p := nd.Parent; p >= 0 && m.t.Nodes[p].Name != "" {
		parts = append(parts, "node above "+m.t.Nodes[p].Name)
	}
	if nd.Comment != "" {
		parts = append(parts, "["+nd.Comment+"]")
	}
	left := strings.Join(parts, dim.Render(" · "))

	var right []string
	if m.o.Note != "" {
		right = append(right, m.o.Note)
	}
	if m.zoom != fitZoom {
		right = append(right, "zoom "+num(zooms[m.zoom]/zooms[fitZoom])+"×")
	}
	if m.tips {
		right = append(right, "scale from tips")
	}
	right = append(right, fmt.Sprintf("%d/%d", m.cursor+1, len(m.names)), "? keys")
	r := dim.Render(strings.Join(right, " · "))
	room := m.width - 1 - lipgloss.Width(r) - 2
	return padR(truncANSI(left, room), room) + "  " + r
}
