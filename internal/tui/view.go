package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

var (
	colorRed   = lipgloss.Color("#C8102E")
	colorCream = lipgloss.Color("#F5F0E6")
	colorInk   = lipgloss.Color("#1A1A1A")

	appStyle = lipgloss.NewStyle().
			Background(colorCream).
			Foreground(colorInk).
			Padding(1, 2)

	headerStyle = lipgloss.NewStyle().
			Background(colorRed).
			Foreground(colorCream).
			Bold(true).
			Padding(0, 1)

	helpStyle = lipgloss.NewStyle().
			Foreground(colorInk).
			Faint(true)
)

// View desenha o cabeçalho, as cartas e a ajuda de teclas.
func (m Model) View() string {
	cards := make([]string, 0, len(m.cards))
	for i, c := range m.cards {
		cards = append(cards, m.renderCard(c, i == m.cursor))
	}
	row := lipgloss.JoinHorizontal(lipgloss.Top, cards...)
	help := helpStyle.Render("←/→ seleciona • enter expande • y copia • Y report • q sai")

	parts := []string{
		headerStyle.Render("♦ VALETE ♣"),
		"",
		row,
		"",
		help,
	}
	if m.toast != "" {
		parts = append(parts, helpStyle.Render(m.toast))
	}

	return appStyle.Render(lipgloss.JoinVertical(lipgloss.Left, parts...))
}

func (m Model) renderCard(c *card, selected bool) string {
	marker := "▸"
	if c.expanded {
		marker = "▾"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", c.suit, strings.ToUpper(c.name))
	fmt.Fprintf(&b, "estado: %s\n", c.status)
	fmt.Fprintf(&b, "tarefa: %s\n", truncate(c.goal, 28))
	fmt.Fprintf(&b, "tempo:  %s\n", formatDuration(m.elapsed()))
	fmt.Fprintf(&b, "%s detalhes", marker)

	if c.expanded {
		b.WriteString("\n")
		fmt.Fprintf(&b, "modelo: %s\n", orDash(c.info.Model))
		fmt.Fprintf(&b, "esforço: %s\n", orDash(c.info.Effort))
		if len(c.info.Quota) == 0 {
			b.WriteString("cota: —\n")
		}
		for _, q := range c.info.Quota {
			fmt.Fprintf(&b, "cota: %s %s %d%%\n", q.Group, q.Window, q.RemainingPct)
		}
		if c.tokens.CacheRead > 0 {
			fmt.Fprintf(&b, "tokens: %d (cache %d)\n", c.tokens.Total, c.tokens.CacheRead)
		} else {
			fmt.Fprintf(&b, "tokens: %d\n", c.tokens.Total)
		}
		fmt.Fprintf(&b, "tentativas: %d\n", c.attempts)
		if c.lastError != "" {
			fmt.Fprintf(&b, "erro: %s\n", truncate(c.lastError, 40))
		}
		b.WriteString("últimos:\n")
		if len(c.notes) == 0 {
			b.WriteString("  —\n")
		}
		for _, note := range c.notes {
			fmt.Fprintf(&b, "  %s\n", truncate(note, 28))
		}
	}

	return cardStyle(selected).Render(strings.TrimRight(b.String(), "\n"))
}

func cardStyle(selected bool) lipgloss.Style {
	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorRed).
		Background(colorCream).
		Foreground(colorInk).
		Padding(0, 1).
		Width(34)
	if selected {
		style = style.BorderStyle(lipgloss.DoubleBorder())
	}
	return style
}

func (m Model) elapsed() time.Duration {
	elapsed := m.now.Sub(m.started)
	if elapsed < 0 {
		return 0
	}
	return elapsed
}

func formatDuration(d time.Duration) string {
	total := int(d.Seconds())
	return fmt.Sprintf("%02d:%02d", total/60, total%60)
}

func truncate(s string, limit int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	if limit <= 1 {
		return string(runes[:limit])
	}
	return string(runes[:limit-1]) + "…"
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}
