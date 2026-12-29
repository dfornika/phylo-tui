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
	return l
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
				x[i] = max(x[p]+1, int(math.Round(l.Depth[i]*s)))
			} else {
				x[i] = 0
			}
			widest = max(widest, x[i])
		}
		return widest
	}
	if l.MaxDepth > 0 && fit > 1 {
		lo, hi := 0.0, float64(fit-1)/l.MaxDepth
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

// Directions a cell's line goes, from its centre.
const (
	Up uint8 = 1 << iota
	Down
	Left
	Right
)

// Band is the lines of rows [top, top+n) and columns [left, left+w): each
// cell is the directions its line goes (Up|Down|Left|Right). Only nodes
// whose lines cross the band are drawn, so a frame costs about the same for
// any tree size.
func (l *Layout) Band(t *Tree, x []int, top, n, left, w int) [][]uint8 {
	grid := make([][]uint8, n)
	cells := make([]uint8, n*max(w, 0))
	for r := range grid {
		grid[r] = cells[r*w : (r+1)*w]
	}
	set := func(r, c int, b uint8) {
		r, c = r-top, c-left
		if r >= 0 && r < n && c >= 0 && c < w {
			grid[r][c] |= b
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
				set(r, xp, b)
			}
		}
		for _, c := range ch {
			r := l.Row[c]
			if r < top || r > bottom {
				continue
			}
			set(r, xp, Right)
			for col := max(xp+1, left); col < min(x[c], left+w); col++ {
				set(r, col, Left|Right)
			}
			set(r, x[c], Left)
		}
	}
	return grid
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
