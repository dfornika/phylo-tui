// Package ui is phylo-tui's screen: the tree on the left, one metadata row
// per leaf on the right, a legend when there is something to explain, and
// a status line.
package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/dfornika/phylo-tui/internal/meta"
	"github.com/dfornika/phylo-tui/internal/pix"
	"github.com/dfornika/phylo-tui/internal/query"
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

	Color    string   // colour the leaves by this column from the start
	Branches bool     // and the branches of clades that are all one colour
	Filter   string   // show only the leaves this query matches
	Columns  []string // the table columns to show, in this order (nil: all)

	Midpoint  bool   // root the tree at its midpoint
	Ladderize string // "up" (big clades on top), "down", or "" (file order)
	Cut       bool   // draw long branches cut short
	Overview  bool   // open with the whole tree on the screen

	Graphics string // draw the tree in pixels: off (text), auto, kitty or sixel
	Tmux     bool   // running inside tmux

	ColorCats bool     // colour a column of numbers or dates as categories
	Inputs    Inputs   // where the tree and metadata came from, for session files
	Session   *Session // a session to restore: its root, folds, marks and the like
}

// BigTree is the number of leaves past which the viewer opens with the
// whole tree on the screen.
const BigTree = 20000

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
	colourOverlay
	columnOverlay
	exportOverlay
)

// zooms are the horizontal zoom steps; zooms[fitZoom] fits the pane.
var zooms = []float64{0.25, 0.5, 0.75, 1, 1.5, 2, 3, 4, 6, 8, 12, 16, 24, 32}

const fitZoom = 3

// column is a table column as shown.
type column struct {
	name    string
	w       int
	numeric bool
	kind    kind
}

// Model is the viewer's state.
//
// Leaves are known by their id: their row in the whole tree's drawing
// order. Metadata, selection, highlights, colours and search matches are
// kept per id, so they hold when a filter changes which leaves are drawn.
// The drawn tree is the whole tree, or the part the filter keeps, and its
// rows are view rows; leaf maps a view row to its id.
type Model struct {
	o        Options
	base     *tree.Tree   // as read
	rooted   *tree.Tree   // re-rooted, or base
	full     *tree.Tree   // rooted, then ladderized: every leaf
	idOf     []int        // per node of rooted and full: the leaf's id, or -1
	rerooted bool         // rooted is not base
	ladder   int          // 0: file order; 1: big clades on top; 2: at the bottom
	folded   map[int]bool // per node of full: drawn as one row
	cut      bool         // long branches drawn cut short
	vz       int          // 0: a leaf a line; 1: four; 2: the whole tree
	names    []string     // per id
	low      []string     // names in lower case, for queries
	lowRows  [][]string
	join     *meta.Join
	cols     []column
	shown    []int // table columns shown after the ID column, in order
	colNames []string

	// the tree as drawn
	t         *tree.Tree
	lay       *tree.Layout
	fullOf    []int  // per view node: its node in full
	ids       []int  // the drawn leaves, folded ones too, in order
	rows      []span // per view row: the leaves it stands for
	leaf      []int  // per view row: its first leaf's id
	rowOf     []int  // per id: its view row, or -1
	pos, size []int  // per view node: preorder position, nodes in its clade
	gen       int    // counts changes of the drawn tree
	filter    string
	fq        *query.Query

	width, height int
	sized         bool

	cursor, top int // view rows
	up          int // the cursor is this many nodes above the leaf on its row
	focus       pane
	zoom        int // index into zooms
	pan         int // first tree column shown
	colOff      int // first of the shown columns on screen after the ID column
	tips        bool
	ov          overlay
	ovTop       int
	ovCur       int // the line chosen in a picker
	mouse       bool
	light       bool
	plain       bool // fewer than 256 colours
	bare        bool // no colours at all
	theme       string

	sel    []bool // per id
	hl     []int  // per id: highlight group, or -1
	groups []string
	hlGen  int // counts changes of highlights
	paint  paint
	legend bool // the legend is open, when there is one

	search      string
	match       []bool // per id
	nMatch      int    // matches among the drawn leaves
	searchFrom  int    // cursor row when the search prompt opened
	searchPrior string

	prompt  promptKind
	input   string
	message string // a line for the status bar, until the next key

	drag int // view row a drag started on, or -1

	exportAt int    // the export the path prompt is for
	confirm  string // a path there is a file at already, to write over on a second enter

	c *cache
	g *pixels // pixel mode

	// placement for the current width, zoom and tree
	x      []int
	scale  float64
	xKey   [3]int
	widest int
	// and in braille dots, for the overview
	x2      []int
	scale2  float64
	x2Key   [3]int
	widest2 int
}

