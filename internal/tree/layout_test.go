package tree

import (
	"strings"
	"testing"
)

// build makes ((A:1,B:1):1,(C:1,D:1,E:2):2,F:3); by hand.
func build() *Tree {
	t := New()
	ab, cde := t.Add(t.Root), t.Add(t.Root)
	f := t.Add(t.Root)
	for _, c := range []struct {
		p    int
		name string
		len  float64
	}{{ab, "A", 1}, {ab, "B", 1}, {cde, "C", 1}, {cde, "D", 1}, {cde, "E", 2}} {
		i := t.Add(c.p)
		t.Nodes[i].Name, t.Nodes[i].Length, t.Nodes[i].HasLength = c.name, c.len, true
	}
	t.Nodes[ab].Length, t.Nodes[ab].HasLength = 1, true
	t.Nodes[cde].Length, t.Nodes[cde].HasLength = 2, true
	t.Nodes[f].Name, t.Nodes[f].Length, t.Nodes[f].HasLength = "F", 3, true
	return t
}

func draw(l *Layout, t *Tree, x []int, top, n, left, w int) string {
	var b strings.Builder
	for _, row := range l.Band(t, x, top, n, left, w) {
		for _, c := range row {
			b.WriteRune(Glyph(c))
		}
		b.WriteString("|\n")
	}
	return b.String()
}

func TestLayout(t *testing.T) {
	tr := build()
	l := NewLayout(tr)
	if l.MaxDepth != 4 || l.Cladogram {
		t.Fatalf("max depth %v, cladogram %v", l.MaxDepth, l.Cladogram)
	}
	var rows []int
	for _, i := range []int{tr.Root, 1, 2} {
		rows = append(rows, l.Row[i])
	}
	if rows[0] != 2 || rows[1] != 0 || rows[2] != 3 { // root between A and F, AB on A, CDE on D
		t.Fatalf("rows %v", rows)
	}
	x, scale := l.Columns(tr, 9, 1)
	if scale != 2 {
		t.Fatalf("scale %v", scale)
	}
	want := "" +
		"┌─┬─     |\n" +
		"│ └─     |\n" +
		"│   ┌─   |\n" +
		"├───┼─   |\n" +
		"│   └─── |\n" +
		"└─────   |\n"
	got := draw(l, tr, x, 0, 6, 0, 9)
	// leaves end in ╴ (their marker goes there)
	got = strings.ReplaceAll(got, "╴", " ")
	if got != want {
		t.Errorf("drawing:\n%s\nwant:\n%s", got, want)
	}
	// a band and a window give the same cells as the whole drawing
	part := strings.ReplaceAll(draw(l, tr, x, 3, 3, 2, 5), "╴", " ")
	if part != "──┼─ |\n  └──|\n──── |\n" {
		t.Errorf("band:\n%s", part)
	}
}

func TestShortBranchesStayVisible(t *testing.T) {
	tr := build()
	for i := range tr.Nodes {
		if tr.Nodes[i].Name == "A" {
			tr.Nodes[i].Length = 0
		}
	}
	l := NewLayout(tr)
	x, _ := l.Columns(tr, 9, 1)
	if a := tr.Nodes[1].Children[0]; x[a] <= x[1] {
		t.Errorf("a zero-length branch is drawn on its parent: %d, %d", x[a], x[1])
	}
}
