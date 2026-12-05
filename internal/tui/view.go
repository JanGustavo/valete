package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/state"
)

var (
	colorRed       = lipgloss.Color("#C8102E")
	colorRedBright = lipgloss.Color("#FF6B7D")
	colorCream     = lipgloss.Color("#F5F0E6")
	colorInk       = lipgloss.Color("#1A1A1A")
	colorSurface   = lipgloss.Color("#232125")
	colorMuted     = lipgloss.Color("#9C9488")
	colorGreen     = lipgloss.Color("#4ADE80")
	colorAmber     = lipgloss.Color("#FBBF24")

	headerStyle = lipgloss.NewStyle().
			Background(colorRed).
			Foreground(colorCream).
			Bold(true).
			Padding(0, 1)

	helpStyle = lipgloss.NewStyle().
			Background(colorInk).
			Foreground(colorMuted)

	toastStyle = lipgloss.NewStyle().
			Background(colorInk).
			Foreground(colorGreen).
			Bold(true)
)

// View desenha o cabeçalho, as cartas alinhadas, o erro completo (se houver)
// e a barra de atalhos com tema escuro (#1A1A1A) e detalhes em creme/vermelho.
func (m Model) View() string {
	totalW, cardW := m.layoutWidths()

	header := m.renderHeader(totalW)

	bodies := make([]string, len(m.cards))
	maxLines := 0
	for i, c := range m.cards {
		bodies[i] = m.renderCardBody(c, cardW-4)
		if lines := strings.Count(bodies[i], "\n") + 1; lines > maxLines {
			maxLines = lines
		}
	}

	renderedCards := make([]string, len(m.cards))
	for i, body := range bodies {
		padded := padBodyLines(body, maxLines)
		renderedCards[i] = cardStyle(i == m.cursor, cardW).Render(padded)
	}
	spacer := lipgloss.NewStyle().Background(colorInk).Render("  ")
	row := lipgloss.JoinHorizontal(lipgloss.Top, renderedCards[0], spacer, renderedCards[1])

	sections := []string{header, "", row}
	if m.lastError != "" {
		sections = append(sections, "", m.renderErrorBox(totalW))
	}

	helpText := "←/→ carta • enter detalhes • a tudo • y copiar carta • Y copiar report • q sair"
	sections = append(sections, "", helpStyle.Width(totalW).Render(truncate(helpText, totalW)))
	if m.toast != "" {
		sections = append(sections, toastStyle.Width(totalW).Render(truncate(m.toast, totalW)))
	}

	content := lipgloss.JoinVertical(lipgloss.Left, sections...)
	padded := lipgloss.NewStyle().
		Background(colorInk).
		Foreground(colorCream).
		Padding(1, 2).
		Render(content)

	if m.width > 0 && m.height > 0 {
		return lipgloss.Place(
			m.width,
			m.height,
			lipgloss.Left,
			lipgloss.Top,
			padded,
			lipgloss.WithWhitespaceBackground(colorInk),
		)
	}
	return padded
}

func (m Model) layoutWidths() (totalW, cardW int) {
	avail := m.width - 4
	if avail < 76 {
		avail = 76
	}
	if avail > 120 {
		avail = 120
	}
	cardW = (avail - 2) / 2
	totalW = cardW*2 + 2
	return totalW, cardW
}

func (m Model) renderHeader(totalW int) string {
	left := "♦ VALETE ♣"
	rightParts := []string{fmt.Sprintf("estado: %s", m.status)}
	if m.attempt > 0 {
		rightParts = append(rightParts, fmt.Sprintf("tentativa %d", m.attempt))
	}
	rightParts = append(rightParts, formatDuration(m.elapsed()))
	right := strings.Join(rightParts, "  •  ")

	inner := totalW - 2
	gap := inner - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 2 {
		gap = 2
	}
	line := left + strings.Repeat(" ", gap) + right
	return headerStyle.Width(totalW).Render(line)
}

