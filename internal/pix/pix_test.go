package pix

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
)

var (
	red  = color.RGBA{255, 0, 0, 255}
	blue = color.RGBA{0, 0, 255, 255}
)

func TestInk(t *testing.T) {
	c := NewCanvas(4, 4, color.Black)
	if c.Ink(color.Black) != 0 {
		t.Error("the background is colour 0")
	}
	r := c.Ink(red)
	if c.Ink(red) != r || r == 0 {
		t.Errorf("red is %d, then %d", r, c.Ink(red))
	}
	for i := range 300 {
		c.Ink(color.RGBA{uint8(i), uint8(i / 2), 7, 255})
	}
	if n := len(c.Img.Palette); n != 256 {
		t.Errorf("%d colours, want 256 at most", n)
	}
	// past 256, the nearest
	if got := c.Img.Palette[c.Ink(color.RGBA{254, 1, 1, 255})]; got != red {
		t.Errorf("nearest to almost red is %v", got)
	}
}

func TestDrawing(t *testing.T) {
	c := NewCanvas(20, 10, nil)
	if c.Img.Palette[0].(color.RGBA).A != 0 {
		t.Error("a nil background is transparent")
	}
	in := c.Ink(red)
	c.HLine(2, 8, 5, 1, in)
	c.VLine(10, 1, 8, 2, in)
	c.Disc(15, 5, 2, in)
	at := func(x, y int) bool { return c.Img.ColorIndexAt(x, y) == in }
	for _, p := range [][2]int{{2, 5}, {8, 5}, {11, 1}, {10, 8}, {15, 5}} {
		if !at(p[0], p[1]) {
			t.Errorf("%v not drawn", p)
		}
	}
	for _, p := range [][2]int{{1, 5}, {9, 5}, {9, 1}, {2, 4}, {11, 0}, {12, 5}, {18, 5}} {
		if at(p[0], p[1]) {
			t.Errorf("%v drawn", p)
		}
	}
	c.Rect(-5, -5, 100, 100, in) // clipped, no panic
}

func TestPlaceholders(t *testing.T) {
	s := Placeholders(42, 3, 5)
	if w := ansi.StringWidth(s); w != 5 {
		t.Errorf("5 placeholders are %d cells wide", w)
	}
	if !strings.HasPrefix(s, "\x1b[38;5;42m") {
		t.Errorf("not in colour 42: %q", s)
	}
	cells := []rune(ansi.Strip(s))
	if len(cells) != 15 || cells[0] != kitty.Placeholder || cells[1] != kitty.Diacritic(3) || cells[14] != kitty.Diacritic(4) {
		t.Errorf("cells %q", string(cells))
	}
}

func TestKittyImage(t *testing.T) {
	c := NewCanvas(64, 64, nil)
	c.Disc(32, 32, 20, c.Ink(red))
	s, err := KittyImage(c.Img, 42, 6, 3, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"\x1b_G", "a=T", "f=100", "i=42", "U=1", "c=6", "r=3", "q=2"} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in %.80q", want, s)
		}
	}
	// the picture is in it: base64 PNG after the first chunk's options
	_, data, _ := strings.Cut(s, ";")
	if !strings.HasPrefix(data, "iVBORw0KGgo") {
		t.Errorf("no PNG in %.80q", s)
	}
	in, err := KittyImage(c.Img, 42, 6, 3, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(in, "\x1bPtmux;\x1b\x1b_G") {
		t.Errorf("in tmux: %.40q", in)
	}
	if !strings.Contains(KittyDelete(42, false), "a=d") {
		t.Error("delete")
	}
}

func TestQuery(t *testing.T) {
	q := Query(false)
	if !strings.Contains(q, "i=31") || !strings.HasSuffix(q, "\x1b[c") {
		t.Errorf("query %q", q)
	}
	if !strings.HasPrefix(Query(true), "\x1bPtmux;") {
		t.Error("the kitty query passes through tmux")
	}
}

