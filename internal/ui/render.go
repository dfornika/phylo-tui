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
	if m.prompt != noPrompt {
		lines = append(lines, m.promptLine())
	} else {
		lines = append(lines, m.statusLine())
	}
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
	if m.filter != "" {
		parts = append(parts, fmt.Sprintf("%d of %s", len(m.leaf), plural(len(m.names), "leaf", "leaves")),
			accentSty.Render("filter "+m.filter)+dim.Render(" (F clears)"))
	} else {
		parts = append(parts, plural(len(m.names), "leaf", "leaves"))
	}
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

// body is the headings and the leaf rows: tree, divider, table, and the
// legend on the right.
func (m Model) body(h int) []string {
	tw, mw := m.treeW(), m.mainW()
	rows := min(h, len(m.leaf)-m.top)
	band, own := m.lay.BandOwners(m.t, m.x, m.top, max(0, rows), m.pan, tw)
	out := make([]string, 0, h+1)

	lw := m.legendW()
	var legend []legendLine
	if lw > 0 {
		legend = m.legendLines()
		if len(legend) > h+1 {
			more := len(legend) - h
			legend = append(legend[:h], legendLine{text: dim.Render(fmt.Sprintf("+%d more", more))})
		}
	}
	side := func(i int) string {
		if lw == 0 {
			return ""
		}
		text := ""
		if i < len(legend) {
			text = legend[i].text
		}
		return borderSty.Render("│") + " " + padR(text, lw)
	}

	head := m.scaleBar(tw)
	if m.cols != nil {
		head = padR(head, tw) + borderSty.Render("│") + " " + m.tableHead(m.tableW())
	}
	out = append(out, padR(head, mw-1)+side(0))

	cur := m.cursorNode()
	curRow := m.lay.Row[cur]
	for k := range h {
		r := m.top + k
		var line string
		if k < rows {
			line = m.treeRow(r, band[k], own[k], tw, cur)
		}
		if m.cols != nil {
			_, b := rowPadding(k)
			cells := ""
			if k < rows {
				cells = m.tableRow(r, m.tableW())
				if m.sel[m.leaf[r]] {
					b = accentSty.Render("▌")
				}
			}
			line = padR(line, tw) + borderSty.Render("│") + b + cells
		}
		line = padR(line, mw-1)
		if k < rows && r == curRow {
			line = onSelection(line)
		}
		out = append(out, line+side(k+1))
	}
	return out
}

// treeRow draws view row r: branches, the leaf's marker, its name. cur is
// the cursor's node: when it is a clade, the clade's lines are drawn bright.
func (m Model) treeRow(r int, cells []uint8, owners []int32, w, cur int) string {
	id := m.leaf[r]
	leaf := m.lay.Order[r]
	at := m.x[leaf] - m.pan // the marker's column on screen
	var b strings.Builder
	n := min(max(at, 0), w)
	// the cell where the cursor's clade leaves its parent's line
	joint := -1
	if m.up > 0 && r == m.lay.Row[cur] {
		if p := m.t.Nodes[cur].Parent; p >= 0 {
			joint = m.x[p] - m.pan
		}
	}
	glyph := func(c int) rune {
		o := int(owners[c])
		switch {
		case !m.inCursorClade(o, cur):
			return tree.Glyph(cells[c])
		case c == joint:
			return tree.JointGlyph(cells[c])
		}
		return tree.HeavyGlyph(cells[c])
	}
	for c := 0; c < n; {
		sty, has := m.lineStyle(int(owners[c]), cur)
		e := c + 1
		for e < n {
			s2, h2 := m.lineStyle(int(owners[e]), cur)
			if h2 != has || (has && s2.String() != sty.String()) {
				break
			}
			e++
		}
		var run strings.Builder
		for k := c; k < e; k++ {
			run.WriteRune(glyph(k))
		}
		if has {
			b.WriteString(sty.Render(run.String()))
		} else {
			b.WriteString(run.String())
		}
		c = e
	}
	branches := b.String()
	if at >= w { // the leaf is right of the pane
		return truncANSI(branches, max(0, w-1)) + dim.Render("›")
	}
	name := m.names[id]
	if at < 0 { // scrolled past the leaf: its name at the left edge
		return padR(dim.Render("‹ ")+m.labelStyle(id).Render(midTrunc(name, w-2)), w)
	}
	room := w - at - 2
	label := ""
	if room > 0 {
		label = " " + m.labelStyle(id).Render(midTrunc(name, room))
	}
	return branches + m.marker(id) + label
}