func (m Model) renderCardBody(c *card, innerW int) string {
	marker := "▸"
	if c.expanded {
		marker = "▾"
	}

	title := fmt.Sprintf("%s %s · %s", c.suit, c.role, strings.ToUpper(orDash(c.name)))
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", lipgloss.NewStyle().Bold(true).Foreground(colorCream).Background(colorSurface).Render(truncate(title, innerW)))
	fmt.Fprintf(&b, "estado: %s\n", statusBadge(c.status))
	fmt.Fprintf(&b, "tarefa: %s\n", truncate(c.goal, max(16, innerW-8)))
	fmt.Fprintf(&b, "tempo:  %s\n", formatDuration(m.elapsed()))
	fmt.Fprintf(&b, "%s detalhes", marker)

	if c.expanded {
		b.WriteString("\n")
		fmt.Fprintf(&b, "modelo: %s\n", truncate(orDash(c.info.Model), max(16, innerW-8)))
		fmt.Fprintf(&b, "esforço: %s\n", orDash(c.info.Effort))
		for _, qLine := range formatQuotaLines(c.info.Quota, innerW) {
			fmt.Fprintf(&b, "%s\n", qLine)
		}
		if c.tokens.CacheRead > 0 {
			fmt.Fprintf(&b, "tokens: %d (cache %d)\n", c.tokens.Total, c.tokens.CacheRead)
		} else {
			fmt.Fprintf(&b, "tokens: %d\n", c.tokens.Total)
		}
		fmt.Fprintf(&b, "tentativas: %d\n", c.attempts)
		if c.lastError != "" {
			fmt.Fprintf(&b, "erro: %s\n", truncate(c.lastError, max(24, innerW-6)))
		}
		b.WriteString("últimos:\n")
		notes := c.recentNotes()
		if len(notes) == 0 {
			b.WriteString("  —\n")
		}
		for _, note := range notes {
			fmt.Fprintf(&b, "  %s\n", truncate(note, max(16, innerW-2)))
		}
	}

	return strings.TrimRight(b.String(), "\n")
}

func (m Model) renderErrorBox(totalW int) string {
	title := lipgloss.NewStyle().
		Foreground(colorRedBright).
		Background(colorSurface).
		Bold(true).
		Render("✕ ERRO")
	body := lipgloss.NewStyle().
		Foreground(colorCream).
		Background(colorSurface).
		Width(totalW - 4).
		Render(m.lastError)

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorRed).
		BorderBackground(colorInk).
		Background(colorSurface).
		Foreground(colorCream).
		Padding(0, 1).
		Width(totalW).
		Render(title + "\n" + body)
}

func formatQuotaLines(quota []agent.QuotaLine, innerW int) []string {
	if len(quota) == 0 {
		return []string{"cota: —"}
	}
	type pair struct {
		group string
		items []string
	}
	var order []string
	grouped := make(map[string]*pair)
	for _, q := range quota {
		p, ok := grouped[q.Group]
		if !ok {
			p = &pair{group: q.Group}
			grouped[q.Group] = p
			order = append(order, q.Group)
		}
		p.items = append(p.items, fmt.Sprintf("%s %d%%", q.Window, q.RemainingPct))
	}

	lines := make([]string, 0, len(order))
	for _, g := range order {
		line := fmt.Sprintf("cota: %s %s", g, strings.Join(grouped[g].items, " · "))
		lines = append(lines, truncate(line, max(20, innerW)))
	}
	return lines
}

func statusBadge(s state.Status) string {
	color := colorCream
	switch s {
	case state.StatusCompleted:
		color = colorGreen
	case state.StatusFailed:
		color = colorRedBright
	case state.StatusRunning, state.StatusWaiting:
		color = colorAmber
	}
	return lipgloss.NewStyle().
		Foreground(color).
		Background(colorSurface).
		Bold(s == state.StatusFailed || s == state.StatusCompleted).
		Render(string(s))
}

func cardStyle(selected bool, width int) lipgloss.Style {
	borderColor := colorMuted
	if selected {
		borderColor = colorRed
	}
	style := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderColor).
		BorderBackground(colorInk).
		Background(colorSurface).
		Foreground(colorCream).
		Padding(0, 1).
		Width(width)
	if selected {
		style = style.BorderStyle(lipgloss.DoubleBorder())
	}
	return style
}

func padBodyLines(body string, targetLines int) string {
	lines := strings.Split(body, "\n")
	for len(lines) < targetLines {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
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
