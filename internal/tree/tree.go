// Package tree holds a phylogenetic tree as one flat slice of nodes, and
// lays it out on a grid of terminal cells: one row per leaf, one column per
// step of distance from the root.
package tree

// Node is one node of a tree. Nodes refer to each other by their index in
// Tree.Nodes.
type Node struct {
	Name      string
	Length    float64 // branch length to the parent
	HasLength bool    // the file gave a length (missing lengths count as 0)
	Comment   string  // the text of [...] comments after the node, joined by a space
	Parent    int     // -1 for the root
	Children  []int
}

// Tree is a rooted tree.
type Tree struct {
	Nodes []Node
	Root  int
}

// New is a tree holding only a root.
func New() *Tree { return &Tree{Nodes: []Node{{Parent: -1}}} }

// Add adds a new last child to parent and returns its index.
func (t *Tree) Add(parent int) int {
	i := len(t.Nodes)
	t.Nodes = append(t.Nodes, Node{Parent: parent})
	t.Nodes[parent].Children = append(t.Nodes[parent].Children, i)
	return i
}

// IsLeaf: node i has no children.
func (t *Tree) IsLeaf(i int) bool { return len(t.Nodes[i].Children) == 0 }

// Preorder is every node, parents before their children and children in
// file order. It uses its own stack, so deep (caterpillar) trees are fine.
func (t *Tree) Preorder() []int {
	out := make([]int, 0, len(t.Nodes))
	stack := []int{t.Root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		out = append(out, n)
		ch := t.Nodes[n].Children
		for i := len(ch) - 1; i >= 0; i-- {
			stack = append(stack, ch[i])
		}
	}
	return out
}

// Leaves is the leaves in drawing order, top to bottom.
func (t *Tree) Leaves() []int {
	var out []int
	for _, n := range t.Preorder() {
		if t.IsLeaf(n) {
			out = append(out, n)
		}
	}
	return out
}

// Prune is the tree of the leaves that keep says yes to, and the nodes
// between them and the root. A node left with one child is taken out and
// its branch length added to the child's, so distances from the root stay
// as they were; the root stays, even with one child. orig gives, for each
// node of the new tree, its node in t. With no leaf kept, it is nil, nil.
func (t *Tree) Prune(keep func(leaf int) bool) (pruned *Tree, orig []int) {
	kids := make([]int, len(t.Nodes)) // children with a kept leaf under them
	live := make([]bool, len(t.Nodes))
	pre := t.Preorder()
	for k := len(pre) - 1; k >= 0; k-- {
		i := pre[k]
		if t.IsLeaf(i) {
			live[i] = keep(i)
		} else {
			for _, c := range t.Nodes[i].Children {
				if live[c] {
					kids[i]++
				}
			}
			live[i] = kids[i] > 0
		}
	}
	if !live[t.Root] {
		return nil, nil
	}
	p := New()
	r := t.Nodes[t.Root]
	p.Nodes[0].Name, p.Nodes[0].Comment, p.Nodes[0].Length, p.Nodes[0].HasLength = r.Name, r.Comment, r.Length, r.HasLength
	orig = []int{t.Root}
	type job struct {
		node, parent int
		extra        float64
		extraHas     bool
	}
	var stack []job
	push := func(n, parent int, extra float64, has bool) {
		ch := t.Nodes[n].Children
		for i := len(ch) - 1; i >= 0; i-- {
			if live[ch[i]] {
				stack = append(stack, job{ch[i], parent, extra, has})
			}
		}
	}
	push(t.Root, 0, 0, false)
	for len(stack) > 0 {
		j := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		nd := t.Nodes[j.node]
		if kids[j.node] == 1 { // pass through: its branch goes to its one child
			push(j.node, j.parent, j.extra+nd.Length, j.extraHas || nd.HasLength)
			continue
		}
		i := p.Add(j.parent)
		q := &p.Nodes[i]
		q.Name, q.Comment = nd.Name, nd.Comment
		q.Length, q.HasLength = nd.Length+j.extra, nd.HasLength || j.extraHas
		orig = append(orig, j.node)
		push(j.node, i, 0, false)
	}
	return p, orig
}

// LeafCount is the number of leaves under node n (1 for a leaf).
func (t *Tree) LeafCount(n int) int {
	k := 0
	stack := []int{n}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if t.IsLeaf(i) {
			k++
		}
		stack = append(stack, t.Nodes[i].Children...)
	}
	return k
}

// Subtree is the clade under node n as a tree of its own, n its root. The
// root keeps its name and comment (often a support value) but not its
// branch length, which belongs to the tree above it. orig gives, per node
// of the new tree, its node in t.
func (t *Tree) Subtree(n int) (sub *Tree, orig []int) {
	sub = New()
	r := t.Nodes[n]
	sub.Nodes[0].Name, sub.Nodes[0].Comment = r.Name, r.Comment
	orig = []int{n}
	type job struct{ node, parent int }
	var stack []job
	push := func(node, parent int) {
		ch := t.Nodes[node].Children
		for i := len(ch) - 1; i >= 0; i-- {
			stack = append(stack, job{ch[i], parent})
		}
	}
	push(n, 0)
	for len(stack) > 0 {
		j := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		nd := t.Nodes[j.node]
		i := sub.Add(j.parent)
		q := &sub.Nodes[i]
		q.Name, q.Comment, q.Length, q.HasLength = nd.Name, nd.Comment, nd.Length, nd.HasLength
		orig = append(orig, j.node)
		push(j.node, i)
	}
	return sub, orig
}

// MRCA is the lowest node with every node in ns under it (or the node
// itself, for one). With none it is the root.
func (t *Tree) MRCA(ns ...int) int {
	if len(ns) == 0 {
		return t.Root
	}
	// how many of ns are at or under each node on their paths up
	seen := map[int]int{}
	for _, n := range ns {
		for v := n; v >= 0; v = t.Nodes[v].Parent {
			seen[v]++
		}
	}
	// the lowest node all of them pass through: walk up from the first
	for v := ns[0]; v >= 0; v = t.Nodes[v].Parent {
		if seen[v] == len(ns) {
			return v
		}
	}
	return t.Root
}
