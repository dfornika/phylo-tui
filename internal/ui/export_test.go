package ui

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dfornika/phylo-tui/internal/demo"
	"github.com/dfornika/phylo-tui/internal/newick"
)

// exportVia writes export key k through the menu, to name.
func exportVia(t *testing.T, m Model, k, name string) Model {
	t.Helper()
	m = press(m, "e", k)
	if m.prompt != exportPrompt {
		t.Fatalf("e %s: no file prompt (message %q)", k, m.message)
	}
	m.input = name
	return press(m, "enter")
}

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestExportMenu(t *testing.T) {
	t.Chdir(t.TempDir())
	m := demoModel(t, 120, 30)
	m.o.Source = "demo.nwk"

	// the default name, from the tree's file name
	m = press(m, "e")
	if m.ov != exportOverlay || !strings.Contains(strings.Join(plain(m), "\n"), "Newick of the clade") {
		t.Fatal("e doesn't open the export menu")
	}
	m = press(m, "n")
	if m.prompt != exportPrompt || m.input != "demo-tree.nwk" {
		t.Fatalf("prompt %v, default name %q", m.prompt, m.input)
	}
	m = press(m, "enter")
	if m.prompt != noPrompt || !strings.Contains(m.message, "60 leaves") {
		t.Fatalf("after enter: prompt %v, message %q", m.prompt, m.message)
	}
	trees, err := newick.Parse([]byte(read(t, "demo-tree.nwk")))
	if err != nil || len(trees[0].Leaves()) != 60 {
		t.Fatalf("the Newick written: %v", err)
	}

	// a file there already: the first enter asks, the second writes
	if err := os.WriteFile("taken.nwk", []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	m = exportVia(t, m, "n", "taken.nwk")
	if m.prompt != exportPrompt || read(t, "taken.nwk") != "keep" || !strings.Contains(m.message, "enter again") {
		t.Fatalf("wrote over a file without asking: %q", m.message)
	}
	m = press(m, "enter")
	if m.prompt != noPrompt || !strings.HasPrefix(read(t, "taken.nwk"), "(") {
		t.Fatalf("the second enter didn't write: %q", m.message)
	}

	// never over the tree read
	m.o.Inputs.Tree = "taken.nwk"
	m = exportVia(t, m, "n", "taken.nwk")
	m = press(m, "enter")
	if m.prompt != exportPrompt || !strings.Contains(m.message, "is the tree read") {
		t.Fatalf("wrote over the input: %q", m.message)
	}
	m = press(m, "esc")

	// the clade: on a leaf, the clade above it, as c folds
	m = press(m, "g")
	m = exportVia(t, m, "s", "clade.nwk")
	trees, err = newick.Parse([]byte(read(t, "clade.nwk")))
	if err != nil || len(trees[0].Leaves()) != 4 { // S27 and the 3 leaves beside it
		t.Fatalf("clade of S27: %v %q", err, read(t, "clade.nwk"))
	}
	if trees[0].Nodes[trees[0].Root].HasLength {
		t.Error("the clade's root keeps its branch length")
	}

	// leaves and rows: the selection, the shown columns
	m = press(m, "h", "h", "space")
	m.shown = []int{3, 1} // sample_type, collection_date
	m = exportVia(t, m, "l", "sel.txt")
	if got := strings.Fields(read(t, "sel.txt")); len(got) != 5 || got[0] != "S27" {
		t.Errorf("leaf list: %q", got)
	}
	m = exportVia(t, m, "w", "sel.tsv")
	lines := strings.Split(strings.TrimSpace(read(t, "sel.tsv")), "\n")
	if len(lines) != 6 || lines[0] != "sample_id\tsample_type\tcollection_date" || lines[1] != "S27\trectal swab\t2026-04-13" {
		t.Errorf("rows: %q", lines)
	}

	// the SVG is well-formed XML, with every leaf name in it
	m = exportVia(t, m, "v", "tree.svg")
	svg := read(t, "tree.svg")
	if err := wellFormed(svg); err != nil {
		t.Fatalf("SVG: %v", err)
	}
	for _, name := range m.names {
		if !strings.Contains(svg, ">"+name+"<") {
			t.Errorf("the SVG has no %s", name)
			break
		}
	}

	// the screen: the view without the menu or prompt
	m = exportVia(t, m, "h", "screen.html")
	html := read(t, "screen.html")
	if !strings.Contains(html, "<pre>") || strings.Contains(html, "Export") || strings.Contains(html, "\x1b") {
		t.Error("the screen's HTML holds escapes or the menu")
	}
	if !strings.Contains(html, "color:#F5B83D") {
		t.Error("the screen's HTML lost its colours")
	}
}

func wellFormed(s string) error {
	d := xml.NewDecoder(strings.NewReader(s))
	for {
		_, err := d.Token()
		if err != nil {
			if err.Error() == "EOF" {
				return nil
			}
			return err
		}
	}
}

func TestExportNoMetadata(t *testing.T) {
	m := sized(load(t, fixture(t, "small.nwk"), ""), 80, 14)
	m = press(m, "e", "w")
	if m.prompt == exportPrompt || !strings.Contains(m.message, "no metadata") {
		t.Errorf("rows without metadata: prompt %v, %q", m.prompt, m.message)
	}
	if err := wellFormed(m.SVG()); err != nil {
		t.Error(err)
	}
}

func TestExportShownTree(t *testing.T) {
	m := demoModel(t, 120, 30)
	m = press(m, "f")
	m = typeText(m, "place=Eastport")
	m = press(m, "enter", "R", "L")
	trees, err := newick.Parse([]byte(newick.Format(m.shownTree())))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(trees[0].Leaves()); n != len(m.ids) || n == 60 {
		t.Errorf("filtered tree: %d leaves, %d shown", n, len(m.ids))
	}
}

// TestSession: a session file opens the view it was written from.
func TestSession(t *testing.T) {
	small := fixture(t, "small.nwk")
	dir := t.TempDir()
	t.Chdir(dir)
	nwk, csv := demo.Generate(demo.Size, 1)
	o := load(t, nwk, csv)
	o.Inputs = Inputs{Demo: demo.Size}
	m := sized(o, 120, 30)
	m = press(m, "R", "L")            // midpoint, ladderized
	m = press(m, "g", "h", "h", "c")  // a fold
	m = press(m, "end", "h", "space") // a selection
	m = press(m, "G", "h", "m")       // a highlight
	m = typeText(m, "late")
	m = press(m, "enter", "/")
	m = typeText(m, "ST131")
	m = press(m, "enter", "s") // scale from tips
	m.zoom = fitZoom + 1       // zoomed in (as + does, but without panning)
	m.colourBy(1, false)       // collection_date, as a gradient
	m.colourBy(1, true)        // as categories
	m.shown = []int{4, 2}

	m = exportVia(t, m, "p", "view.json")
	s1, err := ReadSession("view.json")
	if err != nil {
		t.Fatal(err)
	}
	if s1.Rooted == "" || s1.Ladderize != "up" || len(s1.Folded) != 1 || s1.Search != "ST131" ||
		len(s1.Highlights) != 1 || s1.Highlights[0].Label != "late" || len(s1.Selected) == 0 ||
		s1.Color != "collection_date" || !s1.ColorAsCategories || !reflect.DeepEqual(s1.Columns, []string{"sequence_type", "place"}) {
		b, _ := json.MarshalIndent(s1, "", " ")
		t.Fatalf("session: %s", b)
	}

	// open it, as main does: the flags' parts through Options
	o2 := load(t, nwk, csv)
	o2.Inputs = Inputs{Demo: demo.Size}
	o2.Session = s1
	o2.Ladderize, o2.Cut, o2.Color, o2.ColorCats, o2.Branches, o2.Columns = s1.Ladderize, s1.CutLong, s1.Color, s1.ColorAsCategories, s1.Branches, s1.Columns
	m2 := sized(o2, 120, 30)
	if a, b := strings.Join(plain(m), "\n"), strings.Join(plain(m2), "\n"); a != b {
		// the status line says what the last key did: compare the rest
		la, lb := strings.Split(a, "\n"), strings.Split(b, "\n")
		for i := range la[:len(la)-1] {
			if la[i] != lb[i] {
				t.Errorf("line %d differs:\n%s\n%s", i, la[i], lb[i])
			}
		}
	}
	s2 := m2.session(dir)
	if !reflect.DeepEqual(*s1, s2) {
		a, _ := json.MarshalIndent(s1, "", " ")
		b, _ := json.MarshalIndent(s2, "", " ")
		t.Errorf("the session read back differs:\n%s\n%s", a, b)
	}

	// another tree's session
	o3 := load(t, small, "")
	o3.Session = s1
	if _, err := New(o3); err == nil || !strings.Contains(err.Error(), "same tree") {
		t.Errorf("a session of another tree: %v", err)
	}
}

func TestSessionPaths(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "views")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	m := demoModel(t, 100, 20)
	m.o.Inputs = Inputs{Tree: filepath.Join(sub, "t.nwk"), Metadata: []string{filepath.Join(dir, "m.csv")}}
	s := m.session(sub)
	if s.Tree != "t.nwk" || s.Metadata[0] != filepath.Join(dir, "m.csv") {
		t.Errorf("paths: %q %q", s.Tree, s.Metadata)
	}
	b, _ := json.Marshal(s)
	path := filepath.Join(sub, "v.json")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := ReadSession(path)
	if err != nil || r.Tree != filepath.Join(sub, "t.nwk") || r.Metadata[0] != filepath.Join(dir, "m.csv") {
		t.Errorf("read back: %v %q %q", err, r.Tree, r.Metadata)
	}
	if err := os.WriteFile(path, []byte(`{"tree": "x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSession(path); err == nil {
		t.Error("a file without the version reads as a session")
	}
}

func TestExportCommand(t *testing.T) {
	t.Chdir(t.TempDir())
	nwk, csv := demo.Generate(demo.Size, 1)
	o := load(t, nwk, csv)
	var out bytes.Buffer
	done, err := Export(o, Request{Newick: "-", Clade: []string{"S27", "S34"}, Leaves: "l.txt", Rows: "r.csv", SVG: "t.svg", Snapshot: "s.html", Session: "v.json", Width: 100, Height: 30}, &out)
	if err != nil {
		t.Fatal(err)
	}
	if len(done) != 5 {
		t.Errorf("wrote %q", done)
	}
	trees, err := newick.Parse(out.Bytes())
	if err != nil || len(trees[0].Leaves()) != 4 {
		t.Errorf("clade S27,S34 to standard output: %v %q", err, out.String())
	}
	if n := len(strings.Fields(read(t, "l.txt"))); n != 4 {
		t.Errorf("leaves of the clade: %d", n)
	}
	if _, err := Export(o, Request{Newick: "-", SVG: "-"}, &out); err == nil {
		t.Error("two exports to standard output")
	}
	if _, err := Export(o, Request{Leaves: "x", Clade: []string{"nope"}}, &out); err == nil {
		t.Error("a clade of a leaf the tree hasn't")
	}
}

func TestANSIHTML(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"a\x1b[1;38;2;78;121;167mb\x1b[mc", `a<span style="color:#4E79A7;font-weight:bold">b</span>c`},
		{"\x1b[34mx\x1b[0m<", `<span style="color:#2472C8">x</span>&lt;`},
		{"\x1b[38;5;196mx\x1b[39;48;5;236my", `<span style="color:#FF0000">x</span><span style="background:#303030">y</span>`},
		{"\x1b[4;4mu\x1b[24mv", `<span style="text-decoration:underline">u</span>v`},
		{"\x1b[7mr", `<span style="color:#16181D;background:#D8DEE9">r</span>`},
		{"\x1b[38:2::1:2:3mx", `<span style="color:#010203">x</span>`},
		{"\x1b]8;;http://x\x07link\x1b]8;;\x1b\\", `link`},
	} {
		if got := ansiHTML(c.in, "#16181D", "#D8DEE9"); got != c.want {
			t.Errorf("%q:\n got %s\nwant %s", c.in, got, c.want)
		}
	}
}
