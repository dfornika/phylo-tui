package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/dfornika/phylo-tui/internal/demo"
)

func TestFold(t *testing.T) {
	m := demoModel(t, 120, 20)
	m = press(m, "h", "h") // the clade of the first 5 leaves
	ids := m.cursorIDs()
	if len(ids) != 5 {
		t.Fatalf("clade of %d", len(ids))
	}
	m = press(m, "c")
	if len(m.leaf) != 56 || len(m.ids) != 60 || !m.foldedRow(0) || m.up != 0 {
		t.Fatalf("folded: %d rows, %d leaves, row 0 folded %v, up %d", len(m.leaf), len(m.ids), m.foldedRow(0), m.up)
	}
	if got := plain(m)[2]; !strings.Contains(got, "▸") || !strings.Contains(got, "5 leaves") || !strings.Contains(got, "▸ 5") {
		t.Errorf("folded row: %q", got)
	}
	// space selects all of it; a filter keeps it folded
	m = press(m, "space")
	if n := m.countSel(ids); n != 5 {
		t.Errorf("selected %d of the fold", n)
	}
	m = press(m, "A", "f")
	m = typeText(m, "place=Eastport,Westmoor")
	m = press(m, "enter")
	folded := 0
	for r := range m.leaf {
		if m.foldedRow(r) {
			folded++
		}
	}
	if folded != 1 {
		t.Errorf("after a filter: %d folded rows", folded)
	}
	// c on the folded row opens it, with the cursor on the clade
	for r := range m.leaf {
		if m.foldedRow(r) {
			m.cursor, m.up = r, 0
		}
	}
	m = press(m, "c")
	if len(m.folded) != 0 || m.up == 0 {
		t.Errorf("opened: %d folds left, up %d", len(m.folded), m.up)
	}
	m = press(m, "F", "g", "c")                  // on a leaf: folds the clade above
	if len(m.folded) != 1 || len(m.leaf) != 57 { // S27 and the 3 leaves beside it
		t.Errorf("c on a leaf: %d folds, %d rows", len(m.folded), len(m.leaf))
	}
	m = press(m, "E")
	if len(m.folded) != 0 || len(m.leaf) != 60 {
		t.Errorf("E: %d folds, %d rows", len(m.folded), len(m.leaf))
	}
}

func TestReshape(t *testing.T) {
	m := demoModel(t, 120, 20)
	m = press(m, "end", "space") // select the last leaf
	last := m.leaf[m.cursor]
	m = press(m, "g", "h", "h", "c") // and fold a clade at the top
	m = press(m, "L")
	if m.ladder != 1 || len(m.folded) != 1 || !m.sel[last] {
		t.Fatalf("ladder %d, %d folds, selection kept %v", m.ladder, len(m.folded), m.sel[last])
	}
	m = press(m, "L", "L")
	if m.ladder != 0 {
		t.Errorf("L three times: %d", m.ladder)
	}
	// root on the selected leaf: it comes first, and stays selected
	m.cursor, m.up = m.rowOf[last], 0
	m = press(m, "r")
	if !m.rerooted || m.leaf[0] != last || !m.sel[last] || m.leaf[m.cursor] != last {
		t.Errorf("r: rerooted %v, first %s, cursor on %s", m.rerooted, m.names[m.leaf[0]], m.names[m.leaf[m.cursor]])
	}
	if got := plain(m)[0]; !strings.Contains(got, "re-rooted") {
		t.Errorf("title: %q", got)
	}
	m = press(m, "R")
	if !strings.Contains(m.message, "midpoint") {
		t.Errorf("R: %q", m.message)
	}
	m = press(m, "T")
	if m.rerooted || m.ladder != 0 || m.full != m.base {
		t.Errorf("T: rerooted %v ladder %d", m.rerooted, m.ladder)
	}
	for r, id := range m.leaf {
		if id != r {
			t.Fatalf("T: row %d is leaf %d", r, id)
		}
	}
	// the root can't be rooted on
	m = press(m, "h", "h", "h", "h", "h", "h", "h", "h", "h", "h", "r")
	if !strings.Contains(m.message, "on the root") {
		t.Errorf("r on the root: %q", m.message)
	}
}

func TestCutLong(t *testing.T) {
	o := load(t, fixture(t, "outgroup.nwk"), "")
	m := sized(o, 80, 14)
	m = press(m, "b")
	if !m.cut || m.lay.Cap == 0 || !strings.Contains(m.message, "1 branch") {
		t.Fatalf("b: cut %v cap %g %q", m.cut, m.lay.Cap, m.message)
	}
	lines := plain(m)
	if !strings.Contains(lines[1], "long branches cut") || !strings.Contains(strings.Join(lines, "\n"), "═") {
		t.Errorf("no cut drawn:\n%s", strings.Join(lines, "\n"))
	}
	m = press(m, "G")
	if s := plain(m)[13]; !strings.Contains(s, "drawn cut to") {
		t.Errorf("status: %q", s)
	}
	// a tree with no long branch says so, and stays drawn as it was
	d := press(demoModel(t, 120, 20), "b")
	if d.cut || !strings.Contains(d.message, "no branch") {
		t.Errorf("demo b: %v %q", d.cut, d.message)
	}
}

func TestOverview(t *testing.T) {
	m := demoModel(t, 120, 20)
	m = press(m, "z")
	if m.per() != 4 || !m.overview() {
		t.Fatalf("z: %d a line", m.per())
	}
	lines := plain(m)
	if !strings.ContainsRune(lines[2], '⡇') && !strings.ContainsAny(lines[2], "⠀⠤⣀⠒") {
		t.Errorf("no braille: %q", lines[2])
	}
	if !strings.Contains(lines[2], "+3") {
		t.Errorf("summary row: %q", lines[2])
	}
	m = press(m, "j", "space")
	if m.cursor != 4 {
		t.Errorf("j moves a line: cursor %d", m.cursor)
	}
	if _, all := m.selected(); all != 4 {
		t.Errorf("space selects the line: %d", all)
	}
	m = press(m, "z") // 60 leaves fit at four a line: back to one
	if m.overview() {
		t.Errorf("second z: %d a line", m.per())
	}
	// a big tree opens with all of it on the screen
	nwk, csv := demo.Generate(30000, 1)
	big := sized(load(t, nwk, csv), 140, 40)
	if big.vz != 2 || big.per()*big.bodyH() < 30000 {
		t.Errorf("big tree: vz %d, %d a line", big.vz, big.per())
	}
}

func TestReshapeTiming(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	nwk, csv := demo.Generate(100000, 1)
	m := sized(load(t, nwk, csv), 140, 40)
	start := time.Now()
	m = press(m, "R", "L", "h", "h", "h", "c", "b")
	for range 5 {
		m = press(m, "j")
		_ = m.Render()
	}
	m = press(m, "z")
	_ = m.Render()
	took := time.Since(start)
	t.Logf("100000 leaves: midpoint, ladderize, fold, cut and 6 redraws in %v", took)
	limit := 10 * time.Second
	if raceEnabled {
		limit *= 10
	}
	if took > limit {
		t.Errorf("took %v", took)
	}
}

func TestShapeFrames(t *testing.T) {
	m := press(demoModel(t, 110, 16), "h", "h", "c", "j", "j", "j", "h", "c")
	golden(t, "folded", strings.Join(plain(m), "\n"))
	golden(t, "overview", strings.Join(plain(press(demoModel(t, 110, 16), "z")), "\n"))
	o := load(t, fixture(t, "outgroup.nwk"), "")
	o.Cut, o.Midpoint = true, true
	golden(t, "cut-midpoint", frame(t, o, 70, 14))
}
