package tree

import "math"

// Layout places a tree's nodes on rows: leaf i of the drawing order is on
// row i, and an internal node on the middle row between its first and last
// child, as in phylo. Depth is the distance from the root.
type Layout struct {
	Order     []int     // leaves, top to bottom
	Row       []int     // per node: its row
	Lo, Hi    []int     // per node: the first and last leaf row under it
	Depth     []float64 // per node: distance from the root
	MaxDepth  float64
	Cladogram bool // the tree has no branch lengths: depth counts branches

	// Drawing may differ from the true depths: Cut caps long branches, and
	// a node drawn for a folded clade reaches past its own depth.
	Draw    []float64 // per node: the depth it is drawn at (nil: Depth)
	Broken  []bool    // per node: its branch is drawn cut short (nil: none)
	Cap     float64   // the length long branches are cut to, or 0
	Reach   []float64 // per node: how deep the drawing reaches under it (nil: Draw)
	DrawMax float64   // the deepest the drawing reaches

	pre []int
}

// NewLayout lays out t. Negative branch lengths count as 0.
func NewLayout(t *Tree) *Layout {
	n := len(t.Nodes)
	l := &Layout{Row: make([]int, n), Lo: make([]int, n), Hi: make([]int, n), Depth: make([]float64, n)}
	l.pre = t.Preorder()
	l.Cladogram = true
	for i, nd := range t.Nodes {
		if i != t.Root && nd.HasLength {
			l.Cladogram = false
			break
		}
	}
	for _, i := range l.pre {
		nd := &t.Nodes[i]
		if nd.Parent >= 0 {
			step := 1.0
			if !l.Cladogram {
				step = max(0, nd.Length)
				if math.IsNaN(step) || math.IsInf(step, 0) {
					step = 0
				}
			}
			l.Depth[i] = l.Depth[nd.Parent] + step
		}
		if len(nd.Children) == 0 {
			l.Row[i] = len(l.Order)
			l.Lo[i], l.Hi[i] = l.Row[i], l.Row[i]
			l.Order = append(l.Order, i)
			l.MaxDepth = max(l.MaxDepth, l.Depth[i])
		}
	}
	for k := len(l.pre) - 1; k >= 0; k-- { // children before parents
		i := l.pre[k]
		ch := t.Nodes[i].Children
		if len(ch) == 0 {
			continue
		}
		first, last := ch[0], ch[len(ch)-1]
		l.Row[i] = (l.Row[first] + l.Row[last]) / 2
		l.Lo[i], l.Hi[i] = l.Lo[first], l.Hi[last]
	}
	l.DrawMax = l.MaxDepth
	return l
}

// Cut draws branches longer than cap at length cap, marked as cut; cap 0
// draws them all at their length. It keeps reaches set before.
func (l *Layout) Cut(t *Tree, cap float64) {
	if cap <= 0 || l.Cladogram {
		l.Draw, l.Broken, l.Cap = nil, nil, 0
		l.reachMax()
		return
	}
	l.Cap = cap
	l.Draw = make([]float64, len(t.Nodes))
	l.Broken = make([]bool, len(t.Nodes))
	for _, i := range l.pre {
		nd := &t.Nodes[i]
		if nd.Parent < 0 {
			continue
		}
		step := l.Depth[i] - l.Depth[nd.Parent]
		if step > cap {
			step, l.Broken[i] = cap, true
		}
		l.Draw[i] = l.Draw[nd.Parent] + step
	}
	l.reachMax()
}

// SetReach says the drawing at node i reaches depth d (in drawn depth),
// as a folded clade's leaves do.
func (l *Layout) SetReach(i int, d float64) {
	if l.Reach == nil {
		l.Reach = make([]float64, len(l.Depth))
	}
	l.Reach[i] = d
	l.DrawMax = max(l.DrawMax, d)
}

// DrawDepth is the depth node i is drawn at.
func (l *Layout) DrawDepth(i int) float64 {
	if l.Draw != nil {
		return l.Draw[i]
	}
	return l.Depth[i]
}

// ReachOf is how deep the drawing at node i reaches: past its own depth
// for a folded clade.
func (l *Layout) ReachOf(i int) float64 {
	d := l.DrawDepth(i)
	if l.Reach != nil {
		d = max(d, l.Reach[i])
	}
	return d
}

func (l *Layout) reachMax() {
	l.DrawMax = 0
	for _, i := range l.Order {
		l.DrawMax = max(l.DrawMax, l.ReachOf(i))
	}
}

// Columns gives each node a column: depth × scale rounded, but always at
// least one cell right of its parent, so short branches stay visible. At
// zoom 1 the scale is the largest that keeps every node within fit
// columns; zoom multiplies it. A tree with more levels than fit columns
// cannot fit and comes out wider.
func (l *Layout) Columns(t *Tree, fit int, zoom float64) (x []int, scale float64) {
	x = make([]int, len(t.Nodes))
	place := func(s float64) int {
		widest := 0
		for _, i := range l.pre {
			if p := t.Nodes[i].Parent; p >= 0 {
				step := 1
				if l.Broken != nil && l.Broken[i] {
					step = 3 // room for the cut mark
				}
				x[i] = max(x[p]+step, int(math.Round(l.DrawDepth(i)*s)))
			} else {
				x[i] = 0
			}
			widest = max(widest, x[i])
			if l.Reach != nil && l.Reach[i] > 0 {
				widest = max(widest, l.ReachCol(i, x, s))
			}
		}
		return widest
	}
	if l.DrawMax > 0 && fit > 1 {
		lo, hi := 0.0, float64(fit-1)/l.DrawMax
		if place(hi) <= fit-1 {
			lo = hi
		} else {
			for range 40 {
				mid := (lo + hi) / 2
				if place(mid) <= fit-1 {
					lo = mid
				} else {
					hi = mid
				}
			}
		}
		scale = lo
	}
	scale *= zoom
	place(scale)
	return x, scale
}

