package tree_test

import (
	"math"
	"sort"
	"strings"
	"testing"

	"github.com/dfornika/phylo-tui/internal/newick"
	"github.com/dfornika/phylo-tui/internal/tree"
)

func parse(t *testing.T, s string) *tree.Tree {
	t.Helper()
	trees, err := newick.Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return trees[0]
}

func find(t *tree.Tree, name string) int {
	for i, nd := range t.Nodes {
		if nd.Name == name {
			return i
		}
	}
	return -1
}

// distances is the path length between every two leaves, by name.
func distances(t *tree.Tree) map[string]float64 {
	depth := make([]float64, len(t.Nodes))
	for _, i := range t.Preorder() {
		if p := t.Nodes[i].Parent; p >= 0 {
			depth[i] = depth[p] + t.Nodes[i].Length
		}
	}
	anc := func(i int) map[int]bool {
		s := map[int]bool{}
		for ; i >= 0; i = t.Nodes[i].Parent {
			s[i] = true
		}
		return s
	}
	out := map[string]float64{}
	leaves := t.Leaves()
	for _, a := range leaves {
		as := anc(a)
		for _, b := range leaves {
			c := b
			for !as[c] {
				c = t.Nodes[c].Parent
			}
			out[t.Nodes[a].Name+"|"+t.Nodes[b].Name] = depth[a] + depth[b] - 2*depth[c]
		}
	}
	return out
}

func sameDistances(t *testing.T, a, b *tree.Tree) {
	t.Helper()
	da, db := distances(a), distances(b)
	if len(da) != len(db) {
		t.Fatalf("%d pairs, then %d", len(da), len(db))
	}
	for k, v := range da {
		if math.Abs(db[k]-v) > 1e-9 {
			t.Errorf("%s: %g, then %g", k, v, db[k])
		}
	}
}

func TestReroot(t *testing.T) {
	src := "((A:1,B:2)90:3,(C:1,D:1)80:2,E:4);"
	tr := parse(t, src)
	at := find(tr, "C")
	r, orig := tr.Reroot(at, 0.25)
	if r == nil {
		t.Fatal("nil")
	}
	sameDistances(t, tr, r)
	got := newick.Format(r)
	// C's side first, then the rest; the support 80 stays on the branch
	// it was on (length 2), which now runs down to the old root
	want := "(C:0.25,(D:1,((A:1,B:2)90:3,E:4)80:2):0.75);"
	if got != want {
		t.Errorf("rerooted on C:\n got %s\nwant %s", got, want)
	}
	if len(orig) != len(r.Nodes) || orig[r.Root] != -1 {
		t.Errorf("orig %v", orig)
	}
	for i, o := range orig {
		if r.IsLeaf(i) && (o < 0 || tr.Nodes[o].Name != r.Nodes[i].Name) {
			t.Errorf("leaf %d -> %d", i, o)
		}
	}
	// the clade (A,B) is the same; the node above D is not
	ab := r.Nodes[find(r, "A")].Parent
	if orig[ab] != tr.Nodes[find(tr, "A")].Parent {
		t.Errorf("(A,B) lost its node")
	}
	if orig[r.Nodes[find(r, "D")].Parent] != -1 {
		t.Errorf("the turned-round node kept its old node")
	}
	if x, _ := tr.Reroot(tr.Root, 0); x != nil {
		t.Errorf("rooting on the root")
	}
}

func TestRerootTwoChildRoot(t *testing.T) {
	// a rooted tree: the old root goes, its two branches join
	tr := parse(t, "(((A:1,B:1)70:1,C:2)60:1,(D:1,E:1)50:2);")
	at := find(tr, "A")
	r, _ := tr.Reroot(at, 0.5)
	sameDistances(t, tr, r)
	for i, nd := range r.Nodes {
		if i != r.Root && len(nd.Children) == 1 {
			t.Errorf("node %d has one child", i)
		}
	}
	if n := len(r.Nodes); n != len(tr.Nodes) {
		t.Errorf("%d nodes, had %d", n, len(tr.Nodes))
	}
	// the (D,E) clade keeps its support; the joined branch 1+2 has length 3
	de := r.Nodes[find(r, "D")].Parent
	if r.Nodes[de].Name != "50" || r.Nodes[de].Length != 3 {
		t.Errorf("(D,E): %q %g", r.Nodes[de].Name, r.Nodes[de].Length)
	}
	// rooting back on the other side keeps the distances too
	back, _ := r.Reroot(find(r, "D"), 0.5)
	sameDistances(t, tr, back)
}

