package theme

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Bar desenha uma barra de uma linha (título ou rodapé) com left alinhado à
// esquerda e right à direita, sempre em exatamente width células: nunca
// quebra linha. Quando não cabe, corta left primeiro (com …); se nem right
// couber, mostra só right cortado. st recebe padding horizontal de 1.
func Bar(width int, left, right string, st lipgloss.Style) string {
	if width <= 0 {
		width = 96
	}
	inner := max(1, width-2)
	lw, rw := lipgloss.Width(left), lipgloss.Width(right)
	var line string
	switch {
	case rw == 0:
		line = Truncate(left, inner)
	case lw+rw+2 <= inner:
		line = left + strings.Repeat(" ", inner-lw-rw) + right
	case inner-rw-2 >= 4:
		left = Truncate(left, inner-rw-2)
		line = left + strings.Repeat(" ", inner-lipgloss.Width(left)-rw) + right
	default:
		line = Truncate(right, inner)
	}
	return st.Padding(0, 1).Width(width).MaxWidth(width).Render(line)
}

// Hint escolhe, entre variantes da dica de teclas ordenadas da mais completa
// para a mais curta, a primeira que cabe numa linha de width células; se
// nenhuma couber, corta a última com ….
func Hint(width int, variants ...string) string {
	inner := max(1, width-2)
	for _, v := range variants {
		if lipgloss.Width(v) <= inner {
			return v
		}
	}
	if len(variants) == 0 {
		return ""
	}
	return Truncate(variants[len(variants)-1], inner)
}

// Truncate corta s (texto sem ANSI) para caber em limit células, com ….
func Truncate(s string, limit int) string {
	if lipgloss.Width(s) <= limit {
		return s
	}
	if limit <= 1 {
		return strings.Repeat("…", max(0, limit))
	}
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if w+rw > limit-1 {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	return b.String() + "…"
}
