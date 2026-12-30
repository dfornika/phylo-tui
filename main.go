// phylo-tui is a terminal viewer for phylogenetic trees: the tree on the
// left and one row of metadata per leaf on the right, lined up.
//
//	phylo-tui TREE.nwk [META.csv ...]   a Newick tree, with CSV or TSV metadata
//	phylo-tui --demo                    a made-up tree and metadata, to try it
//	phylo-tui --frame 100x30 ...        print one screen as plain text and exit
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/dfornika/phylo-tui/internal/demo"
	"github.com/dfornika/phylo-tui/internal/meta"
	"github.com/dfornika/phylo-tui/internal/newick"
	"github.com/dfornika/phylo-tui/internal/tree"
	"github.com/dfornika/phylo-tui/internal/ui"
)

// version is set when a release is built (-ldflags "-X main.version=...").
var version = "dev"

type files []string

func (f *files) String() string     { return strings.Join(*f, ",") }
func (f *files) Set(v string) error { *f = append(*f, v); return nil }

func main() {
	var metas files
	flag.Var(&metas, "meta", "a metadata `FILE` (CSV or TSV) joined to the leaves by ID; may be given more than once")
	demoFlag := flag.Bool("demo", false, "show a made-up tree and metadata")
	demoLeaves := flag.Int("demo-leaves", demo.Size, "leaves in the --demo tree (`N`), to try large trees")
	idCol := flag.String("id-col", "", "the metadata `COLUMN` holding leaf IDs (default: the first)")
	sep := flag.String("sep", "auto", "the metadata separator: auto, comma or tab")
	strict := flag.Bool("strict", false, "join exact IDs only (no case, space or underscore near matches)")
	which := flag.Int("tree", 1, "which tree to show (`N`), when the file has several")
	noMouse := flag.Bool("no-mouse", false, "leave the mouse to the terminal (M switches it in the viewer too)")
	theme := flag.String("theme", "auto", "colours for a `THEME`: auto (follow the terminal), dark or light")
	colour := flag.String("color", "", "colour the leaves by a metadata `COLUMN`, or none (o picks one in the viewer)")
	flag.StringVar(colour, "colour", "", "the same as --color (`COLUMN`)")
	branches := flag.Bool("branches", false, "with --color, colour the branches of clades that are all one colour too")
	filter := flag.String("filter", "", "show only the leaves this `QUERY` matches, as f does (place=Eastport, date>=2026-01-01...)")
	cols := flag.String("columns", "", "the metadata `COLUMNS` to show, in order, separated by commas")
	midpoint := flag.Bool("midpoint", false, "root the tree at its midpoint (R in the viewer; T puts it back)")
	ladder := flag.String("ladderize", "", "ladderize the tree: `up` (bigger clades on top) or down (L in the viewer)")
	cutLong := flag.Bool("cut-long", false, "draw branches much longer than the rest cut short (b in the viewer)")
	overview := flag.Bool("overview", false, "open with the whole tree on the screen, in braille (z in the viewer; on by default past 20,000 leaves)")
	frame := flag.String("frame", "", "print one screen of `WxH` cells as plain text and exit")
	showVersion := flag.Bool("version", false, "show the version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: phylo-tui [flags] TREE.nwk [META.csv ...]\n"+
			"       phylo-tui --demo\n\n"+
			"View a Newick tree with its metadata: one table row per leaf, lined up\n"+
			"with the tree. TREE may be - for standard input. The metadata's first\n"+
			"column holds the leaf IDs, unless --id-col names another.\n\n")
		flag.PrintDefaults()
	}
	args := parseArgs(os.Args[1:])
	set := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if *showVersion {
		fmt.Println("phylo-tui", version)
		return
	}
	metas = append(metas, args[min(1, len(args)):]...)

	var sepRune rune
	switch *sep {
	case "auto":
	case "comma", ",":
		sepRune = ','
	case "tab", "\\t", "\t":
		sepRune = '\t'
	default:
		fail(fmt.Errorf("--sep %q: use auto, comma or tab", *sep))
	}
	switch *theme {
	case "auto", "dark", "light":
	default:
		fail(fmt.Errorf("--theme %q: use auto, dark or light", *theme))
	}

	o := ui.Options{Strict: *strict, Mouse: !*noMouse, Theme: *theme}
	switch {
	case *demoFlag:
		if len(args) > 0 || len(metas) > 0 {
			fail(fmt.Errorf("--demo shows made-up data: give it no files"))
		}
		if *demoLeaves < 2 {
			fail(fmt.Errorf("--demo-leaves: at least 2"))
		}
		nwk, csv := demo.Generate(*demoLeaves, 1)
		trees, err := newick.Parse([]byte(nwk))
		if err != nil {
			fail(err)
		}
		tab, err := meta.Parse([]byte(csv), ',', "", ".csv")
		if err != nil {
			fail(err)
		}
		tab.Files = []string{"demo.csv"}
		o.Tree, o.Table, o.Source, o.Note = trees[0], tab, "demo.nwk", "demo: made-up data"
	case len(args) == 0:
		flag.Usage()
		os.Exit(2)
	default:
		t, note, err := readTree(args[0], *which)
		if err != nil {
			fail(err)
		}
		o.Tree, o.Note, o.Source = t, note, filepath.Base(args[0])
		if args[0] == "-" {
			o.Source = "stdin"
		}
		for _, f := range metas {
			tab, err := meta.Read(f, sepRune, *idCol)
			if err != nil {
				fail(err)
			}
			tab.Files = []string{filepath.Base(f)}
			if o.Table == nil {
				o.Table = tab
			} else {
				o.Table.Merge(tab)
			}
		}
	}

	o.Color, o.Branches, o.Filter = *colour, *branches, *filter
	o.Midpoint, o.Ladderize, o.Cut, o.Overview = *midpoint, *ladder, *cutLong, *overview
	if o.Color == "none" {
		o.Color = ""
	}
	if *demoFlag && !set["color"] && !set["colour"] {
		o.Color, o.Branches = "sequence_type", true
	}
	if set["columns"] {
		o.Columns = strings.Split(*cols, ",")
	}
	if *frame != "" {
		w, h, err := size(*frame)
		if err != nil {
			fail(err)
		}
		f, err := ui.Frame(o, w, h)
		if err != nil {
			fail(err)
		}
		fmt.Println(f)
		return
	}
	m, err := ui.New(o)
	if err != nil {
		fail(err)
	}
	if _, err := tea.NewProgram(m, programOptions(os.Environ())...).Run(); err != nil {
		fail(err)
	}
}

