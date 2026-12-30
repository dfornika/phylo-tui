package ui

import (
	"fmt"
)

// reshape makes full from rooted and the ladder setting. Ladderizing keeps
// node indices, so ids and folds carry over.
func (m *Model) reshape() {
	switch m.ladder {
	case 1:
		m.full = m.rooted.Ladderize(true)
	case 2:
		m.full = m.rooted.Ladderize(false)
	default:
		m.full = m.rooted
	}
}

// reroot roots rooted on the branch above node at (of rooted), d from it.
// Ids and folds are carried over to the new tree's nodes. It gives the new
// node for at, or -1 when nothing changed.
func (m *Model) reroot(at int, d float64) int {
	t, orig := m.rooted.Reroot(at, d)
	if t == nil {
		return -1
	}
	idOf := make([]int, len(t.Nodes))
	folded := map[int]bool{}
	newAt := -1
	for i, o := range orig {
		idOf[i] = -1
		if o < 0 {
			continue
		}
		if t.IsLeaf(i) {
			idOf[i] = m.idOf[o]
		} else if m.folded[o] {
			folded[i] = true
		}
		if o == at {
			newAt = i
		}
	}
	m.rooted, m.idOf, m.folded, m.rerooted = t, idOf, folded, true
	return newAt
}

// rerootHere roots the tree on the middle of the branch above the cursor's
// node, as phylo does.
func (m *Model) rerootHere() {
	n := m.fullOf[m.cursorNode()]
	if m.full.Nodes[n].Parent < 0 {
		m.message = "the cursor is on the root: move it to a branch to root on (← goes up)"
		return
	}
	what := m.whatAt(m.cursorNode())
	at := m.reroot(n, max(0, m.full.Nodes[n].Length)/2)
	m.reshape()
	m.rebuild(at)
	m.message = "rooted on the branch above " + what + " (T puts the root back)"
}

// whatAt is a drawn node in a few words, for messages.
func (m Model) whatAt(n int) string {
	if m.t.IsLeaf(n) && !m.foldedRow(m.lay.Row[n]) {
		return m.names[m.leaf[m.lay.Row[n]]]
	}
	return "a clade of " + plural(len(m.cladeIDs(n)), "leaf", "leaves")
}

// midpoint roots the tree halfway along its longest path between leaves.
func (m *Model) midpoint() {
	at, d, ok := m.rooted.Midpoint()
	if !ok {
		m.message = "midpoint rooting needs branch lengths"
		return
	}
	m.reroot(at, d)
	m.reshape()
	m.rebuild(-1)
	m.message = "rooted at the midpoint (T puts the root back)"
}

// asRead puts the tree back as the file has it: its root and order.
func (m *Model) asRead() {
	if !m.rerooted && m.ladder == 0 {
		m.message = "the tree is as the file has it"
		return
	}
	// folds only carry over where the nodes are the same
	if m.rerooted {
		m.idOf = make([]int, len(m.base.Nodes))
		for i := range m.idOf {
			m.idOf[i] = -1
		}
		for id, l := range m.base.Leaves() {
			m.idOf[l] = id
		}
		m.folded = map[int]bool{}
	}
	m.rooted, m.rerooted, m.ladder = m.base, false, 0
	m.reshape()
	m.rebuild(-1)
	m.message = "the tree as the file has it: its root and order"
}

// nextLadder goes from file order to big clades on top, to big clades at
// the bottom, and back.
func (m *Model) nextLadder() {
	m.ladder = (m.ladder + 1) % 3
	m.reshape()
	m.rebuild(-1)
	m.message = [...]string{"children in the file's order", "ladderized: bigger clades on top (L again flips it)", "ladderized: bigger clades at the bottom (L again for the file's order)"}[m.ladder]
}

// fold folds the clade under the cursor into one row, or opens it when the
// cursor is on a folded row. On a leaf it folds the clade just above.
func (m *Model) fold() {
	cur := m.cursorNode()
	n := m.fullOf[cur]
	if m.up == 0 && m.foldedRow(m.cursor) {
		// the folded node may be one the filter merged into this one
		stop := -1
		if p := m.t.Nodes[cur].Parent; p >= 0 {
			stop = m.fullOf[p]
		}
		for f := n; f >= 0 && f != stop; f = m.full.Nodes[f].Parent {
			delete(m.folded, f)
		}
		m.rebuild(n)
		m.message = fmt.Sprintf("opened a clade of %s", plural(m.full.LeafCount(n), "leaf", "leaves"))
		return
	}
	if m.up == 0 { // on a leaf: the clade above it
		cur = m.t.Nodes[cur].Parent
		if cur < 0 {
			return
		}
		n = m.fullOf[cur]
	}
	if m.full.Nodes[n].Parent < 0 {
		m.message = "that is the whole tree: move the cursor to a clade inside it (← goes up)"
		return
	}
	k := len(m.cladeIDs(cur))
	m.folded[n] = true
	m.rebuild(n)
	m.message = fmt.Sprintf("folded a clade of %s into one row (c opens it, E opens them all)", plural(k, "leaf", "leaves"))
}

// unfoldAll opens every folded clade.
func (m *Model) unfoldAll() {
	if len(m.folded) == 0 {
		m.message = "no clade is folded"
		return
	}
	n := len(m.folded)
	m.folded = map[int]bool{}
	m.rebuild(-1)
	m.message = fmt.Sprintf("opened %s", plural(n, "folded clade", "folded clades"))
}

// toggleCut draws long branches cut short, or at their length again.
func (m *Model) toggleCut() {
	m.cut = !m.cut
	m.rebuild(-1)
	switch {
	case !m.cut:
		m.message = "branches drawn at their length"
	case m.lay.Cap == 0:
		m.message = "no branch is much longer than the rest"
		m.cut = false
	default:
		n := 0
		for _, b := range m.lay.Broken {
			if b {
				n++
			}
		}
		m.message = fmt.Sprintf("%s longer than %s drawn cut short (═)", plural(n, "branch", "branches"), num(m.lay.Cap))
	}
}

// Vertical zoom: a leaf a line, four a line in braille, or the whole tree.

// per is the view rows a screen line shows.
func (m Model) per() int {
	switch m.vz {
	case 1:
		return 4
	case 2:
		n, h := len(m.leaf), m.bodyH()
		return max(4, 4*((n+4*h-1)/(4*h)))
	}
	return 1
}

// overview: the tree is drawn in braille, several rows a line.
func (m Model) overview() bool { return m.vz > 0 }

func (m *Model) nextVZoom() {
	at := m.lay.Row[m.cursorNode()]
	m.vz = (m.vz + 1) % 3
	if m.vz == 2 && m.per() == 4 { // the whole tree fits at four a line
		m.vz = 0
	}
	m.top = at - m.bodyH()/2*m.per()
	switch m.vz {
	case 0:
		m.message = "a leaf a line"
	default:
		m.message = fmt.Sprintf("overview: %d leaves a line (z for more)", m.per())
		if m.vz == 2 {
			m.message = fmt.Sprintf("overview: the whole tree, %d leaves a line (z for a leaf a line)", m.per())
		}
	}
}

// lineRows are the view rows on the screen line view row r is on.
func (m Model) lineRows(r int) (lo, hi int) {
	p := m.per()
	lo = r / p * p
	return lo, min(len(m.leaf), lo+p) - 1
}
