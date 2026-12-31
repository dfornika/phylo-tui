package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/dfornika/phylo-tui/internal/query"
)

// promptKind is what the line being typed in the status bar is for.
type promptKind int

const (
	noPrompt promptKind = iota
	searchPrompt
	filterPrompt
	labelPrompt
	exportPrompt
)

func (m *Model) openPrompt(k promptKind, text string) {
	m.prompt, m.input = k, text
	if k == searchPrompt {
		m.searchFrom, m.searchPrior = m.cursor, m.search
	}
}

// promptKey edits the line, or ends it with enter (keep) or esc (cancel).
func (m *Model) promptKey(msg tea.KeyPressMsg) {
	switch msg.String() {
	case "esc":
		if m.prompt == searchPrompt {
			_ = m.setSearch(m.searchPrior)
			m.cursor, m.up = m.searchFrom, 0
		}
		m.prompt = noPrompt
		return
	case "enter":
		m.finishPrompt()
		return
	case "backspace", "ctrl+h":
		if r := []rune(m.input); len(r) > 0 {
			m.input = string(r[:len(r)-1])
		}
	case "ctrl+u":
		m.input = ""
	case "ctrl+w", "alt+backspace":
		s := strings.TrimRight(m.input, " ")
		if i := strings.LastIndex(s, " "); i >= 0 {
			m.input = s[:i+1]
		} else {
			m.input = ""
		}
	default:
		if msg.Text == "" || msg.Mod&(tea.ModCtrl|tea.ModAlt) != 0 {
			return
		}
		m.input += msg.Text
	}
	m.edited()
}

func (m *Model) typed(s string) {
	m.input += s
	m.edited()
}

// edited runs a search as it is typed; the other prompts wait for enter.
func (m *Model) edited() {
	if m.prompt == searchPrompt {
		if err := m.setSearch(m.input); err == nil {
			m.matchFrom(m.searchFrom)
		}
	}
}

func (m *Model) finishPrompt() {
	k, text := m.prompt, strings.TrimSpace(m.input)
	switch k {
	case searchPrompt:
		if err := m.setSearch(text); err != nil {
			m.message = err.Error()
			return // keep the prompt open to fix it
		}
		if text != "" && m.nMatch == 0 {
			m.message = "no match among the leaves shown"
		}
	case filterPrompt:
		if err := m.setFilter(text); err != nil {
			m.message = err.Error()
			return
		}
		if text == "" {
			m.message = "showing every leaf"
		}
	case labelPrompt:
		if text == "" {
			text = fmt.Sprintf("highlight %d", len(m.groups)+1)
		}
		m.mark(text)
	case exportPrompt:
		if !m.writeExport(text) {
			return // keep the prompt open to change the name
		}
	}
	m.prompt = noPrompt
}

// promptLine is the status bar while a line is being typed.
func (m Model) promptLine() string {
	var lead, hint string
	switch m.prompt {
	case searchPrompt:
		lead = "/"
		switch _, err := query.Parse(m.input, m.colNames); {
		case err != nil:
			hint = err.Error()
		case strings.TrimSpace(m.input) != "":
			hint = plural(m.nMatch, "match", "matches") + " · enter keeps, esc goes back"
		default:
			hint = "a name or value, or column=value · esc goes back"
		}
	case filterPrompt:
		lead = "show only: "
		switch q, err := query.Parse(m.input, m.colNames); {
		case err != nil:
			hint = err.Error()
		case q == nil:
			hint = "enter shows every leaf · esc goes back"
		default:
			n := 0
			for id := range m.names {
				if q.Match(m.low[id], m.lowRow(id)) {
					n++
				}
			}
			hint = fmt.Sprintf("%d of %d leaves · enter shows them, esc goes back", n, len(m.names))
		}
	case exportPrompt:
		lead = "write the " + exports[m.exportAt].what + " to: "
		hint = "enter writes · esc goes back"
	case labelPrompt:
		ids, what := m.target()
		lead = fmt.Sprintf("highlight %s (%s) as: ", plural(len(ids), "leaf", "leaves"), what)
		hint = "esc goes back"
		if strings.TrimSpace(m.input) == "" {
			hint = fmt.Sprintf("enter names it %q · esc goes back", fmt.Sprintf("highlight %d", len(m.groups)+1))
		}
	}
	if m.message != "" {
		hint = m.message
	}
	left := accentSty.Render(lead) + m.input + accentSty.Render("▏")
	r := dim.Render(hint)
	room := m.width - 1
	if lipgloss.Width(left)+2+lipgloss.Width(r) > room {
		return truncANSI(left+"  "+r, room)
	}
	return padR(left, room-lipgloss.Width(r)) + r
}
