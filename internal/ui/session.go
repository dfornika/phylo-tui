package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dfornika/phylo-tui/internal/newick"
)

// SessionVersion is the version of the session file format.
const SessionVersion = 1

// Inputs is where the tree and metadata came from, so a session file can
// open them again.
type Inputs struct {
	Tree      string   `json:"tree,omitempty"`        // the tree's file
	TreeIndex int      `json:"tree_index,omitempty"`  // which tree of the file, from 1
	Demo      int      `json:"demo_leaves,omitempty"` // or a --demo tree of this many leaves
	Metadata  []string `json:"metadata,omitempty"`
	IDColumn  string   `json:"id_column,omitempty"`
	Separator string   `json:"separator,omitempty"` // auto, comma or tab
	Strict    bool     `json:"strict,omitempty"`

	SessionFile string `json:"-"` // the session file read, if any
}

// Highlight is a highlight as a session file keeps it.
type Highlight struct {
	Label  string   `json:"label"`
	Leaves []string `json:"leaves"`
}

// Session is a view of a tree, as a session file holds it: the files, and
// how the tree is rooted, ordered, folded, coloured and marked. Leaves are
// named by their names in the tree.
type Session struct {
	Version int `json:"phylo_tui_session"`
	Inputs

	Rooted    string      `json:"rooted,omitempty"`    // the re-rooted tree, as Newick
	Ladderize string      `json:"ladderize,omitempty"` // up or down
	Folded    [][2]string `json:"folded,omitempty"`    // each folded clade by its first and last leaf
	CutLong   bool        `json:"cut_long,omitempty"`
	View      string      `json:"view,omitempty"` // overview (four leaves a line) or whole (the whole tree)

	Filter            string   `json:"filter,omitempty"`
	Search            string   `json:"search,omitempty"`
	Color             string   `json:"color,omitempty"`
	ColorAsCategories bool     `json:"color_as_categories,omitempty"`
	Branches          bool     `json:"branches,omitempty"`
	Columns           []string `json:"columns,omitempty"` // the table's columns, in order (with metadata)
	HideLegend        bool     `json:"hide_legend,omitempty"`

	Selected   []string    `json:"selected,omitempty"`
	Highlights []Highlight `json:"highlights,omitempty"`

	Cursor        string  `json:"cursor,omitempty"`
	Zoom          float64 `json:"zoom,omitempty"`
	ScaleFromTips bool    `json:"scale_from_tips,omitempty"`
}

// ReadSession reads a session file. Its file paths are made relative to
// where the session file is, as it writes them.
func ReadSession(path string) (*Session, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Session
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%s: not a session file: %w", path, err)
	}
	if s.Version == 0 {
		return nil, fmt.Errorf("%s: not a phylo-tui session file", path)
	}
	if s.Version > SessionVersion {
		return nil, fmt.Errorf("%s: a session file of version %d; this phylo-tui reads version %d", path, s.Version, SessionVersion)
	}
	dir := filepath.Dir(path)
	at := func(p string) string {
		if p == "" || filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(dir, p)
	}
	s.Tree = at(s.Tree)
	for i, f := range s.Metadata {
		s.Metadata[i] = at(f)
	}
	return &s, nil
}

// session is the view as a session file, its paths relative to dir when
// the files are under it.
func (m Model) session(dir string) Session {
	s := Session{Version: SessionVersion, Inputs: m.o.Inputs}
	rel := func(p string) string {
		if p == "" || p == "-" {
			return p
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return p
		}
		if r, err := filepath.Rel(dir, abs); err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) {
			return r
		}
		return abs
	}
	s.Tree = rel(s.Tree)
	s.Metadata = nil
	for _, f := range m.o.Inputs.Metadata {
		s.Metadata = append(s.Metadata, rel(f))
	}
	if m.rerooted {
		s.Rooted = newick.Format(m.rooted)
	}
	s.Ladderize = [...]string{"", "up", "down"}[m.ladder]
	for f := range m.folded {
		lo, hi := m.cladeEnds(f)
		s.Folded = append(s.Folded, [2]string{m.names[lo], m.names[hi]})
	}
	// in drawing order, so the file reads the same each time
	order := map[string]int{}
	for k, id := range m.fullIDs() {
		if _, ok := order[m.names[id]]; !ok {
			order[m.names[id]] = k
		}
	}
	sortBy(s.Folded, func(f [2]string) int { return order[f[0]] })
	s.CutLong = m.cut
	s.View = [...]string{"", "overview", "whole"}[m.vz]
	s.Filter, s.Search = m.filter, m.search
	if c := m.paint.col; c >= 0 {
		s.Color = m.cols[c].name
		s.ColorAsCategories = m.paint.asCats[c]
	}
	s.Branches = m.paint.branches
	if m.cols != nil {
		s.Columns = []string{}
		for _, c := range m.shown {
			s.Columns = append(s.Columns, m.cols[c].name)
		}
	}
	s.HideLegend = !m.legend
	for _, id := range m.fullIDs() {
		if m.sel[id] {
			s.Selected = append(s.Selected, m.names[id])
		}
	}
	for g, label := range m.groups {
		h := Highlight{Label: label}
		for _, id := range m.fullIDs() {
			if m.hl[id] == g {
				h.Leaves = append(h.Leaves, m.names[id])
			}
		}
		if len(h.Leaves) > 0 {
			s.Highlights = append(s.Highlights, h)
		}
	}
	if len(m.leaf) > 0 {
		s.Cursor = m.names[m.leaf[m.cursor]]
	}
	if m.zoom != fitZoom {
		s.Zoom = zooms[m.zoom] / zooms[fitZoom]
	}
	s.ScaleFromTips = m.tips
	return s
}

