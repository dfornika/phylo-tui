// Package query matches leaves by their name and metadata, for search and
// filter. A query is terms separated by spaces, and a leaf must match all
// of them:
//
//	ST131                text in the leaf name or any value (any case)
//	!ST131               not anywhere
//	place=Eastport       a column's value is exactly this (any case)
//	place=Eastport,Ashford   one of these
//	place!=Eastport      none of these
//	type~swab            the value holds this text
//	type!~swab           the value doesn't hold it
//	date>=2026-03-01     compared as numbers when both are, else as text,
//	depth<0.02           so ISO dates compare by date
//	sample_type="rectal swab"   quotes keep spaces (and , = ~ < >) in
//
// A column is named by its header, in any case, or by the start of it when
// only one header starts that way; name (or leaf, or id) is the leaf
// name. A leaf with no metadata row has empty values.
package query

import (
	"fmt"
	"strconv"
	"strings"
)

// Query is a parsed query.
type Query struct {
	terms []term
}

type term struct {
	col    int    // -1: name or any value; 0: the leaf name; else a column
	op     string // "", "!", "=", "!=", "~", "!~", ">", ">=", "<", "<="
	values []string
	num    []float64
	isNum  []bool
}

var ops = []string{"!=", "!~", ">=", "<=", "=", "~", ">", "<"}

// Parse reads a query. columns is the metadata's headers, the ID column
// first (nil without metadata). An empty query is nil: it matches nothing
// for search and everything for a filter, as the caller decides.
func Parse(s string, columns []string) (*Query, error) {
	toks, err := tokens(s)
	if err != nil {
		return nil, err
	}
	if len(toks) == 0 {
		return nil, nil
	}
	q := &Query{}
	for _, tk := range toks {
		t := term{col: -1}
		if tk.op == "" {
			text := tk.left
			if strings.HasPrefix(text, "!") && !tk.quotedNeg {
				t.op, text = "!", text[1:]
			}
			if text == "" {
				continue
			}
			t.values = []string{strings.ToLower(text)}
		} else {
			if tk.left == "" {
				return nil, fmt.Errorf("%q: name a column before %s", tk.raw, tk.op)
			}
			c, err := column(tk.left, columns)
			if err != nil {
				return nil, err
			}
			t.col, t.op = c, tk.op
			for _, v := range tk.values {
				t.values = append(t.values, strings.ToLower(v))
			}
			if t.op == ">" || t.op == ">=" || t.op == "<" || t.op == "<=" {
				if len(t.values) != 1 || t.values[0] == "" {
					return nil, fmt.Errorf("%q: give one value to compare with", tk.raw)
				}
			}
		}
		for _, v := range t.values {
			f, err := strconv.ParseFloat(v, 64)
			t.num = append(t.num, f)
			t.isNum = append(t.isNum, err == nil)
		}
		q.terms = append(q.terms, t)
	}
	if len(q.terms) == 0 {
		return nil, nil
	}
	return q, nil
}

// column finds a column by name, in any case, or by a prefix only one has.
func column(name string, columns []string) (int, error) {
	low := strings.ToLower(name)
	for i, c := range columns {
		if strings.ToLower(c) == low {
			return i, nil
		}
	}
	switch low {
	case "name", "leaf", "id":
		return 0, nil
	}
	found := -1
	var some []string
	for i, c := range columns {
		if strings.HasPrefix(strings.ToLower(c), low) {
			if found >= 0 {
				some = append(some, c)
				continue
			}
			found = i
			some = append(some, c)
		}
	}
	switch {
	case len(some) == 1:
		return found, nil
	case len(some) > 1:
		return 0, fmt.Errorf("%q could be %s", name, strings.Join(some, " or "))
	case len(columns) == 0:
		return 0, fmt.Errorf("no column %q: there is no metadata (name= matches leaf names)", name)
	}
	return 0, fmt.Errorf("no column %q (columns: %s)", name, strings.Join(columns, ", "))
}

