package ui

import (
	"fmt"
	"math"
	"strconv"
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
		parts = append(parts, fmt.Sprintf("%d of %s", len(m.ids), plural(len(m.names), "leaf", "leaves")),
			accentSty.Render("filter "+m.filter)+dim.Render(" (F clears)"))
	} else {
		parts = append(parts, plural(len(m.names), "leaf", "leaves"))
	}
	if s := m.shapeNote(); s != "" {
		parts = append(parts, accentSty.Render(s))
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
	p := m.per()
	rows := min(h, (len(m.leaf)-m.top+p-1)/p) // screen lines with rows on them
	var band [][]uint8
	var own [][]int32
	var dots, hot [][]uint8
	cur := m.cursorNode()
	pixOn := m.pixelsOn()
	pc := 0 // the picture's width, in pixel mode
	switch {
	case pixOn:
		pc = m.picCols()
	case m.overview():
		dots, hot = m.lay.Braille(m.t, m.x2, m.scale2, m.top, p, max(0, rows), m.pan, m.overviewFit(),
			func(n int) bool { return m.inCursorClade(n, cur) })
	default:
		band, own = m.lay.BandOwners(m.t, m.x, m.top, max(0, rows), m.pan, tw)
	}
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

	curLine := m.lay.Row[cur] / p
	for k := range h {
		r := m.top + k*p // the line's first view row
		lo, hi := m.lineRows(r)
		var line, pre string
		switch {
		case pixOn:
			pre = m.picCells(k, pc)
			line = m.pixelLabel(k, rows, r, lo, hi, tw-pc)
		case k >= rows:
		case m.overview():
			line = m.brailleRow(dots[k], hot[k], lo, hi, tw)
		default:
			line = m.treeRow(r, band[k], own[k], tw, cur)
		}
		if m.cols != nil {
			_, b := rowPadding(k)
			cells := ""
			if k < rows {
				ids := m.rowIDs(lo, hi)
				switch {
				case len(ids) == 1:
					cells = m.tableRow(r, m.tableW())
				case m.overview():
					cells = m.summaryRow(ids, m.tableW(), m.names[ids[0]]+" +"+strconv.Itoa(len(ids)-1))
				default:
					cells = m.summaryRow(ids, m.tableW(), "▸ "+strconv.Itoa(len(ids)))
				}
				if n := m.countSel(ids); n == len(ids) {
					b = accentSty.Render("▌")
				} else if n > 0 {
					b = accentSty.Render("▖")
				}
			}
			line = padR(line, tw-pc) + borderSty.Render("│") + b + cells
		}
		line = padR(line, mw-1-pc)
		if k < rows && r/p == curLine {
			line = onSelection(line)
		}
		out = append(out, pre+line+side(k+1))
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
		case cells[c]&tree.Cut != 0:
			return '═'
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
	if m.foldedRow(r) {
		return m.foldedLabel(r, branches, at, w)
	}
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

// foldedLabel ends the tree row of a folded clade: ▸ at the clade's node,
// a dotted line as far as its deepest leaf, and how many leaves it holds.
func (m Model) foldedLabel(r int, branches string, at, w int) string {
	n := m.lay.Order[r]
	ids := m.rowIDs(r, r)
	text := plural(len(ids), "leaf", "leaves")
	if name := m.t.Nodes[n].Name; name != "" {
		text += " · " + name
	}
	sty := lipgloss.NewStyle()
	switch k := m.countSel(ids); {
	case m.anyMatch(ids):
		sty = matchSty
	case k == len(ids):
		sty = sty.Bold(true).Underline(true)
	}
	if at < 0 {
		return padR(dim.Render("‹ ")+sty.Render(text), w)
	}
	// the dotted line gives way to the label where both don't fit
	reach := min(m.lay.ReachCol(n, m.x, m.scale)-m.pan, w-2-lipgloss.Width(text))
	dots := ""
	if reach > at+1 {
		dots = dim.Render(strings.Repeat("┄", reach-at-1))
	}
	room := w - max(reach, at) - 2
	label := ""
	if room > 0 {
		label = " " + sty.Render(midTrunc(text, room))
	}
	return branches + m.foldMarker(ids) + dots + label
}

// foldMarker is a folded clade's ▸: in its highlight's colour when all of
// it has one, else its leaves' shared colour.
func (m Model) foldMarker(ids []int) string {
	if g := m.sharedHL(ids); g >= 0 {
		if m.bare {
			return hlSymbol(g)
		}
		return hlSty[g].Render("▸")
	}
	if p := &m.paint; p.col >= 0 {
		if s := p.shared(ids); s >= 0 {
			if m.bare {
				return p.symbol(s)
			}
			return p.slotStyle(s).Render("▸")
		}
		return dim.Render("▸")
	}
	return accentSty.Render("▸")
}

// sharedHL is the highlight all these leaves are in, or -1.
func (m Model) sharedHL(ids []int) int {
	g := -1
	for k, id := range ids {
		if m.hl[id] < 0 || (k > 0 && m.hl[id] != g) {
			return -1
		}
		g = m.hl[id]
	}
	return g
}

func (m Model) countSel(ids []int) int {
	n := 0
	for _, id := range ids {
		if m.sel[id] {
			n++
		}
	}
	return n
}

func (m Model) anyMatch(ids []int) bool {
	for _, id := range ids {
		if m.match[id] {
			return true
		}
	}
	return false
}

// brailleRow is a line of the overview: the tree in braille, the part in
// the cursor's clade bright, and a marker for the line's leaves at the
// pane's right edge.
func (m Model) brailleRow(dots, hot []uint8, lo, hi, w int) string {
	var b strings.Builder
	for c := 0; c < len(dots); {
		on := hot[c] != 0
		e := c + 1
		for e < len(dots) && (hot[e] != 0) == on {
			e++
		}
		var run strings.Builder
		for k := c; k < e; k++ {
			if dots[k] == 0 {
				run.WriteByte(' ')
			} else {
				run.WriteRune(tree.BrailleRune(dots[k]))
			}
		}
		if on {
			b.WriteString(cladeSty.Render(run.String()))
		} else {
			b.WriteString(run.String())
		}
		c = e
	}
	ids := m.rowIDs(lo, hi)
	mk := m.lineMarker(ids)
	return padR(b.String(), w-1) + mk
}

// lineMarker sums up an overview line's leaves in one cell: ◆ when one is
// highlighted, a match mark when one matches the search, else ● in their
// shared colour.
func (m Model) lineMarker(ids []int) string {
	for _, id := range ids {
		if g := m.hl[id]; g >= 0 {
			if m.bare {
				return hlSymbol(g)
			}
			return hlSty[g].Render("◆")
		}
	}
	if m.anyMatch(ids) {
		return matchSty.Render("•")
	}
	if p := &m.paint; p.col >= 0 {
		if s := p.shared(ids); s >= 0 {
			if m.bare {
				return p.symbol(s)
			}
			return p.slotStyle(s).Render("●")
		}
		return dim.Render("●")
	}
	return accentSty.Render("●")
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
	scale := m.scale
	if m.overview() && !m.pixelsOn() {
		scale = m.scale2 / 2 // cells, not dots
	}
	if scale <= 0 || m.lay.MaxDepth <= 0 {
		return ""
	}
	cell := 1 / scale // distance per cell
	if m.lay.Cap > 0 {
		return m.ruler(w, cell)
	}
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
		col := int(math.Round(d*scale)) - m.pan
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

// ruler is the scale when long branches are cut, which makes distances
// from the root or the tips wrong past a cut: a bar of a nice length.
func (m Model) ruler(w int, cell float64) string {
	step := niceStep(cell * 6)
	n := max(2, int(math.Round(step/cell)))
	bar := "├" + strings.Repeat("─", n-2) + "┤ " + num(step)
	return dim.Render(padR(bar+" · long branches cut ═ (b)", w))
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

// summaryRow is the table row of several leaves: label in the ID column,
// and for each column the value they share, the range of their numbers or
// dates, or how many values they have.
func (m Model) summaryRow(ids []int, w int, label string) string {
	// they cost a pass over their leaves, so they are kept for the frames
	// that don't change them
	key := fmt.Sprint(m.gen, w, m.paint.gen, m.colOff, m.shown, m.search, themeGen, m.bare, m.per())
	if m.c.sumKey != key || m.c.sums == nil {
		m.c.sumKey, m.c.sums = key, map[int]string{}
	}
	at := m.rowOf[ids[0]]*1_000_000 + len(ids)
	if s, ok := m.c.sums[at]; ok {
		return s
	}
	if len(m.c.sums) > 4096 {
		clear(m.c.sums)
	}
	s := m.makeSummaryRow(ids, w, label)
	m.c.sums[at] = s
	return s
}

func (m Model) makeSummaryRow(ids []int, w int, label string) string {
	cols, _ := m.shownCols(w)
	var parts []string
	for _, i := range cols {
		c := m.cols[i]
		var v string
		if i == 0 {
			v = bold.Render(midTrunc(label, c.w))
			if m.anyMatch(ids) {
				v = matchSty.Render(midTrunc(label, c.w))
			}
		} else {
			v = m.summary(ids, i, c.w)
		}
		if c.numeric {
			parts = append(parts, padL(v, c.w))
		} else {
			parts = append(parts, padR(v, c.w))
		}
	}
	return strings.Join(parts, " ")
}

// summary is column c of these leaves in w cells.
func (m Model) summary(ids []int, c, w int) string {
	first, same, any := "", true, false
	seen := map[string]bool{}
	k := m.cols[c].kind
	lo, hi := "", ""
	var nlo, nhi float64
	for _, id := range ids {
		row := m.row(id)
		if row == nil || row[c] == "" {
			continue
		}
		v := row[c]
		if !any {
			first, lo, hi, any = v, v, v, true
			if k == numbers {
				nlo, _ = strconv.ParseFloat(v, 64)
				nhi = nlo
			}
		} else if v != first {
			same = false
		}
		if len(seen) <= maxCats {
			seen[v] = true
		}
		switch k {
		case numbers:
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				if f < nlo {
					nlo, lo = f, v
				}
				if f > nhi {
					nhi, hi = f, v
				}
			}
		case dates: // ISO dates sort as text
			lo, hi = min(lo, v), max(hi, v)
		}
	}
	switch {
	case !any:
		return dim.Render("–")
	case same:
		if c == m.paint.col {
			if s := m.paint.shared(ids); s >= 0 {
				return m.paint.slotStyle(s).Render(midTrunc(first, w))
			}
		}
		return midTrunc(first, w)
	case k != categories:
		if r := rangeText(lo, hi, k == dates, w); r != "" {
			return dim.Render(r)
		}
	case len(seen) > maxCats:
		return dim.Render(midTrunc(fmt.Sprintf("%d+ values", maxCats), w))
	}
	return dim.Render(midTrunc(fmt.Sprintf("%d values", len(seen)), w))
}

// rangeText is lo–hi in w cells, or "". Dates in one year drop the year
// from the end, then from both ends.
func rangeText(lo, hi string, date bool, w int) string {
	if r := lo + "–" + hi; lipgloss.Width(r) <= w {
		return r
	}
	if date && len(lo) > 5 && len(hi) > 5 && lo[:5] == hi[:5] && lo[4] == hi[4] && (lo[4] == '-' || lo[4] == '/') {
		if r := lo + "–" + hi[5:]; lipgloss.Width(r) <= w {
			return r
		}
		if r := lo[5:] + "–" + hi[5:]; lipgloss.Width(r) <= w {
			return r
		}
	}
	return ""
}

// shapeNote says how the tree is drawn differently from the file, or "".
func (m Model) shapeNote() string {
	var ps []string
	if m.rerooted {
		ps = append(ps, "re-rooted")
	}
	switch m.ladder {
	case 1:
		ps = append(ps, "ladderized ↑")
	case 2:
		ps = append(ps, "ladderized ↓")
	}
	if n := len(m.folded); n > 0 {
		ps = append(ps, plural(n, "clade", "clades")+" folded")
	}
	if len(ps) == 0 {
		return ""
	}
	keys := []string{}
	if m.rerooted || m.ladder > 0 {
		keys = append(keys, "T")
	}
	if len(m.folded) > 0 {
		keys = append(keys, "E")
	}
	return strings.Join(ps, ", ") + dim.Render(" ("+strings.Join(keys, ", ")+")")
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
	} else if ids := m.cursorIDs(); len(ids) > 1 {
		what := "folded clade of "
		if m.overview() {
			what = "line of "
		}
		parts = append(parts, bold.Render(what+plural(len(ids), "leaf", "leaves")))
		if m.overview() {
			parts = append(parts, m.names[ids[0]]+" to "+m.names[ids[len(ids)-1]])
		} else if nd.Name != "" {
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
			b := "branch " + num(nd.Length)
			if m.lay.Broken != nil && m.lay.Broken[node] {
				b += " (drawn cut to " + num(m.lay.Cap) + ")"
			}
			parts = append(parts, b)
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
	if m.pixelsOn() {
		right = append(right, "pixels")
	}
	if m.overview() {
		right = append(right, fmt.Sprintf("%d a line", m.per()))
	}
	if m.zoom != fitZoom {
		right = append(right, "zoom "+num(zooms[m.zoom]/zooms[fitZoom])+"×")
	}
	if m.tips {
		right = append(right, "scale from tips")
	}
	right = append(right, fmt.Sprintf("%d/%d", m.lay.Row[node]+1, len(m.leaf)), "? keys")
	if len(m.leaf) != len(m.ids) { // folded rows: count leaves too
		right[len(right)-2] = fmt.Sprintf("row %d/%d", m.lay.Row[node]+1, len(m.leaf))
	}
	r := dim.Render(strings.Join(right, " · "))
	room := m.width - 1 - lipgloss.Width(r) - 2
	return padR(truncANSI(left, room), room) + "  " + r
}
