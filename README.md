# phylo-tui

A terminal viewer for phylogenetic trees. The tree is on the left and one row
of metadata per leaf on the right, lined up, as in the web viewer
[phylo](https://github.com/dfornika/phylo). It is a single static binary that
needs nothing installed, so it runs on a cluster head node over SSH, in tmux
(2.7 and up) or in the VS Code terminal.

```
phylo-tui · demo.nwk · 60 leaves · demo.csv: 5 columns · 2 without metadata, 1 row not in the tree, 1 near …
0──────0.01────0.02───0.03────0.04───────│ sample_id collection_date place     sample_type ›│ sequence_type
                            ┌─● S27      │ S27       2026-04-13      Westmoor  rectal swab  │ ● ST405 8
                 ┌──────────┤ ┌──┬● S32  │ S32       2026-03-26      Eastport  rectal swab  │ ● ST131 7
                ┌┤          └─┤  └● S05  │ S05       2026-04-17      Riverton  rectal swab  │ ● ST73 7
             ┌──┤│            └● S34     │ S34       2026-04-05      Eastport  urine        │ ● ST38 6
             │  │└● S26                  │ S26       2026-04-12      Westmoor  blood        │ ● ST95 6
             │  └┬────● S22              │ S22       2026-03-14      Eastport  blood        │ ● ST167 5
     ┌───────┤   └─● S58                 │ S58       2026-03-15      Eastport  sputum       │ ● ST410 5
     │       │ ┌┬● S33                   │ S33       2026-04-26      Northvale urine        │ ● ST648 5
     │       │┌┤└● S54                   │ S54       2026-03-26      Northvale blood        │ ● ST69 5
     │       └┤└● S53                    │ S53       2026-03-23      Northvale blood        │ ● ST10 4
┌────┤        └┬● S06                    │ S06       2026-03-18      Northvale sputum       │ ○ no metadata 2
S27 · sequence_type ST131 · from root 0.03982 · branch 0.002202            demo: made-up data · 1/60 · ? keys
```

## Use

```sh
phylo-tui tree.nwk                     # just the tree
phylo-tui tree.nwk metadata.csv        # with metadata (CSV or TSV)
phylo-tui --meta a.csv --meta b.tsv tree.nwk
phylo-tui --demo                       # a made-up tree and metadata
phylo-tui --demo --frame 120x40        # print one screen as text and exit

phylo-tui tree.nwk meta.csv --color place --branches
phylo-tui tree.nwk meta.csv --filter 'collection_date>=2026-01-01 amr_level=high'
phylo-tui tree.nwk meta.csv --columns place,sample_type

phylo-tui tree.nwk --midpoint --ladderize up
phylo-tui tree.nwk --cut-long          # draw an outgroup's long branch cut short
phylo-tui big.nwk --overview           # the whole tree on the screen, in braille
phylo-tui tree.nwk --graphics auto     # the tree in pixels, where the terminal can

phylo-tui --session view.json          # open a view saved with e, p
phylo-tui export --svg tree.svg tree.nwk meta.csv --color place
```

`phylo-tui --help` lists every flag. Flags may come before or after the
files. `--demo` opens coloured by sequence type, branches too
(`--color none` turns that off).

**Trees.** Newick, as IQ-TREE, FastTree, RAxML and BEAST write it: quoted
labels, `[...]` comments, support values on internal nodes, missing branch
lengths (drawn by topology when there are none) and several trees in one
file (`--tree N` picks one). Underscores in labels are kept as they are.

**Metadata.** The first column holds the leaf IDs (`--id-col NAME` picks
another). The separator is told from the file (`--sep` overrides it).
Several files are joined on the ID; where they disagree, the first file's
value is kept. Leaves with no row are drawn with ○, rows with no leaf are
listed, and IDs that differ only in case, spaces, quotes or underscores are
joined and listed too (`--strict` turns that off). Press `u` to see all of
these.

## Find and mark

**Search** (`/`) marks the leaves that match as you type and moves to the
first; `n` and `N` go to the next and previous, and `esc` clears it.
**Filter** (`f`) draws only the leaves that match: the tree is cut down to
them, with the branches between kept at their full length, so distances
from the root stay as they were. `F` shows every leaf again. Selections,
highlights and colours stay with their leaves through a filter.

Both take the same query. Words are all ANDed:

| Query | Matches |
| --- | --- |
| `ST131` | the text in the leaf name or any value, in any case |
| `!ST131` | not anywhere |
| `place=Eastport,Ashford` | a value that is one of these (any case) |
| `place!=Eastport` | a value that is none of these |
| `sample_type~swab`, `!~` | a value that holds the text, or doesn't |
| `collection_date>=2026-03-01`, `>`, `<`, `<=` | numbers compare as numbers, anything else as text, so ISO dates work |
| `sample_type="rectal swab"` | quotes keep spaces in |
| `name~S0` | the leaf name (also `leaf=`, `id=`) |

A column can be named by the start of its header when only one header
starts that way (`coll>=2026-03`). A leaf with no metadata row has empty
values.

**The cursor can sit on a clade.** `←` (or `h`) moves the cursor from a
leaf to the node above it, and again to the node above that; `→` goes back
down. The clade under the cursor is drawn in heavy lines, and the status
line says how many leaves it has and its branch length and label (often a
support value). Clicking a branch puts the cursor on that node.

**Select** with `space` (the leaf or the whole clade under the cursor;
again to unselect), `Shift+↑ ↓` or `J K` to select while moving, a mouse
drag over rows, `a` for every leaf shown and `A` for none. Selected leaves
are underlined and marked with ▌ beside the table.

**Highlight** with `m`: it asks for a label and marks the selection (or,
with nothing selected, the clade under the cursor) with ◆ in a colour of
its own, listed in the legend. `x` takes the highlight off, `X` clears them
all. Up to eight at a time.

**Colour by a column** with `o`, or a click on a column heading. Text
columns get a colour for each value (the eleven commonest, when there are
more than twelve, and the rest as "others"); numbers and dates get a
gradient, and `t` in the picker colours them as values instead. `b` in the
picker colours the branches of every clade whose leaves are all one colour.
The legend on the right (`O` hides it) counts the leaves shown for each
colour and highlight; clicking a line selects those leaves.

**Columns:** `C` picks which table columns show and in what order.

## Reshape

**Fold** a clade with `c`: it becomes one row, drawn as ▸ with a dotted
line as far as its deepest leaf and the number of leaves it holds. Its
table row shows each value the clade's leaves share, the range of their
numbers or dates, or how many values they have. `c` on a folded row opens
it again (on a leaf, `c` folds the clade just above it), and `E` opens
every fold. Folds stay through filters and ladderizing; selecting a folded
row selects all its leaves.

**Re-root** with `r`, on the middle of the branch above the leaf or clade
under the cursor, as phylo does; `R` roots the tree at its midpoint (half
way along the longest path between two leaves). Distances between leaves
stay the same, and support values on internal nodes stay with the branch
they belong to. **Ladderize** with `L`: bigger clades on top, then at the
bottom, then the file's order again. `T` puts the tree back as the file
has it, root and order. The title line says when the tree is drawn
re-rooted, ladderized or with folds.

**Long branches:** `b` draws branches more than four times longer than
90% of the branches cut short, with ═ in them, so an outgroup or a far-off
sample doesn't squash the rest of the tree. The status line gives a cut
branch's true length, and the scale becomes a bar of a set length, since
distances from the root no longer line up past a cut.

**Overview:** `z` draws the tree in braille, four leaves a line, and then
the whole tree on the screen; `z` again goes back to a leaf a line. Each
line's table row sums up its leaves the way a folded row does, and the
marker at the tree's right edge shows a highlight (◆), a search match (•)
or the colour the line's leaves share. Moving, selecting and searching
work a line at a time; `←` still walks up to clades, drawn bright. Trees of
more than 20,000 leaves open this way (`--overview` does it for any tree).

## Export

`e` opens the export menu. Each export asks for a file name, with one
made from the tree's file name filled in (`tree-clade.nwk`), and writes in
the current directory unless you give a path. A file there already is
written over only after a second `enter`, and never the tree, metadata or
session file that was read.

| Key | Writes |
| --- | --- |
| `n` | the tree as shown, as Newick: rooted and ladderized as drawn, cut down by the filter, folded clades whole |
| `s` | the clade under the cursor as Newick (on a leaf, the clade just above it, as `c` folds) |
| `l` | leaf names, one a line: the selected leaves, or the leaf or clade under the cursor |
| `w` | the same leaves' metadata rows, the ID and the shown columns, as CSV (`.tsv` or `.tab` for tabs) |
| `v` | an SVG of the tree as drawn, every row, with the table's shown columns, colours, highlights, a scale bar and the legend, on white |
| `h` | the screen as an HTML page, colours kept (menus and messages left out) |
| `p` | a session file: the files, the root, order, folds, long-branch cuts, filter, search, colours, columns, selection, highlights and zoom |

A session file is JSON that names the tree and metadata by path, relative
to the session file when they are in its folder or below, and the leaves
by name. `phylo-tui --session view.json` opens the same view; flags given
with it win over what it holds (`--color none`), and a tree file given
with it is used in place of the one it names.

**From a script**, `phylo-tui export` writes the same files without
opening the viewer, from the view the other flags or a `--session` set up.
`-` writes to standard output.

```sh
phylo-tui export --svg tree.svg --rows rows.csv tree.nwk meta.csv --filter 'st=ST131'
phylo-tui export --clade S01,S09 --newick - tree.nwk     # the smallest clade holding S01 and S09
phylo-tui export --session view.json --svg view.svg --leaves selected.txt
phylo-tui export --snapshot screen.html --frame 160x50 tree.nwk meta.csv
phylo-tui export --save-session view.json tree.nwk meta.csv --midpoint --color place
```

`--leaves` and `--rows` write the `--clade`'s leaves, else a session's
selected leaves, else every leaf shown. PDF is left out: any SVG tool
converts the drawing.

## Pixels

In a terminal that can show pictures, `p` (or `--graphics auto` at the
start) draws the tree pane as a picture: branches at their true length
rather than rounded to whole cells, thin lines, round markers, and a sharp
overview of thousands of leaves. Rows still line up with the table, and
leaf names, the table, the legend and everything else stay text. Keys,
colours, folds, highlights and the mouse work as in text. `p` again goes
back to text. Text is the default, and the viewer uses pixels only when
the terminal answers that it can show them.

| Terminal | How |
| --- | --- |
| kitty (0.28 and up), Ghostty | the kitty graphics protocol |
| foot, WezTerm, Windows Terminal (1.22 and up), xterm (`-ti vt340`) | Sixel |
| VS Code | Sixel, once `terminal.integrated.enableImages` is on |
| tmux 3.4 and up | Sixel when tmux was built with it; or kitty's protocol passed through to the terminal outside, with `set -g allow-passthrough on` and `--graphics kitty` |
| tmux 2.7 (RHEL 8) | text only |

`--graphics kitty` or `--graphics sixel` skips the question and uses
that protocol. Where a terminal offers both, Sixel is used. For Sixel the
viewer needs the terminal to say how big its cells are, in pixels, to line
the picture up; when it doesn't, `auto` stays in text and `sixel` guesses
small. So far it has been tried in kitty 0.32 and xterm 390.

## Colours

With 256 colours or more the colours are Tableau's 10 (and two more) and a
viridis gradient. With 16 colours they are the terminal's own, picked to
stay apart, and with none (`NO_COLOR`) the markers become the digits and
letters the legend lists.

## Keys

| Key | Does |
| --- | --- |
| `↑ ↓` `j k`, `PgUp PgDn`, `g G` | move leaf by leaf (from a clade, to the leaf past it), by a page, to the ends |
| `← →` `h l` | tree: to the node above, and back down; table: scroll the columns |
| `< >`, `Shift+← →` | pan the tree when zoomed in |
| `Tab` | switch between the tree and the table |
| `+ −`, `0` | zoom the tree sideways; fit it again |
| `s` | scale bar from the root or from the tips |
| `/`, `n N`, `esc` | search; next and previous match; clear the search |
| `f`, `F` | show only the leaves that match; show them all |
| `space`, `Shift+↑ ↓` `J K`, `a A` | select the leaf or clade; select while moving; all, none |
| `m`, `x`, `X` | highlight the selection; take it off; clear all |
| `o`, `O`, `C` | colour by a column; legend on or off; pick the table's columns |
| `c`, `E` | fold the clade under the cursor into one row, or open it; open every fold |
| `r`, `R` | root on the branch above the cursor; root at the midpoint |
| `L`, `T` | ladderize (up, down, file order); the tree as the file has it |
| `b` | draw long branches cut short |
| `z` | overview: four leaves a line in braille, the whole tree, back to one |
| `p` | draw the tree in pixels, in terminals that show pictures, or in text |
| `e` | export: Newick, leaf list, rows, SVG, the screen as HTML, a session file |
| `u` | leaves and rows that don't match |
| `M` | mouse on or off (off lets the terminal select text) |
| `?`, `q` | keys, quit |

Click a row to move there, a branch to go to its node, a column heading to
colour by it and a legend line to select its leaves; drag over rows to
select them. The wheel scrolls, Shift+wheel scrolls sideways.

## Build

```sh
go build .            # or take the static binary from a CI run's artifacts
go test ./...
```

## Plan

The five rounds of the first plan are in:

1. **Read and draw**: Newick and metadata, tree and table lined up,
   scrolling, zoom, scale bar, `--demo`.
2. **Find and mark**: search and filter, selection, colour by a column,
   legend, highlights, column picker.
3. **Reshape**: fold clades into summary rows, re-root on a branch or at
   the midpoint, ladderize, long-branch cuts, an overview in braille for
   very large trees.
4. **Get things out**: Newick of the tree and of a clade, leaf lists,
   rows, SVG, the screen as HTML, session files, and `phylo-tui export`
   for scripts.
5. **Graphics**: the tree pane in pixels, with the kitty protocol or
   Sixel, where the terminal can show it.

Still to come: reading ArborView HTML and Nextstrain JSON.