// lineStyle is how the line of node o is drawn, and false for plain: in
// the colour its clade shares, when branches are coloured, else in the
// accent colour when it is in the cursor's clade (which is drawn in heavy
// lines too, so it shows whatever the colours).
func (m Model) lineStyle(o, cur int) (lipgloss.Style, bool) {
	switch {
	case o < 0:
		return lipgloss.Style{}, false
	case m.paint.branches && m.paint.uni != nil && m.paint.uni[o] >= 0:
		return m.paint.slotStyle(m.paint.uni[o]), true
	case m.inCursorClade(o, cur):
		return cladeSty, true
	}
	return lipgloss.Style{}, false
}

// inCursorClade: the cursor is on a clade, and node o is in it.
func (m Model) inCursorClade(o, cur int) bool { return m.up > 0 && m.inClade(o, cur) }

// marker is a leaf's marker: ◆ in its highlight's colour, ○ without
// metadata, ● in the colour of its value, or plain ●.
func (m Model) marker(id int) string {
	if g := m.hl[id]; g >= 0 {
		if m.bare {
			return hlSymbol(g)
		}
		return hlSty[g].Render("◆")
	}
	if m.join != nil && m.join.Row[id] < 0 {
		return dim.Render("○")
	}
	if p := &m.paint; p.col >= 0 {
		if m.bare {
			return p.symbol(p.slot[id])
		}
		return p.slotStyle(p.slot[id]).Render("●")
	}
	return accentSty.Render("●")
}

