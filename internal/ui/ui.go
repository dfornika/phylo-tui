// Package ui is phylo-tui's screen: the tree on the left, one metadata row
// per leaf on the right, and a status line.
package ui

import (
	"fmt"
	"math"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dfornika/phylo-tui/internal/meta"
	"github.com/dfornika/phylo-tui/internal/tree"
)

// Options is what to show.
type Options struct {
	Tree   *tree.Tree
	Table  *meta.Table // nil without metadata
	Strict bool        // join exact IDs only
	Source string      // the tree's file name
	Note   string      // shown in the status line, as "demo: made-up data"
	Mouse  bool
	Theme  string // auto (follow the terminal), dark or light
}

type pane int

const (
	treePane pane = iota
	tablePane
)

type overlay int

const (
	noOverlay overlay = iota
	helpOverlay
	mismatchOverlay
)

// zooms are the horizontal zoom steps; zooms[fitZoom] fits the pane.
var zooms = []float64{0.25, 0.5, 0.75, 1, 1.5, 2, 3, 4, 6, 8, 12, 16, 24, 32}

const fitZoom = 3

// column is a table column as shown.
type column struct {
	name    string
	w       int
	numeric bool
}

// Model is the viewer's state.
type Model struct {
	o     Options
	t     *tree.Tree
	lay   *tree.Layout
	names []string // per leaf row
	join  *meta.Join
	cols  []column

	width, height int
	sized         bool

	cursor, top int // leaf rows
	focus       pane
	zoom        int // index into zooms
	pan         int // first tree column shown
	colOff      int // first table column shown after the ID column
	tips        bool
	ov          overlay
	ovTop       int
	mouse       bool
	light       bool
	plain       bool // fewer than 256 colours
	theme       string

	// placement for the current width and zoom
	x      []int
	scale  float64
	xKey   [2]int
	widest int
}

// New is a viewer for o.
func New(o Options) Model {
	m := Model{o: o, t: o.Tree, lay: tree.NewLayout(o.Tree), zoom: fitZoom, mouse: o.Mouse, theme: o.Theme, xKey: [2]int{-1, -1}}
	for _, l := range m.lay.Order {
		m.names = append(m.names, o.Tree.Nodes[l].Name)
	}
	if m.theme == "light" {
		m.light = true
	}
	applyTheme(!m.light, true)
	if o.Table != nil {
		m.join = o.Table.JoinLeaves(m.names, o.Strict)
		m.cols = columns(o.Table, m.names)
	}
	return m
}

// columns sizes each column to its longest value, within a cap.
func columns(t *meta.Table, names []string) []column {
	cols := make([]column, len(t.Columns))
	for i, c := range t.Columns {
		cap := 24
		if i == 0 {
			cap = 40
		}
		cols[i] = column{name: c, w: lipgloss.Width(c), numeric: t.Numeric[i]}
		if i == 0 {
			for _, n := range names {
				cols[i].w = max(cols[i].w, min(cap, lipgloss.Width(n)))
			}
		}
		for _, row := range t.Rows {
			if cols[i].w >= cap {
				break
			}
			cols[i].w = max(cols[i].w, min(cap, lipgloss.Width(row[i])))
		}
		cols[i].w = min(cols[i].w, cap)
	}
	return cols
}

// Init asks for the terminal's background colour.
func (m Model) Init() tea.Cmd { return tea.RequestBackgroundColor }

// Update handles keys, the mouse and the terminal.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		if m.theme == "" || m.theme == "auto" {
			m.light = !msg.IsDark()
		}
		applyTheme(!m.light, !m.plain)
	case tea.ColorProfileMsg:
		m.plain = !richProfile(msg.Profile)
		applyTheme(!m.light, !m.plain)
	case tea.WindowSizeMsg:
		m.width, m.height, m.sized = msg.Width, msg.Height, true
	case tea.KeyPressMsg:
		m, cmd = m.key(msg.String())
	case tea.MouseClickMsg:
		m.click(msg.Mouse())
	case tea.MouseWheelMsg:
		m.wheel(msg.Mouse())
	}
	m.settle()
	return m, cmd
}

