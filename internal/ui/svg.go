package ui

import (
	"fmt"
	"html"
	"image/color"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// SVG sizes, in pixels (CSS pixels: 96 to the inch).
const (
	svgPad   = 16.0
	svgRowH  = 16.0
	svgFont  = 11.0
	svgCharW = svgFont * 0.6 // a monospace font's advance
	svgTreeW = 560.0
)

// SVG is the tree as drawn (rooted, ordered, filtered and folded as on the
// screen, long branches cut if they are) with every row, not just those
// on the screen: branches, leaf markers in their colours, highlights,
// names, the table's shown columns, a scale bar and the legend. It is
// drawn on white, for a page or a slide, at sizes of its own rather than
// as a copy of the terminal.
func (m Model) SVG() string {
	var b strings.Builder
	t, lay := m.t, m.lay
	n := len(m.leaf)
	top := svgPad + 24 + svgRowH // the title, the headings, then the rows

	// longest label, folded rows' text included
	longest := 4
	for r := range n {
		longest = max(longest, len([]rune(m.svgLabel(r))))
	}
	longest = min(longest, 48)
	x0 := svgPad + 10 // room for the root's stub
	sx := 0.0
	if lay.DrawMax > 0 {
		sx = svgTreeW / lay.DrawMax
	}
	xOf := func(i int) float64 { return x0 + lay.DrawDepth(i)*sx }
	labelEnd := x0 + svgTreeW + 10 + float64(longest)*svgCharW
	tableX := labelEnd + 16

	// rows of nodes: leaves on their row's middle, a node between its
	// first and last child
	y := make([]float64, len(t.Nodes))
	pre := t.Preorder()
	for k := len(pre) - 1; k >= 0; k-- {
		i := pre[k]
		ch := t.Nodes[i].Children
		if len(ch) == 0 {
			y[i] = top + float64(lay.Row[i])*svgRowH + svgRowH/2
			continue
		}
		y[i] = (y[ch[0]] + y[ch[len(ch)-1]]) / 2
	}

	// the table's columns
	type col struct {
		c     int
		x, w  float64
		right bool
	}
	var cols []col
	tableEnd := labelEnd
	if m.cols != nil {
		at := tableX
		for _, c := range append([]int{0}, m.shown...) {
			w := float64(m.cols[c].w)*svgCharW + 14
			if c == m.paint.col {
				w += 12
			}
			cols = append(cols, col{c, at, w, m.cols[c].numeric})
			at += w
		}
		tableEnd = at
	}
	legend := m.svgLegend()
	legendX := tableEnd + 24
	legendW := 0.0
	for _, l := range legend {
		legendW = max(legendW, float64(len([]rune(l.text))+4)*svgCharW)
	}
	width := tableEnd + svgPad
	if len(legend) > 0 {
		width = legendX + legendW + svgPad
	}
	bottom := top + float64(n)*svgRowH
	height := max(bottom, top+float64(len(legend))*svgRowH) + 40 + svgPad

	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%s" height="%s" viewBox="0 0 %s %s" font-family="DejaVu Sans Mono, Menlo, Consolas, monospace" font-size="%s">`+"\n",
		f1(width), f1(height), f1(width), f1(height), f1(svgFont))
	fmt.Fprintf(&b, "<title>%s</title>\n", esc(m.svgTitle()))
	fmt.Fprintf(&b, `<rect width="100%%" height="100%%" fill="#FFFFFF"/>`+"\n")
	fmt.Fprintf(&b, `<text x="%s" y="%s" font-size="13" font-weight="bold" fill="#1F2328">%s</text>`+"\n", f1(svgPad), f1(svgPad+12), esc(m.svgTitle()))

	// stripes, so a row can be followed from the tree to the table
	b.WriteString(`<g fill="#F3F5F8">` + "\n")
	for r := 1; r < n; r += 2 {
		fmt.Fprintf(&b, `<rect x="%s" y="%s" width="%s" height="%s"/>`+"\n", f1(x0), f1(top+float64(r)*svgRowH), f1(tableEnd-x0), f1(svgRowH))
	}
	b.WriteString("</g>\n")

	// branches
	stroke := func(i int) string {
		if p := &m.paint; p.branches && p.uni != nil && p.uni[i] >= 0 {
			return p.hex(p.uni[i])
		}
		return "#3D4450"
	}
	b.WriteString(`<g fill="none" stroke-width="1.2" stroke-linecap="square">` + "\n")
	root := t.Root
	fmt.Fprintf(&b, `<path stroke="%s" d="M%s %sH%s"/>`+"\n", stroke(root), f1(x0-8), f1(y[root]), f1(x0))
	for _, i := range pre {
		nd := t.Nodes[i]
		var d strings.Builder
		if p := nd.Parent; p >= 0 {
			xp, xn := xOf(p), xOf(i)
			if lay.Broken != nil && lay.Broken[i] {
				xm := (xp + xn) / 2
				fmt.Fprintf(&d, "M%s %sH%sM%s %sH%s", f1(xp), f1(y[i]), f1(xm-3), f1(xm+3), f1(y[i]), f1(xn))
				fmt.Fprintf(&d, "M%s %sL%s %sM%s %sL%s %s", f1(xm-5), f1(y[i]+4), f1(xm-1), f1(y[i]-4), f1(xm+1), f1(y[i]+4), f1(xm+5), f1(y[i]-4))
			} else {
				fmt.Fprintf(&d, "M%s %sH%s", f1(xp), f1(y[i]), f1(xn))
			}
		}
		if ch := nd.Children; len(ch) > 1 {
			fmt.Fprintf(&d, "M%s %sV%s", f1(xOf(i)), f1(y[ch[0]]), f1(y[ch[len(ch)-1]]))
		}
		if d.Len() > 0 {
			fmt.Fprintf(&b, `<path stroke="%s" d="%s"/>`+"\n", stroke(i), d.String())
		}
	}
	b.WriteString("</g>\n")

	// leaves and folded clades, and their names
	for r := range n {
		i := lay.Order[r]
		ids := m.rowIDs(r, r)
		x, yy := xOf(i), y[i]
		textX := x + 7
		if m.foldedRow(r) {
			xr := x0 + lay.ReachOf(i)*sx
			fill := "#C9CED6"
			if g := m.sharedHL(ids); g >= 0 {
				fill = hlLight[g]
			} else if p := &m.paint; p.col >= 0 {
				if s := p.shared(ids); s >= 0 {
					fill = p.hex(s)
				}
			}
			h := svgRowH * 0.38
			fmt.Fprintf(&b, `<path fill="%s" fill-opacity="0.75" stroke="%s" d="M%s %sL%s %sL%s %sZ"/>`+"\n",
				fill, fill, f1(x), f1(yy), f1(max(xr, x+6)), f1(yy-h), f1(max(xr, x+6)), f1(yy+h))
			textX = max(xr, x+6) + 6
		} else {
			b.WriteString(m.svgMarker(ids[0], x, yy) + "\n")
		}
		label := m.svgLabel(r)
		if len([]rune(label)) > longest {
			label = midTrunc(label, longest)
		}
		if m.anyMatch(ids) {
			fmt.Fprintf(&b, `<rect x="%s" y="%s" width="%s" height="%s" fill="#F5B83D" fill-opacity="0.45"/>`+"\n",
				f1(textX-1), f1(yy-svgRowH/2+2), f1(float64(len([]rune(label)))*svgCharW+2), f1(svgRowH-4))
		}
		weight := ""
		if k := m.countSel(ids); k == len(ids) {
			weight = ` font-weight="bold" text-decoration="underline"`
		}
		fill := "#1F2328"
		if len(ids) == 1 && m.join != nil && m.join.Row[ids[0]] < 0 {
			fill = "#6B7280"
		}
		fmt.Fprintf(&b, `<text x="%s" y="%s" fill="%s"%s>%s</text>`+"\n", f1(textX), f1(yy+svgFont*0.35), fill, weight, esc(label))
	}

	// the table
	if m.cols != nil {
		b.WriteString(`<g fill="#1F2328">` + "\n")
		for _, c := range cols {
			name := midTrunc(m.cols[c.c].name, m.cols[c.c].w)
			tx, anchor := c.x+6, ""
			if c.right {
				tx, anchor = c.x+c.w-8, ` text-anchor="end"`
			}
			fmt.Fprintf(&b, `<text x="%s" y="%s" font-weight="bold" fill="#4B5563"%s>%s</text>`+"\n", f1(tx), f1(top-5), anchor, esc(name))
		}
		fmt.Fprintf(&b, `<path stroke="#B4BBC8" d="M%s %sH%s"/>`+"\n", f1(tableX), f1(top-0.5), f1(tableEnd))
		for r := range n {
			ids := m.rowIDs(r, r)
			yy := top + float64(r)*svgRowH + svgRowH/2 + svgFont*0.35
			row := m.row(ids[0])
			for _, c := range cols {
				var v, fill string
				swatch := ""
				switch {
				case len(ids) > 1 && c.c == 0:
					v = "▸ " + strconv.Itoa(len(ids))
				case len(ids) > 1:
					v, fill = ansi.Strip(m.summary(ids, c.c, m.cols[c.c].w)), "#6B7280"
					if s := m.paint.shared(ids); c.c == m.paint.col && s >= 0 && m.paint.slot != nil {
						swatch = m.paint.hex(s)
						fill = ""
					}
				case c.c == 0:
					v = m.names[ids[0]]
					if row == nil {
						fill = "#6B7280"
					}
				case row == nil:
					v, fill = "–", "#9AA0A6"
				default:
					v = row[c.c]
					if c.c == m.paint.col && m.paint.slot[ids[0]] >= 0 {
						swatch = m.paint.hex(m.paint.slot[ids[0]])
					}
				}
				v = midTrunc(v, m.cols[c.c].w)
				tx, anchor := c.x+6, ""
				if c.c == m.paint.col {
					if swatch != "" {
						fmt.Fprintf(&b, `<rect x="%s" y="%s" width="8" height="8" rx="1.5" fill="%s"/>`+"\n", f1(c.x+6), f1(yy-7.5), swatch)
					}
					tx += 12
				}
				if c.right {
					tx, anchor = c.x+c.w-8, ` text-anchor="end"`
				}
				attr := anchor
				if fill != "" {
					attr += ` fill="` + fill + `"`
				}
				if v != "" {
					fmt.Fprintf(&b, `<text x="%s" y="%s"%s>%s</text>`+"\n", f1(tx), f1(yy), attr, esc(v))
				}
			}
		}
		b.WriteString("</g>\n")
	}

	// the scale
	sy := bottom + 20
	switch {
	case lay.Cladogram:
		fmt.Fprintf(&b, `<text x="%s" y="%s" fill="#6B7280">no branch lengths: drawn by topology</text>`+"\n", f1(x0), f1(sy+4))
	case sx > 0:
		step := niceStep(lay.DrawMax / 5)
		w := step * sx
		fmt.Fprintf(&b, `<path fill="none" stroke="#3D4450" stroke-width="1.2" d="M%s %sH%sM%s %sV%sM%s %sV%s"/>`+"\n",
			f1(x0), f1(sy), f1(x0+w), f1(x0), f1(sy-3), f1(sy+3), f1(x0+w), f1(sy-3), f1(sy+3))
		note := num(step)
		if lay.Cap > 0 {
			note += " · long branches cut short (//) to " + num(lay.Cap)
		}
		fmt.Fprintf(&b, `<text x="%s" y="%s" fill="#3D4450">%s</text>`+"\n", f1(x0+w+6), f1(sy+4), esc(note))
	}

	// the legend
	ly := top + svgRowH/2
	for _, l := range legend {
		switch l.kind {
		case "head":
			fmt.Fprintf(&b, `<text x="%s" y="%s" font-weight="bold" fill="#1F2328">%s</text>`+"\n", f1(legendX), f1(ly+svgFont*0.35), esc(l.text))
		case "dot", "ring", "diamond":
			b.WriteString(svgShape(l.kind, l.colour, legendX+4, ly) + "\n")
			fmt.Fprintf(&b, `<text x="%s" y="%s" fill="#1F2328">%s</text>`+"\n", f1(legendX+14), f1(ly+svgFont*0.35), esc(l.text))
		case "text":
			fmt.Fprintf(&b, `<text x="%s" y="%s" fill="#6B7280">%s</text>`+"\n", f1(legendX+14), f1(ly+svgFont*0.35), esc(l.text))
		}
		ly += svgRowH
	}
	b.WriteString("</svg>\n")
	return b.String()
}

