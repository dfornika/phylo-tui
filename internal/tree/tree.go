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
