package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/state"
)

// Cada carta conta só o tempo em que o próprio agente trabalhou; o
// cabeçalho mostra o total da tarefa.
func TestEachCardTimesOnlyItsOwnTurns(t *testing.T) {
	m := newTestModel()
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 140, Height: 40})
	t0 := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	now := t0
	m.clock = func() time.Time { return now }
	m.started, m.now = t0, t0
	dev, qa := m.cards[0], m.cards[1]
	at := func(d time.Duration, ev orchestrator.Event) {
		now = t0.Add(d)
		m.apply(ev)
	}

	at(0, orchestrator.Event{Kind: orchestrator.EventTurn, Role: "dev"})            // dev 0:00–2:00
	at(2*time.Minute, orchestrator.Event{Kind: orchestrator.EventTurn, Role: "qa"}) // qa 2:00–2:30
	at(150*time.Second, orchestrator.Event{Kind: orchestrator.EventTurn, Role: "dev"})
	// Tick no meio do 2º turno do Dev: 3:10.
	m, _ = update(t, m, tickMsg(t0.Add(190*time.Second)))

	if got := m.cardElapsed(dev); got != 2*time.Minute+40*time.Second {
		t.Fatalf("Dev = %v, quer 2m40s (2m + 40s em andamento)", got)
	}
	if got := m.cardElapsed(qa); got != 30*time.Second {
		t.Fatalf("QA = %v, quer 30s (parado enquanto o Dev trabalha)", got)
	}
	view := m.View()
	for _, w := range []string{"total 03:10", "tempo:  02:40", "tempo:  00:30"} {
		if !strings.Contains(view, w) {
			t.Fatalf("painel sem %q:\n%s", w, view)
		}
	}

	at(200*time.Second, orchestrator.Event{Kind: orchestrator.EventState, Status: state.StatusCompleted})
	if got := m.cardElapsed(dev); got != 2*time.Minute+50*time.Second {
		t.Fatalf("Dev ao concluir = %v, quer 2m50s (cronômetro parado)", got)
	}
}
