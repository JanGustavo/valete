package guide

import (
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
