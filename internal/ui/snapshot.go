package ui

import (
	"fmt"
	"html"
	"strconv"
	"strings"
)

// Snapshot is the screen as a standalone HTML page: the text in a <pre>,
// its colours as CSS, as fleur's cmd/snapshot does for its docs. Menus,
// prompts and the last message are left out, so it shows the view itself.
// It is drawn in full colour whatever the terminal has.
func (m Model) Snapshot() string {
	v := m
	v.ov, v.prompt, v.message = noOverlay, noPrompt, ""
	applyTheme(!m.light, true)
	screen := v.Render()
	applyTheme(!m.light, !m.plain)

	bg, fgc := "#16181D", "#D8DEE9"
	if m.light {
		bg, fgc = "#FFFFFF", "#1F2328"
	}
	name := "phylo-tui"
	if m.o.Source != "" {
		name += " · " + m.o.Source
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>%s</title>
<style>
body { margin: 0; padding: 16px; background: %s; }
pre { margin: 0; color: %s; font: 13px/1.25 "JetBrains Mono", "DejaVu Sans Mono", Menlo, Consolas, monospace; }
pre span { white-space: pre; }
</style>
</head>
<body>
<pre>`, html.EscapeString(name), bg, fgc)
	b.WriteString(ansiHTML(screen, bg, fgc))
	b.WriteString("</pre>\n</body>\n</html>\n")
	return b.String()
}

// sgr is the text style that SGR escapes set.
type sgr struct {
	fg, bg                                  string
	bold, faint, italic, under, rev, strike bool
}

func (s sgr) css(bg, fg string) string {
	f, k := s.fg, s.bg
	if s.rev {
		if f == "" {
			f = fg
		}
		if k == "" {
			k = bg
		}
		f, k = k, f
	}
	var p []string
	if f != "" {
		p = append(p, "color:"+f)
	}
	if k != "" {
		p = append(p, "background:"+k)
	}
	if s.bold {
		p = append(p, "font-weight:bold")
	}
	if s.faint {
		p = append(p, "opacity:0.6")
	}
	if s.italic {
		p = append(p, "font-style:italic")
	}
	var deco []string
	if s.under {
		deco = append(deco, "underline")
	}
	if s.strike {
		deco = append(deco, "line-through")
	}
	if len(deco) > 0 {
		p = append(p, "text-decoration:"+strings.Join(deco, " "))
	}
	return strings.Join(p, ";")
}

// ansi16 is xterm's 16 colours, for the escapes that name one.
var ansi16 = [16]string{"#000000", "#CD3131", "#0DBC79", "#E5E510", "#2472C8", "#BC3FBC", "#11A8CD", "#E5E5E5",
	"#666666", "#F14C4C", "#23D18B", "#F5F543", "#3B8EEA", "#D670D6", "#29B8DB", "#FFFFFF"}

// ansi256 is colour n of xterm's 256.
func ansi256(n int) string {
	switch {
	case n < 16:
		return ansi16[n]
	case n < 232:
		n -= 16
		lv := func(v int) int {
			if v == 0 {
				return 0
			}
			return 55 + 40*v
		}
		return fmt.Sprintf("#%02X%02X%02X", lv(n/36), lv(n/6%6), lv(n%6))
	}
	g := 8 + 10*(n-232)
	return fmt.Sprintf("#%02X%02X%02X", g, g, g)
}

// apply sets the style from one SGR escape's parameters.
func (s *sgr) apply(params string) {
	if params == "" {
		*s = sgr{}
		return
	}
	ps := strings.Split(params, ";")
	num := func(i int) int {
		if i >= len(ps) {
			return -1
		}
		v, _ := strconv.Atoi(strings.SplitN(ps[i], ":", 2)[0])
		return v
	}
	// colour reads a 38/48 colour at ps[i]; it gives the colour and the
	// parameters it took
	colour := func(i int) (string, int) {
		switch num(i + 1) {
		case 5:
			return ansi256(max(0, min(255, num(i+2)))), 3
		case 2:
			return fmt.Sprintf("#%02X%02X%02X", max(0, num(i+2)), max(0, num(i+3)), max(0, num(i+4))), 5
		}
		return "", 1
	}
	for i := 0; i < len(ps); i++ {
		switch v := num(i); {
		case v == 0:
			*s = sgr{}
		case v == 1:
			s.bold = true
		case v == 2:
			s.faint = true
		case v == 3:
			s.italic = true
		case v == 4:
			s.under = !strings.HasSuffix(ps[i], ":0")
		case v == 7:
			s.rev = true
		case v == 9:
			s.strike = true
		case v == 22:
			s.bold, s.faint = false, false
		case v == 23:
			s.italic = false
		case v == 24:
			s.under = false
		case v == 27:
			s.rev = false
		case v == 29:
			s.strike = false
		case v >= 30 && v <= 37:
			s.fg = ansi16[v-30]
		case v >= 90 && v <= 97:
			s.fg = ansi16[v-90+8]
		case v >= 40 && v <= 47:
			s.bg = ansi16[v-40]
		case v >= 100 && v <= 107:
			s.bg = ansi16[v-100+8]
		case v == 39:
			s.fg = ""
		case v == 49:
			s.bg = ""
		case v == 38 || v == 48:
			if strings.Contains(ps[i], ":") { // 38:2::r:g:b, all in one parameter
				s.colonColour(ps[i], v == 38)
				continue
			}
			c, n := colour(i)
			if v == 38 {
				s.fg = c
			} else {
				s.bg = c
			}
			i += n - 1
		}
	}
}

// colonColour reads a colour written with colons, as 38:2::r:g:b or
// 38:5:n.
func (s *sgr) colonColour(p string, fore bool) {
	f := strings.Split(p, ":")
	c := ""
	switch {
	case len(f) >= 3 && f[1] == "5":
		n, _ := strconv.Atoi(f[2])
		c = ansi256(max(0, min(255, n)))
	case len(f) >= 5 && f[1] == "2":
		rgb := f[len(f)-3:]
		r, _ := strconv.Atoi(rgb[0])
		g, _ := strconv.Atoi(rgb[1])
		b, _ := strconv.Atoi(rgb[2])
		c = fmt.Sprintf("#%02X%02X%02X", r, g, b)
	}
	if fore {
		s.fg = c
	} else {
		s.bg = c
	}
}

// ansiHTML turns text with SGR escapes into HTML spans. Other escapes are
// dropped.
func ansiHTML(s, bg, fg string) string {
	var b strings.Builder
	var cur sgr
	var run strings.Builder
	flush := func() {
		if run.Len() == 0 {
			return
		}
		text := html.EscapeString(run.String())
		if css := cur.css(bg, fg); css != "" {
			b.WriteString(`<span style="` + css + `">` + text + `</span>`)
		} else {
			b.WriteString(text)
		}
		run.Reset()
	}
	for i := 0; i < len(s); {
		c := s[i]
		if c != 0x1b {
			run.WriteByte(c)
			i++
			continue
		}
		if i+1 < len(s) && s[i+1] == '[' { // CSI: parameters, then a final byte
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			if j < len(s) && s[j] == 'm' {
				next := cur
				next.apply(s[i+2 : j])
				if next != cur {
					flush()
					cur = next
				}
			}
			i = j + 1
			continue
		}
		if i+1 < len(s) && s[i+1] == ']' { // OSC: up to BEL or ESC \
			j := i + 2
			for j < len(s) && s[j] != 0x07 && !(s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\') {
				j++
			}
			if j < len(s) && s[j] == 0x1b {
				j++
			}
			i = j + 1
			continue
		}
		i += 2 // another escape: ESC and one byte
	}
	flush()
	return b.String()
}
