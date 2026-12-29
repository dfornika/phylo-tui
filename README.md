# phylo-tui

A terminal viewer for phylogenetic trees. The tree is on the left and one row
of metadata per leaf on the right, lined up, as in the web viewer
[phylo](https://github.com/dfornika/phylo). It is a single static binary that
needs nothing installed, so it runs on a cluster head node over SSH, in tmux
(2.7 and up) or in the VS Code terminal.

```
phylo-tui · demo.nwk · 60 leaves · demo.csv: 5 columns · 2 without metadata, 1 row not in the tree, 1 near …
0────────0.01─────0.02──────0.03─────0.04────────│ sample_id collection_date place     sample_type          ›
                                   ┌─● S27       │ S27       2026-04-13      Westmoor  rectal swab
                     ┌─────────────┤ ┌───┬● S32  │ S32       2026-03-26      Eastport  rectal swab
                    ┌┤             └─┤   └● S05  │ S05       2026-04-17      Riverton  rectal swab
                ┌───┤│               └● S34      │ S34       2026-04-05      Eastport  urine
                │   │└─● S26                     │ S26       2026-04-12      Westmoor  blood
                │   └─┬─────● S22                │ S22       2026-03-14      Eastport  blood
      ┌─────────┤     └─● S58                    │ S58       2026-03-15      Eastport  sputum
      │         │  ┌┬● S33                       │ S33       2026-04-26      Northvale urine
      │         │┌─┤└● S54                       │ S54       2026-03-26      Northvale blood
      │         └┤ └● S53                        │ S53       2026-03-23      Northvale blood
┌─────┤          └┬● S06                         │ S06       2026-03-18      Northvale sputum
S27 · from root 0.03982 · branch 0.002202                                  demo: made-up data · 1/60 · ? keys
```

## Use

```sh
phylo-tui tree.nwk                     # just the tree
phylo-tui tree.nwk metadata.csv        # with metadata (CSV or TSV)
phylo-tui --meta a.csv --meta b.tsv tree.nwk
phylo-tui --demo                       # a made-up tree and metadata
phylo-tui --demo --frame 120x40        # print one screen as text and exit
```

`phylo-tui --help` lists every flag.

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

## Keys

| Key | Does |
| --- | --- |
| `↑ ↓` `j k`, `PgUp PgDn`, `g G` | move leaf by leaf, by a page, to the ends |
| `Tab` | switch between the tree and the table |
| `← →` `h l` | tree: pan when zoomed in; table: scroll the columns |
| `+ −`, `0` | zoom the tree sideways; fit it again |
| `s` | scale bar from the root or from the tips |
| `u` | leaves and rows that don't match |
| `M` | mouse on or off (off lets the terminal select text) |
| `?`, `q` | keys, quit |

Click a row to move there; the wheel scrolls, Shift+wheel scrolls sideways.

## Build

```sh
go build .            # or take the static binary from a CI run's artifacts
go test ./...
```

## Plan

This is the first of five rounds:

1. **Read and draw** (this): Newick and metadata, tree and table lined up,
   scrolling, zoom, scale bar, `--demo`.
2. **Find and mark**: search and filter, selection, colour by a column,
   legend, highlights, column picker.
3. **Reshape**: collapse clades with summary rows, re-root, ladderize,
   long-branch breaks, an overview zoom for very large trees.
4. **Get things out**: Newick of a subtree, leaf lists, rows, SVG, a
   terminal snapshot, a session file.
5. **Graphics**: try drawing the tree pane with Sixel or the kitty
   protocol, where the terminal can show it.
