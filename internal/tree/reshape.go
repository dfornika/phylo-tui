package tree

import (
	"math"
	"sort"
)

// LeafCounts is, per node, the number of leaves under it (1 for a leaf).
func (t *Tree) LeafCounts() []int {
	n := make([]int, len(t.Nodes))
	pre := t.Preorder()
	for k := len(pre) - 1; k >= 0; k-- {
		i := pre[k]
		if t.IsLeaf(i) {
			n[i] = 1
		}
		if p := t.Nodes[i].Parent; p >= 0 {
			n[p] += n[i]
		}
	}
	return n
}

// Ladderize is a copy of t with each node's children sorted by the number
// of leaves under them: the larger clades first (on top) with bigFirst,
// else last. Ties keep the order they had. Node indices are unchanged.
func (t *Tree) Ladderize(bigFirst bool) *Tree {
	count := t.LeafCounts()
	out := &Tree{Nodes: make([]Node, len(t.Nodes)), Root: t.Root}
	copy(out.Nodes, t.Nodes)
	for i := range out.Nodes {
		ch := append([]int(nil), out.Nodes[i].Children...)
		sort.SliceStable(ch, func(a, b int) bool {
			if bigFirst {
				return count[ch[a]] > count[ch[b]]
			}
			return count[ch[a]] < count[ch[b]]
		})
		out.Nodes[i].Children = ch
	}
	return out
}

// edge is a branch of the tree seen without a root: to a neighbour, with
// what the file said about the branch. An internal node's label (often a
// support value) and comment describe the branch above it, so they go
// with the branch when the root moves.
type edge struct {
	to      int
	length  float64
	has     bool
	label   string
	comment string
}

// Reroot is t rooted on the branch above node at, at distance d from at
// (0 < d < its length; d is clamped into it). The new root has two
// children: at's clade first, then the rest of the tree, with the branches
// between at and the old root turned round. An internal node's label and
// comment move with the branch above it, so support values stay on the
// branches they belong to. A node left with one child (the old root, when
// it had two) is taken out and its two branches joined. The new root has
// no name and no length.
//
// orig gives, per node of the new tree, the node of t it came from, or -1
// for the new root and for nodes whose clade is not what it was (those on
// the path from at to the old root). It is nil, nil when at is the root.
func (t *Tree) Reroot(at int, d float64) (*Tree, []int) {
	if at == t.Root || at < 0 || at >= len(t.Nodes) {
		return nil, nil
	}
	adj := make([][]edge, len(t.Nodes))
	for i, nd := range t.Nodes {
		if nd.Parent < 0 {
			continue
		}
		e := edge{length: nd.Length, has: nd.HasLength}
		if len(nd.Children) > 0 {
			e.label, e.comment = nd.Name, nd.Comment
		}
		e.to = nd.Parent
		adj[i] = append(adj[i], e)
		e.to = i
		adj[nd.Parent] = append(adj[nd.Parent], e)
	}
	top := t.Nodes[at]
	length := max(0, top.Length)
	d = max(0, min(length, d))

	out := New()
	orig := []int{-1}
	// same is true when a node is reached from its parent in t: the clade
	// under it is then what it was.
	type job struct {
		node, from, parent int
		length             float64
		has                bool
		label, comment     string
		same               bool
	}
	var stack []job
	// the first child is at's side, the second the rest; push in reverse
	// order, as the stack takes the last first
	stack = append(stack,
		job{node: top.Parent, from: at, parent: 0, length: length - d, has: top.HasLength, same: false},
		job{node: at, from: top.Parent, parent: 0, length: d, has: top.HasLength, label: labelOf(t, at), comment: commentOf(t, at), same: true},
	)
	for len(stack) > 0 {
		j := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		var next []edge
		for _, e := range adj[j.node] {
			if e.to != j.from {
				next = append(next, e)
			}
		}
		if len(next) == 1 && len(adj[j.node]) == 2 {
			// one way on: take this node out and join its branches
			e := next[0]
			label, comment := e.label, e.comment
			if label == "" {
				label = j.label
			}
			if comment == "" {
				comment = j.comment
			}
			stack = append(stack, job{node: e.to, from: j.node, parent: j.parent, length: j.length + e.length,
				has: j.has || e.has, label: label, comment: comment, same: t.Nodes[e.to].Parent == j.node})
			continue
		}
		i := out.Add(j.parent)
		q := &out.Nodes[i]
		q.Length, q.HasLength = j.length, j.has
		if len(next) == 0 { // a leaf keeps its own name and comment
			q.Name, q.Comment = t.Nodes[j.node].Name, t.Nodes[j.node].Comment
			orig = append(orig, j.node)
		} else {
			q.Name, q.Comment = j.label, j.comment
			if j.same {
				orig = append(orig, j.node)
			} else {
				orig = append(orig, -1)
			}
		}
		// children in the order t had them, the turned-round branch last
		ord := orderAround(t, j.node, next)
		for k := len(ord) - 1; k >= 0; k-- {
			e := ord[k]
			stack = append(stack, job{node: e.to, from: j.node, parent: i, length: e.length, has: e.has,
				label: e.label, comment: e.comment, same: t.Nodes[e.to].Parent == j.node})
		}
	}
	return out, orig
}

