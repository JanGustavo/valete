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

// NarrowWidth é a largura abaixo da qual as telas entram no modo estreito
// (Termux em retrato, splits): cartões sem margem lateral e textos curtos.
const NarrowWidth = 60

// CardLayout calcula a largura de um cartão com borda arredondada para um
// terminal de outerW colunas. cardW é o valor para Style.Width (conteúdo +
// padding, sem a borda), padX o padding horizontal e innerW a largura útil
// do conteúdo. Em telas estreitas o cartão ocupa a largura toda; nas largas
// fica limitado a maxW para manter a medida de leitura.
func CardLayout(outerW, maxW int) (cardW, padX, innerW int) {
	if outerW <= 0 {
		outerW = 96
	}
	if outerW < NarrowWidth {
		cardW, padX = outerW-2, 1
	} else {
		cardW, padX = min(maxW, outerW-6), 2
	}
	cardW = max(cardW, 2*padX+8)
	return cardW, padX, cardW - 2*padX
}
