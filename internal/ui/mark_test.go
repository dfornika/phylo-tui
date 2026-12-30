package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/dfornika/phylo-tui/internal/demo"
)

func demoModel(t *testing.T, w, h int) Model {
	t.Helper()
	nwk, csv := demo.Generate(demo.Size, 1)
	return sized(load(t, nwk, csv), w, h)
}

func typeText(m Model, s string) Model {
	for _, r := range s {
		if r == ' ' {
			m = press(m, "space")
			continue
		}
		m = press(m, string(r))
	}
	return m
}

func TestSearch(t *testing.T) {
	m := demoModel(t, 120, 20)
	m = press(m, "/")
	m = typeText(m, "place=eastport")
	if m.prompt != searchPrompt || m.nMatch != 11 {
		t.Fatalf("prompt %v, %d matches", m.prompt, m.nMatch)
	}
	first := m.cursor
	if !m.match[m.leaf[first]] {
		t.Fatal("the cursor isn't on a match as the search is typed")
	}
	m = press(m, "enter", "n")
	if m.cursor <= first || !m.match[m.leaf[m.cursor]] {
		t.Fatalf("n: cursor %d", m.cursor)
	}
	m = press(m, "N")
	if m.cursor != first {
		t.Fatalf("N: cursor %d, want %d", m.cursor, first)
	}
	if !strings.Contains(plain(m)[len(plain(m))-1], "/place=eastport 1 of 11") {
		t.Errorf("status line: %q", plain(m)[len(plain(m))-1])
	}
	m = press(m, "esc")
	if m.search != "" || m.nMatch != 0 {
		t.Error("esc doesn't clear the search")
	}
	// esc in the prompt goes back to where it was
	m = press(m, "g", "/", "S", "5", "esc")
	if m.cursor != 0 || m.search != "" || m.prompt != noPrompt {
		t.Errorf("esc in the prompt: cursor %d, search %q", m.cursor, m.search)
	}
	// a bad query keeps the prompt open and says why
	m = press(m, "/")
	m = typeText(m, "nope=1")
	m = press(m, "enter")
	if m.prompt != searchPrompt || !strings.Contains(m.message, "no column") {
		t.Errorf("bad query: prompt %v, message %q", m.prompt, m.message)
	}
}

func TestFilter(t *testing.T) {
	m := demoModel(t, 120, 20)
	m = press(m, "/")
	m = typeText(m, "riverton")
	m = press(m, "enter", "f")
	m = typeText(m, "place=Eastport,Riverton")
	m = press(m, "enter")
	if m.prompt != noPrompt || m.filter == "" || len(m.leaf) != 15 {
		t.Fatalf("filter %q, %d leaves", m.filter, len(m.leaf))
	}
	for _, id := range m.leaf {
		if p := m.row(id)[2]; p != "Eastport" && p != "Riverton" {
			t.Fatalf("leaf %s from %s", m.names[id], p)
		}
	}
	if m.nMatch != 4 {
		t.Errorf("matches among those shown: %d", m.nMatch)
	}
	if !strings.Contains(plain(m)[0], "15 of 60 leaves") {
		t.Errorf("title: %q", plain(m)[0])
	}
	// the cursor stays on its leaf when the filter goes
	m = press(m, "j", "j", "j")
	id := m.leaf[m.cursor]
	m = press(m, "F")
	if len(m.leaf) != 60 || m.leaf[m.cursor] != id {
		t.Errorf("F: %d leaves, cursor on %s", len(m.leaf), m.names[m.leaf[m.cursor]])
	}
	m = press(m, "f")
	m = typeText(m, "place=nowhere")
	m = press(m, "enter")
	if !strings.Contains(m.message, "no leaf matches") || len(m.leaf) != 60 {
		t.Errorf("a filter matching nothing: %q", m.message)
	}
}