// decodeSixel reads back what Sixel writes, for the tests.
func decodeSixel(t *testing.T, s string) image.Image {
	t.Helper()
	body, ok := strings.CutPrefix(s, "\x1bP0;1;0q")
	if !ok || !strings.HasSuffix(body, "\x1b\\") {
		t.Fatalf("not a sixel sequence: %.30q", s)
	}
	body = strings.TrimSuffix(body, "\x1b\\")
	var w, h int
	pal := map[int]color.RGBA{}
	img := (*image.RGBA)(nil)
	x, band, cur := 0, 0, 0
	num := func(i int) (int, int) {
		j := i
		for j < len(body) && body[j] >= '0' && body[j] <= '9' {
			j++
		}
		n, _ := strconv.Atoi(body[i:j])
		return n, j
	}
	put := func(ch byte, n int) {
		v := ch - 63
		for range n {
			for k := range 6 {
				if v&(1<<k) != 0 {
					img.Set(x, band*6+k, pal[cur])
				}
			}
			x++
		}
	}
	for i := 0; i < len(body); {
		switch c := body[i]; {
		case c == '"':
			f := strings.SplitN(body[i+1:], "#", 2)[0]
			p := strings.Split(f, ";")
			w, _ = strconv.Atoi(p[2])
			h, _ = strconv.Atoi(p[3])
			img = image.NewRGBA(image.Rect(0, 0, w, h))
			i += 1 + len(f)
		case c == '#':
			n, j := num(i + 1)
			if j < len(body) && body[j] == ';' {
				parts := strings.SplitN(body[j+1:], ";", 4)
				_, k := num(j + 1)
				r, k2 := num(k + 1)
				g, k3 := num(k2 + 1)
				b, k4 := num(k3 + 1)
				_ = parts
				pal[n] = color.RGBA{uint8(r * 255 / 100), uint8(g * 255 / 100), uint8(b * 255 / 100), 255}
				i = k4
				continue
			}
			cur, i = n, j
		case c == '!':
			n, j := num(i + 1)
			put(body[j], n)
			i = j + 1
		case c == '$':
			x, i = 0, i+1
		case c == '-':
			x, band, i = 0, band+1, i+1
		case c >= 63 && c <= 126:
			put(c, 1)
			i++
		default:
			t.Fatalf("unexpected %q at %d", c, i)
		}
	}
	return img
}

func TestSixel(t *testing.T) {
	c := NewCanvas(37, 25, color.White) // not whole bands, on purpose
	c.HLine(0, 36, 3, 1, c.Ink(red))
	c.VLine(20, 0, 24, 3, c.Ink(blue))
	c.Disc(8, 15, 5, c.Ink(red))
	s := Sixel(c.Img)
	back := decodeSixel(t, s)
	if back.Bounds() != c.Img.Bounds() {
		t.Fatalf("size %v, want %v", back.Bounds(), c.Img.Bounds())
	}
	same := func(a, b color.Color) bool {
		r1, g1, b1, _ := a.RGBA()
		r2, g2, b2, _ := b.RGBA()
		d := func(u, v uint32) bool { return u>>8 > v>>8+3 || v>>8 > u>>8+3 }
		return !d(r1, r2) && !d(g1, g2) && !d(b1, b2)
	}
	for y := range 25 {
		for x := range 37 {
			if !same(back.At(x, y), c.Img.At(x, y)) {
				t.Fatalf("pixel %d,%d is %v, want %v", x, y, back.At(x, y), c.Img.At(x, y))
			}
		}
	}
	// a blank picture is small: runs, not a sixel per pixel
	if n := len(Sixel(NewCanvas(800, 600, color.Black).Img)); n > 3000 {
		t.Errorf("a blank 800×600 picture is %d bytes", n)
	}
}

func TestPNGSmall(t *testing.T) {
	c := NewCanvas(800, 800, nil)
	in := c.Ink(red)
	for y := 10; y < 800; y += 20 {
		c.HLine(100, 700, y, 1, in)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, c.Img); err != nil {
		t.Fatal(err)
	}
	if b.Len() > 40000 {
		t.Errorf("an 800×800 tree-like picture is %d bytes as PNG", b.Len())
	}
}
