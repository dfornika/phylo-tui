package ui

import (
	"fmt"

	"github.com/dfornika/phylo-tui/internal/query"
	"github.com/dfornika/phylo-tui/internal/tree"
)

// The drawn tree is made in steps: the tree as read is re-rooted and
// ladderized (full), cut down by the filter, and has its folded clades
// drawn as one row each. Leaves keep their ids through all of it.

// span is the leaves a view row stands for: ids[lo:hi]. A leaf's row has
// one; a folded clade's row has all of the clade's.
type span struct{ lo, hi int }

// showAll draws the whole tree.
func (m *Model) showAll() {
	m.filter, m.fq = "", nil
	m.rebuild(-1)
}

// setFilter draws only the leaves the query matches; "" draws them all.
func (m *Model) setFilter(s string) error {
	q, err := query.Parse(s, m.colNames)
	if err != nil {
		return err
	}
	if q == nil {
		m.showAll()
		return nil
	}
	if p, _ := m.full.Prune(func(node int) bool { return m.leafMatches(q, node) }); p == nil {
		return fmt.Errorf("no leaf matches %s", s)
	}
	m.filter, m.fq = s, q
	m.rebuild(-1)
	return nil
}

func (m Model) leafMatches(q *query.Query, node int) bool {
	id := m.idOf[node]
	return q.Match(m.low[id], m.lowRow(id))
}

// rebuild makes the drawn tree from full, the filter and the folded
// clades. The cursor stays on its leaf, or on keep (a node of full) when
// keep >= 0 and it is drawn.
func (m *Model) rebuild(keep int) {
	at := -1 // the id under the cursor
	if m.leaf != nil && len(m.leaf) > 0 {
		at = m.leaf[max(0, min(len(m.leaf)-1, m.cursor))]
		if keep < 0 && m.up > 0 {
			keep = m.fullOf[m.cursorNode()]
		}
	}

	// the filter
	t1, o1 := m.full, []int(nil)
	if m.fq != nil {
		t1, o1 = m.full.Prune(func(node int) bool { return m.leafMatches(m.fq, node) })
	}
	of1 := func(n int) int {
		if o1 == nil {
			return n
		}
		return o1[n]
	}
	// the folds
	// a node of t1 is folded when its node in full is, or one of the nodes
	// the filter took out between it and the node above it
	t2, o2 := t1.Collapse(func(n int) bool {
		stop := -1
		if p := t1.Nodes[n].Parent; p >= 0 {
			stop = of1(p)
		}
		for f := of1(n); f >= 0 && f != stop; f = m.full.Nodes[f].Parent {
			if m.folded[f] {
				return true
			}
		}
		return false
	})
	of2 := func(n int) int {
		if o2 == nil {
			return n
		}
		return o2[n]
	}
	lay := tree.NewLayout(t2)
	cut := 0.0
	if m.cut {
		cut = t1.LongBranches()
	}
	lay.Cut(t2, cut)

	// leaves under each node of t1, and how deep the drawing of each goes
	count := t1.LeafCounts()
	m.fullOf = make([]int, len(t2.Nodes))
	for i := range t2.Nodes {
		m.fullOf[i] = of1(of2(i))
	}
	m.ids = make([]int, 0, len(m.names))
	pre1 := t1.Preorder()
	for _, n := range pre1 {
		if t1.IsLeaf(n) {
			m.ids = append(m.ids, m.idOf[of1(n)])
		}
	}
	if o2 != nil {
		reach := reaches(t1, pre1, cut, lay.Cladogram)
		for _, n := range lay.Order {
			if c := of2(n); !t1.IsLeaf(c) {
				// in drawn depth: as far below n as the clade's deepest leaf
				lay.SetReach(n, lay.DrawDepth(n)+reach[c])
			}
		}
	}
	m.rows = make([]span, len(lay.Order))
	m.leaf = make([]int, len(lay.Order))
	m.rowOf = make([]int, len(m.names))
	for i := range m.rowOf {
		m.rowOf[i] = -1
	}
	k := 0
	for r, n := range lay.Order {
		c := count[of2(n)]
		m.rows[r] = span{k, k + c}
		m.leaf[r] = m.ids[k]
		for _, id := range m.ids[k : k+c] {
			m.rowOf[id] = r
		}
		k += c
	}

	m.t, m.lay = t2, lay
	m.gen++
	m.pos, m.size = make([]int, len(t2.Nodes)), make([]int, len(t2.Nodes))
	pre := t2.Preorder()
	for k, i := range pre {
		m.pos[i] = k
	}
	for k := len(pre) - 1; k >= 0; k-- {
		i := pre[k]
		m.size[i]++
		if p := t2.Nodes[i].Parent; p >= 0 {
			m.size[p] += m.size[i]
		}
	}

	// the cursor
	m.up = 0
	placed := false
	if keep >= 0 {
		for i, f := range m.fullOf {
			if f == keep {
				m.cursorTo(i)
				placed = true
				break
			}
		}
	}
	if !placed && at >= 0 && m.rowOf[at] >= 0 {
		m.cursor = m.rowOf[at]
	}
	m.cursor = max(0, min(len(m.leaf)-1, m.cursor))
	m.recount()
	m.paint.clades(m)
}

// reaches is, per node of t, how much deeper than it its deepest leaf is
// drawn, with branches cut to cut (0: not cut).
func reaches(t *tree.Tree, pre []int, cut float64, cladogram bool) []float64 {
	r := make([]float64, len(t.Nodes))
	for k := len(pre) - 1; k >= 0; k-- {
		i := pre[k]
		p := t.Nodes[i].Parent
		if p < 0 {
			continue
		}
		step := max(0, t.Nodes[i].Length)
		if cladogram {
			step = 1
		}
		if cut > 0 {
			step = min(step, cut)
		}
		r[p] = max(r[p], r[i]+step)
	}
	return r
}

// inClade: node d is in the clade of node c (or is c).
func (m Model) inClade(d, c int) bool {
	return d >= 0 && m.pos[d] >= m.pos[c] && m.pos[d] < m.pos[c]+m.size[c]
}

// lowRow is leaf id's metadata in lower case, or nil.
func (m Model) lowRow(id int) []string {
	if m.join == nil || m.join.Row[id] < 0 {
		return nil
	}
	return m.lowRows[m.join.Row[id]]
}

// row is leaf id's metadata, or nil.
func (m Model) row(id int) []string {
	if m.join == nil || m.join.Row[id] < 0 {
		return nil
	}
	return m.o.Table.Rows[m.join.Row[id]]
}

// cladeRows are the view rows of the leaves under node n.
func (m Model) cladeRows(n int) (lo, hi int) { return m.lay.Lo[n], m.lay.Hi[n] }

// rowIDs are the leaves view rows lo to hi stand for.
func (m Model) rowIDs(lo, hi int) []int { return m.ids[m.rows[lo].lo:m.rows[hi].hi] }

// cladeIDs are the leaves under drawn node n, folded ones too.
func (m Model) cladeIDs(n int) []int { return m.rowIDs(m.cladeRows(n)) }

// folded: view row r is a folded clade.
func (m Model) foldedRow(r int) bool { return !m.full.IsLeaf(m.fullOf[m.lay.Order[r]]) }

// cursorIDs are the leaves under the cursor: its clade's, its row's or, in
// the overview, its line's.
func (m Model) cursorIDs() []int {
	if m.up > 0 {
		return m.cladeIDs(m.cursorNode())
	}
	lo, hi := m.lineRows(m.cursor)
	return m.rowIDs(lo, hi)
}
