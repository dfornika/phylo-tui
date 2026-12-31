package ui

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/dfornika/phylo-tui/internal/pix"
)

// Pixel mode draws the tree pane as a picture, in terminals that can show
// one: smooth branch lengths, thin lines and round markers at any zoom.
// Leaf names, the table and everything else stay text, so rows still line
// up. Text stays the default; --graphics or p asks the terminal what it
// can do, and anything it doesn't answer means text.
//
// Two ways to show the picture:
//
//   - kitty graphics (kitty, Ghostty): the picture is sent with each change
//     and shown through Unicode placeholder characters, which are ordinary
//     text to Bubble Tea, so it redraws them like any other cell. Through
//     tmux this needs allow-passthrough on, and --graphics kitty, as tmux
//     doesn't pass the terminal's answer back.
//   - Sixel (foot, WezTerm, Windows Terminal, xterm -ti vt340, VS Code with
//     terminal.integrated.enableImages, tmux 3.4 built with Sixel): the
//     picture is written over blank cells that Bubble Tea never changes,
//     a moment after each frame, and the screen is cleared when it has to
//     go. It is picked first when the terminal offers both.

type gfxProto int

const (
	gfxNone gfxProto = iota
	gfxKitty
	gfxSixel
)

func (p gfxProto) String() string {
	switch p {
	case gfxKitty:
		return "kitty"
	case gfxSixel:
		return "Sixel"
	}
	return "none"
}

// kittyID is the picture's image id. Placeholders name it as a 256-colour
// foreground, so it is 1 to 255.
const kittyID = 42

// sixelDelay is how long a Sixel picture waits after its frame, so Bubble
// Tea has written the blank cells it goes over first.
const sixelDelay = 50 * time.Millisecond

// askTimeout is how long to wait for the terminal's answers.
const askTimeout = 2 * time.Second

// Guessed cell sizes, when the terminal doesn't say. kitty scales the
// picture to its cells, so the guess only sets how sharp it is; a Sixel
// picture is drawn at its size, so the guess is small (xterm's default
// font), to fall short rather than spill past the tree pane.
const (
	guessW, guessH           = 10, 20
	guessSixelW, guessSixelH = 6, 13
)

// pixels is pixel mode's state. Models are copied by value; this is shared.
type pixels struct {
	want    string   // what --graphics asked for: off, auto, kitty or sixel
	tmux    bool     // inside tmux: kitty sequences pass through it
	proto   gfxProto // what draws, once the terminal has answered
	known   bool     // the terminal has answered (or kept quiet too long)
	asking  bool
	on      bool // draw the tree as a picture
	kittyOK bool // the terminal answered the kitty query
	sixelOK bool // DA1 listed Sixel
	cellW   int  // a cell in pixels, when the terminal said
	cellH   int
	winW    int // the window in pixels, when the terminal said
	winH    int
	fg, bg  color.Color // the terminal's colours, when it said
	colours int         // counts changes of fg and bg

	key     pixKey // what the picture on the screen shows
	shown   bool   // a Sixel picture is on the screen
	cols    int    // and its size in cells
	rows    int
	seq     int    // counts Sixel pictures: only the latest is sent
	pending string // the Sixel picture waiting for its tick
}

// pixKey is everything a picture depends on.
type pixKey struct {
	proto                                gfxProto
	gen, top, per, pan, zoom, cursor, up int
	cols, rows, cw, ch                   int
	hlGen, paintGen, themeGen, colours   int
	branches, light                      bool
	drawn                                bool
}

type askDoneMsg struct{}

type sixelMsg struct{ seq int }

// pixelsOn: the tree is laid out for a picture (it may be hidden under an
// overlay).
func (m Model) pixelsOn() bool { return m.g.on && m.g.proto != gfxNone }

// drawPixels: a picture is on the screen now.
func (m Model) drawPixels() bool {
	return m.pixelsOn() && m.sized && m.ov == noOverlay && m.width >= 40 && m.height >= 8
}