// labelStyle is a leaf name's style: marked when it matches the search,
// bold and underlined when selected.
func (m Model) labelStyle(id int) lipgloss.Style {
	sty := lipgloss.NewStyle()
	if m.match[id] {
		sty = matchSty
	}
	if m.sel[id] {
		sty = sty.Bold(true).Underline(true)
	}
	return sty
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

// shownCols are the table columns on screen: the ID column, then the
// shown ones from colOff on, as many as fit in w; more says some are cut
// off on the right.
func (m Model) shownCols(w int) (cols []int, more bool) {
	if m.cols == nil {
		return nil, false
	}
	if s, more := m.fitCols(w); !more {
		return s, false
	}
	return m.fitCols(w - 2) // room for the › that says there are more
}

func (m Model) fitCols(w int) ([]int, bool) {
	shown := []int{0}
	used := m.cols[0].w
	for k := m.colOff; k < len(m.shown); k++ {
		c := m.shown[k]
		if used+1+m.cols[c].w > w && len(shown) > 1 {
			return shown, true
		}
		shown = append(shown, c)
		used += 1 + m.cols[c].w
	}
	return shown, false
}

// headingAt is the column whose heading is at x cells into the table, or
// -1.
func (m Model) headingAt(x int) int {
	cols, _ := m.shownCols(m.tableW())
	at := 0
	for _, c := range cols {
		if x >= at && x < at+m.cols[c].w {
			return c
		}
		at += m.cols[c].w + 1
	}
	return -1
}

func (m Model) tableHead(w int) string {
	sty := head
	if m.focus == tablePane {
		sty = headOn
	}
	cols, more := m.shownCols(w)
	var parts []string
	for _, i := range cols {
		c := m.cols[i]
		name := midTrunc(c.name, c.w)
		s := sty
		if i == m.paint.col {
			s = s.Underline(true)
		}
		if c.numeric {
			parts = append(parts, s.Render(padL(name, c.w)))
		} else {
			parts = append(parts, s.Render(padR(name, c.w)))
		}
	}
	gap := " "
	if m.colOff > 0 { // columns hidden on the left, in the gap after the ID
		gap = dim.Render("‹")
	}
	out := parts[0]
	if len(parts) > 1 {
		out += gap + strings.Join(parts[1:], " ")
	}
	if more {
		out = padR(out, w-1) + dim.Render("›")
	}
	return out
}

func (m Model) tableRow(r, w int) string {
	id := m.leaf[r]
	row := m.row(id)
	cols, _ := m.shownCols(w)
	var parts []string
	for _, i := range cols {
		c := m.cols[i]
		var v string
		switch {
		case i == 0:
			v = midTrunc(m.names[id], c.w)
			switch {
			case row == nil:
				v = dim.Render(v)
			case m.match[id] || m.sel[id]:
				v = m.labelStyle(id).Render(v)
			}
		case row == nil:
			v = dim.Render("–")
		case i == m.paint.col && m.paint.slot[id] >= 0:
			v = m.paint.slotStyle(m.paint.slot[id]).Render(midTrunc(row[i], c.w))
		default:
			v = midTrunc(row[i], c.w)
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
	node := m.cursorNode()
	nd := m.t.Nodes[node]
	var parts []string
	if m.up > 0 {
		lo, hi := m.cladeRows(node)
		parts = append(parts, bold.Render("clade of "+plural(hi-lo+1, "leaf", "leaves")))
		if nd.Name != "" {
			parts = append(parts, "label "+nd.Name)
		}
	} else {
		id := m.leaf[m.cursor]
		parts = append(parts, bold.Render(m.names[id]))
		if p := m.paint.col; p >= 0 {
			if row := m.row(id); row != nil && row[p] != "" {
				parts = append(parts, m.cols[p].name+" "+row[p])
			}
		}
		if g := m.hl[id]; g >= 0 {
			parts = append(parts, "◆ "+m.groups[g])
		}
	}
	if m.lay.Cladogram {
		parts = append(parts, fmt.Sprintf("%s from the root", plural(int(m.lay.Depth[node]), "branch", "branches")))
	} else {
		parts = append(parts, "from root "+num(m.lay.Depth[node]))
		if nd.HasLength {
			parts = append(parts, "branch "+num(nd.Length))
		}
	}
	if p := nd.Parent; m.up == 0 && p >= 0 && m.t.Nodes[p].Name != "" {
		parts = append(parts, "node above "+m.t.Nodes[p].Name)
	}
	if nd.Comment != "" {
		parts = append(parts, "["+nd.Comment+"]")
	}
	left := strings.Join(parts, dim.Render(" · "))
	if m.message != "" {
		left = accentSty.Render(m.message)
	}

	var right []string
	if m.o.Note != "" {
		right = append(right, m.o.Note)
	}
	if m.search != "" {
		s := "/" + m.search + " " + plural(m.nMatch, "match", "matches")
		if k := m.matchRank(m.cursor); k > 0 && m.up == 0 {
			s = fmt.Sprintf("/%s %d of %d", m.search, k, m.nMatch)
		}
		right = append(right, s)
	}
	if shown, all := m.selected(); all > 0 {
		s := fmt.Sprintf("%d selected", shown)
		if all > shown {
			s = fmt.Sprintf("%d selected (%d hidden)", all, all-shown)
		}
		right = append(right, s)
	}
	if m.zoom != fitZoom {
		right = append(right, "zoom "+num(zooms[m.zoom]/zooms[fitZoom])+"×")
	}
	if m.tips {
		right = append(right, "scale from tips")
	}
	right = append(right, fmt.Sprintf("%d/%d", m.lay.Row[node]+1, len(m.leaf)), "? keys")
	r := dim.Render(strings.Join(right, " · "))
	room := m.width - 1 - lipgloss.Width(r) - 2
	return padR(truncANSI(left, room), room) + "  " + r
}
