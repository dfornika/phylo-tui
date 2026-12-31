package ui

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"

	"github.com/dfornika/phylo-tui/internal/demo"
)

// run carries out cmd, and the commands it batches, and returns the
// messages that come back within wait each (a long tick is left out).
func run(cmd tea.Cmd, wait time.Duration) []tea.Msg {
	if cmd == nil {
		return nil
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	select {
	case msg := <-ch:
		if b, ok := msg.(tea.BatchMsg); ok {
			var out []tea.Msg
			for _, c := range b {
				out = append(out, run(c, wait)...)
			}
			return out
		}
		if msg == nil {
			return nil
		}
		return []tea.Msg{msg}
	case <-time.After(wait):
		return nil
	}
}

// raws are the escape sequences among msgs.
func raws(msgs []tea.Msg) string {
	var b strings.Builder
	for _, m := range msgs {
		if r, ok := m.(tea.RawMsg); ok {
			b.WriteString(fmt.Sprint(r.Msg))
		}
	}
	return b.String()
}

func cleared(msgs []tea.Msg) bool {
	for _, m := range msgs {
		if fmt.Sprintf("%T", m) == fmt.Sprintf("%T", tea.ClearScreen()) {
			return true
		}
	}
	return false
}

func send(m Model, msg tea.Msg) (Model, []tea.Msg) {
	next, cmd := m.Update(msg)
	return next.(Model), run(cmd, 200*time.Millisecond)
}

// answer is the terminal's answers to the query: kitty's when kittyOK,
// the cell size, and DA1 with attrs.
func answer(m Model, kittyOK bool, attrs ...int) (Model, []tea.Msg) {
	if kittyOK {
		m, _ = send(m, uv.KittyGraphicsEvent{Options: kitty.Options{ID: 31}, Payload: []byte("OK")})
	}
	m, _ = send(m, uv.CellSizeEvent{Width: 10, Height: 20})
	return send(m, uv.PrimaryDeviceAttributesEvent(attrs))
}

func pixelModel(t *testing.T, want string) Model {
	t.Helper()
	nwk, csv := demo.Generate(demo.Size, 1)
	o := load(t, nwk, csv)
	o.Graphics = want
	m := sized(o, 120, 30)
	run(m.Init(), 50*time.Millisecond) // asks, when want does
	return m
}

func placeholders(s string) int { return strings.Count(s, string(kitty.Placeholder)) }

func TestPixelsOffByDefault(t *testing.T) {
	m := pixelModel(t, "")
	if strings.Contains(raws(run(m.Init(), 100*time.Millisecond)), "\x1b_G") {
		t.Error("the terminal is asked about pictures without --graphics")
	}
	if placeholders(m.Render()) > 0 || m.pixelsOn() {
		t.Error("pixels without --graphics")
	}
	// p asks; no answer of use leaves it text
	m, msgs := send(m, tea.KeyPressMsg{Code: 'p', Text: "p"})
	if q := raws(msgs); !strings.Contains(q, "i=31") || !strings.Contains(q, "\x1b[c") {
		t.Fatalf("p doesn't ask: %q", q)
	}
	m, _ = answer(m, false, 62, 22)
	if m.pixelsOn() || !strings.Contains(m.message, "stays text") {
		t.Errorf("no pictures here, yet on %v: %q", m.pixelsOn(), m.message)
	}
	if !strings.Contains(plain(m)[3], "─") {
		t.Error("the text tree is gone")
	}
}

func TestKittyPixels(t *testing.T) {
	m := pixelModel(t, "auto")
	if !strings.Contains(raws(run(m.Init(), 100*time.Millisecond)), "i=31") {
		t.Fatal("--graphics auto doesn't ask")
	}
	text := plain(m)
	m, msgs := answer(m, true, 62, 22)
	if !m.pixelsOn() || m.g.proto != gfxKitty {
		t.Fatalf("kitty answered, yet proto %v on %v (%s)", m.g.proto, m.pixelsOn(), m.message)
	}
	sent := raws(msgs)
	for _, want := range []string{"a=T", "U=1", "i=42", fmt.Sprintf("c=%d", m.picCols()), fmt.Sprintf("r=%d", m.picRows())} {
		if !strings.Contains(sent, want) {
			t.Errorf("no %q in the picture sent: %.100q", want, sent)
		}
	}
	screen := m.Render()
	if n, want := placeholders(screen), m.picCols()*m.picRows(); n != want {
		t.Errorf("%d placeholders, want %d", n, want)
	}
	lines := strings.Split(screen, "\n")
	pixLines := plain(m)
	for i, l := range lines {
		if w := ansi.StringWidth(l); w != m.width {
			t.Errorf("line %d is %d cells wide, want %d", i, w, m.width)
		}
	}
	// the divider stays where the text view has it, and the names come
	// after the picture
	tw := m.treeW()
	for _, i := range []int{1, 2, 10} {
		if a, b := ansi.Cut(text[i], tw, tw+1), ansi.Cut(pixLines[i], tw, tw+1); a != "│" || b != "│" {
			t.Errorf("line %d: divider at %d is %q, then %q", i, tw, a, b)
		}
	}
	if name := m.names[m.leaf[0]]; !strings.Contains(pixLines[2], " "+name+" ") {
		t.Errorf("no name on the first row: %q", pixLines[2])
	}

	// moving sends a new picture; what the picture doesn't show sends none
	m, msgs = send(m, tea.KeyPressMsg{Code: 'j', Text: "j"})
	if !strings.Contains(raws(msgs), "a=T") {
		t.Error("no new picture after j")
	}
	m, msgs = send(m, tea.KeyPressMsg{Code: 's', Text: "s"})
	if raws(msgs) != "" {
		t.Error("a new picture for the scale bar")
	}
	// an overlay hides it, and closing it shows it again, as it was
	m, msgs = send(m, tea.KeyPressMsg{Code: '?', Text: "?"})
	if raws(msgs) != "" || placeholders(m.Render()) > 0 {
		t.Error("the picture under the help")
	}
	m, msgs = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if raws(msgs) != "" || placeholders(m.Render()) == 0 {
		t.Error("closing the help: picture sent again, or not shown")
	}
	// p goes back to text, and takes the picture off the terminal
	m, msgs = send(m, tea.KeyPressMsg{Code: 'p', Text: "p"})
	if !strings.Contains(raws(msgs), "a=d") || m.pixelsOn() || placeholders(m.Render()) > 0 {
		t.Error("p doesn't go back to text")
	}
	if !strings.Contains(plain(m)[3], "─") {
		t.Error("no text tree after pixels")
	}
}

func TestKittyNeeds256Colours(t *testing.T) {
	m := pixelModel(t, "kitty")
	m, _ = send(m, tea.ColorProfileMsg{Profile: colorprofile.ANSI})
	m, _ = answer(m, true, 62)
	if m.pixelsOn() {
		t.Error("kitty placeholders in 16 colours")
	}
}

func TestSixelPixels(t *testing.T) {
	m := pixelModel(t, "auto")
	m, msgs := answer(m, false, 62, 4, 22)
	if !m.pixelsOn() || m.g.proto != gfxSixel {
		t.Fatalf("DA1 listed Sixel, yet proto %v (%s)", m.g.proto, m.message)
	}
	if raws(msgs) != "" {
		t.Error("the Sixel picture went out with its frame, not after it")
	}
	var tick sixelMsg
	for _, msg := range msgs {
		if s, ok := msg.(sixelMsg); ok {
			tick = s
		}
	}
	if tick.seq == 0 {
		t.Fatal("no tick for the picture")
	}
	m, msgs = send(m, tick)
	sent := raws(msgs)
	if !strings.HasPrefix(sent, "\x1b7\x1b[3;1H\x1bP0;1;0q") || !strings.HasSuffix(sent, "\x1b\\\x1b8") {
		t.Errorf("sixel picture: %.40q … %q", sent, sent[max(0, len(sent)-10):])
	}
	if !strings.Contains(sent, fmt.Sprintf("\"1;1;%d;%d", m.picCols()*10, m.picRows()*20/6*6)) {
		t.Error("the picture's size")
	}
	// the cells under the picture are blank, and stay so as the cursor moves
	before := strings.Split(m.Render(), "\n")
	m2, _ := send(m, tea.KeyPressMsg{Code: 'j', Text: "j"})
	after := strings.Split(m2.Render(), "\n")
	for i := firstRowY; i < len(before)-1; i++ {
		a, b := ansi.Strip(ansi.Cut(before[i], 0, m.picCols())), ansi.Strip(ansi.Cut(after[i], 0, m.picCols()))
		if a != b || strings.TrimSpace(a) != "" || !strings.HasPrefix(before[i], a) {
			t.Fatalf("line %d under the picture: %q then %q", i, a, b)
		}
	}
	// an old tick sends nothing
	if _, msgs = send(m2, tick); raws(msgs) != "" {
		t.Error("an old picture sent")
	}
	// an overlay clears the screen, as the picture would show through
	m, msgs = send(m, tea.KeyPressMsg{Code: 'u', Text: "u"})
	if !cleared(msgs) {
		t.Error("no clear for the overlay")
	}
	m, msgs = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	found := false
	for _, msg := range msgs {
		_, found = msg.(sixelMsg)
	}
	if !found {
		t.Error("no picture after the overlay")
	}
}

func TestSixelNeedsCellSize(t *testing.T) {
	m := pixelModel(t, "auto")
	m, _ = send(m, uv.PrimaryDeviceAttributesEvent{62, 4}) // Sixel, but no cell size
	if m.pixelsOn() || !strings.Contains(m.message, "cells") {
		t.Errorf("Sixel without a cell size: on %v, %q", m.pixelsOn(), m.message)
	}
	// the window's size in pixels does as well
	m = pixelModel(t, "auto")
	m, _ = send(m, uv.PixelSizeEvent{Width: 1200, Height: 600})
	m, _ = send(m, uv.PrimaryDeviceAttributesEvent{62, 4})
	if cw, ch, _ := m.cell(); !m.pixelsOn() || cw != 10 || ch != 20 {
		t.Errorf("cell %dx%d from a 1200×600 window of 120×30, on %v", cw, ch, m.pixelsOn())
	}
}

func TestSixelFirst(t *testing.T) {
	m := pixelModel(t, "auto")
	if m, _ = answer(m, true, 62, 4); m.g.proto != gfxSixel {
		t.Errorf("kitty and Sixel both: %v", m.g.proto)
	}
	m = pixelModel(t, "auto") // without a cell size, kitty
	m, _ = send(m, uv.KittyGraphicsEvent{Options: kitty.Options{ID: 31}, Payload: []byte("OK")})
	if m, _ = send(m, uv.PrimaryDeviceAttributesEvent{62, 4}); m.g.proto != gfxKitty {
		t.Errorf("kitty and Sixel, no cell size: %v", m.g.proto)
	}
}

func TestForcedSixel(t *testing.T) {
	m := pixelModel(t, "sixel")
	m, _ = send(m, uv.PrimaryDeviceAttributesEvent{62}) // no cell size, no 4
	if !m.pixelsOn() || m.g.proto != gfxSixel {
		t.Fatal("--graphics sixel not taken")
	}
	if !strings.Contains(m.message, "guessed") {
		t.Errorf("no word on the guessed cell size: %q", m.message)
	}
	m = pixelModel(t, "kitty")
	if m, msgs := send(m, askDoneMsg{}); !m.pixelsOn() || m.g.proto != gfxKitty {
		t.Fatalf("--graphics kitty not taken after a timeout (%v)", msgs)
	}
}

func TestPixelClick(t *testing.T) {
	m := pixelModel(t, "kitty")
	m, _ = answer(m, true)
	r := m.lay.Row[m.t.Root]
	m, _ = send(m, tea.MouseClickMsg{X: 0, Y: firstRowY + r - m.top, Button: tea.MouseLeft})
	if m.cursorNode() != m.t.Root {
		t.Fatalf("clicking the root's line: cursor on %d", m.cursorNode())
	}
	// a click on a name moves to its row
	m, _ = send(m, tea.MouseClickMsg{X: m.picCols() + 2, Y: firstRowY + 3, Button: tea.MouseLeft})
	if m.cursor != m.top+3 || m.up != 0 {
		t.Errorf("clicking a name: cursor %d up %d", m.cursor, m.up)
	}
}

func TestPixelOverview(t *testing.T) {
	nwk, csv := demo.Generate(5000, 1)
	o := load(t, nwk, csv)
	o.Graphics, o.Overview = "kitty", true
	m := sized(o, 160, 50)
	run(m.Init(), 50*time.Millisecond)
	start := time.Now()
	m, msgs := answer(m, true)
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("the whole-tree picture took %v", took)
	}
	if !strings.Contains(raws(msgs), "a=T") {
		t.Fatal("no picture")
	}
	if n := placeholders(m.Render()); n != m.picCols()*m.picRows() {
		t.Errorf("%d placeholders", n)
	}
}