// ask asks the terminal what it can draw. The answers come back as
// messages; DA1's answer, or a timeout, ends the asking.
func (m Model) ask() tea.Cmd {
	m.g.asking = true
	return tea.Batch(tea.RequestForegroundColor, tea.Raw(pix.Query(m.g.tmux)),
		tea.Tick(askTimeout, func(time.Time) tea.Msg { return askDoneMsg{} }))
}

// pixelMsg handles the terminal's answers and Sixel ticks; it reports
// whether msg was one, and any command to run.
func (m *Model) pixelMsg(msg tea.Msg) (bool, tea.Cmd) {
	g := m.g
	switch msg := msg.(type) {
	case tea.ForegroundColorMsg:
		g.fg = msg.Color
		g.colours++
	case uv.KittyGraphicsEvent:
		if msg.Options.ID == pix.QueryID {
			g.kittyOK = strings.HasPrefix(string(msg.Payload), "OK")
		}
	case uv.CellSizeEvent:
		g.cellW, g.cellH = msg.Width, msg.Height
	case uv.PixelSizeEvent:
		g.winW, g.winH = msg.Width, msg.Height
	case uv.PrimaryDeviceAttributesEvent:
		for _, a := range msg {
			if a == 4 {
				g.sixelOK = true
			}
		}
		if g.asking {
			m.answered()
		}
	case askDoneMsg:
		if g.asking {
			m.answered()
		}
	case sixelMsg:
		if msg.seq == g.seq && g.pending != "" && m.drawPixels() {
			s := g.pending
			g.pending, g.shown = "", true
			return true, tea.Raw(s)
		}
	default:
		return false, nil
	}
	return true, nil
}

// answered picks how to draw, now the terminal has answered (or not).
func (m *Model) answered() {
	g := m.g
	g.asking, g.known = false, true
	told := g.cellW > 0 || g.winW > 0 // the cell size, to line Sixel up
	switch g.want {
	case "kitty":
		g.proto = gfxKitty
	case "sixel":
		g.proto = gfxSixel
	default:
		// Sixel first: the terminals that also answer kitty's query
		// (WezTerm, Konsole) may not show its placeholders, while kitty
		// and Ghostty, which do, have no Sixel
		switch {
		case g.sixelOK && told:
			g.proto = gfxSixel
		case g.kittyOK:
			g.proto = gfxKitty
		case g.sixelOK:
			// a guess would draw a picture that spills over the screen
			g.on = false
			m.message = "this terminal shows Sixel but didn't say how big its cells are: the tree stays text (--graphics sixel to try anyway)"
			return
		}
	}
	if g.proto == gfxNone {
		g.on = false
		m.message = "this terminal didn't say it can show pictures: the tree stays text (--graphics kitty or sixel to try anyway)"
		return
	}
	if g.proto == gfxKitty && m.plain {
		g.on = false
		m.message = "pixels need 256 colours or more: the tree stays text"
		return
	}
	g.on = true
	m.message = m.pixelNote()
}

// pixelNote says the tree is drawn in pixels, and how.
func (m Model) pixelNote() string {
	s := fmt.Sprintf("the tree in pixels (%s) · p for text", m.g.proto)
	if cw, _, guessed := m.cell(); guessed && m.g.proto == gfxSixel && cw > 0 {
		s += " · cell size guessed, the picture may not line up"
	}
	return s
}

// togglePixels is p: ask the terminal the first time, then switch.
func (m *Model) togglePixels() tea.Cmd {
	g := m.g
	switch {
	case g.asking:
		m.message = "asking the terminal what it can draw…"
	case !g.known:
		if g.want == "" || g.want == "off" {
			g.want = "auto"
		}
		m.message = "asking the terminal what it can draw…"
		return m.ask()
	case g.proto == gfxNone:
		m.message = "this terminal didn't say it can show pictures (--graphics kitty or sixel to try anyway)"
	default:
		g.on = !g.on
		if g.on {
			m.message = m.pixelNote()
		} else {
			m.message = "the tree in text · p for pixels"
			if g.proto == gfxKitty {
				g.key = pixKey{}
				return tea.Raw(pix.KittyDelete(kittyID, g.tmux))
			}
		}
	}
	return nil
}