// svgLabel is the text after a row's marker: the leaf's name, or a folded
// clade's size and label.
func (m Model) svgLabel(r int) string {
	ids := m.rowIDs(r, r)
	if !m.foldedRow(r) {
		return m.names[ids[0]]
	}
	s := plural(len(ids), "leaf", "leaves")
	if name := m.t.Nodes[m.lay.Order[r]].Name; name != "" {
		s += " · " + name
	}
	return s
}

// svgTitle is the drawing's title: the file, the leaves, and how the tree
// is drawn differently from it.
func (m Model) svgTitle() string {
	parts := []string{}
	if m.o.Source != "" {
		parts = append(parts, m.o.Source)
	}
	if m.filter != "" {
		parts = append(parts, fmt.Sprintf("%d of %s", len(m.ids), plural(len(m.names), "leaf", "leaves")), "filter "+m.filter)
	} else {
		parts = append(parts, plural(len(m.names), "leaf", "leaves"))
	}
	if m.rerooted {
		parts = append(parts, "re-rooted")
	}
	if m.ladder > 0 {
		parts = append(parts, "ladderized")
	}
	if k := len(m.folded); k > 0 {
		parts = append(parts, plural(k, "clade", "clades")+" folded")
	}
	return strings.Join(parts, " · ")
}