// Match: the leaf matches every term. name and row must be lower-cased
// already (as Lower does); row is nil for a leaf with no metadata.
func (q *Query) Match(name string, row []string) bool {
	if q == nil {
		return false
	}
	for i := range q.terms {
		if !q.terms[i].match(name, row) {
			return false
		}
	}
	return true
}

func (t *term) match(name string, row []string) bool {
	if t.col < 0 {
		has := strings.Contains(name, t.values[0])
		for i := 1; !has && i < len(row); i++ {
			has = strings.Contains(row[i], t.values[0])
		}
		return has == (t.op == "")
	}
	v := name
	if t.col > 0 {
		v = ""
		if t.col < len(row) {
			v = row[t.col]
		}
	}
	switch t.op {
	case "=", "!=":
		eq := false
		for _, w := range t.values {
			eq = eq || v == w
		}
		return eq == (t.op == "=")
	case "~", "!~":
		has := false
		for _, w := range t.values {
			has = has || strings.Contains(v, w)
		}
		return has == (t.op == "~")
	}
	if v == "" {
		return false
	}
	var c int
	if f, err := strconv.ParseFloat(v, 64); err == nil && t.isNum[0] {
		switch {
		case f < t.num[0]:
			c = -1
		case f > t.num[0]:
			c = 1
		}
	} else {
		c = strings.Compare(v, t.values[0])
	}
	switch t.op {
	case ">":
		return c > 0
	case ">=":
		return c >= 0
	case "<":
		return c < 0
	}
	return c <= 0
}

// Lower is s in lower case, for Match.
func Lower(s string) string { return strings.ToLower(s) }

// LowerRow is a row in lower case, for Match.
func LowerRow(row []string) []string {
	out := make([]string, len(row))
	for i, v := range row {
		out[i] = strings.ToLower(v)
	}
	return out
}

type token struct {
	raw       string
	left      string // the column, or the whole term without an operator
	op        string
	values    []string
	quotedNeg bool // the term started with a quote, so a ! in it is text
}

// tokens splits s at spaces outside quotes, and each term at its first
// operator outside quotes, and the values at commas outside quotes.
func tokens(s string) ([]token, error) {
	var out []token
	rs := []rune(s)
	i := 0
	for {
		for i < len(rs) && (rs[i] == ' ' || rs[i] == '\t') {
			i++
		}
		if i >= len(rs) {
			return out, nil
		}
		start := i
		tk := token{quotedNeg: rs[i] == '"' || rs[i] == '\''}
		var cur strings.Builder
		var quote rune
		inValues := false
		for i < len(rs) {
			r := rs[i]
			if quote != 0 {
				if r == quote {
					quote = 0
				} else {
					cur.WriteRune(r)
				}
				i++
				continue
			}
			if r == '"' || r == '\'' {
				quote = r
				i++
				continue
			}
			if r == ' ' || r == '\t' {
				break
			}
			if !inValues {
				if op := opAt(rs, i, start); op != "" {
					tk.left, tk.op, inValues = cur.String(), op, true
					cur.Reset()
					i += len(op)
					continue
				}
			} else if r == ',' {
				tk.values = append(tk.values, cur.String())
				cur.Reset()
				i++
				continue
			}
			cur.WriteRune(r)
			i++
		}
		if quote != 0 {
			return nil, fmt.Errorf("a quote isn't closed: %s", string(rs[start:]))
		}
		if inValues {
			tk.values = append(tk.values, cur.String())
		} else {
			tk.left = cur.String()
		}
		tk.raw = string(rs[start:i])
		out = append(out, tk)
	}
}

func opAt(rs []rune, i, start int) string {
	for _, op := range ops {
		if i+len(op) <= len(rs) && string(rs[i:i+len(op)]) == op {
			// a leading ! is negation of a plain term, not !=
			if i == start && op[0] == '!' {
				continue
			}
			return op
		}
	}
	return ""
}

// Column is the column term i names: 0 for the leaf name, -1 for none.
func (q *Query) Column(i int) int { return q.terms[i].col }
