package ui

import (
	"fmt"

	"github.com/dfornika/phylo-tui/internal/query"
)

// setSearch marks the leaves the query matches; "" clears the marks.
func (m *Model) setSearch(s string) error {
	q, err := query.Parse(s, m.colNames)
	if err != nil {
		return err
	}
	m.search = s
	if q == nil {
		m.search = ""
	}
	for id := range m.match {
		m.match[id] = q.Match(m.low[id], m.lowRow(id))
	}
	m.recount()
	return nil
}

// recount counts the matches among the drawn leaves.
func (m *Model) recount() {
	m.nMatch = 0
	for _, id := range m.ids {
		if m.match[id] {
			m.nMatch++
		}
	}
}

// nextMatch moves the cursor to the next match below (d > 0) or above,
// round from the end.
func (m *Model) nextMatch(d int) {
	if m.nMatch == 0 {
		if m.search != "" {
			m.message = "no match among the leaves shown"
		}
		return
	}
	n := len(m.leaf)
	from := m.cursor
	if m.up > 0 { // from a clade, start past its edge
		lo, hi := m.cladeRows(m.cursorNode())
		from = hi
		if d < 0 {
			from = lo
		}
	}
	for k := 1; k <= n; k++ {
		r := ((from+d*k)%n + n) % n
		if m.rowMatches(r) {
			if (d > 0 && r <= from) || (d < 0 && r >= from) {
				m.message = "search went round to the other end"
			}
			m.cursor, m.up = r, 0
			return
		}
	}
}

// matchFrom puts the cursor on the first match at or after view row from,
// as the search is typed.
func (m *Model) matchFrom(from int) {
	n := len(m.leaf)
	for k := range n {
		r := (from + k) % n
		if m.rowMatches(r) {
			m.cursor, m.up = r, 0
			return
		}
	}
	m.cursor = from
}

// matchRank is which match view row r is (1 for the first), or 0.
func (m Model) matchRank(r int) int {
	if !m.rowMatches(r) {
		return 0
	}
	k := 0
	for v := 0; v <= r; v++ {
		if m.rowMatches(v) {
			k++
		}
	}
	return k
}

// rowMatches: a leaf view row r stands for matches the search.
func (m Model) rowMatches(r int) bool {
	for _, id := range m.rowIDs(r, r) {
		if m.match[id] {
			return true
		}
	}
	return false
}

// target is the leaves a selection action works on: the selected ones
// among those drawn, or, with none selected, the clade or leaf under the
// cursor.
func (m Model) target() (ids []int, what string) {
	for _, id := range m.ids {
		if m.sel[id] {
			ids = append(ids, id)
		}
	}
	if len(ids) > 0 {
		return ids, "selected"
	}
	ids = append(ids, m.cursorIDs()...)
	switch {
	case len(ids) == 1:
		return ids, "leaf"
	case m.up == 0 && m.overview():
		return ids, "line"
	}
	return ids, "clade"
}

// toggle selects the leaf or clade under the cursor, or unselects it when
// all of it is selected already.
func (m *Model) toggle() {
	ids := m.cursorIDs()
	all := true
	for _, id := range ids {
		if all = m.sel[id]; !all {
			break
		}
	}
	for _, id := range ids {
		m.sel[id] = !all
	}
	if len(ids) > 1 {
		verb := "selected"
		if all {
			verb = "unselected"
		}
		m.message = fmt.Sprintf("%s %s", verb, plural(len(ids), "leaf", "leaves"))
	}
}

// extend selects the cursor's leaf and the next one down (d > 0) or up,
// and moves there, as Shift+arrows do.
func (m *Model) extend(d int) {
	if m.up > 0 {
		lo, hi := m.cladeRows(m.cursorNode())
		for _, id := range m.rowIDs(lo, hi) {
			m.sel[id] = true
		}
		m.cursor, m.up = hi, 0
		if d < 0 {
			m.cursor = lo
		}
	}
	for _, id := range m.cursorIDs() {
		m.sel[id] = true
	}
	m.cursor = max(0, min(len(m.leaf)-1, m.cursor+d*m.per()))
	for _, id := range m.cursorIDs() {
		m.sel[id] = true
	}
}

// selectAll selects every drawn leaf, or unselects every leaf.
func (m *Model) selectAll(on bool) {
	if !on {
		clear(m.sel)
		return
	}
	for _, id := range m.ids {
		m.sel[id] = true
	}
}

// selected counts the selected leaves among those drawn, and in all.
func (m Model) selected() (shown, all int) {
	for _, id := range m.ids {
		if m.sel[id] {
			shown++
		}
	}
	for _, s := range m.sel {
		if s {
			all++
		}
	}
	return shown, all
}

// mark highlights the target leaves as a new group with this label. They
// leave any group they were in.
func (m *Model) mark(label string) {
	m.hlGen++
	ids, what := m.target()
	if len(m.groups) >= maxHighlights {
		// reuse a group nobody is in, or say no
		free := -1
		for g := range m.groups {
			if m.groupSize(g) == 0 {
				free = g
				break
			}
		}
		if free < 0 {
			m.message = fmt.Sprintf("there are %d highlights already: x or X clears some", maxHighlights)
			return
		}
		m.groups[free] = label
		for _, id := range ids {
			m.hl[id] = free
		}
	} else {
		m.groups = append(m.groups, label)
		for _, id := range ids {
			m.hl[id] = len(m.groups) - 1
		}
	}
	m.message = fmt.Sprintf("highlighted %s (%s) as %q", plural(len(ids), "leaf", "leaves"), what, label)
}

func (m Model) groupSize(g int) int {
	n := 0
	for _, h := range m.hl {
		if h == g {
			n++
		}
	}
	return n
}

// unmark takes the target leaves out of their highlights.
func (m *Model) unmark() {
	m.hlGen++
	ids, what := m.target()
	n := 0
	for _, id := range ids {
		if m.hl[id] >= 0 {
			m.hl[id] = -1
			n++
		}
	}
	m.message = fmt.Sprintf("took the highlight off %s (%s)", plural(n, "leaf", "leaves"), what)
}

// clearHighlights takes every highlight away.
func (m *Model) clearHighlights() {
	m.hlGen++
	for i := range m.hl {
		m.hl[i] = -1
	}
	m.groups = nil
	m.message = "cleared the highlights"
}
