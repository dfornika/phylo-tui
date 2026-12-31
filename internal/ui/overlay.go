package ui

import (
	"fmt"
	"math"
	"strings"
)

// pickerHead is the lines above a picker's choices.
const pickerHead = 2

// overlayKey handles a key while an overlay is open.
func (m *Model) overlayKey(k string) {
	if m.ov == colourOverlay || m.ov == columnOverlay {
		m.pickerKey(k)
		return
	}
	if m.ov == exportOverlay {
		m.exportKey(k)
		return
	}
	switch k {
	case "esc", "q", "?", "u", "enter":
		m.ov = noOverlay
	case "down", "j":
		m.ovTop++
	case "up", "k":
		m.ovTop--
	case "pgdown", "ctrl+f", "space":
		m.ovTop += m.bodyH()
	case "pgup", "ctrl+b":
		m.ovTop -= m.bodyH()
	case "home", "g":
		m.ovTop = 0
	case "end", "G":
		m.ovTop = math.MaxInt / 2
	}
}

// pickerLen is how many choices the open picker has.
func (m Model) pickerLen() int {
	if m.ov == colourOverlay {
		return len(m.cols) // none, then every column but the ID
	}
	if m.ov == exportOverlay {
		return len(exports)
	}
	return len(m.cols) - 1
}

// pickerKey: the colour picker and the column picker.
func (m *Model) pickerKey(k string) {
	switch k {
	case "esc", "q":
		m.ov = noOverlay
		return
	case "down", "j":
		m.ovCur++
		return
	case "up", "k":
		m.ovCur--
		return
	case "home", "g":
		m.ovCur = 0
		return
	case "end", "G":
		m.ovCur = m.pickerLen() - 1
		return
	}
	if m.ov == colourOverlay {
		c := m.ovCur // 0 is none, else the column
		switch k {
		case "enter", "space", "o":
			if c == 0 {
				m.colourBy(-1, false)
			} else {
				m.colourBy(c, false)
			}
			m.ov = noOverlay
		case "t":
			if c > 0 && m.cols[c].kind != categories {
				m.colourBy(c, true)
			}
		case "b":
			m.paint.branches = !m.paint.branches
		}
		return
	}
	// column picker: choice i is columnOrder()[i]
	order := m.columnOrder()
	c := order[m.ovCur]
	at := -1
	for i, s := range m.shown {
		if s == c {
			at = i
		}
	}
	switch k {
	case "enter", "C":
		m.ov = noOverlay
	case "space", "x":
		if at >= 0 {
			m.shown = append(m.shown[:at], m.shown[at+1:]...)
		} else {
			m.shown = append(m.shown, c) // last of those shown
		}
	case "a":
		m.shown = m.shown[:0]
		for i := 1; i < len(m.cols); i++ {
			m.shown = append(m.shown, i)
		}
	case "shift+up", "K", "shift+down", "J":
		if at < 0 {
			return
		}
		d := 1
		if k == "shift+up" || k == "K" {
			d = -1
		}
		if j := at + d; j >= 0 && j < len(m.shown) {
			m.shown[at], m.shown[j] = m.shown[j], m.shown[at]
		}
	}
	// the cursor stays on the same column
	for i, o := range m.columnOrder() {
		if o == c {
			m.ovCur = i
		}
	}
}

// columnOrder is the column picker's lines: the shown columns in their
// order, then the hidden ones.
func (m Model) columnOrder() []int {
	order := append([]int{}, m.shown...)
	in := map[int]bool{}
	for _, c := range m.shown {
		in[c] = true
	}
	for c := 1; c < len(m.cols); c++ {
		if !in[c] {
			order = append(order, c)
		}
	}
	return order
}

// overlayView is the open overlay's lines from ovTop, h of them.
func (m Model) overlayView(h int) []string {
	lines := m.overlayLines()
	out := make([]string, 0, h+1)
	var name, hint string
	switch m.ov {
	case helpOverlay:
		name = "Keys"
	case mismatchOverlay:
		name = "Leaves and metadata rows that don't match"
	case colourOverlay:
		name, hint = "Colour by", "j k choose · enter colours · t gradient or categories · b branches · esc closes"
	case columnOverlay:
		name, hint = "Columns", "j k choose · space shows or hides · J K move · a all · esc closes"
	case exportOverlay:
		name, hint = "Export", "j k choose · enter or the letter asks for a file name · esc closes"
	}
	if hint == "" {
		hint = "esc closes"
		if len(lines) > h {
			hint = fmt.Sprintf("%d–%d of %d · j k scroll · esc closes", m.ovTop+1, min(len(lines), m.ovTop+h), len(lines))
		}
	}
	out = append(out, title.Render(name)+dim.Render("  "+hint))
	for k := range h {
		if i := m.ovTop + k; i < len(lines) {
			out = append(out, lines[i])
		} else {
			out = append(out, "")
		}
	}
	return out
}

func (m Model) overlayLines() []string {
	switch m.ov {
	case helpOverlay:
		return helpLines
	case colourOverlay:
		return m.colourLines()
	case columnOverlay:
		return m.columnLines()
	case exportOverlay:
		return m.exportLines()
	}
	return m.mismatchLines()
}

// choice is a picker line, marked when it is the chosen one.
func (m Model) choice(i int, s string) string {
	if i == m.ovCur {
		return accentSty.Render("▸ ") + s
	}
	return "  " + s
}

