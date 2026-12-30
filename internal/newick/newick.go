// Package newick reads and writes trees in Newick format.
//
// It reads what pipeline trees usually hold: quoted labels ('it”s', "x"),
// [...] comments (BEAST and IQ-TREE annotations, [&R]), internal node
// labels such as support values, missing branch lengths, and several trees
// in one file. Underscores in unquoted labels are kept as they are, since
// sample IDs often have them.
package newick

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/dfornika/phylo-tui/internal/tree"
)

// Error is a syntax error, with its place in the input.
type Error struct {
	Line, Col int
	Msg       string
}

func (e *Error) Error() string { return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Col, e.Msg) }

// Read reads every tree in r.
func Read(r io.Reader) ([]*tree.Tree, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Parse reads every tree in data. A last tree without its ';' is accepted.
func Parse(data []byte) ([]*tree.Tree, error) {
	if bytes.HasPrefix(bytes.TrimSpace(bytes.ToUpper(firstLine(data))), []byte("#NEXUS")) {
		return nil, &Error{Line: 1, Col: 1, Msg: "this is a NEXUS file; only Newick is read so far"}
	}
	p := &parser{s: data}
	var trees []*tree.Tree
	for {
		p.skipSpace()
		if p.i >= len(p.s) {
			break
		}
		if p.s[p.i] == ';' { // an empty tree, as in ";;"
			p.i++
			continue
		}
		t, err := p.tree()
		if err != nil {
			return nil, err
		}
		trees = append(trees, t)
	}
	if len(trees) == 0 {
		return nil, &Error{Line: 1, Col: 1, Msg: "no tree found"}
	}
	return trees, nil
}

func firstLine(b []byte) []byte {
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		return b[:i]
	}
	return b
}

type parser struct {
	s []byte
	i int
}

func (p *parser) errAt(at int, format string, args ...any) error {
	line, col := 1, 1
	for _, c := range p.s[:min(at, len(p.s))] {
		if c == '\n' {
			line, col = line+1, 1
		} else if c&0xC0 != 0x80 { // count characters, not UTF-8 bytes
			col++
		}
	}
	return &Error{Line: line, Col: col, Msg: fmt.Sprintf(format, args...)}
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v'
}

func (p *parser) skipSpace() {
	for p.i < len(p.s) && isSpace(p.s[p.i]) {
		p.i++
	}
}

// tree reads one tree, up to and including its ';'.
func (p *parser) tree() (*tree.Tree, error) {
	t := tree.New()
	cur, depth := t.Root, 0
	opens := []int{} // where each open '(' is, for errors
	for {
		if p.i >= len(p.s) {
			if depth > 0 {
				return nil, p.errAt(opens[len(opens)-1], "this '(' is never closed")
			}
			return t, nil
		}
		at, c := p.i, p.s[p.i]
		nd := &t.Nodes[cur]
		switch {
		case isSpace(c):
			p.i++
		case c == '(':
			if nd.Name != "" || nd.HasLength || len(nd.Children) > 0 {
				return nil, p.errAt(at, "unexpected '(' (a ',' may be missing before it)")
			}
			depth++
			opens = append(opens, at)
			cur = t.Add(cur)
			p.i++
		case c == ',':
			if depth == 0 {
				return nil, p.errAt(at, "',' outside any parentheses (a ';' may be missing before it)")
			}
			cur = t.Add(nd.Parent)
			p.i++
		case c == ')':
			if depth == 0 {
				return nil, p.errAt(at, "')' without a matching '('")
			}
			depth--
			opens = opens[:len(opens)-1]
			cur = nd.Parent
			p.i++
		case c == ':':
			p.i++
			p.skipSpace()
			start := p.i
			for p.i < len(p.s) && strings.IndexByte("0123456789.eE+-naifNAIF", p.s[p.i]) >= 0 {
				p.i++
			}
			v, err := strconv.ParseFloat(string(p.s[start:p.i]), 64)
			if err != nil {
				return nil, p.errAt(start, "a branch length should follow ':'")
			}
			if nd.HasLength {
				return nil, p.errAt(at, "a second branch length for one node")
			}
			nd.Length, nd.HasLength = v, true
		case c == '[':
			end := bytes.IndexByte(p.s[p.i:], ']')
			if end < 0 {
				return nil, p.errAt(at, "this '[' comment is never closed")
			}
			text := strings.TrimSpace(string(p.s[p.i+1 : p.i+end]))
			if nd.Comment != "" && text != "" {
				nd.Comment += " "
			}
			nd.Comment += text
			p.i += end + 1
		case c == ']':
			return nil, p.errAt(at, "']' without a matching '['")
		case c == ';':
			if depth > 0 {
				return nil, p.errAt(opens[len(opens)-1], "this '(' is never closed")
			}
			p.i++
			return t, nil
		case c == '\'' || c == '"':
			name, err := p.quoted()
			if err != nil {
				return nil, err
			}
			addName(nd, name)
		default:
			start := p.i
			for p.i < len(p.s) && !isSpace(p.s[p.i]) && strings.IndexByte("()[]',:;\"", p.s[p.i]) < 0 {
				p.i++
			}
			addName(nd, string(p.s[start:p.i]))
		}
	}
}

// quoted reads a label in quotes; a doubled quote stands for one.
func (p *parser) quoted() (string, error) {
	q, start := p.s[p.i], p.i
	p.i++
	var b strings.Builder
	for p.i < len(p.s) {
		c := p.s[p.i]
		p.i++
		if c != q {
			b.WriteByte(c)
			continue
		}
		if p.i < len(p.s) && p.s[p.i] == q {
			b.WriteByte(q)
			p.i++
			continue
		}
		return b.String(), nil
	}
	return "", p.errAt(start, "this quoted label is never closed")
}

// addName sets a node's label; words split by spaces join with one space.
func addName(nd *tree.Node, s string) {
	if nd.Name != "" {
		nd.Name += " "
	}
	nd.Name += s
}

// Format writes t as Newick, ending in ';'. Labels that need it are quoted.
func Format(t *tree.Tree) string {
	var b strings.Builder
	type frame struct{ n, next int }
	stack := []frame{{t.Root, 0}}
	for len(stack) > 0 {
		f := &stack[len(stack)-1]
		ch := t.Nodes[f.n].Children
		if f.next == 0 && len(ch) > 0 {
			b.WriteByte('(')
		}
		if f.next < len(ch) {
			if f.next > 0 {
				b.WriteByte(',')
			}
			c := ch[f.next]
			f.next++
			stack = append(stack, frame{c, 0})
			continue
		}
		if len(ch) > 0 {
			b.WriteByte(')')
		}
		nd := t.Nodes[f.n]
		b.WriteString(Quote(nd.Name))
		if nd.Comment != "" {
			b.WriteString("[" + nd.Comment + "]")
		}
		if nd.HasLength {
			b.WriteString(":" + strconv.FormatFloat(nd.Length, 'g', -1, 64))
		}
		stack = stack[:len(stack)-1]
	}
	b.WriteByte(';')
	return b.String()
}

// Quote is a label as Newick writes it: quoted when it holds a character
// that would end it.
func Quote(s string) string {
	if s == "" || strings.IndexFunc(s, func(r rune) bool {
		return strings.ContainsRune("()[]',:;\" \t\n", r)
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