// orderAround puts a node's onward branches in t's order: its children as
// t has them, then its parent.
func orderAround(t *Tree, n int, next []edge) []edge {
	var out []edge
	for _, c := range t.Nodes[n].Children {
		for _, e := range next {
			if e.to == c {
				out = append(out, e)
			}
		}
	}
	for _, e := range next {
		if e.to == t.Nodes[n].Parent {
			out = append(out, e)
		}
	}
	return out
}

func labelOf(t *Tree, n int) string {
	if t.IsLeaf(n) {
		return ""
	}
	return t.Nodes[n].Name
}

func commentOf(t *Tree, n int) string {
	if t.IsLeaf(n) {
		return ""
	}
	return t.Nodes[n].Comment
}

// Midpoint is where midpoint rooting puts the root: on the branch above
// node at, at distance d from it, halfway along the longest path between
// two leaves. ok is false when the tree has fewer than two leaves or no
// branch lengths. Negative lengths count as 0.
func (t *Tree) Midpoint() (at int, d float64, ok bool) {
	n := len(t.Nodes)
	length := func(i int) float64 {
		l := t.Nodes[i].Length
		if l < 0 || math.IsNaN(l) || math.IsInf(l, 0) {
			return 0
		}
		return l
	}
	// the leaf farthest from any start, by a walk over the unrooted tree
	far := func(start int) (int, []float64, []int) {
		dist := make([]float64, n)
		from := make([]int, n)
		seen := make([]bool, n)
		for i := range from {
			from[i] = -1
		}
		stack := []int{start}
		seen[start] = true
		best := -1
		for len(stack) > 0 {
			u := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if t.IsLeaf(u) && (best < 0 || dist[u] > dist[best]) {
				best = u
			}
			visit := func(v int, l float64) {
				if v >= 0 && !seen[v] {
					seen[v] = true
					dist[v] = dist[u] + l
					from[v] = u
					stack = append(stack, v)
				}
			}
			visit(t.Nodes[u].Parent, length(u))
			for _, c := range t.Nodes[u].Children {
				visit(c, length(c))
			}
		}
		return best, dist, from
	}
	a, _, _ := far(t.Root)
	if a < 0 {
		return 0, 0, false
	}
	b, dist, from := far(a)
	if b == a || dist[b] <= 0 {
		return 0, 0, false
	}
	half := dist[b] / 2
	// walk back from b towards a until the halfway point is passed
	for v := b; from[v] >= 0; v = from[v] {
		u := from[v]
		if dist[u] <= half {
			// the midpoint is on the branch between u and v
			if t.Nodes[v].Parent == u { // v is below u
				return v, dist[v] - half, true
			}
			return u, half - dist[u], true // u is below v
		}
	}
	return 0, 0, false
}

// Collapse is a copy of t where the nodes fold says yes to (the root
// aside) keep no children: each is drawn as one leaf. orig gives, per node
// of the copy, its node in t. With nothing folded it is t, nil.
func (t *Tree) Collapse(fold func(node int) bool) (*Tree, []int) {
	any := false
	for i := range t.Nodes {
		if i != t.Root && !t.IsLeaf(i) && fold(i) {
			any = true
			break
		}
	}
	if !any {
		return t, nil
	}
	out := &Tree{Nodes: make([]Node, 0, len(t.Nodes))}
	orig := make([]int, 0, len(t.Nodes))
	type job struct{ node, parent int }
	stack := []job{{t.Root, -1}}
	for len(stack) > 0 {
		j := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		nd := t.Nodes[j.node]
		i := len(out.Nodes)
		out.Nodes = append(out.Nodes, Node{Name: nd.Name, Length: nd.Length, HasLength: nd.HasLength, Comment: nd.Comment, Parent: j.parent})
		orig = append(orig, j.node)
		if j.parent >= 0 {
			out.Nodes[j.parent].Children = append(out.Nodes[j.parent].Children, i)
		} else {
			out.Root = i
		}
		if j.node != t.Root && fold(j.node) {
			continue
		}
		for k := len(nd.Children) - 1; k >= 0; k-- {
			stack = append(stack, job{nd.Children[k], i})
		}
	}
	return out, orig
}

// LongBranches finds branches much longer than the rest: longer than four
// times the length 90% of branches are within. It gives that cap, and 0
// when no branch is that long or the tree has too few lengths to say.
func (t *Tree) LongBranches() float64 {
	var ls []float64
	for i, nd := range t.Nodes {
		if i != t.Root && nd.HasLength && nd.Length > 0 && !math.IsInf(nd.Length, 0) {
			ls = append(ls, nd.Length)
		}
	}
	if len(ls) < 4 {
		return 0
	}
	sort.Float64s(ls)
	c := 4 * ls[int(0.9*float64(len(ls)-1))]
	if ls[len(ls)-1] <= c {
		return 0
	}
	return c
}