// New is a viewer for o, or an error when o's colour, filter or columns
// don't fit the data.
func New(o Options) (Model, error) {
	m := Model{o: o, base: o.Tree, rooted: o.Tree, full: o.Tree, zoom: fitZoom, mouse: o.Mouse, theme: o.Theme,
		xKey: [3]int{-1, -1, -1}, x2Key: [3]int{-1, -1, -1}, drag: -1, legend: true, c: &cache{labelGen: -1},
		folded: map[int]bool{}, cut: o.Cut, g: &pixels{want: o.Graphics, tmux: o.Tmux}}
	switch o.Graphics {
	case "", "off", "auto", "kitty", "sixel":
	default:
		return m, fmt.Errorf("--graphics %q: use off, auto, kitty or sixel", o.Graphics)
	}
	m.idOf = make([]int, len(o.Tree.Nodes))
	for i := range m.idOf {
		m.idOf[i] = -1
	}
	for _, l := range o.Tree.Leaves() {
		name := o.Tree.Nodes[l].Name
		m.idOf[l] = len(m.names)
		m.names = append(m.names, name)
		m.low = append(m.low, query.Lower(name))
	}
	if o.Overview || len(m.names) > BigTree {
		m.vz = 2
	}
	switch o.Ladderize {
	case "", "none":
	case "up":
		m.ladder = 1
	case "down":
		m.ladder = 2
	default:
		return m, fmt.Errorf("--ladderize %q: use up or down", o.Ladderize)
	}
	if o.Session != nil && o.Session.Rooted != "" {
		if err := m.rootFrom(o.Session.Rooted); err != nil {
			return m, err
		}
	}
	if o.Midpoint {
		if at, d, ok := m.rooted.Midpoint(); ok {
			m.reroot(at, d)
		} else {
			return m, fmt.Errorf("--midpoint: the tree needs branch lengths and two leaves")
		}
	}
	m.reshape()
	n := len(m.names)
	m.sel, m.hl, m.match = make([]bool, n), make([]int, n), make([]bool, n)
	for i := range m.hl {
		m.hl[i] = -1
	}
	if m.theme == "light" {
		m.light = true
	}
	applyTheme(!m.light, true)
	m.paint.col = -1
	if o.Table != nil {
		m.join = o.Table.JoinLeaves(m.names, o.Strict)
		m.cols = columns(o.Table, m.names)
		m.colNames = o.Table.Columns
		for _, row := range o.Table.Rows {
			m.lowRows = append(m.lowRows, query.LowerRow(row))
		}
		for i := 1; i < len(m.cols); i++ {
			m.shown = append(m.shown, i)
		}
		if o.Columns != nil {
			shown, err := m.pickColumns(o.Columns)
			if err != nil {
				return m, err
			}
			m.shown = shown
		}
	}
	m.showAll()
	if o.Filter != "" {
		if err := m.setFilter(o.Filter); err != nil {
			return m, fmt.Errorf("--filter: %w", err)
		}
	}
	m.paint.branches = o.Branches
	if o.Color != "" {
		c, err := m.findColumn(o.Color)
		if err != nil {
			return m, fmt.Errorf("--color: %w", err)
		}
		m.colourBy(c, o.ColorCats)
	}
	if o.Session != nil {
		if err := m.restore(o.Session); err != nil {
			return m, err
		}
	}
	return m, nil
}

// findColumn is a metadata column by name, as queries name them.
func (m *Model) findColumn(name string) (int, error) {
	if m.cols == nil {
		return 0, fmt.Errorf("%q: there is no metadata", name)
	}
	q, err := query.Parse(name+"=x", m.colNames)
	if err != nil {
		return 0, err
	}
	c := q.Column(0)
	if c == 0 {
		return 0, fmt.Errorf("%q is the ID column", name)
	}
	return c, nil
}

