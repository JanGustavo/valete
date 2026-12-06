package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/jangustavo/valete/internal/theme"
)

// maxLogLines limita o histórico do mini terminal de cada carta.
const maxLogLines = 2000

type logKind int

const (
	logText logKind = iota
	logTool
	logThinking
	logMark
	logError
)

// logLine é uma linha do mini terminal. open indica uma linha de texto que
// ainda recebe pedaços (o agy manda o texto em deltas).
type logLine struct {
	kind logKind
	text string
	open bool
}

func (c *card) push(l logLine) {
	if n := len(c.log); n > 0 {
		c.log[n-1].open = false
	}
	c.log = append(c.log, l)
	if over := len(c.log) - maxLogLines; over > 0 {
		c.log = append([]logLine(nil), c.log[over:]...)
	}
}

// logText acrescenta texto do agente, continuando a linha aberta e
// quebrando nos \n recebidos.
func (c *card) logText(s string) {
	parts := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i, p := range parts {
		n := len(c.log)
		if i == 0 && n > 0 && c.log[n-1].kind == logText && c.log[n-1].open {
			c.log[n-1].text += p
			continue
		}
		c.push(logLine{kind: logText, text: p, open: true})
	}
}

func (c *card) logTool(s string) { c.push(logLine{kind: logTool, text: s}) }
func (c *card) logMark(s string) { c.push(logLine{kind: logMark, text: s}) }
func (c *card) logErr(s string)  { c.push(logLine{kind: logError, text: "✗ " + s}) }

// logThinking mostra a prévia numérica do raciocínio em uma linha só,
// atualizada no lugar enquanto não houver texto de pensamento.
func (c *card) logThinking(total int) {
	text := "· pensando · ~" + compactCount(total)
	if n := len(c.log); n > 0 && c.log[n-1].kind == logThinking {
		if c.log[n-1].open {
			return // já existe pensamento textual aberto; não sobrescreve
		}
		if strings.HasPrefix(c.log[n-1].text, "· pensando") {
			c.log[n-1].text = text
			return
		}
	}
	c.push(logLine{kind: logThinking, text: text})
}

// logThinkingText acrescenta trechos reais do raciocínio do agente no mini
// terminal, mantendo o histórico completo para scroll.
func (c *card) logThinkingText(s string) {
	parts := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i, p := range parts {
		n := len(c.log)
		if i == 0 && n > 0 && c.log[n-1].kind == logThinking && c.log[n-1].open {
			c.log[n-1].text += p
			continue
		}
		c.push(logLine{kind: logThinking, text: p, open: true})
	}
}

func (c *card) wrappedLogLines(width int, emptyHint string) []string {
	if width <= 4 {
		return nil
	}
	bg := theme.CodeSurface
	styles := map[logKind]lipgloss.Style{
		logText:     lipgloss.NewStyle().Foreground(theme.Text).Background(bg),
		logTool:     lipgloss.NewStyle().Foreground(theme.Info).Background(bg),
		logThinking: lipgloss.NewStyle().Foreground(theme.Muted).Background(bg).Italic(true),
		logMark:     lipgloss.NewStyle().Foreground(theme.Muted).Background(bg),
		logError:    lipgloss.NewStyle().Foreground(theme.Danger).Background(bg).Bold(true),
	}
	inner := width - 2 // 1 de margem de cada lado

	var out []string
	blank := false
	for _, l := range c.log {
		text := strings.TrimRight(strings.ReplaceAll(l.text, "\t", "  "), " ")
		if strings.TrimSpace(text) == "" {
			if blank || len(out) == 0 {
				continue
			}
			blank = true
			out = append(out, "")
			continue
		}
		blank = false
		st := styles[l.kind]
		if l.kind == logText {
			var strong bool
			text, strong = plainMarkdown(text)
			if strong {
				st = st.Bold(true).Foreground(theme.Accent)
			}
		}
		for _, part := range wrapPlainText(text, inner) {
			out = append(out, st.Render(part))
		}
	}
	if len(out) == 0 && emptyHint != "" {
		out = []string{styles[logMark].Render(truncate(emptyHint, inner))}
	}
	return out
}

// renderLog desenha rows linhas do mini terminal em width colunas, sobre um
// fundo mais escuro que a carta. Quando logScrolled é false acompanha o fim;
// caso contrário mostra a janela definida por logScroll.
func (c *card) renderLog(width, rows int, emptyHint string) string {
	if rows <= 0 || width <= 4 {
		return ""
	}
	bg := theme.CodeSurface
	out := c.wrappedLogLines(width, emptyHint)
	if len(out) > rows {
		maxStart := len(out) - rows
		start := maxStart
		if c.logScrolled {
			start = min(max(0, c.logScroll), maxStart)
		}
		out = out[start : start+rows]
	}
	for len(out) < rows {
		out = append(out, "")
	}
	pad := lipgloss.NewStyle().Background(bg).Width(width).Padding(0, 1)
	for i, l := range out {
		out[i] = pad.Render(l)
	}
	return theme.Fill(strings.Join(out, "\n"), 0, bg)
}

