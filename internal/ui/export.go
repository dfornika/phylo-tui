package ui

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dfornika/phylo-tui/internal/newick"
	"github.com/dfornika/phylo-tui/internal/tree"
)

// Exports: what the e menu writes, each also open to scripts through
// "phylo-tui export". Files go only where the user says, by default into
// the current directory, and never over the tree or metadata read.

// export is a line of the export menu.
type export struct {
	key  string
	what string // what it writes, for the menu and messages
	name string // the default file name's ending
	make func(m Model, path string) ([]byte, string, error)
}

// exports is set in init, as its functions draw the menu that lists it.
var exports []export

func init() {
	exports = []export{
		{"n", "Newick of the tree", "-tree.nwk", Model.newickFile},
		{"s", "Newick of the clade", "-clade.nwk", Model.cladeFile},
		{"l", "leaf list", "-leaves.txt", Model.leavesFile},
		{"w", "metadata rows", "-rows.csv", Model.rowsFile},
		{"v", "SVG drawing", ".svg", Model.svgFile},
		{"h", "screen as HTML", "-screen.html", Model.snapshotFile},
		{"p", "session file", ".session.json", Model.sessionFile},
	}
}

// exportLines are the menu's lines: each export with what it would hold
// now.
func (m Model) exportLines() []string {
	out := []string{dim.Render("Write a file. Enter (or the letter) asks where, in the current directory unless you give a path."), ""}
	for i, e := range exports {
		out = append(out, m.choice(i, accentSty.Render(e.key)+"  "+padR(e.what, 21)+dim.Render(m.exportAbout(i))))
	}
	return out
}

// exportAbout says what an export would hold now.
func (m Model) exportAbout(i int) string {
	switch exports[i].key {
	case "n":
		s := plural(len(m.ids), "leaf", "leaves")
		var how []string
		if m.filter != "" {
			how = append(how, "filtered")
		}
		if m.rerooted {
			how = append(how, "as re-rooted")
		}
		if m.ladder > 0 {
			how = append(how, "ladderized")
		}
		if len(how) > 0 {
			s += ", " + strings.Join(how, ", ")
		}
		if len(m.folded) > 0 {
			s += "; folded clades written whole"
		}
		return s
	case "s":
		n, onLeaf := m.exportClade()
		k := plural(len(m.cladeOf(n)), "leaf", "leaves")
		switch {
		case n == m.full.Root:
			return "the whole tree, " + k
		case onLeaf:
			return "the clade just above " + m.names[m.leaf[m.cursor]] + ", " + k
		}
		return "the clade under the cursor, " + k
	case "l":
		return m.targetText() + ", one name a line"
	case "w":
		if m.cols == nil {
			return "no metadata"
		}
		return fmt.Sprintf("%s: the ID and %s (.tsv for tabs)", m.targetText(), plural(len(m.shown), "column", "columns"))
	case "v":
		s := fmt.Sprintf("the tree as drawn, %s, with the table and legend", plural(len(m.leaf), "row", "rows"))
		if len(m.leaf) > 5000 {
			s += " (a big file: f or c draws fewer)"
		}
		return s
	case "h":
		return fmt.Sprintf("this screen, %d×%d, its colours kept", m.width, m.height)
	case "p":
		return "the files, root, order, folds, colours, marks: phylo-tui --session opens it"
	}
	return ""
}

// exportKey handles a key in the export menu.
func (m *Model) exportKey(k string) {
	switch k {
	case "esc", "q", "e":
		m.ov = noOverlay
		return
	case "down", "j":
		m.ovCur++
		return
	case "up", "k":
		m.ovCur--
		return
	case "home", "g":
		m.ovCur = 0
		return
	case "end", "G":
		m.ovCur = len(exports) - 1
		return
	case "enter", "space":
	default:
		found := false
		for i, e := range exports {
			if e.key == k {
				m.ovCur, found = i, true
			}
		}
		if !found {
			return
		}
	}
	i := max(0, min(len(exports)-1, m.ovCur))
	if exports[i].key == "w" && m.cols == nil {
		m.message = "no metadata: l writes the leaf list"
		return
	}
	m.ov = noOverlay
	m.exportAt, m.confirm = i, ""
	m.openPrompt(exportPrompt, m.baseName()+exports[i].name)
}