// cell is a cell's size in pixels: as the terminal said, from the window's
// size, or a guess.
func (m Model) cell() (w, h int, guessed bool) {
	g := m.g
	switch {
	case g.cellW > 0 && g.cellH > 0:
		return g.cellW, g.cellH, false
	case g.winW > 0 && g.winH > 0 && m.width > 0 && m.height > 0:
		return g.winW / m.width, g.winH / m.height, false
	}
	if g.proto == gfxSixel {
		return guessSixelW, guessSixelH, true
	}
	return guessW, guessH, true
}

// picCols is the picture's width in cells: the tree pane less the names,
// or less the line marker in the overview.
func (m Model) picCols() int {
	tw := m.treeW()
	if m.overview() {
		return min(pix.MaxPlaceholders, max(1, tw-1))
	}
	return min(pix.MaxPlaceholders, max(4, tw-1-m.labelW()))
}

// picRows is the picture's height in cells: the body's.
func (m Model) picRows() int { return min(pix.MaxPlaceholders, m.bodyH()) }

// picture sends the picture for the screen as it is now, when it has
// changed, or takes a Sixel picture off when it has to go.
func (m *Model) picture() tea.Cmd {
	g := m.g
	if !m.drawPixels() {
		if g.shown {
			g.shown, g.pending, g.key = false, "", pixKey{}
			g.seq++
			return tea.ClearScreen
		}
		if g.proto == gfxSixel {
			g.key = pixKey{}
		}
		return nil
	}
	cw, ch, _ := m.cell()
	cols, rows := m.picCols(), m.picRows()
	k := pixKey{proto: g.proto, gen: m.gen, top: m.top, per: m.per(), pan: m.pan, zoom: m.zoom,
		cursor: m.cursor, up: m.up, cols: cols, rows: rows, cw: cw, ch: ch,
		hlGen: m.hlGen, paintGen: m.paint.gen, themeGen: themeGen, colours: g.colours,
		branches: m.paint.branches, light: m.light, drawn: true}
	if k == g.key {
		return nil
	}
	g.key = k
	h := rows * ch
	if g.proto == gfxSixel {
		h = h / 6 * 6 // whole bands, so none spills onto the status line
	}
	c := m.treePicture(cols*cw, h, cw, ch)
	switch g.proto {
	case gfxKitty:
		s, err := pix.KittyImage(c.Img, kittyID, cols, rows, g.tmux)
		if err != nil {
			m.message = "pixels: " + err.Error()
			return nil
		}
		return tea.Raw(s)
	case gfxSixel:
		var clear tea.Cmd
		if g.shown && (g.cols != cols || g.rows != rows) {
			clear, g.shown = tea.ClearScreen, false
		}
		g.cols, g.rows = cols, rows
		g.seq++
		seq := g.seq
		// over the tree pane's first body cell; the cursor goes back where
		// Bubble Tea left it
		g.pending = "\x1b7" + ansi.CursorPosition(1, firstRowY+1) + pix.Sixel(c.Img) + "\x1b8"
		return tea.Batch(clear, tea.Tick(sixelDelay, func(time.Time) tea.Msg { return sixelMsg{seq} }))
	}
	return nil
}

// picCells is screen line k's part of the picture: placeholders for
// kitty, blanks for Sixel to draw over.
func (m Model) picCells(k, cols int) string {
	if m.g.proto == gfxKitty {
		return pix.Placeholders(kittyID, k, cols)
	}
	return strings.Repeat(" ", cols)
}

// colourOf is a style's foreground colour, or def.
func colourOf(s lipgloss.Style, def color.Color) color.Color {
	c := s.GetForeground()
	if _, none := c.(lipgloss.NoColor); none || c == nil {
		return def
	}
	return c
}