func (m *Model) pickColumns(names []string) ([]int, error) {
	var out []int
	seen := map[int]bool{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		c, err := m.findColumn(n)
		if err != nil {
			return nil, fmt.Errorf("--columns: %w", err)
		}
		if !seen[c] {
			out = append(out, c)
			seen[c] = true
		}
	}
	return out, nil
}

// columns sizes each column to its longest value, within a cap.
func columns(t *meta.Table, names []string) []column {
	cols := make([]column, len(t.Columns))
	for i, c := range t.Columns {
		cap := 24
		if i == 0 {
			cap = 40
		}
		cols[i] = column{name: c, w: lipgloss.Width(c), numeric: t.Numeric[i], kind: columnKind(t, i)}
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

// Init asks for the terminal's background colour, and what it can draw
// when --graphics asks for pixels.
func (m Model) Init() tea.Cmd {
	if w := m.g.want; w != "" && w != "off" {
		return tea.Batch(tea.RequestBackgroundColor, m.ask())
	}
	return tea.RequestBackgroundColor
}

// Update handles keys, the mouse and the terminal.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	if ok, c := m.pixelMsg(msg); ok {
		m.settle()
		return m, tea.Batch(c, m.picture())
	}
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		if m.theme == "" || m.theme == "auto" {
			m.light = !msg.IsDark()
		}
		m.g.bg = msg.Color
		m.g.colours++
		applyTheme(!m.light, !m.plain)
	case tea.ColorProfileMsg:
		m.plain = !richProfile(msg.Profile)
		m.bare = noColour(msg.Profile)
		applyTheme(!m.light, !m.plain)
	case tea.WindowSizeMsg:
		m.width, m.height, m.sized = msg.Width, msg.Height, true
	case tea.KeyPressMsg:
		m.message = ""
		m, cmd = m.key(msg)
	case tea.PasteMsg:
		if m.prompt != noPrompt {
			m.typed(strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(msg.Content))
		}
	case tea.MouseClickMsg:
		m.click(msg.Mouse())
	case tea.MouseMotionMsg:
		m.motion(msg.Mouse())
	case tea.MouseReleaseMsg:
		m.drag = -1
	case tea.MouseWheelMsg:
		m.wheel(msg.Mouse())
	}
	m.settle()
	return m, tea.Batch(cmd, m.picture())
}

func (m Model) key(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	k := msg.String()
	quit := tea.Quit
	if m.g.proto == gfxKitty {
		quit = tea.Sequence(tea.Raw(pix.KittyDelete(kittyID, m.g.tmux)), tea.Quit)
	}
	if k == "ctrl+c" {
		return m, quit
	}
	if m.prompt != noPrompt {
		m.promptKey(msg)
		return m, nil
	}
	if m.ov != noOverlay {
		m.overlayKey(k)
		return m, nil
	}
	page := max(1, m.bodyH()-1) * m.per()
	switch k {
	case "q":
		return m, quit
	case "p":
		return m, m.togglePixels()
	case "down", "j":
		m.move(1)
	case "up", "k":
		m.move(-1)
	case "shift+down", "J":
		m.extend(1)
	case "shift+up", "K":
		m.extend(-1)
	case "pgdown", "ctrl+f":
		m.up = 0
		m.cursor += page
		m.top += page
	case "pgup", "ctrl+b":
		m.up = 0
		m.cursor -= page
		m.top -= page
	case "ctrl+d":
		m.up = 0
		m.cursor += page / 2
		m.top += page / 2
	case "ctrl+u":
		m.up = 0
		m.cursor -= page / 2
		m.top -= page / 2
	case "home", "g":
		m.cursor, m.up = 0, 0
	case "end", "G":
		m.cursor, m.up = len(m.leaf)-1, 0
	case "tab", "shift+tab":
		if m.cols != nil {
			m.focus = 1 - m.focus
		}
	case "left", "h":
		if m.focus == tablePane {
			m.colOff--
		} else {
			m.toParent()
		}
	case "right", "l":
		if m.focus == tablePane {
			m.colOff++
		} else {
			m.toChild()
		}
	case "shift+left", "<", ",":
		m.scrollSideways(-1)
	case "shift+right", ">", ".":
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
	case "/":
		m.openPrompt(searchPrompt, "")
	case "n":
		m.nextMatch(1)
	case "N":
		m.nextMatch(-1)
	case "esc":
		if m.search != "" {
			m.setSearch("")
		}
	case "f":
		m.openPrompt(filterPrompt, m.filter)
	case "F":
		if m.filter != "" {
			_ = m.setFilter("")
			m.message = "showing every leaf"
		}
	case "space":
		m.toggle()
	case "a":
		m.selectAll(true)
	case "A":
		m.selectAll(false)
	case "m":
		m.openPrompt(labelPrompt, "")
	case "x":
		m.unmark()
	case "X":
		m.clearHighlights()
	case "o":
		if m.cols != nil {
			m.ov, m.ovTop, m.ovCur = colourOverlay, 0, m.paint.col
			if m.ovCur < 0 {
				m.ovCur = 0
			}
		} else {
			m.message = "no metadata to colour by"
		}
	case "O":
		m.legend = !m.legend
	case "C":
		if m.cols != nil {
			m.ov, m.ovTop, m.ovCur = columnOverlay, 0, 0
		}
	case "c":
		m.fold()
	case "E":
		m.unfoldAll()
	case "r":
		m.rerootHere()
	case "R":
		m.midpoint()
	case "L":
		m.nextLadder()
	case "T":
		m.asRead()
	case "b":
		m.toggleCut()
	case "z":
		m.nextVZoom()
	case "e":
		m.ov, m.ovTop, m.ovCur = exportOverlay, 0, 0
	}
	return m, nil
}

