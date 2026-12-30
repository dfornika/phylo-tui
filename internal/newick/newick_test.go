package newick

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dfornika/phylo-tui/internal/tree"
)

func one(t *testing.T, s string) *tree.Tree {
	t.Helper()
	trees, err := Parse([]byte(s))
	if err != nil {
		t.Fatalf("Parse(%q): %v", s, err)
	}
	if len(trees) != 1 {
		t.Fatalf("Parse(%q): %d trees", s, len(trees))
	}
	return trees[0]
}

func names(tr *tree.Tree) []string {
	var out []string
	for _, i := range tr.Leaves() {
		out = append(out, tr.Nodes[i].Name)
	}
	return out
}

func TestParse(t *testing.T) {
	cases := []struct {
		in     string
		leaves string
		out    string // Format of the result
	}{
		{"(A,B,(C,D));", "A B C D", "(A,B,(C,D));"},
		{"(A:0.1,B:0.2,(C:0.3,D:0.4):0.5);", "A B C D", "(A:0.1,B:0.2,(C:0.3,D:0.4):0.5);"},
		{"((A:1,B:2)95:0.5,C:3)root;", "A B C", "((A:1,B:2)95:0.5,C:3)root;"},
		{"('sample one':1,'it''s':2,\"dq\":3);", "sample one|it's|dq", "('sample one':1,'it''s':2,dq:3);"},
		{"(A[&rate=1.2]:1e-3,B:2.5E2)[&R];", "A B", "(A[&rate=1.2]:0.001,B:250)[&R];"},
		{"[&R] ( A , B ) ;", "A B", "(A,B)[&R];"},
		{"(A,B)", "A B", "(A,B);"},                        // no ';' at the end
		{"(A_1,B-2.x)", "A_1 B-2.x", "(A_1,B-2.x);"},      // underscores kept
		{"(A,(B,C,D,E));", "A B C D E", "(A,(B,C,D,E));"}, // polytomy
		{"((A));", "A", "((A));"},
		{"(Á:1,ñ:2);", "Á ñ", "(Á:1,ñ:2);"},
		{"(A:-0.1,B:0);", "A B", "(A:-0.1,B:0);"},
	}
	for _, c := range cases {
		tr := one(t, c.in)
		sep := " "
		if strings.Contains(c.leaves, "|") {
			sep = "|"
		}
		if got := strings.Join(names(tr), sep); got != c.leaves {
			t.Errorf("%q leaves: %q, want %q", c.in, got, c.leaves)
		}
		if got := Format(tr); got != c.out {
			t.Errorf("%q formats as %q, want %q", c.in, got, c.out)
		}
		// and back again
		if again := Format(one(t, Format(tr))); again != c.out {
			t.Errorf("%q round trip: %q", c.in, again)
		}
	}
}

func TestParseSeveral(t *testing.T) {
	trees, err := Parse([]byte("(A,B);\n(C,D);\n\n((E,F),G);\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(trees) != 3 || strings.Join(names(trees[2]), " ") != "E F G" {
		t.Fatalf("got %d trees", len(trees))
	}
}

func TestErrors(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "no tree found"},
		{"((A,B);", "line 1, column 1: this '(' is never closed"},
		{"(A,B));", "line 1, column 6: ')' without a matching '('"},
		{"(A:x,B);", "line 1, column 4: a branch length should follow ':'"},
		{"(A:1:2,B);", "second branch length"},
		{"(A[oops,B);", "comment is never closed"},
		{"('A,B);", "quoted label is never closed"},
		{"(A,B)\n(C,D);", "line 2, column 1: unexpected '('"},
		{"A,B;", "outside any parentheses"},
		{"#NEXUS\nbegin trees;", "NEXUS"},
	}
	for _, c := range cases {
		_, err := Parse([]byte(c.in))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("Parse(%q) error %v, want %q", c.in, err, c.want)
		}
	}
}

func TestDeepTree(t *testing.T) {
	// a caterpillar of 50,000 leaves: no recursion to overflow
	n := 50000
	var b strings.Builder
	b.WriteString(strings.Repeat("(", n-1) + "L0")
	for i := 1; i < n; i++ {
		b.WriteString(",L" + string(rune('0'+i%10)) + ")")
	}
	tr := one(t, b.String()+";")
	if got := len(tr.Leaves()); got != n {
		t.Fatalf("%d leaves", got)
	}
	if len(Format(tr)) == 0 {
		t.Fatal("no output")
	}
}

func TestFixtures(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/*.nwk")
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Parse(data); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}
