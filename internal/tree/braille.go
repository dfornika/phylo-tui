package tree

// Braille draws the tree small, in braille dots: each cell is 2 dots
// across and 4 down. Rows [top, top+lines*per) are drawn on lines screen
// lines, per rows to a line, so a dot row covers per/4 rows (per is a
// multiple of 4). x gives each node's dot column; columns [left,
// left+w*2) are drawn on w cells.
//
// The result is, per line and cell, the dot pattern (add 0x2800 for its
// rune), and the dots of the nodes hot says yes to, to colour them. A
// folded clade's leaf (one with a reach) is drawn on to its reach in every
// other dot, at scale s.
func (l *Layout) Braille(t *Tree, x []int, s float64, top, per, lines, left, w int, hot func(int) bool) (dots, hotDots [][]uint8) {
	per = max(4, per)
	w = max(w, 0)
	dots = make([][]uint8, lines)
	hotDots = make([][]uint8, lines)
	cells := make([]uint8, 2*lines*w)
	for k := range dots {
		dots[k] = cells[k*w : (k+1)*w]
		hotDots[k] = cells[(lines+k)*w : (lines+k+1)*w]
	}
	end := top + lines*per // first row past the band
	dy := func(r int) int { return (r - top) * 4 / per }
	set := func(y, xd int, h bool) {
		xd -= 2 * left
		if y < 0 || y >= lines*4 || xd < 0 || xd >= 2*w {
			return
		}
		bit := brailleBit[y%4][xd%2]
		dots[y/4][xd/2] |= bit
		if h {
			hotDots[y/4][xd/2] |= bit
		}
	}
	lo, hi := 2*left, 2*(left+w) // dot columns drawn
	hline := func(y, a, b int, h bool, every int) {
		for xd := max(a, lo); xd <= min(b, hi-1); xd++ {
			if every == 1 || (xd-a)%every == 0 {
				set(y, xd, h)
			}
		}
	}
	for p, nd := range t.Nodes {
		ch := nd.Children
		if len(ch) == 0 {
			continue
		}
		r0, r1 := l.Row[ch[0]], l.Row[ch[len(ch)-1]]
		if r1 < top || r0 >= end {
			continue
		}
		hp := hot != nil && hot(p)
		xp := x[p]
		if xp >= lo && xp < hi {
			for y := max(0, dy(max(r0, top))); y <= min(lines*4-1, dy(min(r1, end-1))); y++ {
				set(y, xp, hp)
			}
		}
		for _, c := range ch {
			r := l.Row[c]
			if r < top || r >= end {
				continue
			}
			hc := hot != nil && hot(c)
			y := dy(r)
			hline(y, xp, x[c], hc, 1)
			if len(t.Nodes[c].Children) == 0 && l.Reach != nil && l.Reach[c] > 0 {
				hline(y, x[c]+2, l.ReachCol(c, x, s), hc, 2)
			}
		}
	}
	return dots, hotDots
}

// brailleBit is the bit of each dot in a braille cell, by row and column.
var brailleBit = [4][2]uint8{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

// BrailleRune is the braille character for a cell's dots.
func BrailleRune(d uint8) rune { return rune(0x2800 + int(d)) }