func (m Model) colourLines() []string {
	on := "off"
	if m.paint.branches {
		on = "on"
	}
	out := []string{dim.Render("Colour the leaf markers and the column's cells. Branches of one-colour clades: " + on + " (b)"), ""}
	w := 4
	for _, c := range m.cols[1:] {
		w = max(w, min(24, len([]rune(c.name))))
	}
	name := "none"
	if m.paint.col < 0 {
		name = bold.Render("none") + dim.Render("  now")
	}
	out = append(out, m.choice(0, name))
	for c := 1; c < len(m.cols); c++ {
		s := padR(midTrunc(m.cols[c].name, w), w)
		if c == m.paint.col {
			s = bold.Render(s)
		}
		s += "  " + dim.Render(m.colourSummary(c))
		if c == m.paint.col {
			s += dim.Render("  now")
		}
		out = append(out, m.choice(c, s))
	}
	return out
}

func (m Model) columnLines() []string {
	out := []string{dim.Render(fmt.Sprintf("The table shows %s after %s, in this order:", plural(len(m.shown), "column", "columns"), m.cols[0].name)), ""}
	for i, c := range m.columnOrder() {
		box := "[ ] "
		if i < len(m.shown) {
			box = accentSty.Render("[x] ")
		}
		out = append(out, m.choice(i, box+m.cols[c].name))
	}
	return out
}

var helpLines = func() []string {
	keys := [][2]string{
		{"↑ ↓  j k", "move leaf by leaf (from a clade: to the leaf past it)"},
		{"← →  h l", "tree: to the node above, and back down · table: scroll the columns"},
		{"< >  Shift+← →", "pan the tree sideways when zoomed in"},
		{"PgUp PgDn  ctrl+u ctrl+d", "move by a page, half a page"},
		{"g G  Home End", "first and last leaf"},
		{"Tab", "switch between the tree and the table"},
		{"+ −", "zoom the tree sideways (branch-length scale)"},
		{"0", "fit the tree to the pane again"},
		{"s", "scale bar from the root or from the tips"},
		{"", ""},
		{"/  n N", "search names and values, next and previous match · esc clears"},
		{"f  F", "show only the leaves that match · show them all again"},
		{"space", "select the leaf or clade under the cursor (again: unselect)"},
		{"J K  Shift+↑ ↓", "select while moving down or up"},
		{"a A", "select every leaf shown · unselect all"},
		{"m  x  X", "highlight the selection (or the clade) · take it off · clear all"},
		{"o", "colour by a column (gradient for numbers and dates)"},
		{"O", "legend on or off"},
		{"C", "choose and order the table's columns"},
		{"", ""},
		{"c  E", "fold the clade under the cursor into one row, or open it · open all"},
		{"r  R", "root on the middle of the branch above the cursor · at the midpoint"},
		{"L", "ladderize: bigger clades on top, at the bottom, file order"},
		{"T", "the tree as the file has it (its root and order)"},
		{"b", "draw branches much longer than the rest cut short (═)"},
		{"z", "overview: four leaves a line in braille, the whole tree, back"},
		{"p", "draw the tree in pixels, in terminals that show pictures, or in text"},
		{"", ""},
		{"e", "export: Newick of the tree or the clade, the leaf list, metadata"},
		{"", "rows, an SVG, the screen as HTML, a session file (--session opens it)"},
		{"", ""},
		{"u", "leaves without metadata, rows not in the tree, near matches"},
		{"M", "mouse on or off (off lets the terminal select text)"},
		{"?  q", "this help · quit"},
		{"", ""},
		{"mouse", "click a row to move there, a branch to go to its node, a heading"},
		{"", "to colour by that column, a legend line to select its leaves;"},
		{"", "drag over rows to select them; wheel scrolls, Shift+wheel sideways"},
		{"", ""},
		{"search, filter", "words are ANDed; a word is text anywhere, or column=a,b"},
		{"", "column!=a  column~text  column!~text  column>=n  <  >  <="},
		{"", "\"quote values\" with spaces · name= is the leaf name · !text"},
		{"", ""},
		{"● ○ ◆", "leaf with metadata, leaf without, highlighted leaf"},
		{"▌ underline", "selected leaf (▖: some of a folded clade or line)"},
		{"▸ ┄", "folded clade, as deep as its deepest leaf"},
	}
	var out []string
	for _, k := range keys {
		out = append(out, "  "+headOnPad(k[0], 26)+k[1])
	}
	return out
}()

func headOnPad(s string, w int) string {
	return s + strings.Repeat(" ", max(1, w-len([]rune(s))))
}

func (m Model) mismatchLines() []string {
	j := m.join
	if j == nil {
		return nil
	}
	var out []string
	section := func(heading, why string, items []string) {
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, bold.Render(fmt.Sprintf("%s (%d)", heading, len(items))))
		if why != "" {
			out = append(out, dim.Render(why))
		}
		if len(items) == 0 {
			out = append(out, dim.Render("  none"))
		}
		for _, it := range items {
			out = append(out, "  "+it)
		}
	}
	section("Leaves without a metadata row", "drawn with ○; their table cells show –", j.NoRow)
	section("Rows not in the tree", "a renamed sample, or a genome dropped before the tree was built?", j.NoLeaf)
	var near []string
	for _, n := range j.Near {
		near = append(near, n.Leaf+dim.Render("  joined to row  ")+n.ID)
	}
	section("Near matches, joined", "the IDs differ in case, spaces, quotes or underscores; --strict turns this off", near)
	if t := m.o.Table; len(t.Dups) > 0 {
		section("IDs on more than one row", "the first row is kept", t.Dups)
	}
	if len(j.DupLeaves) > 0 {
		section("Leaf names used more than once", "", j.DupLeaves)
	}
	if t := m.o.Table; t.Conflicts > 0 {
		out = append(out, "", bold.Render(fmt.Sprintf("%d cells differ between metadata files", t.Conflicts)), dim.Render("the first file's value is kept"))
	}
	return out
}
