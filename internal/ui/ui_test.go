package ui

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dfornika/phylo-tui/internal/demo"
	"github.com/dfornika/phylo-tui/internal/meta"
	"github.com/dfornika/phylo-tui/internal/newick"
)

var update = flag.Bool("update", false, "rewrite the golden frames in testdata/")

func load(t testing.TB, nwk, csv string) Options {
	t.Helper()
	trees, err := newick.Parse([]byte(nwk))
	if err != nil {
		t.Fatal(err)
	}
	o := Options{Tree: trees[0], Source: "test.nwk"}
	if csv != "" {
		tab, err := meta.Parse([]byte(csv), 0, "", ".csv")
		if err != nil {
			t.Fatal(err)
		}
		tab.Files = []string{"test.csv"}
		o.Table = tab
	}
	return o
}

func fixture(t testing.TB, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("../../testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// golden compares a frame with testdata/name.txt (go test -update rewrites it).
func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name+".txt")
	if *update {
		if err := os.WriteFile(path, []byte(got+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got+"\n" != string(want) {
		t.Errorf("%s differs (go test ./internal/ui -update rewrites it):\n%s", name, got)
	}
}

func frame(t *testing.T, o Options, w, h int) string {
	t.Helper()
	f, err := Frame(o, w, h)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestFrames(t *testing.T) {
	small := load(t, fixture(t, "small.nwk"), fixture(t, "small.csv"))
	golden(t, "small", frame(t, small, 100, 16))
	golden(t, "small-no-meta", frame(t, load(t, fixture(t, "small.nwk"), ""), 80, 14))
	golden(t, "cladogram", frame(t, load(t, fixture(t, "nolengths.nwk"), ""), 60, 10))
	nwk, csv := demo.Generate(demo.Size, 1)
	golden(t, "demo", frame(t, load(t, nwk, csv), 120, 30))
}

// press sends keys to a sized model, one key or rune per string.
func press(m Model, keys ...string) Model {
	for _, k := range keys {
		var msg tea.KeyPressMsg
		switch k {
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case "end":
			msg = tea.KeyPressMsg{Code: tea.KeyEnd}
		case "tab":
			msg = tea.KeyPressMsg{Code: tea.KeyTab}
		case "right":
			msg = tea.KeyPressMsg{Code: tea.KeyRight}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "space":
			msg = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
		case "left":
			msg = tea.KeyPressMsg{Code: tea.KeyLeft}
		case "backspace":
			msg = tea.KeyPressMsg{Code: tea.KeyBackspace}
		case "shift+down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModShift}
		default:
			r := []rune(k)[0]
			msg = tea.KeyPressMsg{Code: r, Text: k}
		}
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	return m
}

func sized(o Options, w, h int) Model {
	m, err := New(o)
	if err != nil {
		panic(err)
	}
	next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return next.(Model)
}

func plain(m Model) []string { return strings.Split(ansi.Strip(m.Render()), "\n") }

func TestKeys(t *testing.T) {
	nwk, csv := demo.Generate(demo.Size, 1)
	m := sized(load(t, nwk, csv), 120, 20)
	m = press(m, "j", "j", "down")
	if m.cursor != 3 {
		t.Fatalf("cursor %d", m.cursor)
	}
	m = press(m, "end")
	if m.cursor != demo.Size-1 || m.top != demo.Size-m.bodyH() {
		t.Fatalf("end: cursor %d top %d", m.cursor, m.top)
	}
	if !strings.Contains(plain(m)[len(plain(m))-1], "60/60") {
		t.Error("status line doesn't show the row")
	}
	m = press(m, "g", "+", "+")
	if m.zoom != fitZoom+2 || m.widest < m.treeFit() {
		t.Fatalf("zoom %d widest %d", m.zoom, m.widest)
	}
	m = press(m, ">", ">")
	if m.pan == 0 {
		t.Error("> doesn't pan the zoomed tree")
	}
	m = press(m, "0")
	if m.zoom != fitZoom || m.pan != 0 {
		t.Error("0 doesn't fit the tree again")
	}
	m = press(m, "tab", "right")
	if m.focus != tablePane || m.colOff != 1 {
		t.Fatalf("focus %v colOff %d", m.focus, m.colOff)
	}
	if !strings.Contains(plain(m)[1], "sample_id‹") {
		t.Errorf("no ‹ for hidden columns: %q", plain(m)[1])
	}
	m = press(m, "u")
	if m.ov != mismatchOverlay || !strings.Contains(strings.Join(plain(m), "\n"), "Rows not in the tree (1)") {
		t.Fatal("u doesn't show the mismatches")
	}
	m = press(m, "esc", "?")
	if m.ov != helpOverlay {
		t.Fatal("? doesn't show the keys")
	}
	_, cmd := press(m, "esc").Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if cmd == nil {
		t.Error("q doesn't quit")
	}
}

func TestMouse(t *testing.T) {
	nwk, csv := demo.Generate(demo.Size, 1)
	m := sized(load(t, nwk, csv), 120, 20)
	next, _ := m.Update(tea.MouseClickMsg{X: 100, Y: firstRowY + 4, Button: tea.MouseLeft})
	m = next.(Model)
	if m.cursor != 4 || m.focus != tablePane {
		t.Fatalf("click: cursor %d focus %v", m.cursor, m.focus)
	}
	for range 3 {
		next, _ = m.Update(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelDown})
		m = next.(Model)
	}
	if m.top != 9 || m.cursor != 9 {
		t.Fatalf("wheel: top %d cursor %d", m.top, m.cursor)
	}
}

// TestLarge checks the size targets: a frame of a 10,000-leaf tree well
// under a second, and a 100,000-leaf tree in a few.
func TestLarge(t *testing.T) {
	for _, c := range []struct {
		n     int
		limit time.Duration
	}{{10_000, time.Second}, {100_000, 5 * time.Second}} {
		if testing.Short() && c.n > 10_000 {
			continue
		}
		nwk, csv := demo.Generate(c.n, 7)
		start := time.Now()
		o := load(t, nwk, csv)
		m := sized(o, 160, 50)
		m = press(m, "end", "+", "g")
		_ = m.Render()
		took := time.Since(start)
		t.Logf("%d leaves: read, joined, laid out and drawn in %v", c.n, took)
		if took > c.limit && !raceEnabled {
			t.Errorf("%d leaves took %v (aim: under %v)", c.n, took, c.limit)
		}

		// colour, filter, search, select and highlight, then a few frames
		start = time.Now()
		o.Color, o.Branches = "place", true
		m = sized(o, 160, 50)
		m = press(m, "f")
		m = typeText(m, "amr_level=high")
		m = press(m, "enter", "/")
		m = typeText(m, "eastport")
		m = press(m, "enter", "n", "left", "left", "space", "m", "enter", "j", "G")
		for range 5 {
			m = press(m, "k")
			_ = m.Render()
		}
		took = time.Since(start)
		t.Logf("%d leaves: coloured, filtered to %d, searched, marked and drawn 5 times in %v", c.n, len(m.leaf), took)
		if took > c.limit && !raceEnabled {
			t.Errorf("%d leaves took %v (aim: under %v)", c.n, took, c.limit)
		}
	}
}

func TestTooSmall(t *testing.T) {
	m := sized(load(t, "(A,B);", ""), 30, 5)
	if !strings.Contains(m.Render(), "at least 40×8") {
		t.Error(m.Render())
	}
}
