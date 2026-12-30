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

func TestPrune(t *testing.T) {
	tr := build() // ((A:1,B:1):1,(C:1,D:1,E:2):2,F:3);
	keep := map[string]bool{"A": true, "C": true, "E": true}
	p, orig := tr.Prune(func(i int) bool { return keep[tr.Nodes[i].Name] })
	if len(orig) != len(p.Nodes) {
		t.Fatalf("orig %v for %d nodes", orig, len(p.Nodes))
	}
	var names []string
	depth := map[string]float64{}
	l := NewLayout(p)
	for _, i := range l.Order {
		names = append(names, p.Nodes[i].Name)
		depth[p.Nodes[i].Name] = l.Depth[i]
		if tr.Nodes[orig[i]].Name != p.Nodes[i].Name {
			t.Errorf("orig maps %d to %d", i, orig[i])
		}
	}
	if strings.Join(names, ",") != "A,C,E" {
		t.Fatalf("leaves %v", names)
	}
	// A's parent had one kept child, so it goes and A's branch takes its length
	if depth["A"] != 2 || depth["C"] != 3 || depth["E"] != 4 || len(p.Nodes[p.Root].Children) != 2 {
		t.Errorf("depths %v, root children %v", depth, p.Nodes[p.Root].Children)
	}
	if q, _ := tr.Prune(func(int) bool { return false }); q != nil {
		t.Error("nothing kept, but a tree")
	}
	// one leaf: the root keeps it as its only child
	one, _ := tr.Prune(func(i int) bool { return tr.Nodes[i].Name == "F" })
	if len(one.Nodes) != 2 || one.Nodes[1].Length != 3 {
		t.Errorf("one leaf: %+v", one.Nodes)
	}
}

func TestOwners(t *testing.T) {
	tr := build()
	l := NewLayout(tr)
	x, _ := l.Columns(tr, 9, 1)
	_, own := l.BandOwners(tr, x, 0, 6, 0, 9)
	ab := 1
	// row 0: the joint on the root's line starts AB's branch, then A's
	if own[0][0] != int32(ab) || own[0][2] != int32(ab) || own[0][3] != int32(tr.Nodes[ab].Children[0]) {
		t.Errorf("row 0 owners %v", own[0])
	}
	// row 2: the root's vertical line between its children
	if own[2][0] != int32(tr.Root) || own[2][8] != -1 {
		t.Errorf("row 2 owners %v", own[2])
	}
}
