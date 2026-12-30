package demo

import (
	"testing"

	"github.com/dfornika/phylo-tui/internal/meta"
	"github.com/dfornika/phylo-tui/internal/newick"
)

func TestGenerate(t *testing.T) {
	nwk, csv := Generate(Size, 1)
	again, _ := Generate(Size, 1)
	if nwk != again {
		t.Fatal("not the same for the same seed")
	}
	trees, err := newick.Parse([]byte(nwk))
	if err != nil {
		t.Fatal(err)
	}
	leaves := trees[0].Leaves()
	if len(leaves) != Size {
		t.Fatalf("%d leaves", len(leaves))
	}
	tab, err := meta.Parse([]byte(csv), 0, "", ".csv")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, l := range leaves {
		names = append(names, trees[0].Nodes[l].Name)
	}
	j := tab.JoinLeaves(names, false)
	if len(j.NoRow) == 0 || len(j.NoLeaf) != 1 || len(j.Near) != 1 {
		t.Errorf("no row %v, no leaf %v, near %v", j.NoRow, j.NoLeaf, j.Near)
	}
}
