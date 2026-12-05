package guide

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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
		width:  92,
		height: 26,
	}
	m.rerender()
	return m
}

func (m *pagerModel) rerender() {
	contentW := m.width - 4
	if contentW < 40 {
		contentW = 40
	}
	if contentW > 96 {
		contentW = 96
	}
	rendered := Render(m.raw, contentW)
	m.lines = strings.Split(rendered, "\n")
	m.clampOffset()
}

func (m *pagerModel) pageSize() int {
	h := m.height - 4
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
	page := m.pageSize()
	end := m.offset + page
	if end > len(m.lines) {
		end = len(m.lines)
	}
	visible := strings.Join(m.lines[m.offset:end], "\n")

	pct := 100
	if maxOff := m.maxOffset(); maxOff > 0 {
		pct = (m.offset * 100) / maxOff
	}
	footer := lipgloss.NewStyle().
		Background(colorCream).
		Foreground(colorMuted).
		Padding(0, 1).
		Render(fmt.Sprintf("↑/↓ ou j/k rolar • PgUp/PgDn página • g/G início/fim • q sair  (%d%%)", pct))

	body := lipgloss.NewStyle().
		Background(colorCream).
		Foreground(colorInk).
		Padding(1, 2).
		Render(visible + "\n\n" + footer)

	if m.width > 0 && m.height > 0 {
		return lipgloss.Place(
			m.width,
			m.height,
			lipgloss.Left,
			lipgloss.Top,
			body,
			lipgloss.WithWhitespaceBackground(colorCream),
		)
	}
	return body
}

// RunPager abre o guia em um visualizador interativo rolável no terminal.
func RunPager(ctx context.Context, md string) error {
	p := tea.NewProgram(newPagerModel(md), tea.WithContext(ctx), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		return fmt.Errorf("guide: exibir pager: %w", err)
	}
	return nil
}
