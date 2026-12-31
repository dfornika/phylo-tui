// Package pix draws small pictures in memory and sends them to a terminal
// as pixels: with the kitty graphics protocol (and Unicode placeholders,
// so the picture sits in ordinary text cells) or as Sixel.
//
// The pictures are paletted: a tree is lines and dots in a few dozen
// colours, which keeps Sixel exact and PNG small.
package pix

import (
	"image"
	"image/color"
	"math"
)

// Canvas is a paletted picture being drawn. Colour 0 is the background.
type Canvas struct {
	Img   *image.Paletted
	index map[color.RGBA]uint8
}

// NewCanvas is a w×h picture filled with bg; a nil bg is transparent.
func NewCanvas(w, h int, bg color.Color) *Canvas {
	c := &Canvas{index: map[color.RGBA]uint8{}}
	first := color.RGBA{}
	if bg != nil {
		first = rgba(bg)
	}
	c.Img = image.NewPaletted(image.Rect(0, 0, max(1, w), max(1, h)), color.Palette{first})
	c.index[first] = 0
	return c
}

// rgba is c as opaque 8-bit RGB (or all zero when transparent).
func rgba(c color.Color) color.RGBA {
	r, g, b, a := c.RGBA()
	if a == 0 {
		return color.RGBA{}
	}
	return color.RGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: 255}
}

// Ink is the palette index of colour c, added when new. Past 256 colours
// the nearest one already there is used.
func (c *Canvas) Ink(col color.Color) uint8 {
	k := rgba(col)
	if i, ok := c.index[k]; ok {
		return i
	}
	if len(c.Img.Palette) < 256 {
		i := uint8(len(c.Img.Palette))
		c.Img.Palette = append(c.Img.Palette, k)
		c.index[k] = i
		return i
	}
	best, bestD := 0, math.MaxInt
	for i, p := range c.Img.Palette[1:] {
		q := p.(color.RGBA)
		dr, dg, db := int(q.R)-int(k.R), int(q.G)-int(k.G), int(q.B)-int(k.B)
		if d := dr*dr + dg*dg + db*db; d < bestD {
			best, bestD = i+1, d
		}
	}
	return uint8(best)
}

// W and H are the picture's size.
func (c *Canvas) W() int { return c.Img.Rect.Dx() }
func (c *Canvas) H() int { return c.Img.Rect.Dy() }

// Rect fills [x0, x1) × [y0, y1), clipped to the picture.
func (c *Canvas) Rect(x0, y0, x1, y1 int, ink uint8) {
	x0, y0 = max(x0, 0), max(y0, 0)
	x1, y1 = min(x1, c.W()), min(y1, c.H())
	for y := y0; y < y1; y++ {
		row := c.Img.Pix[y*c.Img.Stride:]
		for x := x0; x < x1; x++ {
			row[x] = ink
		}
	}
}

// HLine draws a horizontal line from x0 to x1 (both included) at y, w
// pixels thick, centred on y.
func (c *Canvas) HLine(x0, x1, y, w int, ink uint8) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	t := y - (w-1)/2
	c.Rect(x0, t, x1+1, t+w, ink)
}

// VLine draws a vertical line from y0 to y1 (both included) at x, w pixels
// thick, centred on x.
func (c *Canvas) VLine(x, y0, y1, w int, ink uint8) {
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	l := x - (w-1)/2
	c.Rect(l, y0, l+w, y1+1, ink)
}

// Dotted draws a horizontal dotted line from x0 to x1 at y: on pixels on
// and off pixels off.
func (c *Canvas) Dotted(x0, x1, y, on, off int, ink uint8) {
	for x := x0; x <= x1; x += on + off {
		c.Rect(x, y, min(x+on, x1+1), y+1, ink)
	}
}

// Line draws a one-pixel line between two points.
func (c *Canvas) Line(x0, y0, x1, y1 int, ink uint8) {
	dx, dy := abs(x1-x0), -abs(y1-y0)
	sx, sy := sgn(x1-x0), sgn(y1-y0)
	e := dx + dy
	for {
		c.Rect(x0, y0, x0+1, y0+1, ink)
		if x0 == x1 && y0 == y1 {
			return
		}
		if e2 := 2 * e; e2 >= dy {
			e += dy
			x0 += sx
		}
		if e2 := 2 * e; e2 <= dx {
			e += dx
			y0 += sy
		}
	}
}

// Disc fills a circle of radius r around (cx, cy).
func (c *Canvas) Disc(cx, cy, r float64, ink uint8) {
	c.ring(cx, cy, r, -1, ink)
}

// Ring draws a circle's outline, w pixels wide, inside radius r.
func (c *Canvas) Ring(cx, cy, r, w float64, ink uint8) {
	c.ring(cx, cy, r, max(0, r-w), ink)
}

func (c *Canvas) ring(cx, cy, r, inner float64, ink uint8) {
	if r < 0.75 { // too small to be round: one pixel
		c.Rect(int(cx), int(cy), int(cx)+1, int(cy)+1, ink)
		return
	}
	for y := int(math.Floor(cy - r)); y <= int(math.Ceil(cy+r)); y++ {
		for x := int(math.Floor(cx - r)); x <= int(math.Ceil(cx+r)); x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			d := dx*dx + dy*dy
			if d <= r*r && (inner < 0 || d >= inner*inner) {
				c.Rect(x, y, x+1, y+1, ink)
			}
		}
	}
}

// Diamond fills a square on its corner, r from its centre to each corner.
func (c *Canvas) Diamond(cx, cy, r float64, ink uint8) {
	for y := int(math.Floor(cy - r)); y <= int(math.Ceil(cy+r)); y++ {
		for x := int(math.Floor(cx - r)); x <= int(math.Ceil(cx+r)); x++ {
			dx, dy := math.Abs(float64(x)+0.5-cx), math.Abs(float64(y)+0.5-cy)
			if dx+dy <= r {
				c.Rect(x, y, x+1, y+1, ink)
			}
		}
	}
}

// Wedge fills a triangle pointing left: its tip at (x0, cy), its right
// side from (x1, cy-h) to (x1, cy+h). A folded clade is drawn so.
func (c *Canvas) Wedge(x0, x1, cy, h float64, ink uint8) {
	if x1 <= x0 {
		x1 = x0 + 1
	}
	for x := int(math.Floor(x0)); x <= int(math.Ceil(x1)); x++ {
		f := (float64(x) + 0.5 - x0) / (x1 - x0)
		if f < 0 || f > 1 {
			continue
		}
		half := h * f
		c.Rect(x, int(math.Round(cy-half)), x+1, int(math.Round(cy+half))+1, ink)
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func sgn(v int) int {
	switch {
	case v < 0:
		return -1
	case v > 0:
		return 1
	}
	return 0
}
