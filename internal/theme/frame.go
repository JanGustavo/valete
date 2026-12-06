package theme

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Frame monta uma tela cheia: header no topo, footer preso na última linha
// e body centralizado na horizontal no espaço entre os dois, com uma linha
// de respiro abaixo do header. Quando o terminal é mais baixo que o
// conteúdo, o body é cortado por baixo para header e footer continuarem
// visíveis. width ou height <= 0 (tamanho ainda desconhecido) devolve as
// partes empilhadas, sem preencher a tela.
func Frame(width, height int, header, body, footer string, bg lipgloss.TerminalColor) string {
	ws := lipgloss.WithWhitespaceBackground(bg)
	if width <= 0 || height <= 0 {
		return lipgloss.JoinVertical(lipgloss.Left, header, "", body, "", footer)
	}

	bodyH := height - lipgloss.Height(header) - lipgloss.Height(footer)
	if bodyH < 1 {
		// Terminal baixo demais até para o chrome: mostra o que couber.
		lines := strings.Split(lipgloss.JoinVertical(lipgloss.Left, header, footer), "\n")
		return strings.Join(lines[:min(len(lines), height)], "\n")
	}

	area := lipgloss.JoinVertical(lipgloss.Left, "", body)
	if lines := strings.Split(area, "\n"); len(lines) > bodyH {
		area = strings.Join(lines[:bodyH], "\n")
	}
	area = lipgloss.Place(width, bodyH, lipgloss.Center, lipgloss.Top, area, ws)
	return lipgloss.JoinVertical(lipgloss.Left, header, area, footer)
}
