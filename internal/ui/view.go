package ui

import (
	"fmt"

	"github.com/dfornika/phylo-tui/internal/query"
	"github.com/dfornika/phylo-tui/internal/tree"
)

// showAll draws the whole tree.
func (m *Model) showAll() {
	m.filter = ""
	leaf := make([]int, len(m.names))
	for i := range leaf {
		leaf[i] = i
	}
	m.setView(m.full, m.fullLay, leaf)
}

// setView makes t, laid out as lay, the drawn tree, with leaf mapping its
// rows to ids. The cursor stays on the same leaf when it is still drawn,
// and otherwise moves to the nearest one that is.
func (m *Model) setView(t *tree.Tree, lay *tree.Layout, leaf []int) {
	at := -1
	if m.leaf != nil {
		at = m.leaf[max(0, min(len(m.leaf)-1, m.cursor))]
	}
	m.t, m.lay, m.leaf = t, lay, leaf
	m.gen++
	m.pos, m.size = make([]int, len(t.Nodes)), make([]int, len(t.Nodes))
	pre := t.Preorder()
	for k, i := range pre {
		m.pos[i] = k
	}
	for k := len(pre) - 1; k >= 0; k-- {
		i := pre[k]
		m.size[i]++
		if p := t.Nodes[i].Parent; p >= 0 {
			m.size[p] += m.size[i]
		}
	}
	m.cursor, m.up = 0, 0
	for r, id := range leaf {
		if id >= at {
			m.cursor = r
			break
		}
		m.cursor = r
	}
	m.recount()
	m.paint.clades(m)
}

// inClade: node d is in the clade of node c (or is c).
func (m Model) inClade(d, c int) bool {
	return d >= 0 && m.pos[d] >= m.pos[c] && m.pos[d] < m.pos[c]+m.size[c]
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
	p, orig := m.full.Prune(func(node int) bool {
		id := m.fullLay.Row[node]
		return q.Match(m.low[id], m.lowRow(id))
	})
	if p == nil {
		return fmt.Errorf("no leaf matches %s", s)
	}
	lay := tree.NewLayout(p)
	leaf := make([]int, len(lay.Order))
	for r, n := range lay.Order {
		leaf[r] = m.fullLay.Row[orig[n]]
	}
	m.setView(p, lay, leaf)
	m.filter = s
	return nil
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