// parseArgs parses the flags, which may come before or after the files,
// and returns the files. After "--" everything is a file.
func parseArgs(rest []string) []string {
	var files []string
	for {
		_ = flag.CommandLine.Parse(rest) // flag.ExitOnError: errors exit
		left := flag.Args()
		if used := len(rest) - len(left); used > 0 && rest[used-1] == "--" {
			return append(files, left...)
		}
		if len(left) == 0 {
			return files
		}
		files = append(files, left[0])
		rest = left[1:]
	}
}

// readTree reads tree number which (from 1) from path, or standard input
// for "-".
func readTree(path string, which int) (*tree.Tree, string, error) {
	f := os.Stdin
	if path != "-" {
		var err error
		if f, err = os.Open(path); err != nil {
			return nil, "", err
		}
		defer f.Close()
	}
	trees, err := newick.Read(f)
	if err != nil {
		return nil, "", fmt.Errorf("%s: %w", path, err)
	}
	if which < 1 || which > len(trees) {
		return nil, "", fmt.Errorf("%s: --tree %d, but the file has %s", path, which, plural(len(trees), "tree", "trees"))
	}
	note := ""
	if len(trees) > 1 {
		note = fmt.Sprintf("tree %d of %d (--tree)", which, len(trees))
	}
	return trees[which-1], note, nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func size(s string) (w, h int, err error) {
	a, b, ok := strings.Cut(strings.ToLower(s), "x")
	if ok {
		w, err = strconv.Atoi(a)
		if err == nil {
			h, err = strconv.Atoi(b)
		}
	}
	if !ok || err != nil || w < 1 || h < 1 {
		return 0, 0, fmt.Errorf("--frame %q: give it as WIDTHxHEIGHT, like 100x30", s)
	}
	return w, h, nil
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "phylo-tui:", err)
	os.Exit(1)
}
