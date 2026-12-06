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
		return Fill(lipgloss.JoinVertical(lipgloss.Left, header, "", body, "", footer), 0, bg)
	}

	bodyH := height - lipgloss.Height(header) - lipgloss.Height(footer)
	if bodyH < 1 {
		// Terminal baixo demais até para o chrome: mostra o que couber.
		lines := strings.Split(lipgloss.JoinVertical(lipgloss.Left, header, footer), "\n")
		return Fill(strings.Join(lines[:min(len(lines), height)], "\n"), width, bg)
	}

	area := lipgloss.JoinVertical(lipgloss.Left, "", body)
	if lines := strings.Split(area, "\n"); len(lines) > bodyH {
		area = strings.Join(lines[:bodyH], "\n")
	}
	area = lipgloss.Place(width, bodyH, lipgloss.Center, lipgloss.Top, area, ws)
	return Fill(lipgloss.JoinVertical(lipgloss.Left, header, area, footer), width, bg)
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

// Fill garante que nenhuma célula fique sem fundo: cada linha começa com a
// cor bg, a cor é reaplicada depois de todo reset de estilo (\x1b[0m), que é
// por onde vazam os espaços de preenchimento do lipgloss (JoinVertical,
// JoinHorizontal) e o resto de linhas curtas, e cada linha é completada com
// espaços pintados até width. Sem perfil de cor (pipe, NO_COLOR) não muda nada.
func Fill(view string, width int, bg lipgloss.TerminalColor) string {
	probe := lipgloss.NewStyle().Background(bg).Render(" ")
	idx := strings.Index(probe, " ")
	if idx <= 0 {
		return view
	}
	on := probe[:idx]
	const reset = "\x1b[0m"
	lines := strings.Split(view, "\n")
	for i, l := range lines {
		l = strings.ReplaceAll(l, "\x1b[m", reset)
		l = strings.ReplaceAll(l, reset, reset+on)
		if pad := width - lipgloss.Width(l); pad > 0 {
			l += strings.Repeat(" ", pad)
		}
		lines[i] = on + l + reset
	}
	return strings.Join(lines, "\n")
}