func (m Model) key(k string) (Model, tea.Cmd) {
	if m.ov != noOverlay {
		switch k {
		case "esc", "q", "?", "u", "enter":
			m.ov = noOverlay
		case "ctrl+c":
			return m, tea.Quit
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
		return m, nil
	}
	page := max(1, m.bodyH()-1)
	switch k {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "down", "j":
		m.cursor++
	case "up", "k":
		m.cursor--
	case "pgdown", "ctrl+f":
		m.cursor += page
		m.top += page
	case "pgup", "ctrl+b":
		m.cursor -= page
		m.top -= page
	case "ctrl+d":
		m.cursor += page / 2
		m.top += page / 2
	case "ctrl+u":
		m.cursor -= page / 2
		m.top -= page / 2
	case "home", "g":
		m.cursor = 0
	case "end", "G":
		m.cursor = len(m.names) - 1
	case "tab", "shift+tab":
		if m.cols != nil {
			m.focus = 1 - m.focus
		}
	case "left", "h":
		m.scrollSideways(-1)
	case "right", "l":
		m.scrollSideways(1)
	case "+", "=":
		m.setZoom(m.zoom + 1)
	case "-", "_":
		m.setZoom(m.zoom - 1)
	case "0":
		m.setZoom(fitZoom)
		m.pan = 0
	case "s":
		m.tips = !m.tips
	case "u":
		if m.join != nil {
			m.ov, m.ovTop = mismatchOverlay, 0
		}
	case "?":
		m.ov, m.ovTop = helpOverlay, 0
	case "M":
		m.mouse = !m.mouse
	}
	return m, nil
}

// scrollSideways moves the focused pane: the tree by a few columns, the
// table by one column.
func (m *Model) scrollSideways(d int) {
	if m.focus == tablePane {
		m.colOff += d
		return
	}
	m.pan += d * max(4, m.treeFit()/8)
}

// setZoom changes the zoom and keeps the cursor's leaf where it was on screen.
func (m *Model) setZoom(z int) {
	z = max(0, min(len(zooms)-1, z))
	if z == m.zoom {
		return
	}
	m.place()
	leaf := m.lay.Order[m.cursor]
	at := m.x[leaf] - m.pan
	m.zoom = z
	m.place()
	m.pan = m.x[leaf] - at
}

// settle keeps every position in range and the cursor on screen.
func (m *Model) settle() {
	n := len(m.names)
	m.cursor = max(0, min(n-1, m.cursor))
	h := m.bodyH()
	m.top = max(0, min(m.top, n-h))
	if m.cursor < m.top {
		m.top = m.cursor
	}
	if m.cursor >= m.top+h {
		m.top = m.cursor - h + 1
	}
	m.place()
	m.pan = max(0, min(m.pan, m.widest+1-m.treeFit()))
	if m.cols != nil {
		m.colOff = max(0, min(m.colOff, len(m.cols)-2))
	}
	if m.ov != noOverlay {
		m.ovTop = max(0, min(m.ovTop, len(m.overlayLines())-m.bodyH()))
	}
}

// place works out the tree's columns for the current width and zoom, when
// they have changed.
func (m *Model) place() {
	key := [2]int{m.treeFit(), m.zoom}
	if key == m.xKey {
		return
	}
	m.x, m.scale = m.lay.Columns(m.t, key[0], zooms[m.zoom]/zooms[fitZoom])
	m.widest = 0
	for _, l := range m.lay.Order {
		m.widest = max(m.widest, m.x[l])
	}
	m.xKey = key
}

// Screen geometry: the title on row 0, headings on row 1, the leaf rows
// from row 2, the status line last.
const firstRowY = 2

func (m Model) bodyH() int { return max(1, m.height-3) }

// treeW is the tree pane's width; the table pane starts two cells after it,
// past the divider, and is tableW wide.
func (m Model) treeW() int {
	if m.cols == nil {
		return m.width - 1 // the last cell is the row's padding
	}
	w := max(30, m.width*45/100)
	// the room a narrow table doesn't need goes to the tree
	need := 2
	for _, c := range m.cols {
		need += c.w + 1
	}
	w = max(w, m.width-need)
	return max(16, min(w, m.width-21))
}

func (m Model) tableW() int { return m.width - 1 - m.treeW() - 2 }

// labelW is the room kept right of the deepest leaf for its name.
func (m Model) labelW() int {
	longest := 0
	for _, n := range m.names {
		longest = max(longest, lipgloss.Width(n))
		if longest >= 24 {
			break
		}
	}
	return max(4, min(longest, 24, m.treeW()/3))
}

// treeFit is the columns the drawing fits in at zoom 1: the pane less a
// marker, a space and the label room.
func (m Model) treeFit() int { return max(4, m.treeW()-2-m.labelW()) }

// click moves the cursor to the clicked row, and focuses the pane clicked.
func (m *Model) click(ms tea.Mouse) {
	if ms.Button != tea.MouseLeft || m.ov != noOverlay {
		return
	}
	if r := ms.Y - firstRowY; r >= 0 && r < m.bodyH() && m.top+r < len(m.names) {
		m.cursor = m.top + r
	}
	if m.cols != nil && ms.Y >= firstRowY-1 && ms.Y < firstRowY+m.bodyH() {
		m.focus = treePane
		if ms.X > m.treeW() {
			m.focus = tablePane
		}
	}
}

// wheel scrolls three rows at a time, or sideways over the focused pane.
func (m *Model) wheel(ms tea.Mouse) {
	if m.ov != noOverlay {
		switch ms.Button {
		case tea.MouseWheelUp:
			m.ovTop -= 3
		case tea.MouseWheelDown:
			m.ovTop += 3
		}
		return
	}
	down := 0
	switch ms.Button {
	case tea.MouseWheelUp:
		down = -3
	case tea.MouseWheelDown:
		down = 3
	case tea.MouseWheelLeft:
		m.focusAt(ms.X)
		m.scrollSideways(-1)
		return
	case tea.MouseWheelRight:
		m.focusAt(ms.X)
		m.scrollSideways(1)
		return
	}
	if ms.Mod&tea.ModShift != 0 {
		m.focusAt(ms.X)
		m.scrollSideways(sign(down))
		return
	}
	// move the view, and the cursor with it where it would leave the view
	h, n := m.bodyH(), len(m.names)
	m.top = max(0, min(m.top+down, n-h))
	m.cursor = max(m.top, min(m.cursor, m.top+h-1))
}

func (m *Model) focusAt(x int) {
	if m.cols != nil {
		m.focus = treePane
		if x > m.treeW() {
			m.focus = tablePane
		}
	}
}

func sign(v int) int {
	switch {
	case v < 0:
		return -1
	case v > 0:
		return 1
	}
	return 0
}

// View draws the screen.
func (m Model) View() tea.View {
	content := ""
	if m.sized {
		content = m.Render()
	}
	v := tea.NewView(content)
	v.AltScreen = true
	v.WindowTitle = "phylo-tui"
	if m.o.Source != "" {
		v.WindowTitle += " · " + m.o.Source
	}
	if m.mouse {
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}

// Frame is one screen of w×h cells as plain text, for --frame and tests.
func Frame(o Options, w, h int) string {
	m := New(o)
	next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return ansi.Strip(next.(Model).Render())
}

// Size reports a too-small terminal.
func (m Model) tooSmall() string {
	return fmt.Sprintf("phylo-tui needs a terminal of at least 40×8 (this one is %d×%d)", m.width, m.height)
}
