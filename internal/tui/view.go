package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/state"
	"github.com/jangustavo/valete/internal/theme"
)

var (
	// Paleta suave compartilhada (internal/theme).
	colorRed       = theme.FocusBorder
	colorRedBright = theme.Danger
	colorCream     = theme.Text
	colorInk       = theme.Ink
	colorSurface   = theme.Surface
	colorErrorBg   = theme.ErrorSurface
	colorBorder    = theme.Hairline
	colorMuted     = theme.Muted
	colorGreen     = theme.Success
	colorAmber     = theme.Warning
	colorCyan      = theme.Info

	headerStyle = theme.Title()

	labelStyle = lipgloss.NewStyle().
			Background(colorSurface).
			Foreground(colorMuted)

	valueStyle = lipgloss.NewStyle().
			Background(colorSurface).
			Foreground(colorCream)

	helpStyle = lipgloss.NewStyle().
			Background(colorSurface).
			Foreground(colorMuted).
			Padding(0, 1)

	toastStyle = lipgloss.NewStyle().
			Background(colorInk).
			Foreground(colorGreen).
			Bold(true)

	surfaceSpace = lipgloss.NewStyle().
			Background(colorSurface).
			Render(" ")
)

func surfPad(n int) string {
	if n <= 0 {
		return ""
	}
	return lipgloss.NewStyle().Background(colorSurface).Render(strings.Repeat(" ", n))
}

// View desenha o painel de forma responsiva (2 colunas amplas em telas
// largas, ou empilhado em terminais estreitos) com scroll vertical global
// preservando cabeçalho e rodapé sempre visíveis.
func (m Model) View() string {
	outerW, totalW, cardW, stacked := m.layoutWidths()

	bodyLines := strings.Split(m.renderCenteredBody(outerW, totalW, cardW, stacked), "\n")
	scrollHint := ""
	if m.height > 0 {
		vpH := m.viewportHeight()
		if len(bodyLines) > vpH {
			start := min(max(0, m.pageScroll), len(bodyLines)-vpH)
			end := start + vpH
			scrollHint = fmt.Sprintf("↕ %d-%d/%d", start+1, end, len(bodyLines))
			bodyLines = bodyLines[start:end]
		}
	}

	header := m.renderHeader(outerW, scrollHint)
	footer := theme.Bar(outerW, theme.Hint(outerW, m.footerHelps(scrollHint != "" || m.anyCardScrollable())...), "", helpStyle)
	if m.toast != "" {
		footer = lipgloss.JoinVertical(lipgloss.Left, footer, toastStyle.Width(outerW).Render("  "+truncate(m.toast, max(20, outerW-4))))
	}
	return theme.Frame(m.width, m.height, header, strings.Join(bodyLines, "\n"), footer, colorInk)
}

func (m Model) renderCenteredBody(outerW, totalW, cardW int, stacked bool) string {
	bodies := make([]string, len(m.cards))
	maxLines := 0
	innerW := max(20, cardW-2)
	for i, c := range m.cards {
		bodies[i] = m.renderCardBody(c, i == m.cursor, innerW)
		if lines := strings.Count(bodies[i], "\n") + 1; lines > maxLines {
			maxLines = lines
		}
	}

	renderedCards := make([]string, len(m.cards))
	for i, body := range bodies {
		if !stacked {
			body = padBodyLines(body, maxLines)
		}
		renderedCards[i] = renderCard(body, i == m.cursor, cardW)
	}

	var row string
	if stacked {
		row = lipgloss.JoinVertical(lipgloss.Left, renderedCards[0], "", renderedCards[1])
	} else {
		spacer := lipgloss.NewStyle().Background(colorInk).Render("  ")
		row = lipgloss.JoinHorizontal(lipgloss.Top, renderedCards[0], spacer, renderedCards[1])
	}

	var sections []string
	if m.pendingPerm != nil {
		sections = append(sections, m.renderPermissionBox(totalW), "")
	}
	sections = append(sections, row)
	if m.booting {
		bootBox := lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorCyan).
			BorderBackground(colorInk).
			Background(colorSurface).
			Foreground(colorCream).
			Padding(0, 1).
			Width(totalW).
			Render(lipgloss.NewStyle().Foreground(colorCyan).Background(colorSurface).Render("• Inicializando modelos e cota do agy…"))
		bootBox = theme.Fill(bootBox, 0, colorSurface)
		sections = append(sections, "", bootBox)
	}
	if m.lastError != "" {
		sections = append(sections, "", m.renderErrorBox(totalW))
	}
	if m.finished || m.changes != "" {
		sections = append(sections, "", m.renderChangesBox(totalW))
	}
	if m.finished && m.starter != nil {
		sections = append(sections, "", m.renderPromptBox(totalW))
	}

	content := lipgloss.JoinVertical(lipgloss.Left, sections...)
	return lipgloss.PlaceHorizontal(
		outerW,
		lipgloss.Center,
		content,
		lipgloss.WithWhitespaceBackground(colorInk),
	)
}