// targetText says which leaves the leaf list and rows hold.
func (m Model) targetText() string {
	ids, what := m.target()
	switch what {
	case "selected":
		return plural(len(ids), "selected leaf", "selected leaves")
	case "leaf":
		return "the leaf under the cursor (space selects more)"
	case "line":
		return "the cursor's line, " + plural(len(ids), "leaf", "leaves")
	}
	return "the cursor's clade, " + plural(len(ids), "leaf", "leaves")
}

// baseName is the start of a default file name: the tree's file name
// without its extension.
func (m Model) baseName() string {
	b := filepath.Base(m.o.Source)
	if b == "." || b == "" || b == "/" {
		b = "tree"
	}
	if e := filepath.Ext(b); e != "" && e != b {
		b = strings.TrimSuffix(b, e)
	}
	return b
}

// writeExport writes export i to the path typed, and says what it wrote.
// A file there already is written over only after a second enter.
func (m *Model) writeExport(text string) (done bool) {
	e := exports[m.exportAt]
	path := expandHome(text)
	if path == "" {
		m.message = "give a file name"
		return false
	}
	if st, err := os.Stat(path); err == nil {
		if st.IsDir() {
			m.message = path + " is a directory: give a file name"
			return false
		}
		if m.confirm != path {
			m.confirm = path
			m.message = path + " is there already: enter again writes over it"
			return false
		}
	}
	data, what, err := e.make(*m, path)
	if err == nil {
		err = m.writeFile(path, data)
	}
	if err != nil {
		m.message = err.Error()
		return false
	}
	m.message = fmt.Sprintf("wrote %s to %s", what, path)
	return true
}

// writeFile writes data to path, never over a file the viewer read.
func (m Model) writeFile(path string, data []byte) error {
	if in := m.isInput(path); in != "" {
		return fmt.Errorf("%s is the %s read: give another name", path, in)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		var pe *fs.PathError
		if errors.As(err, &pe) {
			return fmt.Errorf("can't write %s: %v", path, pe.Err)
		}
		return err
	}
	return nil
}

// isInput says which input path is, or "".
func (m Model) isInput(path string) string {
	same := func(a, b string) bool {
		if a == "" || a == "-" || b == "" {
			return false
		}
		sa, err1 := os.Stat(a)
		sb, err2 := os.Stat(b)
		return err1 == nil && err2 == nil && os.SameFile(sa, sb)
	}
	if same(path, m.o.Inputs.Tree) {
		return "tree"
	}
	for _, f := range m.o.Inputs.Metadata {
		if same(path, f) {
			return "metadata file"
		}
	}
	if same(path, m.o.Inputs.SessionFile) {
		return "session file"
	}
	return ""
}

func expandHome(p string) string {
	p = strings.TrimSpace(p)
	if p == "~" || strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, p[1:])
		}
	}
	return p
}

// shownTree is the tree as rooted and ordered, cut down by the filter:
// what is drawn, with folded clades whole.
func (m Model) shownTree() *tree.Tree {
	if m.fq == nil {
		return m.full
	}
	t, _ := m.full.Prune(func(n int) bool { return m.leafMatches(m.fq, n) })
	return t
}

func (m Model) newickFile(string) ([]byte, string, error) {
	return []byte(newick.Format(m.shownTree()) + "\n"), "the tree (" + plural(len(m.ids), "leaf", "leaves") + ")", nil
}

