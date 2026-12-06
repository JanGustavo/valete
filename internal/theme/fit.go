package theme

import (
	"fmt"
	"strings"
	"unicode/utf8"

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

// CheckPainted procura "buracos": células visíveis (inclusive espaços) sem
// cor de fundo. Em terminais com transparência ou com conteúdo antigo na
// tela, essas células deixam vazar o que está atrás. Só faz sentido com o
// lipgloss emitindo cores (veja ForceTrueColor). Devolve nil se tudo pinta.
func CheckPainted(view string) error {
	bgSet := false
	var holes []string
	for row, line := range strings.Split(view, "\n") {
		col, start := 0, -1
		flush := func() {
			if start >= 0 {
				holes = append(holes, fmt.Sprintf("linha %d, colunas %d-%d", row, start, col-1))
				start = -1
			}
		}
		for i := 0; i < len(line); {
			if line[i] == '\x1b' && i+1 < len(line) && line[i+1] == '[' {
				j := i + 2
				for j < len(line) && (line[j] < 0x40 || line[j] > 0x7e) {
					j++
				}
				if j < len(line) && line[j] == 'm' {
					bgSet = applySGR(line[i+2:j], bgSet)
				}
				i = j + 1
				continue
			}
			r, size := utf8.DecodeRuneInString(line[i:])
			i += size
			w := lipgloss.Width(string(r))
			if !bgSet && start < 0 {
				start = col
			}
			if bgSet {
				flush()
			}
			col += w
		}
		flush()
		if len(holes) > 8 {
			break
		}
	}
	if len(holes) > 0 {
		return fmt.Errorf("%d trecho(s) sem fundo: %s", len(holes), strings.Join(holes, "; "))
	}
	return nil
}

// applySGR atualiza se há cor de fundo ativa após os parâmetros de um SGR.
func applySGR(params string, bgSet bool) bool {
	if params == "" {
		return false
	}
	ps := strings.Split(params, ";")
	for k := 0; k < len(ps); k++ {
		switch p := ps[k]; {
		case p == "0" || p == "":
			bgSet = false
		case p == "49":
			bgSet = false
		case p == "48":
			bgSet = true
			if k+1 < len(ps) && ps[k+1] == "5" {
				k += 2
			} else if k+1 < len(ps) && ps[k+1] == "2" {
				k += 4
			}
		case p == "38":
			if k+1 < len(ps) && ps[k+1] == "5" {
				k += 2
			} else if k+1 < len(ps) && ps[k+1] == "2" {
				k += 4
			}
		case len(p) == 2 && p[0] == '4' && p[1] >= '0' && p[1] <= '7',
			len(p) == 3 && p[:2] == "10" && p[2] >= '0' && p[2] <= '7':
			bgSet = true
		}
	}
	return bgSet
}

// ForceTrueColor faz o lipgloss emitir cores em testes (sem TTY ele não
// emite). 0 é termenv.TrueColor; usamos a constante para não depender do
// termenv diretamente. Devolve uma função que restaura o perfil anterior.
func ForceTrueColor() func() {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(0)
	return func() { lipgloss.SetColorProfile(prev) }
}
