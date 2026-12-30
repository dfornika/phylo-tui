package ui

import (
	"image/color"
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

// Colours for colouring by a column and for highlights. With 256 colours
// or more they are these hex colours; with fewer they are the terminal's
// own 16, picked to stay apart.
var (
	// categories: Tableau's 10, and two more
	catHex      = [maxCats]string{"#4E79A7", "#F28E2B", "#E15759", "#76B7B2", "#59A14F", "#EDC948", "#B07AA1", "#FF9DA7", "#9C755F", "#A0CBE8", "#8CD17D", "#D37295"}
	catHexLight = [maxCats]string{"#3B6290", "#D9751A", "#C8414A", "#4E9A94", "#3F8A37", "#B8960B", "#8E5A82", "#D86C7A", "#7F5B44", "#4F8DBF", "#4E9A3C", "#B5527A"}
	catANSI     = [maxCats]string{"4", "3", "1", "6", "2", "11", "5", "13", "9", "14", "10", "12"}

	// a gradient: viridis, its darkest end left out on a dark background
	// and its lightest on a light one
	viridis  = []string{"#440154", "#472D7B", "#3B528B", "#2C728E", "#21918C", "#28AE80", "#5EC962", "#ADDC30", "#FDE725"}
	gradANSI = [gradBins]string{"4", "6", "2", "3", "1"}

	hlDark  = [maxHighlights]string{"#FF6EC7", "#7CFC00", "#00E5FF", "#FFD700", "#FF8C00", "#C77DFF", "#FF5555", "#40E0D0"}
	hlLight = [maxHighlights]string{"#C2185B", "#2E7D32", "#00838F", "#9E7A00", "#E65100", "#7B1FA2", "#C62828", "#00796B"}
	hlANSI  = [maxHighlights]string{"13", "10", "14", "11", "3", "5", "9", "6"}
)

const (
	maxCats       = 12 // with more values, the last colour is "other", drawn dim
	gradLevels    = 16
	gradBins      = 5 // levels drawn with 16 colours, and legend rows
	maxHighlights = 8
)

// The styles, set by applyTheme (from the event loop only).
var (
	bold = lipgloss.NewStyle().Bold(true)

	dim, title, head, headOn, selSty, borderSty, accentSty lipgloss.Style
	matchSty, pickedSty, cladeSty                          lipgloss.Style

	catSty  [maxCats]lipgloss.Style
	gradSty [gradLevels]lipgloss.Style
	hlSty   [maxHighlights]lipgloss.Style
)

func init() { applyTheme(true, true) }

// themeGen counts calls of applyTheme, so what was drawn with the old
// styles is drawn again.
var themeGen int

// applyTheme sets the styles for a dark or light background. Without at
// least 256 colours (rich false) the cursor row uses reverse video, as a
// background tint may be invisible or absent, and colours come from the
// terminal's 16.
func applyTheme(dark, rich bool) {
	themeGen++
	p := lightPalette
	if dark {
		p = darkPalette
	}
	dim, title, head = fg(p.muted), fg(p.accent).Bold(true), fg(p.muted).Bold(true)
	headOn = fg(p.accent).Bold(true)
	accentSty, borderSty = fg(p.accent), fg(p.border)
	cladeSty = fg(p.accent).Bold(true)
	pickedSty = lipgloss.NewStyle().Bold(true).Underline(true)
	selSty = fg(p.selFg).Background(lipgloss.Color(p.selBg)).Bold(true)
	matchSty = fg("#111111").Background(lipgloss.Color(p.accent))
	if !rich {
		selSty = lipgloss.NewStyle().Reverse(true)
		matchSty = fg("0").Background(lipgloss.Color("3"))
	}
	for i := range catSty {
		switch {
		case !rich:
			catSty[i] = fg(catANSI[i])
		case dark:
			catSty[i] = fg(catHex[i])
		default:
			catSty[i] = fg(catHexLight[i])
		}
	}
	lo, hi := 0.25, 1.0
	if !dark {
		lo, hi = 0, 0.8
	}
	for i := range gradSty {
		if !rich {
			gradSty[i] = fg(gradANSI[i*gradBins/gradLevels])
			continue
		}
		t := lo + (hi-lo)*float64(i)/float64(gradLevels-1)
		gradSty[i] = lipgloss.NewStyle().Foreground(ramp(viridis, t))
	}
	for i := range hlSty {
		switch {
		case !rich:
			hlSty[i] = fg(hlANSI[i])
		case dark:
			hlSty[i] = fg(hlDark[i])
		default:
			hlSty[i] = fg(hlLight[i])
		}
	}
}

func fg(c string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(c)) }

// ramp is the colour at t (0 to 1) along stops, mixed in RGB.
func ramp(stops []string, t float64) color.Color {
	t = max(0, min(1, t))
	f := t * float64(len(stops)-1)
	i := min(int(f), len(stops)-2)
	a, b := rgb(stops[i]), rgb(stops[i+1])
	u := f - float64(i)
	mix := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*u + 0.5) }
	return color.RGBA{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B), A: 255}
}

func rgb(hex string) color.RGBA {
	var v [3]uint8
	for k := range v {
		var n uint8
		for _, c := range hex[1+2*k : 3+2*k] {
			n <<= 4
			switch {
			case c >= '0' && c <= '9':
				n |= uint8(c - '0')
			case c >= 'a' && c <= 'f':
				n |= uint8(c - 'a' + 10)
			case c >= 'A' && c <= 'F':
				n |= uint8(c - 'A' + 10)
			}
		}
		v[k] = n
	}
	return color.RGBA{R: v[0], G: v[1], B: v[2], A: 255}
}

// richProfile: the terminal has 256 colours or more.
func richProfile(p colorprofile.Profile) bool { return p >= colorprofile.ANSI256 }

// noColour: the terminal shows no colour at all (or NO_COLOR is set).
func noColour(p colorprofile.Profile) bool { return p < colorprofile.ANSI }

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
