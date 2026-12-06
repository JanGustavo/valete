package guide

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jangustavo/valete/internal/theme"
)

func TestGuideFitsEveryTerminalSize(t *testing.T) {
	for _, s := range theme.TerminalSizes {
		m := newPagerModel(firstUseMarkdown)
		next, _ := m.Update(tea.WindowSizeMsg{Width: s.W, Height: s.H})
		if err := theme.CheckFit(next.(pagerModel).View(), s.W, s.H); err != nil {
			t.Errorf("guia %v", err)
		}
	}
}

func TestGuideHasNoTransparentHoles(t *testing.T) {
	defer theme.ForceTrueColor()()
	for _, s := range theme.TerminalSizes {
		m := newPagerModel(firstUseMarkdown)
		next, _ := m.Update(tea.WindowSizeMsg{Width: s.W, Height: s.H})
		if err := theme.CheckPainted(next.(pagerModel).View()); err != nil {
			t.Errorf("guia %dx%d: %v", s.W, s.H, err)
		}
	}
}

// Sem o Frame por cima: cada linha do guia já sai pintada pelo próprio
// renderizador, para nenhum trecho de cartão ficar com o fundo errado.
func TestRenderedGuideLinesArePainted(t *testing.T) {
	defer theme.ForceTrueColor()()
	for _, w := range []int{38, 80, 140} {
		for i, l := range strings.Split(Render(firstUseMarkdown, w), "\n") {
			if l == "" {
				continue
			}
			if err := theme.CheckPainted(l); err != nil {
				t.Fatalf("largura %d, linha %d: %v", w, i, err)
			}
		}
	}
}
