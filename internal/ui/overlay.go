package ui

import (
	"fmt"
	"strings"
)

// overlayView is the open overlay's lines from ovTop, h of them.
func (m Model) overlayView(h int) []string {
	lines := m.overlayLines()
	out := make([]string, 0, h+1)
	name := "Keys"
	if m.ov == mismatchOverlay {
		name = "Leaves and metadata rows that don't match"
	}
	hint := "esc closes"
	if len(lines) > h {
		hint = fmt.Sprintf("%d–%d of %d · j k scroll · esc closes", m.ovTop+1, min(len(lines), m.ovTop+h), len(lines))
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
	if m.ov == helpOverlay {
		return helpLines
	}
	return m.mismatchLines()
}

var helpLines = func() []string {
	keys := [][2]string{
		{"↑ ↓  j k", "move leaf by leaf"},
		{"PgUp PgDn  ctrl+u ctrl+d", "move by a page, half a page"},
		{"g G  Home End", "first and last leaf"},
		{"Tab", "switch between the tree and the table"},
		{"← →  h l", "tree: pan when zoomed in · table: scroll the columns"},
		{"+ −", "zoom the tree sideways (branch-length scale)"},
		{"0", "fit the tree to the pane again"},
		{"s", "scale bar from the root or from the tips"},
		{"u", "leaves without metadata, rows not in the tree, near matches"},
		{"M", "mouse on or off (off lets the terminal select text)"},
		{"?", "this help"},
		{"q", "quit"},
		{"", ""},
		{"mouse", "click a row to move there, wheel to scroll, Shift+wheel sideways"},
		{"● ○", "leaf with metadata, leaf without"},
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