func (m Model) viewportHeight() int {
	chrome := 4 // header + espaço + espaço + footer
	if m.toast != "" {
		chrome++
	}
	return max(4, m.height-chrome)
}

func (m Model) viewportStep() int {
	if m.height <= 0 {
		return 8
	}
	return max(3, m.viewportHeight()-2)
}

func (m Model) maxPageScroll() int {
	if m.height <= 0 {
		return 0
	}
	outerW, totalW, cardW, stacked := m.layoutWidths()
	total := strings.Count(m.renderCenteredBody(outerW, totalW, cardW, stacked), "\n") + 1
	return max(0, total-m.viewportHeight())
}

func (m *Model) scrollBy(delta int) {
	maxS := m.maxPageScroll()
	m.pageScroll = min(maxS, max(0, m.pageScroll+delta))
}

func (m *Model) scrollToBottom() {
	m.pageScroll = m.maxPageScroll()
}

func (m Model) layoutWidths() (outerW, totalW, cardW int, stacked bool) {
	outerW = m.width
	if outerW <= 0 {
		outerW = 96
	}
	avail := outerW - 4
	if avail < 36 {
		avail = 36
	}
	if outerW < 82 {
		stacked = true
		cardW = avail
		totalW = cardW
		return outerW, totalW, cardW, stacked
	}
	if avail > 180 {
		avail = 180
	}
	cardW = (avail - 2) / 2
	totalW = cardW*2 + 2
	return outerW, totalW, cardW, false
}

func (m Model) renderHeader(outerW int, scrollHint string) string {
	left := "♦ VALETE ♣"
	statusLabel := string(m.status)
	// RUNNING/WAITING da tarefa não dizem quem trabalha: mostra a carta ativa.
	if c := m.activeCard(); c != nil && (m.status == state.StatusRunning || m.status == state.StatusWaiting) {
		statusLabel = strings.ToUpper(c.role) + " " + c.suit + " trabalhando"
	}
	if m.booting {
		statusLabel = "PREPARANDO"
	}
	narrow := outerW < theme.NarrowWidth
	rightParts := []string{fmt.Sprintf("estado: %s", statusLabel)}
	if narrow {
		rightParts[0] = statusLabel
	}
	if m.attempt > 0 {
		if narrow {
			rightParts = append(rightParts, fmt.Sprintf("#%d", m.attempt))
		} else {
			rightParts = append(rightParts, fmt.Sprintf("tentativa %d", m.attempt))
		}
	}
	if scrollHint != "" {
		rightParts = append(rightParts, scrollHint)
	}
	total := formatDuration(m.elapsed())
	if !narrow {
		total = "total " + total
	}
	rightParts = append(rightParts, total)
	sep := "  •  "
	if narrow {
		left = "♦ VALETE"
		sep = " · "
	}
	return theme.Bar(outerW, left, strings.Join(rightParts, sep), headerStyle)
}