func (c *card) logScrollStatus(width, rows int) string {
	if rows <= 0 || len(c.log) == 0 {
		return ""
	}
	total := len(c.wrappedLogLines(width, ""))
	if total <= rows {
		return ""
	}
	maxStart := total - rows
	if !c.logScrolled {
		return fmt.Sprintf("↕ %d-%d/%d", maxStart+1, total, total)
	}
	start := min(max(0, c.logScroll), maxStart)
	return fmt.Sprintf("↑ %d-%d/%d · End: fim", start+1, start+rows, total)
}

func (m Model) cardLogMetrics(c *card) (rows, total int) {
	rows = m.logRows()
	if rows <= 0 {
		return 0, 0
	}
	_, _, cardW, _ := m.layoutWidths()
	innerW := max(20, cardW-2)
	return rows, len(c.wrappedLogLines(innerW, ""))
}

func (m Model) anyCardScrollable() bool {
	rows := m.logRows()
	if rows <= 0 {
		return false
	}
	_, _, cardW, _ := m.layoutWidths()
	innerW := max(20, cardW-2)
	for _, c := range m.cards {
		if len(c.wrappedLogLines(innerW, "")) > rows {
			return true
		}
	}
	return false
}

func (m *Model) scrollSelectedCard(delta int) bool {
	if len(m.cards) == 0 {
		return false
	}
	c := m.cards[m.cursor]
	rows, total := m.cardLogMetrics(c)
	maxStart := total - rows
	if rows <= 0 || maxStart <= 0 {
		c.logScrolled = false
		c.logScroll = 0
		return false
	}
	if !c.logScrolled {
		if delta >= 0 {
			return false
		}
		c.logScrolled = true
		c.logScroll = max(0, maxStart+delta)
		return true
	}
	next := c.logScroll + delta
	if next >= maxStart {
		c.logScrolled = false
		c.logScroll = 0
		return true
	}
	c.logScroll = max(0, next)
	return true
}

func (m *Model) scrollSelectedCardTop() {
	if len(m.cards) == 0 {
		return
	}
	c := m.cards[m.cursor]
	rows, total := m.cardLogMetrics(c)
	if rows <= 0 || total <= rows {
		return
	}
	c.logScrolled = true
	c.logScroll = 0
}

func (m *Model) scrollSelectedCardBottom() {
	if len(m.cards) == 0 {
		return
	}
	c := m.cards[m.cursor]
	c.logScrolled = false
	c.logScroll = 0
}

// logEmptyHint diz o que vai aparecer no mini terminal antes do 1º turno.
func logEmptyHint(role string) string {
	if role == "QA" {
		return "espera o Dev terminar o turno…"
	}
	return "aguardando o primeiro turno…"
}

// logRows decide a altura do mini terminal pelo espaço livre: lado a lado,
// ocupa a altura que sobra (até 18 linhas); empilhado (Termux), divide o
// espaço entre as duas cartas (3 a 8 linhas). Caixas de erro, mudanças e
// prompt descontam o espaço que usam. Tecla t esconde.
func (m Model) logRows() int {
	if m.hideLogs {
		return 0
	}
	if m.height <= 0 {
		return 6
	}
	_, _, _, stacked := m.layoutWidths()
	extra := 0
	if m.booting {
		extra += 4
	}
	if m.pendingPerm != nil {
		_, totalW, _, _ := m.layoutWidths()
		extra += m.permissionBoxHeight(totalW) + 1
	}
	if m.lastError != "" {
		extra += 5
	}
	if m.finished || m.changes != "" {
		extra += 8
	}
	if m.finished && m.starter != nil {
		extra += 4
	}
	for _, c := range m.cards {
		if c.expanded {
			// Detalhes abertos (Enter) têm prioridade: o terminal encolhe.
			extra += 12 + len(c.info.Quota) + len(c.recentNotes())
			break
		}
	}
	free := m.viewportHeight() - extra
	if stacked {
		return min(8, max(3, (free-16)/2))
	}
	return min(18, max(3, free-8))
}

// plainMarkdown tira a marcação do Markdown que o agente responde (**, `,
// #, "- ") para o mini terminal não mostrar asteriscos crus. strong indica
// título ou linha toda em negrito ("## Resultado", "**Pontos:**").
func plainMarkdown(line string) (string, bool) {
	t := strings.TrimSpace(line)
	indent := line[:len(line)-len(strings.TrimLeft(line, " "))]
	strong := false
	if h := strings.TrimLeft(t, "#"); h != t && strings.HasPrefix(h, " ") {
		t, strong = strings.TrimSpace(h), true
	}
	if strings.HasPrefix(t, "**") && (strings.HasSuffix(t, "**") || strings.HasSuffix(t, "**:")) && strings.Count(t, "**") == 2 {
		strong = true
	}
	if strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") {
		t = "• " + t[2:]
	}
	if t == "---" || t == "***" {
		t = strings.Repeat("─", 12)
	}
	t = strings.NewReplacer("**", "", "__", "", "`", "").Replace(t)
	return indent + t, strong
}
