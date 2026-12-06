package theme

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestBarAlwaysOneLineExactWidth(t *testing.T) {
	cases := []struct{ left, right string }{
		{"♦ VALETE — CONFIGURAÇÃO DE PERFIL ♣", "etapa 3/9"},
		{"♦ central", "♣"},
		{"", "estado: RUNNING • 01:02"},
		{strings.Repeat("x", 300), strings.Repeat("y", 300)},
	}
	for _, w := range []int{10, 40, 80, 200} {
		for _, c := range cases {
			out := Bar(w, c.left, c.right, lipgloss.NewStyle())
			if strings.Contains(out, "\n") || lipgloss.Width(out) != w {
				t.Fatalf("w=%d %q/%q: %q (largura %d)", w, c.left, c.right, out, lipgloss.Width(out))
			}
		}
	}
	if out := Bar(40, "♦ VALETE — CONFIGURAÇÃO DE PERFIL ♣", "etapa 3", lipgloss.NewStyle()); !strings.Contains(out, "etapa 3") || !strings.Contains(out, "…") {
		t.Fatalf("deveria cortar a esquerda e manter a direita: %q", out)
	}
}

func TestHintPicksShortWhenNarrow(t *testing.T) {
	full, mid, short := "↑/↓ navegar • Enter selecionar • q sair", "↑/↓ navegar • Enter • q sair", "↑↓ • Enter • q"
	if got := Hint(80, full, mid, short); got != full {
		t.Fatalf("80 cols: %q", got)
	}
	if got := Hint(32, full, mid, short); got != mid {
		t.Fatalf("32 cols: %q", got)
	}
	if got := Hint(20, full, mid, short); got != short {
		t.Fatalf("20 cols: %q", got)
	}
	if got := Hint(8, full, mid, short); lipgloss.Width(got) > 6 {
		t.Fatalf("8 cols: %q", got)
	}
}

func TestTruncateWide(t *testing.T) {
	if got := Truncate("abcdef", 4); got != "abc…" {
		t.Fatalf("%q", got)
	}
	if got := Truncate("abc", 4); got != "abc" {
		t.Fatalf("%q", got)
	}
}