// svgMarker is a leaf's marker: ◆ in its highlight's colour, ○ without
// metadata, ● in the colour of its value, or plain ●.
func (m Model) svgMarker(id int, x, y float64) string {
	switch {
	case m.hl[id] >= 0:
		return svgShape("diamond", hlLight[m.hl[id]], x, y)
	case m.join != nil && m.join.Row[id] < 0:
		return svgShape("ring", "#8B93A7", x, y)
	case m.paint.col >= 0:
		return svgShape("dot", m.paint.hex(m.paint.slot[id]), x, y)
	}
	return svgShape("dot", "#3D4450", x, y)
}

func svgShape(kind, fill string, x, y float64) string {
	switch kind {
	case "diamond":
		return fmt.Sprintf(`<path fill="%s" d="M%s %sL%s %sL%s %sL%s %sZ"/>`, fill, f1(x), f1(y-4.5), f1(x+4.5), f1(y), f1(x), f1(y+4.5), f1(x-4.5), f1(y))
	case "ring":
		return fmt.Sprintf(`<circle cx="%s" cy="%s" r="3" fill="#FFFFFF" stroke="%s" stroke-width="1.2"/>`, f1(x), f1(y), fill)
	}
	return fmt.Sprintf(`<circle cx="%s" cy="%s" r="3.2" fill="%s"/>`, f1(x), f1(y), fill)
}

