package tui

import (
	"context"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/state"
	"github.com/jangustavo/valete/internal/theme"
)

type nopStarter struct{}

func (nopStarter) Start(context.Context, string) (<-chan orchestrator.Event, error) { return nil, nil }

// panelStates cobre o painel inicial, expandido e o fim de tarefa com caixas
// de erro, mudanças e novo prompt (o estado do print com buracos).
func panelStates(t *testing.T, w, h int) map[string]Model {
	m := newTestModel()
	m, _ = update(t, m, tea.WindowSizeMsg{Width: w, Height: h})
	out := map[string]Model{"inicial": m}
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	out["expandido"] = m
	f := m
	f.status, f.finished, f.starter = state.StatusCompleted, true, nopStarter{}
	f.changes = "pasta sem git\n M hello.go\n?? nomes.md"
	f.lastError = "permissão negada: o agente tentou rodar touch marcador.txt; rode valete resume task-1 --allow \"touch\""
	out["concluido"] = f
	return out
}

func TestPanelFitsEveryTerminalSize(t *testing.T) {
	for _, s := range theme.TerminalSizes {
		for name, m := range panelStates(t, s.W, s.H) {
			if err := theme.CheckFit(m.View(), s.W, s.H); err != nil {
				t.Errorf("painel %s %v", name, err)
			}
		}
	}
}

func TestPanelHasNoTransparentHoles(t *testing.T) {
	defer theme.ForceTrueColor()()
	for _, s := range theme.TerminalSizes {
		for name, m := range panelStates(t, s.W, s.H) {
			if err := theme.CheckPainted(m.View()); err != nil {
				t.Errorf("painel %s %dx%d: %v", name, s.W, s.H, err)
			}
		}
	}
}

// Cada caixa precisa sair pintada sozinha: se dependesse do Fill da tela,
// os buracos dentro dela ganhariam o fundo da tela em vez do da caixa.
func TestPanelBoxesArePaintedOnTheirOwn(t *testing.T) {
	defer theme.ForceTrueColor()()
	for _, s := range []struct{ W, H int }{{40, 15}, {100, 30}, {150, 40}} {
		for name, m := range panelStates(t, s.W, s.H) {
			_, totalW, cardW, _ := m.layoutWidths()
			boxes := map[string]string{
				"erro":     m.renderErrorBox(totalW),
				"mudanças": m.renderChangesBox(totalW),
				"prompt":   m.renderPromptBox(totalW),
			}
			for i, c := range m.cards {
				boxes[c.role] = renderCard(m.renderCardBody(c, i == m.cursor, max(20, cardW-2)), i == m.cursor, cardW)
			}
			for bn, b := range boxes {
				if err := theme.CheckPainted(b); err != nil {
					t.Errorf("%s/%s %dx%d: %v", name, bn, s.W, s.H, err)
				}
			}
		}
	}
}
