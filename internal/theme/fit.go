package theme

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// TerminalSizes cobre do Termux em retrato com teclado aberto até monitores
// largos. Usado pelas varreduras de layout dos pacotes de interface.
var TerminalSizes = []struct{ W, H int }{
	{40, 15},  // Termux retrato, teclado aberto
	{45, 30},  // Termux retrato, teclado fechado
	{60, 20},  // celular deitado / split estreito
	{80, 24},  // padrão VT100
	{100, 30}, // notebook
	{150, 40}, // monitor
	{220, 60}, // ultrawide
}

// CheckFit verifica se view ocupa exatamente w×h células: h linhas, nenhuma
// mais larga que w. Devolve nil quando cabe.
func CheckFit(view string, w, h int) error {
	lines := strings.Split(view, "\n")
	if len(lines) != h {
		return fmt.Errorf("%dx%d: %d linhas, quer %d", w, h, len(lines), h)
	}
	for i, l := range lines {
		if got := lipgloss.Width(l); got > w {
			return fmt.Errorf("%dx%d: linha %d com %d células: %q", w, h, i, got, stripANSI(l))
		}
	}
	return nil
}

func stripANSI(s string) string {
	var b strings.Builder
	esc := false
	for _, r := range s {
		switch {
		case r == '\x1b':
			esc = true
		case esc && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'):
			esc = false
		case !esc:
			b.WriteRune(r)
		}
	}
	return b.String()
}