func TestMidpoint(t *testing.T) {
	tr := parse(t, "((A:1,B:1):1,(C:1,D:9):1);") // longest path A..D = 12
	at, d, ok := tr.Midpoint()
	if !ok {
		t.Fatal("not ok")
	}
	if tr.Nodes[at].Name != "D" || math.Abs(d-6) > 1e-9 {
		t.Errorf("midpoint on %q at %g, want D at 6", tr.Nodes[at].Name, d)
	}
	r, _ := tr.Reroot(at, d)
	sameDistances(t, tr, r)
	// every leaf is at most half the longest path from the root
	depth := map[int]float64{}
	for _, i := range r.Preorder() {
		if p := r.Nodes[i].Parent; p >= 0 {
			depth[i] = depth[p] + r.Nodes[i].Length
		}
	}
	far := 0.0
	for _, l := range r.Leaves() {
		far = max(far, depth[l])
	}
	if math.Abs(far-6) > 1e-9 {
		t.Errorf("deepest leaf %g, want 6", far)
	}
	if _, _, ok := parse(t, "(A,B);").Midpoint(); ok {
		t.Errorf("no lengths: ok")
	}
}

func TestLadderize(t *testing.T) {
	tr := parse(t, "(A,(B,(C,D)),E);")
	names := func(x *tree.Tree) string {
		var s []string
		for _, l := range x.Leaves() {
			s = append(s, x.Nodes[l].Name)
		}
		return strings.Join(s, "")
	}
	if got := names(tr.Ladderize(true)); got != "CDBAE" {
		t.Errorf("big first: %s", got)
	}
	if got := names(tr.Ladderize(false)); got != "AEBCD" {
		t.Errorf("big last: %s", got)
	}
	if names(tr) != "ABCDE" {
		t.Errorf("the tree changed")
	}
}

func TestCollapse(t *testing.T) {
	tr := parse(t, "((A,B)x,(C,(D,E)y)z);")
	z := find(tr, "z")
	c, orig := tr.Collapse(func(n int) bool { return n == z })
	var got []string
	for _, l := range c.Leaves() {
		got = append(got, c.Nodes[l].Name)
	}
	if strings.Join(got, ",") != "A,B,z" {
		t.Errorf("leaves %v", got)
	}
	if orig[find(c, "z")] != z {
		t.Errorf("orig")
	}
	if same, o := tr.Collapse(func(int) bool { return false }); same != tr || o != nil {
		t.Errorf("nothing folded: a copy")
	}
	if counts := tr.LeafCounts(); counts[z] != 3 || counts[tr.Root] != 5 || tr.LeafCount(z) != 3 {
		t.Errorf("counts %v", counts)
	}
}

func TestLongBranches(t *testing.T) {
	tr := parse(t, "((((A:0.002,B:0.003):0.001,(C:0.002,D:0.001):0.002):0.003,((E:0.001,F:0.002):0.001,G:0.004):0.002):0.01,REF:0.35);")
	c := tr.LongBranches()
	if c <= 0 || c >= 0.35 {
		t.Fatalf("cap %g", c)
	}
	var long []string
	for i, nd := range tr.Nodes {
		if i != tr.Root && nd.Length > c {
			long = append(long, nd.Name)
		}
	}
	sort.Strings(long)
	if strings.Join(long, ",") != "REF" {
		t.Errorf("long: %v (cap %g)", long, c)
	}
	if c := parse(t, "((A:1,B:1):1,(C:1,D:1):1);").LongBranches(); c != 0 {
		t.Errorf("even tree: cap %g", c)
	}
	l := tree.NewLayout(tr)
	l.Cut(tr, c)
	if !l.Broken[find(tr, "REF")] || l.DrawMax >= l.MaxDepth {
		t.Errorf("cut: drawn %g of %g", l.DrawMax, l.MaxDepth)
	}
}

func TestSubtreeAndMRCA(t *testing.T) {
	tr := parse(t, "((A:1,B:2)x:3,(C:1,(D:1,E:1):2):1);")
	a, b, d, e := find(tr, "A"), find(tr, "B"), find(tr, "D"), find(tr, "E")
	x := tr.MRCA(a, b)
	if tr.Nodes[x].Name != "x" || tr.MRCA(a) != a || tr.MRCA(a, d) != tr.Root || tr.MRCA() != tr.Root {
		t.Fatalf("MRCA: %d", x)
	}
	sub, orig := tr.Subtree(x)
	if got := newick.Format(sub); got != "(A:1,B:2)x;" {
		t.Errorf("subtree: %s", got)
	}
	if orig[0] != x || len(orig) != 3 {
		t.Errorf("orig: %v", orig)
	}
	de := tr.MRCA(d, e)
	if got, _ := tr.Subtree(de); newick.Format(got) != "(D:1,E:1);" {
		t.Errorf("subtree: %s", newick.Format(got))
	}
}