// move goes down (d > 0) or up a leaf; from a clade, to the leaf just past
// it.
func (m *Model) move(d int) {
	if m.up > 0 {
		c := m.cursorNode()
		if d > 0 {
			m.cursor = m.lay.Hi[c] + 1
		} else {
			m.cursor = m.lay.Lo[c] - 1
		}
		m.up = 0
		return
	}
	m.cursor += d * m.per()
}

// cursorNode is the node the cursor is on: the leaf on its row, or up
// nodes above it.
func (m Model) cursorNode() int {
	n := m.lay.Order[m.cursor]
	for range m.up {
		p := m.t.Nodes[n].Parent
		if p < 0 {
			break
		}
		n = p
	}
	return n
}

// toParent moves the cursor to the node above, and pans to it when it is
// off the pane.
func (m *Model) toParent() {
	if m.t.Nodes[m.cursorNode()].Parent < 0 {
		return
	}
	m.up++
	m.panTo(m.cursorNode())
}

// toChild moves back down towards the leaf on the cursor's row.
func (m *Model) toChild() {
	if m.up > 0 {
		m.up--
		m.panTo(m.cursorNode())
	}
}

func (m *Model) panTo(node int) {
	m.place()
	at := m.colOf(node) - m.pan
	if at < 0 || at >= m.treeFit() {
		m.pan = max(0, m.colOf(node)-m.treeFit()/4)
	}
}