// TestPixelProgram runs the viewer in Bubble Tea, as a terminal that
// speaks kitty graphics answers it, and reads what Bubble Tea writes.
func TestPixelProgram(t *testing.T) {
	nwk, csv := demo.Generate(demo.Size, 1)
	o := load(t, nwk, csv)
	o.Graphics = "auto"
	m, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	in, typed := io.Pipe()
	var out syncBuffer
	p := tea.NewProgram(m, tea.WithInput(in), tea.WithOutput(&out), tea.WithWindowSize(120, 30),
		tea.WithColorProfile(colorprofile.TrueColor))
	done := make(chan error, 1)
	go func() { _, err := p.Run(); done <- err }()
	wait := func(what string, ok func(string) bool) {
		t.Helper()
		for range 100 {
			if ok(out.String()) {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("no %s in the output", what)
	}
	wait("query", func(s string) bool { return strings.Contains(s, "i=31") })
	io.WriteString(typed, "\x1b_Gi=31;OK\x1b\\\x1b[6;20;10t\x1b[?62;22c")
	wait("picture", func(s string) bool { return strings.Contains(s, "U=1") })
	wait("placeholders", func(s string) bool { return strings.Contains(s, "\x1b[38;5;42m"+string(kitty.Placeholder)) })
	io.WriteString(typed, "q")
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		p.Kill()
		t.Fatal("q didn't quit")
	}
	typed.Close()
}

type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}
