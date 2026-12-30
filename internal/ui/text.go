package ui

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Text layout helpers, as in fleur's and slurm-monitor's TUIs.

// truncANSI cuts styled text to n visible cells.
func truncANSI(s string, n int) string {
	if lipgloss.Width(s) <= n {
		return s
	}
	return ansi.Truncate(s, max(0, n-1), "…")
}

// padR fits styled text to exactly w cells, left-aligned.
func padR(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = truncANSI(s, w)
	return s + strings.Repeat(" ", max(0, w-lipgloss.Width(s)))
}

// padL fits styled text to exactly w cells, right-aligned.
func padL(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = truncANSI(s, w)
	return strings.Repeat(" ", max(0, w-lipgloss.Width(s))) + s
}

// midTrunc cuts plain text to w cells by taking out its middle, so both
// ends of an ID stay readable.
func midTrunc(s string, w int) string {
	n := lipgloss.Width(s)
	if n <= w {
		return s
	}
	if w <= 1 {
		return ansi.Truncate(s, w, "")
	}
	head := (w - 1) / 2
	tail := w - 1 - head
	return ansi.Truncate(s, head, "") + "…" + ansi.TruncateLeft(s, n-tail, "")
}

// blanks look alike and are one cell wide each: space, no-break space, en
// space, figure space.
var blanks = [4]string{" ", "\u00a0", "\u2002", "\u2007"}

// rowPadding is a pair of blank cells that differs for each of 16 rows.
// When lines move up or down, Bubble Tea recognises them by their text and
// has the terminal scroll part of the screen, which leaves blank or
// misplaced rows in some terminals (slurm-monitor found this in tmux);
// lines that differ by row are redrawn instead.
func rowPadding(i int) (a, b string) { return blanks[i%4], blanks[i/4%4] }

// num is a branch length or distance, short.
func num(v float64) string {
	return strconv.FormatFloat(v, 'g', 4, 64)
}
