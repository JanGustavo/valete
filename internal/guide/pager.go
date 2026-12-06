package guide

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/jangustavo/valete/internal/theme"
)

type pagerModel struct {
	raw    string
	lines  []string
	offset int
	width  int
	height int
}

func newPagerModel(md string) pagerModel {
	m := pagerModel{
		raw:    md,
		width:  100,
		height: 28,
	}
	m.rerender()
	return m
}

func (m *pagerModel) contentWidth() int {
	w := m.width - 6
	if m.width < theme.NarrowWidth {
		// Termux em retrato: sem margem lateral, cada coluna conta.
		w = m.width - 2
	}
	if w < 20 {
		w = 20
	}
	if w > 144 {
		w = 144
	}
	return w
}

func (m *pagerModel) rerender() {
	rendered := Render(m.raw, m.contentWidth())
	all := strings.Split(rendered, "\n")
	// Remove a primeira linha (título H1) do corpo rolável pois fica fixada no topo.
	if len(all) > 1 && strings.Contains(all[0], "♦ ") {
		all = all[1:]
		for len(all) > 0 && strings.TrimSpace(stripANSI(all[0])) == "" {
			all = all[1:]
		}
	}
	m.lines = all
	m.clampOffset()
}

func stripANSI(s string) string {
	var b strings.Builder
	inEsc := false
	for i := 0; i < len(s); i++ {
		if s[i] == '\x1b' {
			inEsc = true
			continue
		}
		if inEsc {
			if (s[i] >= 'a' && s[i] <= 'z') || (s[i] >= 'A' && s[i] <= 'Z') {
				inEsc = false
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (m *pagerModel) pageSize() int {
	h := m.height - 6
	if h < 5 {
		return 5
	}
	return h
}

func (m *pagerModel) maxOffset() int {
	maxOff := len(m.lines) - m.pageSize()
	if maxOff < 0 {
		return 0
	}
	return maxOff
}

func (m *pagerModel) clampOffset() {
	if m.offset < 0 {
		m.offset = 0
	}
	if maxOff := m.maxOffset(); m.offset > maxOff {
		m.offset = maxOff
	}
}

func (m pagerModel) Init() tea.Cmd { return nil }

func (m pagerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.rerender()
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "esc", "ctrl+c", "enter":
			return m, tea.Quit
		case "down", "j":
			m.offset++
		case "up", "k":
			m.offset--
		case "pgdown", " ", "f":
			m.offset += m.pageSize()
		case "pgup", "b":
			m.offset -= m.pageSize()
		case "home", "g":
			m.offset = 0
		case "end", "G":
			m.offset = m.maxOffset()
		}
		m.clampOffset()
	}
	return m, nil
}

func (m pagerModel) View() string {
	outerW := m.width
	if outerW <= 0 {
		outerW = 96
	}
	contentW := m.contentWidth()

	pct := 100
	if maxOff := m.maxOffset(); maxOff > 0 {
		pct = (m.offset * 100) / maxOff
	}

	left := "♦ VALETE — GUIA DE PRIMEIRO USO ♣"
	if outerW < theme.NarrowWidth {
		left = "♦ guia de uso"
	}
	header := theme.Bar(outerW, left, fmt.Sprintf("%d%%", pct), h1Style)

	page := m.pageSize()
	end := m.offset + page
	if end > len(m.lines) {
		end = len(m.lines)
	}
	visible := append([]string(nil), m.lines[m.offset:end]...)
	for len(visible) < page {
		visible = append(visible, "")
	}

	centeredBody := lipgloss.PlaceHorizontal(
		outerW,
		lipgloss.Center,
		strings.Join(visible, "\n"),
		lipgloss.WithWhitespaceBackground(colorInk),
	)

	footerRight := ""
	if outerW >= 100 {
		footerRight = fmt.Sprintf("largura %d cols", contentW)
	}
	footer := theme.Bar(outerW, theme.Hint(outerW,
		"↑/↓ ou j/k rolar • PgUp/PgDn página • g/G início/fim • q sair",
		"↑↓ rolar • PgUp/PgDn • g/G • q sair"), footerRight,
		lipgloss.NewStyle().Background(colorCard).Foreground(colorMuted))

	full := lipgloss.NewStyle().
		Background(colorInk).
		Foreground(colorCream).
		Render(header + "\n\n" + centeredBody + "\n\n" + footer)

	if m.width > 0 && m.height > 0 {
		return lipgloss.Place(
			m.width,
			m.height,
			lipgloss.Center,
			lipgloss.Top,
			full,
			lipgloss.WithWhitespaceBackground(colorInk),
		)
	}
	return full
}

// RunPager abre o guia em um visualizador interativo rolável no terminal.
func RunPager(ctx context.Context, md string) error {
	p := tea.NewProgram(newPagerModel(md), tea.WithContext(ctx), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		return fmt.Errorf("guide: exibir pager: %w", err)
	}
	return nil
}