func (m Model) renderCardBody(c *card, selected bool, innerW int) string {
	marker := "▸"
	if c.expanded {
		marker = "▾"
	}

	suitColor := colorRedBright
	if c.role == "QA" {
		suitColor = colorCyan
	}
	suitStyled := lipgloss.NewStyle().Bold(true).Foreground(suitColor).Background(colorSurface).Render(c.suit)
	badge := ""
	if selected {
		badge = surfaceSpace + lipgloss.NewStyle().Foreground(colorAmber).Background(colorSurface).Bold(true).Render("●")
	}

	var b strings.Builder
	titleText := fmt.Sprintf("%s · %s", c.role, strings.ToUpper(orDash(c.name)))
	maxTitleW := max(8, innerW-4)
	fmt.Fprintf(&b, "%s%s%s%s\n", suitStyled, surfaceSpace, roleStyledWithText(truncate(titleText, maxTitleW)), badge)
	statusLine := labelStyle.Render("estado:") + surfaceSpace + statusBadge(c.status)
	if live := c.liveLabel(); live != "" {
		statusLine += labelStyle.Render(" · " + live)
	}
	fmt.Fprintf(&b, "%s\n", lipgloss.NewStyle().MaxWidth(innerW).Render(statusLine))
	fmt.Fprintf(&b, "%s\n", cardKV("tarefa:", goalTitle(c.goal), valueStyle, innerW))
	fmt.Fprintf(&b, "%s%s%s\n", labelStyle.Render("tempo: "), surfaceSpace, valueStyle.Render(formatDuration(m.cardElapsed(c))))
	if rows := m.logRows(); rows > 0 {
		fmt.Fprintf(&b, "%s\n", c.renderLog(innerW, rows, logEmptyHint(c.role)))
	}
	detLabel := lipgloss.NewStyle().Foreground(colorCyan).Background(colorSurface).Bold(true).Render(marker + " detalhes")
	if rows := m.logRows(); rows > 0 {
		if status := c.logScrollStatus(innerW, rows); status != "" {
			gap := innerW - lipgloss.Width(detLabel) - lipgloss.Width(status)
			if gap >= 2 {
				detLabel += surfPad(gap) + lipgloss.NewStyle().Foreground(colorMuted).Background(colorSurface).Render(status)
			}
		}
	}
	fmt.Fprintf(&b, "%s", detLabel)

	if c.expanded {
		divider := lipgloss.NewStyle().Foreground(colorBorder).Background(colorSurface).Render(strings.Repeat("─", max(10, innerW)))
		b.WriteString("\n" + divider + "\n")
		modelStyle := lipgloss.NewStyle().Foreground(colorCyan).Background(colorSurface)
		fmt.Fprintf(&b, "%s\n", cardKV("modelo:", orDash(c.info.Model), modelStyle, innerW))
		fmt.Fprintf(&b, "%s\n", cardKV("esforço:", orDash(c.info.Effort), valueStyle, innerW))
		for _, qLine := range formatQuotaLines(c.info.Quota, innerW) {
			fmt.Fprintf(&b, "%s\n", qLine)
		}
		tokStr := fmt.Sprintf("%d", c.tokens.Total)
		if c.tokens.CacheRead > 0 {
			tokStr = fmt.Sprintf("%d (cache %d)", c.tokens.Total, c.tokens.CacheRead)
		}
		fmt.Fprintf(&b, "%s\n", cardKV("tokens:", tokStr, valueStyle, innerW))
		fmt.Fprintf(&b, "%s\n", cardKV("tentativas:", fmt.Sprintf("%d", c.attempts), valueStyle, innerW))
		if c.lastError != "" {
			errStyle := lipgloss.NewStyle().Foreground(colorRedBright).Background(colorSurface).Bold(true)
			for idx, line := range wrapPlainText(normalizeSingleLine(c.lastError), max(12, innerW-6)) {
				if idx == 0 {
					fmt.Fprintf(&b, "%s%s%s\n", errStyle.Render("erro:"), surfaceSpace, valueStyle.Render(line))
				} else {
					fmt.Fprintf(&b, "%s%s\n", surfPad(6), valueStyle.Render(line))
				}
			}
		}
		b.WriteString(labelStyle.Render("últimos:") + "\n")
		notes := c.recentNotes()
		if len(notes) == 0 {
			b.WriteString(labelStyle.Render("  —") + "\n")
		}
		for _, note := range notes {
			for _, part := range wrapPlainText(normalizeSingleLine(note), max(12, innerW-2)) {
				fmt.Fprintf(&b, "%s%s\n", surfPad(2), valueStyle.Render(part))
			}
		}
	}

	return strings.TrimRight(b.String(), "\n")
}

