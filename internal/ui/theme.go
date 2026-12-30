package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
)

// The palette and the way it is applied follow fleur's TUI
// (github.com/fleur-cwl/fleur, tui/internal/ui/theme.go, MIT licence), as
// slurm-monitor's do, so the tools look alike.

type palette struct{ accent, muted, border, selBg, selFg string }

var darkPalette = palette{accent: "#F5B83D", muted: "#8B93A7", border: "#4C566A", selBg: "#323C55", selFg: "#FFFFFF"}

var lightPalette = palette{accent: "#A86200", muted: "#667085", border: "#B4BBC8", selBg: "#DCE4F5", selFg: "#111827"}

// The styles, set by applyTheme (from the event loop only).
var (
	bold = lipgloss.NewStyle().Bold(true)

	dim, title, head, headOn, selSty, borderSty, accentSty lipgloss.Style
)

func init() { applyTheme(true, true) }

// applyTheme sets the styles for a dark or light background. Without at
// least 256 colours (rich false) the cursor row uses reverse video, as a
// background tint may be invisible or absent.
func applyTheme(dark, rich bool) {
	p := lightPalette
	if dark {
		p = darkPalette
	}
	dim, title, head = fg(p.muted), fg(p.accent).Bold(true), fg(p.muted).Bold(true)
	headOn = fg(p.accent).Bold(true)
	accentSty, borderSty = fg(p.accent), fg(p.border)
	selSty = fg(p.selFg).Background(lipgloss.Color(p.selBg)).Bold(true)
	if !rich {
		selSty = lipgloss.NewStyle().Reverse(true)
	}
}

func fg(c string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(c)) }

// richProfile: the terminal has 256 colours or more.
func richProfile(p colorprofile.Profile) bool { return p >= colorprofile.ANSI256 }

// onSelection renders s, which may hold coloured parts, as the cursor row:
// the selection's style is set again after each part ends, so the parts
// keep their colours on the selection's background.
func onSelection(s string) string {
	on, _, _ := strings.Cut(selSty.Render("x"), "x")
	if on == "" {
		return s
	}
	s = strings.ReplaceAll(s, "\x1b[0m", "\x1b[m")
	return on + strings.ReplaceAll(s, "\x1b[m", "\x1b[m"+on) + "\x1b[m"
}