// exportClade is the node of full that the clade export writes: the clade
// under the cursor or, on a leaf, the clade just above it, as c folds.
func (m Model) exportClade() (n int, onLeaf bool) {
	cur := m.cursorNode()
	if m.up == 0 && !m.foldedRow(m.cursor) {
		if p := m.t.Nodes[cur].Parent; p >= 0 {
			cur = p
		}
		onLeaf = true
	}
	return m.fullOf[cur], onLeaf
}

// cladeOf is the shown leaves under node n of full, in order.
func (m Model) cladeOf(n int) []int {
	sub, orig := m.full.Subtree(n)
	var out []int
	for _, l := range sub.Leaves() {
		if m.fq == nil || m.leafMatches(m.fq, orig[l]) {
			out = append(out, m.idOf[orig[l]])
		}
	}
	return out
}

// cladeTree is the clade under node n of full as a tree, cut down by the
// filter, or nil when the filter leaves none of it.
func (m Model) cladeTree(n int) *tree.Tree {
	sub, orig := m.full.Subtree(n)
	if m.fq == nil {
		return sub
	}
	p, _ := sub.Prune(func(i int) bool { return m.leafMatches(m.fq, orig[i]) })
	return p
}

func (m Model) cladeFile(string) ([]byte, string, error) {
	n, _ := m.exportClade()
	t := m.cladeTree(n)
	if t == nil {
		return nil, "", errors.New("the filter leaves none of that clade")
	}
	k := len(t.Leaves())
	return []byte(newick.Format(t) + "\n"), "a clade of " + plural(k, "leaf", "leaves"), nil
}

func (m Model) leavesFile(string) ([]byte, string, error) {
	ids, what := m.target()
	return leafList(m.names, ids), fmt.Sprintf("%s (%s)", plural(len(ids), "leaf name", "leaf names"), what), nil
}

func leafList(names []string, ids []int) []byte {
	var b bytes.Buffer
	for _, id := range ids {
		b.WriteString(names[id])
		b.WriteByte('\n')
	}
	return b.Bytes()
}

func (m Model) rowsFile(path string) ([]byte, string, error) {
	if m.cols == nil {
		return nil, "", errors.New("there is no metadata to write")
	}
	ids, what := m.target()
	data, err := m.rowsCSV(ids, path)
	return data, fmt.Sprintf("%s (%s)", plural(len(ids), "row", "rows"), what), err
}

// rowsCSV is the metadata of these leaves, the ID and the shown columns, as
// CSV, or TSV when path ends in .tsv or .tab. A leaf without metadata gets
// its name and empty cells.
func (m Model) rowsCSV(ids []int, path string) ([]byte, error) {
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	switch strings.ToLower(filepath.Ext(path)) {
	case ".tsv", ".tab", ".txt":
		w.Comma = '\t'
	}
	head := []string{m.cols[0].name}
	for _, c := range m.shown {
		head = append(head, m.cols[c].name)
	}
	_ = w.Write(head)
	for _, id := range ids {
		row := m.row(id)
		out := []string{m.names[id]}
		for _, c := range m.shown {
			v := ""
			if row != nil {
				v = row[c]
			}
			out = append(out, v)
		}
		_ = w.Write(out)
	}
	w.Flush()
	return b.Bytes(), w.Error()
}

func (m Model) svgFile(string) ([]byte, string, error) {
	return []byte(m.SVG()), "an SVG of " + plural(len(m.leaf), "row", "rows"), nil
}

func (m Model) snapshotFile(string) ([]byte, string, error) {
	return []byte(m.Snapshot()), fmt.Sprintf("the screen (%d×%d)", m.width, m.height), nil
}

func (m Model) sessionFile(path string) ([]byte, string, error) {
	dir := "."
	if abs, err := filepath.Abs(path); err == nil {
		dir = filepath.Dir(abs)
	}
	b, err := json.MarshalIndent(m.session(dir), "", "  ")
	if err != nil {
		return nil, "", err
	}
	what := "the session"
	if m.o.Inputs.Tree == "-" {
		what += " (the tree came from standard input, so --session can't open it)"
	}
	return append(b, '\n'), what, nil
}