func (m Model) renderErrorBox(totalW int) string {
	title := lipgloss.NewStyle().
		Foreground(colorRedBright).
		Background(colorErrorBg).
		Bold(true).
		Render("✕ ERRO")
	body := lipgloss.NewStyle().
		Foreground(colorCream).
		Background(colorErrorBg).
		Width(totalW - 4).
		Render(m.lastError)

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorRed).
		BorderBackground(colorInk).
		Background(colorErrorBg).
		Foreground(colorCream).
		Padding(0, 1).
		Width(totalW).
		Render(title + "\n" + body)
	return theme.Fill(box, 0, colorErrorBg)
}

func formatQuotaLines(quota []agent.QuotaLine, innerW int) []string {
	if len(quota) == 0 {
		return []string{labelStyle.Render("cota:") + " " + labelStyle.Render("—")}
	}
	type pair struct {
		group string
		items []string
		low   bool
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
		if q.RemainingPct <= 15 {
			p.low = true
		}
		p.items = append(p.items, fmt.Sprintf("%s %d%%", q.Window, q.RemainingPct))
	}

	lines := make([]string, 0, len(order))
	for _, g := range order {
		p := grouped[g]
		valColor := colorCream
		if p.low {
			valColor = colorAmber
		}
		text := fmt.Sprintf("cota: %s %s", shortQuotaGroup(g), strings.Join(p.items, " · "))
		lines = append(lines, lipgloss.NewStyle().Foreground(valColor).Background(colorSurface).Render(truncate(text, max(16, innerW))))
	}
	return lines
}

// footerHelps devolve as dicas de teclas da mais completa para a mais curta;
// theme.Hint escolhe a que cabe (a curta é para o Termux em retrato).
func (m Model) footerHelps(scrollable bool) []string {
	if m.pendingPerm != nil {
		return []string{
			"Clique ou ←/→ + Enter decidir • 1 permitir • 2 sempre • 3 recusar • ↑/↓ rolar card",
			"Clique/Enter decidir • 1 permitir • 3 recusar • ↑↓ rolar",
		}
	}
	if m.inputActive {
		return []string{
			"Enter enviar prompt • Esc voltar ao painel • ↑/↓ rolar • Ctrl+C sair",
			"Enter enviar • Esc voltar • Ctrl+C sair",
		}
	}
	scrollKey, scrollShort := "", ""
	if scrollable {
		scrollKey, scrollShort = "↑/↓/PgUp/PgDn rolar • ", "↑↓ rolar • "
	}
	if m.finished {
		if m.starter != nil {
			return []string{
				scrollKey + "i novo prompt • ←/→ carta • enter detalhes • y/Y copiar • q sair",
				scrollShort + "i novo • ←→ carta • enter • q sair",
			}
		}
		return []string{
			scrollKey + "←/→ carta • enter detalhes • y copiar carta • Y report • q sair",
			scrollShort + "←→ carta • enter • y Y • q sair",
		}
	}
	return []string{
		scrollKey + "←/→ carta • enter detalhes • a tudo • t terminal • y copiar carta • Y copiar report • q sair",
		scrollKey + "←/→ carta • enter detalhes • a tudo • t terminal • y/Y copiar • q sair",
		scrollShort + "←→ carta • enter • a tudo • q sair",
		scrollShort + "←→ • enter • q sair",
	}
}

func roleStyledWithText(text string) string {
	return lipgloss.NewStyle().Bold(true).Foreground(colorCream).Background(colorSurface).Render(text)
}

func cardKV(label, value string, valSt lipgloss.Style, innerW int) string {
	avail := max(4, innerW-lipgloss.Width(label)-1)
	return labelStyle.Render(label) + surfaceSpace + valSt.Render(truncate(normalizeSingleLine(value), avail))
}

func normalizeSingleLine(s string) string {
	s = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ").Replace(s)
	return strings.TrimSpace(s)
}

func shortQuotaGroup(group string) string {
	switch group {
	case "Claude and GPT models":
		return "Claude/GPT"
	case "Gemini Models":
		return "Gemini"
	default:
		return group
	}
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

// renderCard emoldura o corpo de uma carta. O Fill devolve o fundo da carta
// depois de cada reset interno do conteúdo, que senão deixaria buracos.
func renderCard(body string, selected bool, width int) string {
	return theme.Fill(cardStyle(selected, width).Render(body), 0, colorSurface)
}

func cardStyle(selected bool, width int) lipgloss.Style {
	borderColor := colorBorder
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
