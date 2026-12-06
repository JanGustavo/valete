package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jangustavo/valete/internal/theme"
)

func TestPanelFitsEveryTerminalSize(t *testing.T) {
	for _, s := range theme.TerminalSizes {
		m := newTestModel()
		m, _ = update(t, m, tea.WindowSizeMsg{Width: s.W, Height: s.H})
		if err := theme.CheckFit(m.View(), s.W, s.H); err != nil {
			t.Errorf("painel %v", err)
		}
		m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
		m.lastError = "permissão negada: o agente tentou rodar touch marcador.txt; rode valete resume task-1 --allow \"touch\""
		if err := theme.CheckFit(m.View(), s.W, s.H); err != nil {
			t.Errorf("painel expandido %v", err)
		}
	}
}