func sortBy[T any](xs []T, key func(T) int) {
	for i := 1; i < len(xs); i++ { // insertion sort: the lists are short
		for j := i; j > 0 && key(xs[j]) < key(xs[j-1]); j-- {
			xs[j], xs[j-1] = xs[j-1], xs[j]
		}
	}
}

// fullIDs is every leaf in full's drawing order, the filter aside.
func (m Model) fullIDs() []int {
	var out []int
	for _, l := range m.full.Leaves() {
		out = append(out, m.idOf[l])
	}
	return out
}

// cladeEnds is the first and last leaf under node f of full.
func (m Model) cladeEnds(f int) (lo, hi int) {
	a, b := f, f
	for !m.full.IsLeaf(a) {
		a = m.full.Nodes[a].Children[0]
	}
	for !m.full.IsLeaf(b) {
		ch := m.full.Nodes[b].Children
		b = ch[len(ch)-1]
	}
	return m.idOf[a], m.idOf[b]
}

// byName gives, for a leaf name, every leaf of that name.
func (m Model) byName() map[string][]int {
	out := map[string][]int{}
	for id, n := range m.names {
		out[n] = append(out[n], id)
	}
	return out
}

// rootFrom roots the tree as the session's Newick has it. Its leaves must
// be the tree's.
func (m *Model) rootFrom(nwk string) error {
	trees, err := newick.Parse([]byte(nwk))
	if err != nil {
		return fmt.Errorf("the session's re-rooted tree: %w", err)
	}
	t := trees[0]
	ids := m.byName()
	used := map[string]int{}
	idOf := make([]int, len(t.Nodes))
	n := 0
	for i := range idOf {
		idOf[i] = -1
		if !t.IsLeaf(i) {
			continue
		}
		name := t.Nodes[i].Name
		k := used[name]
		if k >= len(ids[name]) {
			return fmt.Errorf("the session's re-rooted tree has a leaf %q that this tree hasn't: is it the same tree?", name)
		}
		idOf[i] = ids[name][k]
		used[name]++
		n++
	}
	if n != len(m.names) {
		return fmt.Errorf("the session's re-rooted tree has %d leaves and this tree %d: is it the same tree?", n, len(m.names))
	}
	m.rooted, m.idOf, m.rerooted = t, idOf, true
	m.folded = map[int]bool{}
	return nil
}

// restore applies the parts of a session that Options has no field for:
// folds, selection, highlights, search, cursor and the like. It runs after
// the tree is rooted, ladderized, filtered and coloured.
func (m *Model) restore(s *Session) error {
	ids := m.byName()
	missing := 0
	each := func(names []string, f func(id int)) {
		for _, n := range names {
			if len(ids[n]) == 0 {
				missing++
			}
			for _, id := range ids[n] {
				f(id)
			}
		}
	}
	// folds: the clade from its first to its last leaf
	if len(s.Folded) > 0 {
		nodeOf := make([]int, len(m.names))
		for i, id := range m.idOf {
			if id >= 0 && m.full.IsLeaf(i) {
				nodeOf[id] = i
			}
		}
		for _, f := range s.Folded {
			a, b := ids[f[0]], ids[f[1]]
			if len(a) == 0 || len(b) == 0 {
				missing++
				continue
			}
			if n := m.full.MRCA(nodeOf[a[0]], nodeOf[b[0]]); n != m.full.Root {
				m.folded[n] = true
			}
		}
		m.rebuild(-1)
	}
	if s.Search != "" {
		if err := m.setSearch(s.Search); err != nil {
			return fmt.Errorf("the session's search: %w", err)
		}
	}
	each(s.Selected, func(id int) { m.sel[id] = true })
	for _, h := range s.Highlights {
		if len(m.groups) >= maxHighlights {
			break
		}
		g := len(m.groups)
		m.groups = append(m.groups, h.Label)
		each(h.Leaves, func(id int) { m.hl[id] = g })
	}
	m.hlGen++
	m.legend = !s.HideLegend
	m.tips = s.ScaleFromTips
	if s.Zoom > 0 {
		best := fitZoom
		for i, z := range zooms {
			if abs(z/zooms[fitZoom]-s.Zoom) < abs(zooms[best]/zooms[fitZoom]-s.Zoom) {
				best = i
			}
		}
		m.zoom = best
	}
	switch s.View {
	case "overview":
		m.vz = 1
	case "whole":
		m.vz = 2
	case "":
		if !m.o.Overview {
			m.vz = 0
		}
	}
	if c := ids[s.Cursor]; len(c) > 0 && m.rowOf[c[0]] >= 0 {
		m.cursor = m.rowOf[c[0]]
	}
	if missing > 0 {
		m.message = fmt.Sprintf("the session names %s this tree hasn't", plural(missing, "leaf", "leaves"))
	}
	return nil
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