func TestCladesAndSelection(t *testing.T) {
	m := demoModel(t, 120, 30)
	m = press(m, "j", "j", "left", "left")
	c := m.cursorNode()
	lo, hi := m.cladeRows(c)
	if m.up != 2 || m.t.IsLeaf(c) || lo > 2 || hi < 2 || hi == lo {
		t.Fatalf("up %d, clade rows %d-%d", m.up, lo, hi)
	}
	if !strings.Contains(plain(m)[len(plain(m))-1], "clade of "+plural(hi-lo+1, "leaf", "leaves")) {
		t.Errorf("status: %q", plain(m)[len(plain(m))-1])
	}
	// the clade is drawn in heavy lines
	if !strings.ContainsAny(strings.Join(plain(m), ""), "━┃┏┗┣") {
		t.Error("no heavy lines for the cursor's clade")
	}
	m = press(m, "right")
	if m.up != 1 {
		t.Fatalf("right: up %d", m.up)
	}
	m = press(m, "left", "space")
	if shown, _ := m.selected(); shown != hi-lo+1 {
		t.Fatalf("space selected %d, want %d", shown, hi-lo+1)
	}
	m = press(m, "space")
	if shown, _ := m.selected(); shown != 0 {
		t.Fatal("space again doesn't unselect")
	}
	m = press(m, "j") // past the clade
	if m.up != 0 || m.cursor != hi+1 {
		t.Fatalf("j from a clade: cursor %d up %d", m.cursor, m.up)
	}
	m = press(m, "shift+down", "J")
	if shown, _ := m.selected(); shown != 3 {
		t.Fatalf("shift+down J selected %d", shown)
	}
	if !strings.Contains(plain(m)[len(plain(m))-1], "3 selected") {
		t.Error("status line doesn't count the selection")
	}
	m = press(m, "A", "a")
	if shown, _ := m.selected(); shown != 60 {
		t.Fatalf("a: %d", shown)
	}
	m = press(m, "A")
	if _, all := m.selected(); all != 0 {
		t.Fatal("A doesn't unselect")
	}
}

func TestHighlights(t *testing.T) {
	m := demoModel(t, 120, 30)
	m = press(m, "J", "J", "m")
	m = typeText(m, "outbreak a")
	m = press(m, "enter")
	if len(m.groups) != 1 || m.groups[0] != "outbreak a" || m.groupSize(0) != 3 {
		t.Fatalf("groups %v, size %d", m.groups, m.groupSize(0))
	}
	f := strings.Join(plain(m), "\n")
	if !strings.Contains(f, "◆ outbreak a 3") || strings.Count(f, "◆") != 4 {
		t.Errorf("legend or markers:\n%s", f)
	}
	// with nothing selected, m takes the cursor's clade, named for its number
	m = press(m, "A", "G", "left", "m", "enter")
	if len(m.groups) != 2 || m.groups[1] != "highlight 2" || m.groupSize(1) < 2 {
		t.Fatalf("groups %v", m.groups)
	}
	m = press(m, "x")
	if m.groupSize(1) != 0 {
		t.Error("x doesn't take the highlight off")
	}
	m = press(m, "X")
	if m.groups != nil || m.groupSize(0) != 0 {
		t.Error("X doesn't clear")
	}
}

func TestColour(t *testing.T) {
	nwk, csv := demo.Generate(demo.Size, 1)
	o := load(t, nwk, csv)
	o.Color = "seq"
	m := sized(o, 120, 30)
	if m.paint.col != 4 || m.paint.grad || len(m.paint.cats) != 10 {
		t.Fatalf("colour column %d, gradient %v, %d values", m.paint.col, m.paint.grad, len(m.paint.cats))
	}
	if !strings.Contains(plain(m)[1], "sequence_type") || m.legendW() == 0 {
		t.Error("no legend")
	}
	// leaves with the same value share a slot; every clade of one value has it
	for i, u := range m.paint.uni {
		if u < 0 || !m.t.IsLeaf(i) {
			continue
		}
		if v := m.row(m.leaf[m.lay.Row[i]])[4]; m.paint.cats[u] != v {
			t.Fatalf("leaf %d coloured as %s, value %s", i, m.paint.cats[u], v)
		}
	}
	m = press(m, "O")
	if m.legendW() != 0 {
		t.Error("O doesn't close the legend")
	}
	m = press(m, "O", "o")
	if m.ov != colourOverlay || m.ovCur != 4 {
		t.Fatalf("o: overlay %v cursor %d", m.ov, m.ovCur)
	}
	m = press(m, "g", "j", "enter") // collection_date
	if m.paint.col != 1 || !m.paint.grad || !m.paint.date || m.ov != noOverlay {
		t.Fatalf("dates: col %d grad %v", m.paint.col, m.paint.grad)
	}
	if !strings.Contains(strings.Join(plain(m), "\n"), "to 2026-") {
		t.Error("the gradient legend doesn't show its end")
	}
	m = press(m, "o", "t")
	if m.paint.grad {
		t.Error("t doesn't colour the dates as categories")
	}
	m = press(m, "g", "enter")
	if m.paint.col != -1 || m.legendW() != 0 {
		t.Error("none doesn't stop colouring")
	}
	// a click on a heading colours by its column; a legend line selects
	m = sized(o, 120, 30)
	tw := m.treeW()
	x := tw + 2 + m.cols[0].w + 1 + 1 // inside collection_date's heading
	next, _ := m.Update(tea.MouseClickMsg{X: x, Y: firstRowY - 1, Button: tea.MouseLeft})
	m = next.(Model)
	if m.paint.col != 1 {
		t.Fatalf("heading click: colour column %d", m.paint.col)
	}
	next, _ = m.Update(tea.MouseClickMsg{X: m.mainW() + 3, Y: firstRowY, Button: tea.MouseLeft})
	m = next.(Model)
	if shown, _ := m.selected(); shown == 0 {
		t.Error("a click on the legend selects nothing")
	}
}

