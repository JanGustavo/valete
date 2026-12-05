package guide

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestRawGuideContainsCoreSections(t *testing.T) {
	raw := Raw()
	for _, want := range []string{
		"Valete", "brief.md", "report.md",
		"valete doctor", "valete run", "valete models", "valete resume",
		".valete/config.json", "--allow",
	} {
		if !strings.Contains(raw, want) {
			t.Fatalf("FIRST_USE.md sem %q", want)
		}
	}
}

func TestRenderFormatsMarkdownAcrossWidths(t *testing.T) {
	raw := Raw()
	for _, w := range []int{20, 80, 120} {
		out := Render(raw, w)
		for _, want := range []string{"♦ Valete — Guia de Primeiro Uso ♣", "valete doctor", "COMPLETED"} {
			if !strings.Contains(out, want) {
				t.Fatalf("Render(width=%d) sem %q:\n%s", w, want, out)
			}
		}
		if strings.Contains(out, "Automatize com `.valete/config.json`") {
			t.Fatalf("H2 ainda tem crases literais:\n%s", out)
		}
	}
}

func TestPagerNavigationAndQuit(t *testing.T) {
	m := newPagerModel(Raw())
	next, _ := m.Update(tea.WindowSizeMsg{Width: 90, Height: 18})
	m = next.(pagerModel)

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = next.(pagerModel)
	if m.offset != 1 {
		t.Fatalf("offset após j = %d, quer 1", m.offset)
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}})
	m = next.(pagerModel)
	if m.offset != m.maxOffset() {
		t.Fatalf("offset após G = %d, quer %d", m.offset, m.maxOffset())
	}
	if !strings.Contains(m.View(), "♦ VALETE — GUIA DE PRIMEIRO USO ♣") {
		t.Fatal("cabeçalho fixo sumiu ao rolar até o final")
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	m = next.(pagerModel)
	if m.offset != 0 {
		t.Fatalf("offset após g = %d, quer 0", m.offset)
	}

	view := m.View()
	if !strings.Contains(view, "q sair") {
		t.Fatalf("View sem rodapé de ajuda:\n%s", view)
	}

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd == nil {
		t.Fatal("q deveria retornar tea.Quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("cmd de q não devolveu tea.QuitMsg")
	}
}

func TestPagerResponsiveWidths(t *testing.T) {
	m := newPagerModel(Raw())
	for _, w := range []int{60, 120, 220} {
		next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: 30})
		pm := next.(pagerModel)
		if w == 220 && pm.contentWidth() <= 100 {
			t.Fatalf("largura 220 deveria expandir conteúdo além de 100 cols, obteve %d", pm.contentWidth())
		}
		if view := pm.View(); !strings.Contains(view, "♦ VALETE — GUIA DE PRIMEIRO USO ♣") {
			t.Fatalf("View(width=%d) sem cabeçalho", w)
		}
	}
}
