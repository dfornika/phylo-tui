package pix

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
)

// QueryID is the image id of the kitty graphics query; a terminal that
// speaks the protocol answers with it.
const QueryID = 31

// Query asks the terminal what it can draw, in an order its answers keep:
// the kitty graphics query (answered only by terminals that speak it),
// the cell and window sizes in pixels, and last the primary device
// attributes, which every terminal answers (4 among them means Sixel).
// The DA1 answer therefore says that the others are in, or never coming.
// In tmux the kitty query goes through to the terminal outside.
func Query(tmux bool) string {
	q := ansi.KittyGraphics([]byte("AAAA"), "i="+strconv.Itoa(QueryID), "s=1", "v=1", "a=q", "t=d", "f=24")
	if tmux {
		q = ansi.TmuxPassthrough(q)
	}
	return q + "\x1b[16t" + "\x1b[14t" + ansi.RequestPrimaryDeviceAttributes
}

// KittyImage sends img to the terminal as image id with a virtual
// placement cols×rows cells big, which Placeholders then shows. Sending
// again under the same id replaces the picture. Inside tmux each chunk is
// wrapped to pass through to the terminal outside (tmux needs
// allow-passthrough on).
func KittyImage(img image.Image, id, cols, rows int, tmux bool) (string, error) {
	var b bytes.Buffer
	o := &kitty.Options{
		Action:           kitty.TransmitAndPut,
		Format:           kitty.PNG,
		ID:               id,
		Quiet:            2,
		VirtualPlacement: true,
		Columns:          cols,
		Rows:             rows,
		Transmission:     kitty.Direct, // must be set: EncodeGraphics sends nothing for 0
		Chunk:            true,
	}
	if tmux {
		o.ChunkFormatter = ansi.TmuxPassthrough
	}
	if err := kitty.EncodeGraphics(&b, img, o); err != nil {
		return "", err
	}
	return b.String(), nil
}

// KittyDelete takes image id, and its data, off the terminal.
func KittyDelete(id int, tmux bool) string {
	s := ansi.KittyGraphics(nil, "a=d", "d=I", "i="+strconv.Itoa(id), "q=2")
	if tmux {
		s = ansi.TmuxPassthrough(s)
	}
	return s
}

// MaxPlaceholders is the most rows or columns placeholders can number.
const MaxPlaceholders = 297

// Placeholders is row r of image id's cells, from column 0 to cols-1: one
// placeholder character each, with diacritics for its row and column, in
// the 256-colour foreground that names the image (so id must be 1 to
// 255). The terminal draws that part of the picture there; to everything
// else they are ordinary one-cell characters.
func Placeholders(id, r, cols int) string {
	var b strings.Builder
	b.Grow(cols*12 + 16)
	fmt.Fprintf(&b, "\x1b[38;5;%dm", id)
	row := kitty.Diacritic(r)
	for c := range cols {
		b.WriteRune(kitty.Placeholder)
		b.WriteRune(row)
		b.WriteRune(kitty.Diacritic(c))
	}
	b.WriteString("\x1b[39m")
	return b.String()
}

// Sixel is img as a Sixel sequence. Every pixel is set (a transparent
// colour leaves what was there), so a new picture covers the last one.
func Sixel(img *image.Paletted) string {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	var b strings.Builder
	b.WriteString("\x1bP0;1;0q")
	fmt.Fprintf(&b, "\"1;1;%d;%d", w, h)
	skip := make([]bool, len(img.Palette))
	for i, c := range img.Palette {
		r, g, bl, a := c.RGBA()
		if a == 0 {
			skip[i] = true
			continue
		}
		pc := func(v uint32) int { return int((v>>8)*100+127) / 255 }
		fmt.Fprintf(&b, "#%d;2;%d;%d;%d", i, pc(r), pc(g), pc(bl))
	}
	bits := make([][]byte, len(img.Palette))
	inBand := make([]bool, len(img.Palette))
	for y0 := 0; y0 < h; y0 += 6 {
		var used []int
		for y := y0; y < min(y0+6, h); y++ {
			row := img.Pix[y*img.Stride:]
			for x := range w {
				i := row[x]
				if skip[i] {
					continue
				}
				if !inBand[i] {
					inBand[i] = true
					used = append(used, int(i))
					if bits[i] == nil {
						bits[i] = make([]byte, w)
					}
				}
				bits[i][x] |= 1 << (y - y0)
			}
		}
		for k, i := range used {
			if k > 0 {
				b.WriteByte('$')
			}
			fmt.Fprintf(&b, "#%d", i)
			writeRuns(&b, bits[i])
			clear(bits[i])
			inBand[i] = false
		}
		b.WriteByte('-')
	}
	b.WriteString("\x1b\\")
	return b.String()
}

// writeRuns writes a band's sixels for one colour, with repeats, leaving
// off the empty end.
func writeRuns(b *strings.Builder, bits []byte) {
	end := len(bits)
	for end > 0 && bits[end-1] == 0 {
		end--
	}
	for x := 0; x < end; {
		v := bits[x]
		n := 1
		for x+n < end && bits[x+n] == v {
			n++
		}
		ch := byte(63 + v)
		if n > 3 {
			fmt.Fprintf(b, "!%d%c", n, ch)
		} else {
			for range n {
				b.WriteByte(ch)
			}
		}
		x += n
	}
}

// Opaque is c with full alpha, or nil for nil.
func Opaque(c color.Color) color.Color {
	if c == nil {
		return nil
	}
	return rgba(c)
}