func TestColumnPicker(t *testing.T) {
	m := demoModel(t, 120, 20)
	m = press(m, "C", "space") // hide collection_date
	if len(m.shown) != 4 || m.shown[0] != 2 {
		t.Fatalf("shown %v", m.shown)
	}
	if m.columnOrder()[m.ovCur] != 1 {
		t.Error("the cursor doesn't stay on the hidden column")
	}
	m = press(m, "g", "J") // move place after sample_type
	if m.shown[0] != 3 || m.shown[1] != 2 {
		t.Fatalf("J: shown %v", m.shown)
	}
	m = press(m, "esc")
	if !strings.Contains(plain(m)[1], "sample_id sample_type place") {
		t.Errorf("headings: %q", plain(m)[1])
	}
}

func TestOptionErrors(t *testing.T) {
	nwk, csv := demo.Generate(demo.Size, 1)
	for _, c := range []struct {
		edit func(*Options)
		want string
	}{
		{func(o *Options) { o.Color = "nope" }, "--color"},
		{func(o *Options) { o.Color = "sample_id" }, "ID column"},
		{func(o *Options) { o.Filter = "place=nowhere" }, "--filter"},
		{func(o *Options) { o.Columns = []string{"place", "x"} }, "--columns"},
	} {
		o := load(t, nwk, csv)
		c.edit(&o)
		if _, err := New(o); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("error %v, want %q", err, c.want)
		}
	}
	o := load(t, nwk, csv)
	o.Columns = []string{"amr", "place"}
	m, err := New(o)
	if err != nil || len(m.shown) != 2 || m.shown[0] != 5 {
		t.Errorf("--columns: %v %v", m.shown, err)
	}
}

func TestClickBranch(t *testing.T) {
	m := demoModel(t, 120, 30)
	// the root's vertical line is at column 0 on the rows between its children
	r := m.lay.Row[m.t.Root]
	next, _ := m.Update(tea.MouseClickMsg{X: 0, Y: firstRowY + r - m.top, Button: tea.MouseLeft})
	m = next.(Model)
	if m.cursorNode() != m.t.Root {
		t.Fatalf("clicking the root's line: cursor on %d", m.cursorNode())
	}
	// a drag selects the rows it passes
	next, _ = m.Update(tea.MouseClickMsg{X: 80, Y: firstRowY + 1, Button: tea.MouseLeft})
	m = next.(Model)
	next, _ = m.Update(tea.MouseMotionMsg{X: 80, Y: firstRowY + 4, Button: tea.MouseLeft})
	m = next.(Model)
	if shown, _ := m.selected(); shown != 4 {
		t.Errorf("drag selected %d", shown)
	}
}

func TestFrameMarks(t *testing.T) {
	nwk, csv := demo.Generate(demo.Size, 1)
	o := load(t, nwk, csv)
	o.Color, o.Branches, o.Filter = "place", true, "amr_level=high"
	m := sized(o, 120, 24)
	m = press(m, "J", "J", "m")
	m = typeText(m, "cluster")
	m = press(m, "enter", "/", "S1", "enter")
	golden(t, "marks", strings.Join(plain(m), "\n"))
}

func TestSixteenColours(t *testing.T) {
	defer applyTheme(true, true)
	applyTheme(true, false)
	if got := catSty[0].Render("x"); !strings.Contains(got, "\x1b[34m") && !strings.Contains(got, "34") {
		t.Errorf("category 0 with 16 colours: %q", got)
	}
	if got := gradSty[gradLevels-1].Render("x"); !strings.Contains(got, "31") {
		t.Errorf("top of the gradient with 16 colours: %q", got)
	}
	// without colours, markers are the legend's symbols
	nwk, csv := demo.Generate(demo.Size, 1)
	o := load(t, nwk, csv)
	o.Color = "place"
	m := sized(o, 120, 20)
	m.bare = true
	if mk := m.marker(m.leaf[0]); mk == "●" || len([]rune(mk)) != 1 {
		t.Errorf("bare marker %q", mk)
	}
}