// Request is what "phylo-tui export" writes: a path for each export
// wanted ("" for none, "-" for standard output).
type Request struct {
	Newick, Leaves, Rows, SVG, Snapshot, Session string
	Clade                                        []string // leaf names: their smallest clade, for Newick, leaves and rows
	Width, Height                                int      // the screen for Snapshot
}

// Export writes what r asks for, from the view o opens to. Leaves and rows
// are those of r.Clade when it is given, else the selected leaves (a
// session's), else every leaf shown. It gives a line for each file
// written.
func Export(o Options, r Request, stdout io.Writer) ([]string, error) {
	m, err := New(o)
	if err != nil {
		return nil, err
	}
	next, _ := m.Update(tea.WindowSizeMsg{Width: max(40, r.Width), Height: max(8, r.Height)})
	m = next.(Model)

	clade := -1
	if len(r.Clade) > 0 {
		names := m.byName()
		var nodes []int
		for _, n := range r.Clade {
			ids := names[strings.TrimSpace(n)]
			if len(ids) == 0 {
				return nil, fmt.Errorf("--clade: the tree has no leaf %q", n)
			}
			for _, id := range ids {
				for i, x := range m.idOf {
					if x == id && m.full.IsLeaf(i) {
						nodes = append(nodes, i)
					}
				}
			}
		}
		clade = m.full.MRCA(nodes...)
	}
	ids := m.ids
	what := "every leaf shown"
	switch {
	case clade >= 0:
		ids, what = m.cladeOf(clade), "the clade"
		if len(ids) == 0 {
			return nil, errors.New("--clade: the filter leaves none of that clade")
		}
	default:
		var sel []int
		for _, id := range m.ids {
			if m.sel[id] {
				sel = append(sel, id)
			}
		}
		if len(sel) > 0 {
			ids, what = sel, "selected"
		}
	}

	type job struct {
		path string
		make func() ([]byte, string, error)
	}
	jobs := []job{
		{r.Newick, func() ([]byte, string, error) {
			if clade >= 0 {
				t := m.cladeTree(clade)
				return []byte(newick.Format(t) + "\n"), "a clade of " + plural(len(t.Leaves()), "leaf", "leaves"), nil
			}
			return m.newickFile("")
		}},
		{r.Leaves, func() ([]byte, string, error) {
			return leafList(m.names, ids), fmt.Sprintf("%s (%s)", plural(len(ids), "leaf name", "leaf names"), what), nil
		}},
		{r.Rows, func() ([]byte, string, error) {
			if m.cols == nil {
				return nil, "", errors.New("--rows: there is no metadata")
			}
			b, err := m.rowsCSV(ids, r.Rows)
			return b, fmt.Sprintf("%s (%s)", plural(len(ids), "row", "rows"), what), err
		}},
		{r.SVG, func() ([]byte, string, error) { return m.svgFile("") }},
		{r.Snapshot, func() ([]byte, string, error) { return m.snapshotFile("") }},
		{r.Session, func() ([]byte, string, error) { return m.sessionFile(r.Session) }},
	}
	std := 0
	for _, j := range jobs {
		if j.path == "-" {
			std++
		}
	}
	if std > 1 {
		return nil, errors.New("only one export can go to standard output (-)")
	}
	var done []string
	for _, j := range jobs {
		if j.path == "" {
			continue
		}
		data, what, err := j.make()
		if err != nil {
			return done, err
		}
		if j.path == "-" {
			if _, err := stdout.Write(data); err != nil {
				return done, err
			}
			continue
		}
		if err := m.writeFile(expandHome(j.path), data); err != nil {
			return done, err
		}
		done = append(done, fmt.Sprintf("wrote %s to %s", what, j.path))
	}
	return done, nil
}