// treePicture draws the screen's band of the tree, w×h pixels, with cells
// of cw×ch: as the text view draws it (rows, zoom, pan, colours, the
// cursor's clade in heavy lines), but with branches at their true length.
func (m Model) treePicture(w, h, cw, ch int) *pix.Canvas {
	g := m.g
	var bg color.Color // kitty: transparent, the terminal's own background shows
	if g.proto == gfxSixel {
		bg = g.bg
		if bg == nil {
			bg = color.RGBA{A: 255}
			if m.light {
				bg = color.RGBA{255, 255, 255, 255}
			}
		}
	}
	c := pix.NewCanvas(w, h, pix.Opaque(bg))
	line := g.fg
	if line == nil {
		line = rgb("#C9CED6")
		if m.light {
			line = rgb("#3D4450")
		}
	}
	muted := colourOf(dim, rgb("#8B93A7"))
	accent := colourOf(accentSty, rgb("#F5B83D"))
	ink := c.Ink(line)
	dimInk, accentInk := c.Ink(muted), c.Ink(accent)

	t, lay := m.t, m.lay
	p := float64(m.per())
	top := m.top
	fch := float64(ch)
	lines := (h + ch - 1) / ch
	bottom := top + lines*m.per() // first view row past the picture

	// the cursor's line, as the text view's selection bar
	if band := selSty.GetBackground(); band != nil {
		if _, none := band.(lipgloss.NoColor); !none {
			cur := (lay.Row[m.cursorNode()] - top) / m.per()
			if cur >= 0 && cur < lines {
				c.Rect(0, cur*ch, w, (cur+1)*ch, c.Ink(band))
			}
		}
	}

	yRow := func(r int) float64 { return (float64(r-top) + 0.5) / p * fch }
	xOf := func(d float64) float64 { return (d*m.scale-float64(m.pan))*float64(cw) + float64(cw)/2 }
	ys := m.nodeYs(yRow)
	lw := max(1, int(math.Round(fch/16)))
	cur := m.cursorNode()
	inks := map[int]uint8{}
	inkFor := func(o int) (uint8, int) {
		if m.paint.branches && m.paint.uni != nil && m.paint.uni[o] >= 0 {
			s := m.paint.uni[o]
			i, ok := inks[s]
			if !ok {
				i = c.Ink(colourOf(m.paint.slotStyle(s), muted))
				inks[s] = i
			}
			if m.inCursorClade(o, cur) {
				return i, lw + 1
			}
			return i, lw
		}
		if m.inCursorClade(o, cur) {
			return accentInk, lw + 1
		}
		return ink, lw
	}
	visible := func(r0, r1 int) bool { return r1 >= top && r0 < bottom }

	// branches: each node's horizontal line from its parent, and its own
	// vertical line down to its children
	for i, nd := range t.Nodes {
		y := int(math.Round(ys[i]))
		if pr := nd.Parent; pr >= 0 && visible(lay.Row[i], lay.Row[i]) {
			in, wd := inkFor(i)
			x0, x1 := int(math.Round(xOf(lay.DrawDepth(pr)))), int(math.Round(xOf(lay.DrawDepth(i))))
			if lay.Broken != nil && lay.Broken[i] {
				xm := (x0 + x1) / 2
				gap := max(3, cw/2)
				c.HLine(x0, xm-gap, y, wd, in)
				c.HLine(xm+gap, x1, y, wd, in)
				s := ch / 4
				c.Line(xm-gap-1, y+s, xm-1, y-s, in)
				c.Line(xm+1, y+s, xm+gap+1, y-s, in)
			} else {
				c.HLine(x0, x1, y, wd, in)
			}
		}
		if kids := nd.Children; len(kids) > 1 {
			first, last := kids[0], kids[len(kids)-1]
			if visible(lay.Row[first], lay.Row[last]) {
				in, wd := inkFor(i)
				x := int(math.Round(xOf(lay.DrawDepth(i))))
				c.VLine(x, int(math.Round(ys[first])), int(math.Round(ys[last])), wd, in)
			}
		}
	}

	// leaves and folded clades
	rad := min(fch*0.27, fch/p*0.42)
	right := w - 2
	for r := max(0, top); r < min(len(lay.Order), bottom); r++ {
		i := lay.Order[r]
		ids := m.rowIDs(r, r)
		x, y := xOf(lay.DrawDepth(i)), ys[i]
		end := x + rad
		if m.foldedRow(r) {
			xr := max(xOf(lay.ReachOf(i)), x+float64(cw))
			fill := dimInk
			if gr := m.sharedHL(ids); gr >= 0 {
				fill = c.Ink(colourOf(hlSty[gr], accent))
			} else if pt := &m.paint; pt.col >= 0 {
				if s := pt.shared(ids); s >= 0 {
					fill = c.Ink(colourOf(pt.slotStyle(s), muted))
				}
			} else {
				fill = accentInk
			}
			c.Wedge(x, xr, y, min(fch*0.36, fch/p*0.45), fill)
			end = xr
		} else {
			id := ids[0]
			switch {
			case m.hl[id] >= 0:
				c.Diamond(x, y, rad*1.3, c.Ink(colourOf(hlSty[m.hl[id]], accent)))
			case m.join != nil && m.join.Row[id] < 0:
				c.Ring(x, y, rad, max(1, rad/3), dimInk)
			case m.paint.col >= 0:
				s := m.paint.slot[id]
				in, ok := inks[s]
				if !ok {
					in = c.Ink(colourOf(m.paint.slotStyle(s), muted))
					inks[s] = in
				}
				c.Disc(x, y, rad, in)
			default:
				c.Disc(x, y, rad, accentInk)
			}
		}
		// a dotted line out to the names, which line up right of the picture
		if m.per() == 1 {
			if x0 := int(math.Ceil(end)) + 3; x0 < right {
				c.Dotted(x0, right, int(math.Round(y)), 1, 3, dimInk)
			}
		}
	}
	return c
}

