package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/state"
)

func newTestModel() Model {
	return NewModel(Config{
		DevName: "fake-dev",
		QAName:  "fake-qa",
		DevInfo: agent.Info{
			Model:  "modelo-dev",
			Effort: "alto",
			Quota:  []agent.QuotaLine{{Group: "dev", Window: "5h", RemainingPct: 42}},
		},
		QAInfo: agent.Info{Model: "modelo-qa", Effort: "baixo"},
		Goal:   "criar parser",
		Events: make(chan orchestrator.Event),
	})
}

func update(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	got, ok := next.(Model)
	if !ok {
		t.Fatalf("Update devolveu %T, quer Model", next)
	}
	return got, cmd
}

func TestInitialView(t *testing.T) {
	m := newTestModel()
	view := m.View()

	for _, want := range []string{
		"VALETE", "♥ FAKE-DEV", "♠ FAKE-QA", "estado: IDLE",
		"criar parser", "00:00", "▸ detalhes",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("View sem %q:\n%s", want, view)
		}
	}
	if m.Init() == nil {
		t.Fatal("Init devolveu cmd nil")
	}
}

func TestApplyEvents(t *testing.T) {
	m := newTestModel()

	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventState, Status: state.StatusRunning,
	}})
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventAttempt, Attempt: 1,
	}})
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventText, Role: "dev", Text: "implementei o parser",
	}})
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventUsage, Role: "dev", Usage: &agent.Usage{Total: 30},
	}})
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventState, Status: state.StatusCompleted,
	}})

	if got := m.cards[0].status; got != state.StatusCompleted {
		t.Fatalf("status do dev = %q, quer %q", got, state.StatusCompleted)
	}
	if got := m.cards[0].attempts; got != 1 {
		t.Fatalf("tentativas do dev = %d, quer 1", got)
	}
	if got := m.cards[0].tokens.Total; got != 30 {
		t.Fatalf("tokens do dev = %d, quer 30", got)
	}
	if got := m.FinalStatus(); got != state.StatusCompleted {
		t.Fatalf("FinalStatus = %q, quer %q", got, state.StatusCompleted)
	}
	if view := m.View(); !strings.Contains(view, "estado: COMPLETED") {
		t.Fatalf("View sem estado final:\n%s", view)
	}
}

func TestTextMarksRoleActive(t *testing.T) {
	m := newTestModel()
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventText, Role: "qa", Text: "validando",
	}})

	if got := m.cards[1].status; got != state.StatusRunning {
		t.Fatalf("status do qa = %q, quer %q", got, state.StatusRunning)
	}
	view := m.View()
	if !strings.Contains(view, "estado: RUNNING") {
		t.Fatalf("View sem RUNNING:\n%s", view)
	}
}

func TestEnterExpandsAndCollapses(t *testing.T) {
	m := newTestModel()

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.cards[0].expanded {
		t.Fatal("dev deveria estar expandido")
	}
	view := m.View()
	for _, want := range []string{
		"▾ detalhes", "modelo: modelo-dev", "esforço: alto",
		"cota: dev 5h 42%", "tokens: 0", "tentativas: 0", "últimos:",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("View expandida sem %q:\n%s", want, view)
		}
	}

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.cards[0].expanded {
		t.Fatal("dev deveria estar recolhido")
	}
	if view := m.View(); strings.Contains(view, "modelo: modelo-dev") {
		t.Fatal("detalhes continuam visíveis após recolher")
	}
}

func TestCursorSelectsCard(t *testing.T) {
	m := newTestModel()

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRight})
	if m.cursor != 1 {
		t.Fatalf("cursor = %d, quer 1", m.cursor)
	}

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if !m.cards[1].expanded {
		t.Fatal("qa deveria estar expandido")
	}
	if view := m.View(); !strings.Contains(view, "modelo: modelo-qa") {
		t.Fatalf("View sem detalhes do qa:\n%s", view)
	}

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyLeft})
	if m.cursor != 0 {
		t.Fatalf("cursor = %d, quer 0", m.cursor)
	}
}

func TestTickUpdatesElapsedTime(t *testing.T) {
	m := newTestModel()
	m, _ = update(t, m, tickMsg(m.started.Add(65*time.Second)))

	if view := m.View(); !strings.Contains(view, "01:05") {
		t.Fatalf("View sem tempo 01:05:\n%s", view)
	}
}

func TestQuitKeys(t *testing.T) {
	m := newTestModel()
	_, cmd := update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd == nil {
		t.Fatal("q deveria encerrar o programa")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("cmd de q não devolveu tea.QuitMsg")
	}
}

func TestClosedChannelQuits(t *testing.T) {
	m := newTestModel()
	_, cmd := update(t, m, eventsClosedMsg{})
	if cmd == nil {
		t.Fatal("canal fechado deveria encerrar o programa")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("cmd não devolveu tea.QuitMsg")
	}
}

func TestErrorBecomesNote(t *testing.T) {
	m := newTestModel()
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventError, Err: errFake{},
	}})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	if view := m.View(); !strings.Contains(view, "erro: falha simulada") {
		t.Fatalf("View sem nota de erro:\n%s", view)
	}
}

type errFake struct{}

func (errFake) Error() string { return "falha simulada" }

func TestErrorGoesToFailingCard(t *testing.T) {
	m := newTestModel()
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventError, Role: "qa", Err: errors.New("falha do qa"),
	}})

	if m.cards[0].lastError != "" {
		t.Fatalf("dev não falhou, mas lastError = %q", m.cards[0].lastError)
	}
	if !strings.Contains(m.cards[1].lastError, "falha do qa") {
		t.Fatalf("qa lastError = %q", m.cards[1].lastError)
	}

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRight})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if view := m.View(); !strings.Contains(view, "erro: falha do qa") {
		t.Fatalf("detalhes do qa sem o erro:\n%s", view)
	}
}

func TestLastErrorReplacesPrevious(t *testing.T) {
	m := newTestModel()
	for _, msg := range []string{"primeiro erro", "último erro"} {
		m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
			Kind: orchestrator.EventError, Role: "dev", Err: errors.New(msg),
		}})
	}

	if got := m.cards[0].lastError; got != "último erro" {
		t.Fatalf("lastError = %q, quer %q", got, "último erro")
	}
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if view := m.View(); !strings.Contains(view, "erro: último erro") {
		t.Fatalf("detalhes sem o último erro:\n%s", view)
	}
}

func TestFailureErrorCarriesCause(t *testing.T) {
	m := newTestModel()
	if err := m.failureError(); err != nil {
		t.Fatalf("failureError sem falha = %v, quer nil", err)
	}

	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventError, Role: "dev", Err: errors.New("boom"),
	}})
	m, _ = update(t, m, eventMsg{ev: orchestrator.Event{
		Kind: orchestrator.EventState, Status: state.StatusFailed,
	}})

	err := m.failureError()
	if err == nil {
		t.Fatal("failureError em FAILED = nil")
	}
	for _, want := range []string{"FAILED", "boom"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("failureError %q sem %q", err, want)
		}
	}
}