// legendItem is a line of the SVG's legend.
type legendItem struct {
	kind   string // head, dot, ring, diamond, text or "" for a gap
	colour string
	text   string
}

// svgLegend is the legend as the screen has it, for the drawing: the
// colours and how many of the leaves shown have each, then the highlights.
func (m Model) svgLegend() []legendItem {
	var out []legendItem
	p := &m.paint
	counts := map[int]int{}
	if p.col >= 0 {
		for _, id := range m.ids {
			counts[p.slot[id]]++
		}
		out = append(out, legendItem{kind: "head", text: m.cols[p.col].name})
		if p.grad {
			for b := range gradBins {
				lo, hi := b*gradLevels/gradBins, (b+1)*gradLevels/gradBins-1
				if p.hi == p.lo && b > 0 {
					break
				}
				k := 0
				for s := lo; s <= hi; s++ {
					k += counts[s]
				}
				label := m.gradLabel(p.lo + (p.hi-p.lo)*float64(lo)/gradLevels)
				out = append(out, legendItem{"dot", p.hex((lo + hi) / 2), fmt.Sprintf("%s  %d", label, k)})
			}
			if p.hi > p.lo {
				out = append(out, legendItem{kind: "text", text: "to " + m.gradLabel(p.hi)})
			}
		} else {
			for i, v := range p.cats {
				if i == other && len(p.cats) > maxCats {
					out = append(out, legendItem{"dot", p.hex(other), fmt.Sprintf("%d others  %d", len(p.cats)-other, counts[other])})
					break
				}
				if counts[i] > 0 {
					out = append(out, legendItem{"dot", p.hex(i), fmt.Sprintf("%s  %d", v, counts[i])})
				}
			}
		}
		if k := counts[noValue]; k > 0 {
			out = append(out, legendItem{"dot", p.hex(noValue), fmt.Sprintf("no value  %d", k)})
		}
		if k := counts[noRow]; k > 0 {
			out = append(out, legendItem{"ring", "#8B93A7", fmt.Sprintf("no metadata  %d", k)})
		}
	}
	first := true
	for g, label := range m.groups {
		k := 0
		for _, id := range m.ids {
			if m.hl[id] == g {
				k++
			}
		}
		if k == 0 {
			continue
		}
		if first {
			if len(out) > 0 {
				out = append(out, legendItem{})
			}
			out = append(out, legendItem{kind: "head", text: "highlights"})
			first = false
		}
		out = append(out, legendItem{"diamond", hlLight[g], fmt.Sprintf("%s  %d", label, k)})
	}
	return out
}

// hex is a slot's colour on white: Tableau's 10 (and two more) for
// categories, viridis for a gradient, grey for no value and the rest.
func (p *paint) hex(s int) string {
	switch {
	case s < 0:
		return "#9AA0A6"
	case p.grad:
		return hexOf(ramp(viridis, 0.85*float64(s)/float64(gradLevels-1)))
	case s == other && len(p.cats) > maxCats:
		return "#9AA0A6"
	}
	return catHex[s]
}

func hexOf(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02X%02X%02X", r>>8, g>>8, b>>8)
}

func f1(v float64) string { return strconv.FormatFloat(v, 'f', 1, 64) }

func esc(s string) string { return html.EscapeString(s) }