// ReachCol is the column node i's drawing reaches at scale s, given its
// column in x: past it for a folded clade.
func (l *Layout) ReachCol(i int, x []int, s float64) int {
	c := x[i]
	if l.Reach != nil && l.Reach[i] > 0 {
		// as far past the node as the clade's leaves are deeper than it
		c = max(c, x[i]+int(math.Round((l.Reach[i]-l.DrawDepth(i))*s)))
	}
	return c
}

// Directions a cell's line goes, from its centre.
const (
	Up uint8 = 1 << iota
	Down
	Left
	Right
	// Cut marks the cell of a branch drawn cut short.
	Cut
)

// Band is the lines of rows [top, top+n) and columns [left, left+w): each
// cell is the directions its line goes (Up|Down|Left|Right). Only nodes
// whose lines cross the band are drawn, so a frame costs about the same for
// any tree size.
func (l *Layout) Band(t *Tree, x []int, top, n, left, w int) [][]uint8 {
	dirs, _ := l.BandOwners(t, x, top, n, left, w)
	return dirs
}

// BandOwners is Band, and for each cell the node whose line it is, or -1.
// A node's line is its branch, from the joint on its parent's vertical line
// to its own column, and its own vertical line down to its children: so
// the cells of a clade are the cells owned by its nodes.
func (l *Layout) BandOwners(t *Tree, x []int, top, n, left, w int) ([][]uint8, [][]int32) {
	w = max(w, 0)
	grid := make([][]uint8, n)
	owner := make([][]int32, n)
	cells := make([]uint8, n*w)
	who := make([]int32, n*w)
	for i := range who {
		who[i] = -1
	}
	for r := range grid {
		grid[r] = cells[r*w : (r+1)*w]
		owner[r] = who[r*w : (r+1)*w]
	}
	// set adds directions to a cell. Where lines meet, the cell goes to
	// the line of higher rank: a node's own column (rank 3) over a branch
	// (2) over a parent's vertical line (1). So the joint where a branch
	// leaves its parent's line starts that branch, and the joint in a
	// node's own column is that node's.
	rank := make([]uint8, n*w)
	set := func(r, c int, b uint8, node int, rk uint8) {
		r, c = r-top, c-left
		if r >= 0 && r < n && c >= 0 && c < w {
			grid[r][c] |= b
			if k := r*w + c; rk >= rank[k] {
				owner[r][c], rank[k] = int32(node), rk
			}
		}
	}
	bottom := top + n - 1
	for p, nd := range t.Nodes {
		ch := nd.Children
		if len(ch) == 0 {
			continue
		}
		r0, r1 := l.Row[ch[0]], l.Row[ch[len(ch)-1]]
		if r1 < top || r0 > bottom {
			continue
		}
		xp := x[p]
		if xp >= left && xp < left+w {
			for r := max(r0, top); r <= min(r1, bottom); r++ {
				var b uint8
				if r > r0 {
					b |= Up
				}
				if r < r1 {
					b |= Down
				}
				set(r, xp, b, p, 1)
			}
		}
		for _, c := range ch {
			r := l.Row[c]
			if r < top || r > bottom {
				continue
			}
			set(r, xp, Right, c, 2)
			cut := -1
			if l.Broken != nil && l.Broken[c] {
				cut = (xp + x[c]) / 2
			}
			for col := max(xp+1, left); col < min(x[c], left+w); col++ {
				b := Left | Right
				if col == cut {
					b |= Cut
				}
				set(r, col, b, c, 2)
			}
			set(r, x[c], Left, c, 3)
		}
	}
	return grid, owner
}

// Glyph is the box-drawing character for a cell's directions.
func Glyph(b uint8) rune {
	return glyphs[b&15]
}

var glyphs = [16]rune{
	0:                        ' ',
	Up:                       '╵',
	Down:                     '╷',
	Up | Down:                '│',
	Left:                     '╴',
	Left | Up:                '┘',
	Left | Down:              '┐',
	Left | Up | Down:         '┤',
	Right:                    '╶',
	Right | Up:               '└',
	Right | Down:             '┌',
	Right | Up | Down:        '├',
	Left | Right:             '─',
	Left | Right | Up:        '┴',
	Left | Right | Down:      '┬',
	Left | Right | Up | Down: '┼',
}

// HeavyGlyph is Glyph in heavy lines, to pick out a clade.
func HeavyGlyph(b uint8) rune {
	return heavy[b&15]
}

// JointGlyph is a joint where a heavy branch leaves a light vertical line:
// the cell where a picked-out clade's branch starts on its parent's line.
func JointGlyph(b uint8) rune {
	switch b & (Up | Down) {
	case Up | Down:
		return '┝'
	case Up:
		return '┕'
	case Down:
		return '┍'
	}
	return '╺'
}

var heavy = [16]rune{
	0:                        ' ',
	Up:                       '╹',
	Down:                     '╻',
	Up | Down:                '┃',
	Left:                     '╸',
	Left | Up:                '┛',
	Left | Down:              '┓',
	Left | Up | Down:         '┫',
	Right:                    '╺',
	Right | Up:               '┗',
	Right | Down:             '┏',
	Right | Up | Down:        '┣',
	Left | Right:             '━',
	Left | Right | Up:        '┻',
	Left | Right | Down:      '┳',
	Left | Right | Up | Down: '╋',
}
