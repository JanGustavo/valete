package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/theme"
)

// Um turno real: tentativa, raciocínio (atualizado no lugar), ações, texto
// em pedaços e fim. Cada carta tem o próprio terminal.
func TestMiniTerminalFollowsEachAgent(t *testing.T) {
	m := newTestModel()
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 140, Height: 40})
	dev, qa := m.cards[0], m.cards[1]

	m.apply(orchestrator.Event{Kind: orchestrator.EventAttempt, Attempt: 1})
	m.apply(orchestrator.Event{Kind: orchestrator.EventTurn, Role: "dev"})
	for _, d := range []int{9000, 10350} {
		m.apply(orchestrator.Event{Kind: orchestrator.EventProgress, Role: "dev", Usage: &agent.Usage{Thinking: d, Total: d}})
	}
	m.apply(orchestrator.Event{Kind: orchestrator.EventTool, Role: "dev", Text: "$ go test ./..."})
	m.apply(orchestrator.Event{Kind: orchestrator.EventText, Role: "dev", Text: "Criei 86 nom"})
	m.apply(orchestrator.Event{Kind: orchestrator.EventText, Role: "dev", Text: "es.\nFinalistas: Naipe"})
	m.apply(orchestrator.Event{Kind: orchestrator.EventUsage, Role: "dev", Usage: &agent.Usage{Total: 82907}})

	got := make([]string, len(dev.log))
	for i, l := range dev.log {
		got[i] = l.text
	}
	want := []string{"── tentativa 1 ──", "· pensando · ~19.4k", "$ go test ./...", "Criei 86 nomes.", "Finalistas: Naipe", "✓ turno concluído · 82.9k tokens"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("log do Dev =\n%q\nquer\n%q", got, want)
	}
	if len(qa.log) != 1 || qa.log[0].kind != logMark {
		t.Fatalf("log do QA = %+v, quer só o marco da tentativa", qa.log)
	}

	view := m.View()
	for _, w := range []string{"$ go test ./...", "Finalistas: Naipe", "· pensando · ~19.4k", "✓ turno concluído"} {
		if !strings.Contains(view, w) {
			t.Fatalf("painel sem %q:\n%s", w, view)
		}
	}
}

func TestMiniTerminalShowsTailWrapsAndPads(t *testing.T) {
	c := &card{role: "DEV"}
	for i := 0; i < 50; i++ {
		c.logTool("$ comando " + strings.Repeat("x", i%3))
	}
	c.logText(strings.Repeat("palavra ", 20))
	out := strings.Split(c.renderLog(30, 6, ""), "\n")
	if len(out) != 6 {
		t.Fatalf("%d linhas, quer 6", len(out))
	}
	if !strings.Contains(out[len(out)-1], "palavra") {
		t.Fatalf("última linha do log não aparece:\n%s", strings.Join(out, "\n"))
	}
	empty := (&card{role: "QA"}).renderLog(40, 3, logEmptyHint("QA"))
	if !strings.Contains(empty, "espera o Dev") || strings.Count(empty, "\n") != 2 {
		t.Fatalf("terminal vazio sem dica ou sem altura fixa:\n%s", empty)
	}
	for i := 0; i < maxLogLines+20; i++ {
		c.logTool("x")
	}
	if len(c.log) != maxLogLines {
		t.Fatalf("histórico com %d linhas, quer limite %d", len(c.log), maxLogLines)
	}
}

func TestMiniTerminalToggleAndPainted(t *testing.T) {
	defer theme.ForceTrueColor()()
	m := newTestModel()
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 120, Height: 34})
	m.apply(orchestrator.Event{Kind: orchestrator.EventTool, Role: "dev", Text: "$ ls"})
	if err := theme.CheckPainted(m.View()); err != nil {
		t.Fatalf("terminal com buracos: %v", err)
	}
	if m.logRows() < 3 {
		t.Fatalf("logRows = %d em 120x34, quer espaço para o terminal", m.logRows())
	}
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if m.logRows() != 0 || strings.Contains(m.View(), "$ ls") {
		t.Fatal("tecla t deveria esconder os terminais")
	}
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if !strings.Contains(m.View(), "$ ls") {
		t.Fatal("tecla t de novo deveria mostrar os terminais")
	}
}
