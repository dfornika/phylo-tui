package ui

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/dfornika/phylo-tui/internal/meta"
)

// kind is how a column's values are coloured.
type kind int

const (
	categories kind = iota
	numbers
	dates
)

// columnKind: numbers when every value is one, dates when every value is a
// date, else categories.
func columnKind(t *meta.Table, c int) kind {
	if c == 0 {
		return categories
	}
	if t.Numeric[c] {
		return numbers
	}
	any := false
	for _, row := range t.Rows {
		if row[c] == "" {
			continue
		}
		any = true
		if _, ok := parseDate(row[c]); !ok {
			return categories
		}
	}
	if any {
		return dates
	}
	return categories
}

var dateForms = []string{time.DateOnly, "2006/01/02", "2006-01", "2006/01", time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02 15:04"}

// parseDate reads an ISO-like date: 2026-03-01, 2026/03/01, 2026-03, or a
// date and time.
func parseDate(s string) (time.Time, bool) {
	for _, f := range dateForms {
		if t, err := time.Parse(f, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// paint is how the leaves are coloured.
type paint struct {
	col      int  // the column, or -1 for none
	grad     bool // a gradient (numbers or dates), else categories
	asCats   map[int]bool
	branches bool // colour branches of clades that are all one colour

	slot []int // per id: a category or gradient level; noValue or noRow
	cats []string
	lo   float64 // gradient range
	hi   float64
	date bool

	uni []int // per view node: the slot all its leaves share, or -1
	gen int   // counts changes
}

const (
	noValue = -1 // the row has no value in the column
	noRow   = -2 // the leaf has no metadata row
	other   = maxCats - 1
)

// colourBy colours the leaves by column c (-1: none). With cats, a column
// of numbers or dates is coloured as categories.
func (m *Model) colourBy(c int, cats bool) {
	p := &m.paint
	if p.asCats == nil {
		p.asCats = map[int]bool{}
	}
	p.col, p.slot, p.cats, p.grad = c, nil, nil, false
	p.gen++
	if c < 0 {
		p.uni = nil
		return
	}
	if cats {
		p.asCats[c] = !p.asCats[c]
	}
	n := len(m.names)
	p.slot = make([]int, n)
	k := m.cols[c].kind
	p.grad = k != categories && !p.asCats[c]
	p.date = k == dates
	if p.grad {
		vals := make([]float64, n)
		p.lo, p.hi = math.Inf(1), math.Inf(-1)
		for id := range n {
			row := m.row(id)
			p.slot[id] = noRow
			if row == nil {
				continue
			}
			p.slot[id] = noValue
			v, ok := value(row[c], p.date)
			if !ok {
				continue
			}
			vals[id] = v
			p.slot[id] = 0
			p.lo, p.hi = min(p.lo, v), max(p.hi, v)
		}
		for id := range n {
			if p.slot[id] == 0 {
				t := 0.0
				if p.hi > p.lo {
					t = (vals[id] - p.lo) / (p.hi - p.lo)
				}
				p.slot[id] = min(gradLevels-1, int(t*gradLevels))
			}
		}
	} else {
		count := map[string]int{}
		for id := range n {
			if row := m.row(id); row != nil && row[c] != "" {
				count[row[c]]++
			}
		}
		for v := range count {
			p.cats = append(p.cats, v)
		}
		sort.Slice(p.cats, func(i, j int) bool {
			a, b := p.cats[i], p.cats[j]
			if count[a] != count[b] {
				return count[a] > count[b]
			}
			return a < b
		})
		index := map[string]int{}
		for i, v := range p.cats {
			index[v] = min(i, other)
		}
		for id := range n {
			row := m.row(id)
			switch {
			case row == nil:
				p.slot[id] = noRow
			case row[c] == "":
				p.slot[id] = noValue
			default:
				p.slot[id] = index[row[c]]
			}
		}
	}
	p.clades(m)
}

// value is a cell as a number, or a date as days since 1970.
func value(s string, date bool) (float64, bool) {
	if date {
		t, ok := parseDate(s)
		return float64(t.Unix()) / 86400, ok
	}
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil
}

// clades works out, for each drawn node, the colour all its leaves share.
func (p *paint) clades(m *Model) {
	if p.col < 0 || p.slot == nil {
		p.uni = nil
		return
	}
	t := m.t
	p.uni = make([]int, len(t.Nodes))
	pre := t.Preorder()
	for k := len(pre) - 1; k >= 0; k-- {
		i := pre[k]
		if t.IsLeaf(i) {
			p.uni[i] = p.shared(m.rowIDs(m.lay.Row[i], m.lay.Row[i]))
			continue
		}
		u := p.uni[t.Nodes[i].Children[0]]
		for _, c := range t.Nodes[i].Children[1:] {
			if p.uni[c] != u {
				u = -1
				break
			}
		}
		p.uni[i] = u
	}
}

// shared is the colour slot all these leaves have, or -1.
func (p *paint) shared(ids []int) int {
	s := -1
	for k, id := range ids {
		v := p.slot[id]
		if v < 0 || (v == other && !p.grad && len(p.cats) > maxCats) {
			return -1
		}
		if k > 0 && v != s {
			return -1
		}
		s = v
	}
	return s
}

// slotStyle is the style of a slot.
func (p *paint) slotStyle(s int) lipgloss.Style {
	switch {
	case s < 0:
		return dim
	case p.grad:
		return gradSty[s]
	case s == other && len(p.cats) > maxCats:
		return dim
	}
	return catSty[s]
}

// symbol is a slot's marker when the terminal has no colours: a digit or
// letter the legend explains.
func (p *paint) symbol(s int) string {
	switch {
	case s < 0:
		return "·"
	case p.grad:
		return strconv.Itoa(1 + s*gradBins/gradLevels)
	case s == other && len(p.cats) > maxCats:
		return "+"
	}
	return string("123456789abc"[s])
}

// hlSymbol is a highlight group's marker without colours.
func hlSymbol(g int) string { return string("ABCDEFGH"[g]) }

// legendLine is a line of the legend, and the leaves a click on it selects.
type legendLine struct {
	text string
	ids  func(id int) bool
}

// legendKey is what the legend depends on.
type legendKey struct {
	gen, paint, hl, theme int
	bare                  bool
}

// cache keeps what costs a pass over every leaf, for the frames that
// don't change it. Copies of a Model share it.
type cache struct {
	legendKey legendKey
	legend    []legendLine
	legendW   int
	labelGen  int
	longest   int
	sumKey    string         // what the summary rows below depend on
	sums      map[int]string // summary rows by their first leaf's place in ids
}

// legendLines is the legend: the colours, then the highlights.
func (m Model) legendLines() []legendLine {
	k := legendKey{m.gen, m.paint.gen, m.hlGen, themeGen, m.bare}
	if m.c.legend == nil || m.c.legendKey != k {
		m.c.legend, m.c.legendKey = m.makeLegend(), k
		m.c.legendW = 0
		for _, l := range m.c.legend {
			m.c.legendW = max(m.c.legendW, lipgloss.Width(l.text))
		}
	}
	return m.c.legend
}

func (m Model) makeLegend() []legendLine {
	out := []legendLine{} // not nil, so an empty legend is cached too
	p := &m.paint
	counts := map[int]int{}
	if p.col >= 0 {
		for _, id := range m.ids {
			counts[p.slot[id]]++
		}
	}
	mark := func(s int) string {
		if m.bare {
			return p.symbol(s)
		}
		return p.slotStyle(s).Render("●")
	}
	if p.col >= 0 {
		out = append(out, legendLine{text: bold.Render(m.cols[p.col].name)})
		if p.grad {
			// a scale: each line is where a step of colour starts
			for b := range gradBins {
				lo, hi := b*gradLevels/gradBins, (b+1)*gradLevels/gradBins-1
				n := 0
				for s := lo; s <= hi; s++ {
					n += counts[s]
				}
				label := m.gradLabel(p.lo + (p.hi-p.lo)*float64(lo)/gradLevels)
				if p.hi == p.lo && b > 0 {
					break
				}
				out = append(out, legendLine{text: mark((lo+hi)/2) + " " + label + count(n), ids: func(id int) bool {
					s := p.slot[id]
					return s >= lo && s <= hi
				}})
			}
			if p.hi > p.lo {
				out = append(out, legendLine{text: dim.Render("  to ") + m.gradLabel(p.hi)})
			}
		} else {
			for i, v := range p.cats {
				if i == other && len(p.cats) > maxCats {
					out = append(out, legendLine{text: mark(other) + " " + fmt.Sprintf("%d others", len(p.cats)-other) + count(counts[other]), ids: func(id int) bool { return p.slot[id] == other }})
					break
				}
				s := i
				if counts[s] == 0 { // none of the leaves shown
					continue
				}
				out = append(out, legendLine{text: mark(s) + " " + v + count(counts[s]), ids: func(id int) bool { return p.slot[id] == s }})
			}
		}
		if n := counts[noValue]; n > 0 {
			out = append(out, legendLine{text: mark(noValue) + " " + dim.Render("no value") + count(n), ids: func(id int) bool { return p.slot[id] == noValue }})
		}
		if n := counts[noRow]; n > 0 {
			out = append(out, legendLine{text: dim.Render("○ no metadata") + count(n), ids: func(id int) bool { return p.slot[id] == noRow }})
		}
	}
	first := true
	for g, label := range m.groups {
		n := 0
		for _, id := range m.ids {
			if m.hl[id] == g {
				n++
			}
		}
		if n == 0 {
			continue
		}
		if first {
			if len(out) > 0 {
				out = append(out, legendLine{})
			}
			out = append(out, legendLine{text: bold.Render("highlights")})
			first = false
		}
		sym := hlSty[g].Render("◆")
		if m.bare {
			sym = hlSymbol(g)
		}
		g := g
		out = append(out, legendLine{text: sym + " " + label + count(n), ids: func(id int) bool { return m.hl[id] == g }})
	}
	return out
}

func count(n int) string { return dim.Render(fmt.Sprintf(" %d", n)) }

// gradLabel is a gradient value as the column shows it.
func (m Model) gradLabel(v float64) string {
	if m.paint.date {
		return time.Unix(int64(math.Round(v*86400)), 0).UTC().Format(time.DateOnly)
	}
	return num(v)
}

// legendW is the legend's width, or 0 when it is closed or empty.
func (m Model) legendW() int {
	if !m.legend || m.width < 60 {
		return 0
	}
	m.legendLines()
	w := m.c.legendW
	if w == 0 {
		return 0
	}
	return min(w, max(14, m.width/4))
}

// legendClick selects the leaves of the legend line at body line i, and
// says how many.
func (m *Model) legendClick(i int) {
	lines := m.legendLines()
	if i < 0 || i >= len(lines) || lines[i].ids == nil {
		return
	}
	clear(m.sel)
	n := 0
	for _, id := range m.ids {
		if lines[i].ids(id) {
			m.sel[id] = true
			n++
		}
	}
	m.message = fmt.Sprintf("selected %s", plural(n, "leaf", "leaves"))
}

// colourSummary is a column's values in a few words, for the picker.
func (m Model) colourSummary(c int) string {
	t := m.o.Table
	seen := map[string]bool{}
	for _, row := range t.Rows {
		if row[c] != "" {
			seen[row[c]] = true
		}
	}
	switch k := m.cols[c].kind; {
	case k != categories && !m.paint.asCats[c]:
		what := "numbers"
		if k == dates {
			what = "dates"
		}
		return what + ", as a gradient"
	case len(seen) > maxCats:
		return fmt.Sprintf("%d values (the %d commonest get colours)", len(seen), other)
	}
	return plural(len(seen), "value", "values")
}
