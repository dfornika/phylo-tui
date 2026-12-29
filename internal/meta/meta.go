// Package meta reads metadata tables (CSV or TSV) and joins them to a
// tree's leaves by ID. As in phylo, the first column is the leaf ID unless
// another is named. Mismatches are reported, never silently dropped.
package meta

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Table is metadata rows, the ID column first.
type Table struct {
	Columns []string
	Rows    [][]string
	Numeric []bool // per column: every value that isn't empty is a number
	Files   []string

	Dups      []string // IDs given in more than one row (the first row is kept)
	Conflicts int      // cells where a later file disagreed with an earlier one (the first is kept)
}

// Read reads one CSV or TSV file. sep is ',' or '\t', or 0 to tell from
// the file name and the header line. idCol names the ID column; "" means
// the first.
func Read(path string, sep rune, idCol string) (*Table, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	t, err := Parse(data, sep, idCol, filepath.Ext(path))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	t.Files = []string{path}
	return t, nil
}

// Parse reads a table from data; ext (".tsv", ".csv"...) helps tell the
// separator when sep is 0.
func Parse(data []byte, sep rune, idCol, ext string) (*Table, error) {
	data = bytes.TrimPrefix(data, []byte("\uFEFF"))
	if sep == 0 {
		sep = sniff(data, ext)
	}
	r := csv.NewReader(bytes.NewReader(data))
	r.Comma, r.LazyQuotes, r.FieldsPerRecord = sep, true, -1
	header, err := r.Read()
	if err == io.EOF {
		return nil, errors.New("the file is empty")
	}
	if err != nil {
		return nil, err
	}
	for i := range header {
		header[i] = strings.TrimSpace(header[i])
	}
	id := 0
	if idCol != "" {
		id = -1
		for i, h := range header {
			if h == idCol {
				id = i
				break
			}
		}
		if id < 0 {
			return nil, fmt.Errorf("no column %q (columns: %s)", idCol, strings.Join(header, ", "))
		}
	}
	order := append([]int{id}, without(len(header), id)...)
	t := &Table{}
	for _, i := range order {
		t.Columns = append(t.Columns, header[i])
	}
	seen := map[string]bool{}
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		row := make([]string, len(order))
		for k, i := range order {
			if i < len(rec) {
				row[k] = strings.TrimSpace(rec[i])
			}
		}
		if row[0] == "" {
			continue
		}
		if seen[row[0]] {
			t.Dups = append(t.Dups, row[0])
			continue
		}
		seen[row[0]] = true
		t.Rows = append(t.Rows, row)
	}
	t.typeColumns()
	return t, nil
}

func without(n, skip int) []int {
	var out []int
	for i := range n {
		if i != skip {
			out = append(out, i)
		}
	}
	return out
}

// sniff tells the separator: by extension, else whichever of tab and comma
// the header line has more of.
func sniff(data []byte, ext string) rune {
	switch strings.ToLower(ext) {
	case ".tsv", ".tab":
		return '\t'
	}
	line := data
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		line = data[:i]
	}
	if bytes.Count(line, []byte("\t")) > bytes.Count(line, []byte(",")) {
		return '\t'
	}
	return ','
}

func (t *Table) typeColumns() {
	t.Numeric = make([]bool, len(t.Columns))
	for c := range t.Columns {
		if c == 0 {
			continue
		}
		any, num := false, true
		for _, row := range t.Rows {
			v := row[c]
			if v == "" {
				continue
			}
			any = true
			if _, err := strconv.ParseFloat(v, 64); err != nil {
				num = false
				break
			}
		}
		t.Numeric[c] = any && num
	}
}

// Merge adds other's columns to t, joined on ID. Rows only in other are
// added. A column both have keeps t's value where t has one, and a
// disagreement is counted in Conflicts.
func (t *Table) Merge(o *Table) {
	t.Files = append(t.Files, o.Files...)
	t.Dups = append(t.Dups, o.Dups...)
	col := map[string]int{}
	for i, c := range t.Columns {
		col[c] = i
	}
	dest := make([]int, len(o.Columns)) // o's column -> t's
	for i, c := range o.Columns {
		if i == 0 {
			continue
		}
		if j, ok := col[c]; ok {
			dest[i] = j
			continue
		}
		dest[i] = len(t.Columns)
		col[c] = dest[i]
		t.Columns = append(t.Columns, c)
	}
	byID := map[string]int{}
	for i, row := range t.Rows {
		byID[row[0]] = i
	}
	for i := range t.Rows {
		t.Rows[i] = pad(t.Rows[i], len(t.Columns))
	}
	for _, orow := range o.Rows {
		i, ok := byID[orow[0]]
		if !ok {
			i = len(t.Rows)
			byID[orow[0]] = i
			t.Rows = append(t.Rows, pad([]string{orow[0]}, len(t.Columns)))
		}
		row := t.Rows[i]
		for k := 1; k < len(orow); k++ {
			v, j := orow[k], dest[k]
			switch {
			case v == "":
			case row[j] == "":
				row[j] = v
			case row[j] != v:
				t.Conflicts++
			}
		}
	}
	t.typeColumns()
}

func pad(row []string, n int) []string {
	for len(row) < n {
		row = append(row, "")
	}
	return row
}

// Join is a table joined to a tree's leaves.
type Join struct {
	Row       []int    // per leaf name given to JoinLeaves: its row in the table, or -1
	NoRow     []string // leaves with no row
	NoLeaf    []string // row IDs that no leaf has
	Near      []Near   // leaves joined to a row by a near match
	DupLeaves []string // leaf names given more than once
}

// Near is a leaf joined to a row whose ID differs only in case, spaces,
// quotes or underscores.
type Near struct{ Leaf, ID string }

// JoinLeaves joins t's rows to leaves (in drawing order). Unless strict,
// a leaf with no exact match takes a row whose ID is the same after
// norm, when only one row is.
func (t *Table) JoinLeaves(leaves []string, strict bool) *Join {
	j := &Join{Row: make([]int, len(leaves))}
	exact := map[string]int{}
	for i, row := range t.Rows {
		exact[row[0]] = i
	}
	loose := map[string]int{} // -2: more than one row
	if !strict {
		for i, row := range t.Rows {
			k := norm(row[0])
			if _, ok := loose[k]; ok {
				loose[k] = -2
			} else {
				loose[k] = i
			}
		}
	}
	used := make([]bool, len(t.Rows))
	seen := map[string]bool{}
	for li, name := range leaves {
		if seen[name] {
			j.DupLeaves = append(j.DupLeaves, name)
		}
		seen[name] = true
		j.Row[li] = -1
		if i, ok := exact[name]; ok {
			j.Row[li], used[i] = i, true
			continue
		}
		if i, ok := loose[norm(name)]; ok && i >= 0 && !used[i] {
			j.Row[li], used[i] = i, true
			j.Near = append(j.Near, Near{name, t.Rows[i][0]})
			continue
		}
		j.NoRow = append(j.NoRow, name)
	}
	for i, u := range used {
		if !u {
			j.NoLeaf = append(j.NoLeaf, t.Rows[i][0])
		}
	}
	return j
}

// norm is an ID with case, surrounding space and quotes, and the
// difference between spaces and underscores taken away.
func norm(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `'"`)
	s = strings.ReplaceAll(s, " ", "_")
	return strings.ToLower(s)
}