// nodeYs is every node's height in the picture: a leaf's row's middle,
// and a node halfway between its first and last child.
func (m Model) nodeYs(yRow func(int) float64) []float64 {
	t := m.t
	ys := make([]float64, len(t.Nodes))
	pre := t.Preorder()
	for k := len(pre) - 1; k >= 0; k-- {
		i := pre[k]
		ch := t.Nodes[i].Children
		if len(ch) == 0 {
			ys[i] = yRow(m.lay.Row[i])
			continue
		}
		ys[i] = (ys[ch[0]] + ys[ch[len(ch)-1]]) / 2
	}
	return ys
}

// pixelLabel is the text right of the picture on screen line k, w cells:
// the leaf's name or the folded clade's size, or in the overview the
// line's marker.
func (m Model) pixelLabel(k, rows, r, lo, hi, w int) string {
	if k >= rows {
		return ""
	}
	if m.overview() {
		return padL(m.lineMarker(m.rowIDs(lo, hi)), w)
	}
	ids := m.rowIDs(r, r)
	if m.foldedRow(r) {
		text := plural(len(ids), "leaf", "leaves")
		if name := m.t.Nodes[m.lay.Order[r]].Name; name != "" {
			text += " · " + name
		}
		if lipgloss.Width(text) > w-1 { // the count alone, as the table has it
			text = "▸ " + strconv.Itoa(len(ids))
		}
		sty := lipgloss.NewStyle()
		switch n := m.countSel(ids); {
		case m.anyMatch(ids):
			sty = matchSty
		case n == len(ids):
			sty = sty.Bold(true).Underline(true)
		}
		return " " + sty.Render(midTrunc(text, w-1))
	}
	return " " + m.labelStyle(ids[0]).Render(midTrunc(m.names[ids[0]], w-1))
}

// pixelNodeAt is the node whose line is at view row r, screen column x,
// in the picture: the deepest node above the row's leaf whose branch on
// that row, or own vertical line, is there. -1 for none.
func (m *Model) pixelNodeAt(r, x int) int {
	m.place()
	lay, t := m.lay, m.t
	px := float64(x) + 0.5 // in cells, from the pane's left
	xOf := func(n int) float64 { return lay.DrawDepth(n)*m.scale - float64(m.pan) + 0.5 }
	for a := lay.Order[r]; a >= 0; a = t.Nodes[a].Parent {
		if ch := t.Nodes[a].Children; len(ch) > 1 && lay.Row[ch[0]] <= r && r <= lay.Row[ch[len(ch)-1]] {
			if math.Abs(px-xOf(a)) <= 0.75 {
				return a
			}
		}
		if pr := t.Nodes[a].Parent; pr >= 0 && lay.Row[a] == r {
			if px >= xOf(pr)-0.5 && px <= xOf(a)+0.5 {
				return a
			}
		}
	}
	return -1
}
