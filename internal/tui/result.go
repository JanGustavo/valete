package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// maxResultLines limita a entrega do Dev mostrada no fim (a página rola).
const maxResultLines = 400

// devResult é a resposta final do Dev no último turno: a entrega da tarefa
// (em tarefas sem código, é tudo o que importa).
func (m Model) devResult() string {
	if c := m.cardFor("dev"); c != nil {
		return strings.TrimSpace(c.lastOutput)
	}
	return ""
}

// resultLines desenha a entrega do Dev com o Markdown limpo, antes das
// mudanças no git; vazio quando o Dev não respondeu com texto.
func (m Model) resultLines(width int) []string {
	text := m.devResult()
	if text == "" {
		return nil
	}
	head := lipgloss.NewStyle().Foreground(colorAmber).Background(colorSurface).Bold(true).Width(width)
	body := lipgloss.NewStyle().Foreground(colorCream).Background(colorSurface).Width(width)
	strong := body.Foreground(colorCyan).Bold(true)

	out := []string{head.Render("== Resultado do Dev ==")}
	blank := false
	for _, raw := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line, isStrong := plainMarkdown(strings.ReplaceAll(raw, "\t", "  "))
		if strings.TrimSpace(line) == "" {
			if !blank {
				out = append(out, body.Render(""))
			}
			blank = true
			continue
		}
		blank = false
		st := body
		if isStrong {
			st = strong
		}
		for _, part := range wrapPlainText(strings.TrimRight(line, " "), width) {
			out = append(out, st.Render(part))
		}
		if len(out) >= maxResultLines {
			out = append(out, body.Foreground(colorMuted).Render("… (y copia a carta do Dev com o texto inteiro)"))
			break
		}
	}
	return append(out, body.Render(""))
}