// colOf is the screen column of node n before panning: in the overview,
// the cell of its dot.
func (m Model) colOf(n int) int {
	if m.overview() {
		return m.x2[n] / 2
	}
	return m.x[n]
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

// setZoom changes the zoom and keeps the cursor's node where it was on
// screen.
func (m *Model) setZoom(z int) {
	z = max(0, min(len(zooms)-1, z))
	if z == m.zoom {
		return
	}
	m.place()
	node := m.cursorNode()
	at := m.colOf(node) - m.pan
	m.zoom = z
	m.place()
	m.pan = m.colOf(node) - at
}

// settle keeps every position in range and the cursor on screen.
func (m *Model) settle() {
	n := len(m.leaf)
	m.cursor = max(0, min(n-1, m.cursor))
	m.up = max(0, m.up)
	for m.up > 0 && m.t.Nodes[m.cursorNodeAt(m.up-1)].Parent < 0 {
		m.up--
	}
	h, p := m.bodyH(), m.per()
	if p > 1 && m.up == 0 {
		m.cursor = m.cursor / p * p
	}
	// in lines of p rows: the first shown, and the cursor's
	lines := (n + p - 1) / p
	top := max(0, min(m.top/p, lines-h))
	line := m.lay.Row[m.cursorNode()] / p
	if line < top {
		top = line
	}
	if line >= top+h {
		top = line - h + 1
	}
	m.top = top * p
	m.place()
	widest := m.widest
	if m.overview() {
		widest = m.widest2 / 2
	}
	m.pan = max(0, min(m.pan, widest+1-m.treeFit()))
	if m.cols != nil {
		m.colOff = max(0, min(m.colOff, len(m.shown)-1))
	}
	if m.ov != noOverlay {
		lines := len(m.overlayLines())
		if m.ov == colourOverlay || m.ov == columnOverlay || m.ov == exportOverlay {
			m.ovCur = max(0, min(m.ovCur, m.pickerLen()-1))
			// keep the chosen line in view (the picker's lines start after a heading)
			at := m.ovCur + pickerHead
			if at < m.ovTop {
				m.ovTop = at
			}
			if at >= m.ovTop+m.bodyH() {
				m.ovTop = at - m.bodyH() + 1
			}
		}
		m.ovTop = max(0, min(m.ovTop, lines-m.bodyH()))
	}
}

func (m Model) cursorNodeAt(up int) int {
	n := m.lay.Order[m.cursor]
	for range up {
		if p := m.t.Nodes[n].Parent; p >= 0 {
			n = p
		}
	}
	return n
}

// place works out the tree's columns for the current width, zoom and tree,
// when they have changed.
func (m *Model) place() {
	key := [3]int{m.treeFit(), m.zoom, m.gen}
	if key == m.xKey {
		return
	}
	m.x, m.scale = m.lay.Columns(m.t, key[0], zooms[m.zoom]/zooms[fitZoom])
	m.widest = 0
	for _, l := range m.lay.Order {
		m.widest = max(m.widest, m.lay.ReachCol(l, m.x, m.scale))
	}
	m.xKey = key
	// in dots: two a cell, in the overview's room
	fit2 := 2 * m.overviewFit()
	m.x2, m.scale2 = m.lay.Columns(m.t, fit2, zooms[m.zoom]/zooms[fitZoom])
	m.widest2 = 0
	for _, l := range m.lay.Order {
		m.widest2 = max(m.widest2, m.lay.ReachCol(l, m.x2, m.scale2))
	}
}

// overviewFit is the cells the overview's drawing fits in: the tree pane
// less a marker column.
func (m Model) overviewFit() int { return max(4, m.treeW()-2) }

// Screen geometry: the title on row 0, headings on row 1, the leaf rows
// from row 2, the status line last.
const firstRowY = 2

func (m Model) bodyH() int { return max(1, m.height-3) }

// mainW is the width of the tree and the table: the screen less the legend.
func (m Model) mainW() int {
	if lw := m.legendW(); lw > 0 {
		return m.width - lw - 2
	}
	return m.width
}

// treeW is the tree pane's width; the table pane starts two cells after it,
// past the divider, and is tableW wide.
func (m Model) treeW() int {
	w := m.mainW()
	if m.cols == nil {
		return w - 1 // the last cell is the row's padding
	}
	tw := max(30, w*45/100)
	// the room a narrow table doesn't need goes to the tree
	need := 2 + m.cols[0].w
	for _, c := range m.shown {
		need += m.cols[c].w + 1
	}
	tw = max(tw, w-need)
	return max(16, min(tw, w-21))
}

func (m Model) tableW() int { return m.mainW() - 1 - m.treeW() - 2 }

// labelW is the room kept right of the deepest leaf for its name.
func (m Model) labelW() int {
	if m.c.labelGen != m.gen {
		m.c.longest = 0
		for _, r := range m.leaf {
			m.c.longest = max(m.c.longest, lipgloss.Width(m.names[r]))
			if m.c.longest >= 24 {
				break
			}
		}
		m.c.labelGen = m.gen
	}
	return max(4, min(m.c.longest, 24, m.treeW()/3))
}

// treeFit is the columns the drawing fits in at zoom 1: the pane less a
// marker, a space and the label room.
func (m Model) treeFit() int {
	if m.overview() {
		return m.overviewFit()
	}
	if m.pixelsOn() { // the picture, less half a cell for the leaves' markers
		return max(4, m.picCols()-1)
	}
	return max(4, m.treeW()-2-m.labelW())
}

// rowAt is the view row at screen line y, or -1.
func (m Model) rowAt(y int) int {
	if k := y - firstRowY; k >= 0 && k < m.bodyH() && m.top+k*m.per() < len(m.leaf) {
		return m.top + k*m.per()
	}
	return -1
}

// click moves the cursor to the clicked row, or the node whose branch was
// clicked; a click on a column heading colours by that column, and one on
// the legend selects its leaves.
func (m *Model) click(ms tea.Mouse) {
	if ms.Button != tea.MouseLeft || m.ov != noOverlay || m.prompt != noPrompt {
		return
	}
	if lw := m.legendW(); lw > 0 && ms.X >= m.mainW() {
		m.legendClick(ms.Y - 1)
		return
	}
	tw := m.treeW()
	if ms.Y == firstRowY-1 && m.cols != nil && ms.X > tw {
		if c := m.headingAt(ms.X - tw - 2); c > 0 {
			if c == m.paint.col {
				m.colourBy(-1, false)
			} else {
				m.colourBy(c, false)
			}
		}
		return
	}
	r := m.rowAt(ms.Y)
	if r >= 0 {
		m.cursor, m.up = r, 0
		m.drag = r
		if ms.X < tw && !m.overview() {
			n := -1
			switch {
			case !m.pixelsOn():
				n = m.nodeAt(r, ms.X)
			case ms.X < m.picCols():
				n = m.pixelNodeAt(r, ms.X)
			}
			if n >= 0 && !m.t.IsLeaf(n) {
				m.cursorTo(n)
			}
		}
	}
	m.focusAt(ms.X)
}

// nodeAt is the node whose line is at view row r, screen column x of the
// tree pane, or -1.
func (m *Model) nodeAt(r, x int) int {
	m.place()
	_, own := m.lay.BandOwners(m.t, m.x, r, 1, m.pan+x, 1)
	return int(own[0][0])
}

// cursorTo puts the cursor on node n: on the row of the first leaf under
// it, so many nodes up.
func (m *Model) cursorTo(n int) {
	m.cursor = m.lay.Lo[n]
	m.up = 0
	for c := m.lay.Order[m.cursor]; c != n && c >= 0; c = m.t.Nodes[c].Parent {
		m.up++
	}
}

// motion, with the button held after a click on a row, selects the rows
// from there to here.
func (m *Model) motion(ms tea.Mouse) {
	if ms.Button != tea.MouseLeft || m.drag < 0 {
		return
	}
	r := m.rowAt(ms.Y)
	if r < 0 {
		return
	}
	lo, _ := m.lineRows(min(m.drag, r))
	_, hi := m.lineRows(max(m.drag, r))
	for _, id := range m.rowIDs(lo, hi) {
		m.sel[id] = true
	}
	m.cursor, m.up = r, 0
}

// wheel scrolls three rows at a time, or sideways over the focused pane.
func (m *Model) wheel(ms tea.Mouse) {
	if m.ov != noOverlay {
		step := 3
		if m.ov == colourOverlay || m.ov == columnOverlay || m.ov == exportOverlay {
			step = 1
		}
		d := 0
		switch ms.Button {
		case tea.MouseWheelUp:
			d = -step
		case tea.MouseWheelDown:
			d = step
		}
		if step == 1 {
			m.ovCur += d
		} else {
			m.ovTop += d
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
	p := m.per()
	h, n := m.bodyH()*p, len(m.leaf)
	m.top = max(0, min(m.top+down*p, n-h))
	if row := m.lay.Row[m.cursorNode()]; row < m.top || row >= m.top+h {
		m.cursor, m.up = max(m.top, min(m.cursor, m.top+h-1)), 0
	}
}

func (m *Model) focusAt(x int) {
	if m.cols != nil && x < m.mainW() {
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
func Frame(o Options, w, h int) (string, error) {
	m, err := New(o)
	if err != nil {
		return "", err
	}
	next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return ansi.Strip(next.(Model).Render()), nil
}

// Size reports a too-small terminal.
func (m Model) tooSmall() string {
	return fmt.Sprintf("phylo-tui needs a terminal of at least 40×8 (this one is %d×%d)", m.width, m.height)
}
