// Package demo makes up a tree and its metadata, for --demo, screenshots
// and timing tests. Everything in it is invented: sample IDs, places and
// dates.
package demo

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/dfornika/phylo-tui/internal/newick"
	"github.com/dfornika/phylo-tui/internal/tree"
)

// Size is the number of leaves of the --demo tree.
const Size = 60

var (
	places  = []string{"Northvale", "Eastport", "Millbrook", "Ashford", "Riverton", "Highcliff", "Lakeside", "Westmoor"}
	types   = []string{"urine", "blood", "rectal swab", "wound", "sputum"}
	lineage = []string{"ST131", "ST38", "ST410", "ST648", "ST167", "ST405", "ST10", "ST69", "ST73", "ST95"}
	amr     = []string{"low", "medium", "high"}
)

// Generate makes a tree of n leaves (n ≥ 2) and a CSV of metadata for it,
// the same for the same seed. Clades share a sequence type, mostly share a
// place and are close in time, as outbreak data tends to be. A few leaves
// have no row, one row has no leaf and one ID differs in case, so the
// mismatch overlay has something to show.
func Generate(n int, seed uint64) (nwk, csv string) {
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	t := tree.New()
	type job struct{ node, leaves int }
	stack := []job{{t.Root, n}}
	for len(stack) > 0 {
		j := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		nd := &t.Nodes[j.node]
		if j.node != t.Root {
			nd.HasLength = true
			if j.leaves == 1 {
				nd.Length = round(rng.ExpFloat64() * 0.0015)
			} else {
				nd.Length = round(rng.ExpFloat64() * 0.003)
			}
		}
		if j.leaves == 1 {
			continue
		}
		// split unevenly, but not always into one and the rest
		k := 1 + int(float64(j.leaves-1)*(0.15+0.7*rng.Float64()))
		a, b := t.Add(j.node), t.Add(j.node)
		stack = append(stack, job{b, j.leaves - k}, job{a, k})
	}

	// IDs, shuffled so they don't run in drawing order
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("S%0*d", len(fmt.Sprint(n)), i+1)
	}
	rng.Shuffle(n, func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
	leaves := t.Leaves()
	for i, l := range leaves {
		t.Nodes[l].Name = ids[i]
	}

	// clades of at most n/6 leaves (whole subtrees, so runs of leaf rows)
	// share their metadata
	l := tree.NewLayout(t)
	group := make([]int, n)
	g := 0
	for _, i := range t.Preorder() {
		size := l.Hi[i] - l.Lo[i] + 1
		p := t.Nodes[i].Parent
		if size <= max(1, n/6) && (p < 0 || l.Hi[p]-l.Lo[p]+1 > max(1, n/6)) {
			for r := l.Lo[i]; r <= l.Hi[i]; r++ {
				group[r] = g
			}
			g++
		}
	}
	base := time.Date(2025, 9, 1, 0, 0, 0, 0, time.UTC)
	start := make([]time.Time, g)
	place, st, risk := make([]int, g), make([]int, g), make([]int, g)
	for i := range g {
		start[i] = base.AddDate(0, 0, rng.IntN(300))
		place[i], st[i], risk[i] = rng.IntN(len(places)), i%len(lineage), rng.IntN(len(amr))
	}

	var b strings.Builder
	b.WriteString("sample_id,collection_date,place,sample_type,sequence_type,amr_level\n")
	rows := rng.Perm(n)
	missing := map[int]bool{}
	for len(missing) < max(1, n/25) {
		missing[rng.IntN(n)] = true
	}
	for k, r := range rows {
		if missing[r] {
			continue
		}
		grp := group[r]
		id := t.Nodes[leaves[r]].Name
		if k == 0 {
			id = strings.ToLower(id) // a near match
		}
		pl := place[grp]
		if rng.Float64() < 0.2 {
			pl = rng.IntN(len(places))
		}
		rk := risk[grp]
		if rng.Float64() < 0.15 {
			rk = rng.IntN(len(amr))
		}
		date := start[grp].AddDate(0, 0, rng.IntN(45))
		fmt.Fprintf(&b, "%s,%s,%s,%s,%s,%s\n", id, date.Format(time.DateOnly), places[pl],
			types[rng.IntN(len(types))], lineage[st[grp]], amr[rk])
	}
	fmt.Fprintf(&b, "X%0*d,%s,%s,%s,%s,%s\n", len(fmt.Sprint(n)), n+1, base.Format(time.DateOnly), places[0], types[0], lineage[0], amr[0])
	return newick.Format(t), b.String()
}

func round(v float64) float64 {
	return float64(int64(v*1e6+0.5)) / 1e6
}
