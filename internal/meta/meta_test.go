package meta

import (
	"reflect"
	"testing"
)

func TestParseAndJoin(t *testing.T) {
	csv := "\uFEFFid,city,n\nA,Kelowna,3\nb,\"Prince George\",4.5\nC D,Victoria,\nE,Nanaimo,x\nA,Duplicate,1\n"
	tab, err := Parse([]byte(csv), 0, "", ".csv")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tab.Columns, []string{"id", "city", "n"}) || len(tab.Rows) != 4 {
		t.Fatalf("columns %v, %d rows", tab.Columns, len(tab.Rows))
	}
	if !reflect.DeepEqual(tab.Dups, []string{"A"}) {
		t.Errorf("dups %v", tab.Dups)
	}
	if tab.Numeric[2] {
		t.Error("n has an x in it: not numeric")
	}
	j := tab.JoinLeaves([]string{"A", "B", "C_D", "F", "A"}, false)
	if !reflect.DeepEqual(j.Row, []int{0, 1, 2, -1, 0}) {
		t.Errorf("rows %v", j.Row)
	}
	if !reflect.DeepEqual(j.NoRow, []string{"F"}) || !reflect.DeepEqual(j.NoLeaf, []string{"E"}) {
		t.Errorf("no row %v, no leaf %v", j.NoRow, j.NoLeaf)
	}
	if len(j.Near) != 2 || !reflect.DeepEqual(j.DupLeaves, []string{"A"}) {
		t.Errorf("near %v dup leaves %v", j.Near, j.DupLeaves)
	}
	strict := tab.JoinLeaves([]string{"A", "B"}, true)
	if strict.Row[1] != -1 {
		t.Error("strict joined b to B")
	}
}

func TestIDColumnAndTSV(t *testing.T) {
	tsv := "city\tsample\tst\nKelowna\tA\t131\nVictoria\tB\t38\n"
	tab, err := Parse([]byte(tsv), 0, "sample", "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tab.Columns, []string{"sample", "city", "st"}) || tab.Rows[1][0] != "B" || !tab.Numeric[2] {
		t.Fatalf("%v %v %v", tab.Columns, tab.Rows, tab.Numeric)
	}
	if _, err := Parse([]byte(tsv), 0, "nope", ""); err == nil {
		t.Error("no error for a missing ID column")
	}
}

func TestMerge(t *testing.T) {
	a, _ := Parse([]byte("id,city\nA,Kelowna\nB,\n"), 0, "", "")
	b, _ := Parse([]byte("id,st,city\nB,38,Victoria\nC,131,Nanaimo\nA,410,Vernon\n"), 0, "", "")
	a.Merge(b)
	want := [][]string{{"A", "Kelowna", "410"}, {"B", "Victoria", "38"}, {"C", "Nanaimo", "131"}}
	if !reflect.DeepEqual(a.Columns, []string{"id", "city", "st"}) || !reflect.DeepEqual(a.Rows, want) {
		t.Fatalf("%v %v", a.Columns, a.Rows)
	}
	if a.Conflicts != 1 {
		t.Errorf("conflicts %d", a.Conflicts)
	}
}
