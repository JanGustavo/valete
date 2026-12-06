package tui

import (
	"strings"
	"testing"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/state"
)

func TestLiveTurnShowsWhoWorksAndThinkingProgress(t *testing.T) {
	m := newTestModel()
	dev, qa := m.cards[0], m.cards[1]

	m.apply(orchestrator.Event{Kind: orchestrator.EventState, Status: state.StatusRunning})
	m.apply(orchestrator.Event{Kind: orchestrator.EventTurn, Role: "dev"})
	// O orquestrador emite WAITING (da tarefa) logo após o início do turno:
	// não pode derrubar o Dev para WAITING.
	m.apply(orchestrator.Event{Kind: orchestrator.EventState, Status: state.StatusWaiting})
	for _, d := range []int{19000, 350} {
		m.apply(orchestrator.Event{Kind: orchestrator.EventProgress, Role: "dev", Usage: &agent.Usage{Thinking: d, Total: d}})
	}

	if dev.status != state.StatusRunning || qa.status != state.StatusWaiting {
		t.Fatalf("estados dev=%s qa=%s, quer RUNNING e WAITING", dev.status, qa.status)
	}
	if got := dev.liveLabel(); got != "pensando · ~19.4k" {
		t.Fatalf("liveLabel = %q", got)
	}
	if view := m.View(); !strings.Contains(view, "pensando · ~19.4k") || !strings.Contains(view, "DEV ♥ trabalhando") {
		t.Fatalf("painel sem o progresso do raciocínio ou sem quem trabalha:\n%s", view)
	}

	m.apply(orchestrator.Event{Kind: orchestrator.EventUsage, Role: "dev", Usage: &agent.Usage{Total: 82907}})
	m.apply(orchestrator.Event{Kind: orchestrator.EventInfo, Role: "dev", Info: &agent.Info{
		Model: "claude-opus-5-5", Quota: []agent.QuotaLine{{Group: "Claude Code", Window: "5h", RemainingPct: 71}},
	}})
	if dev.tokens.Total != 82907 || dev.live.Total != 0 {
		t.Fatalf("tokens=%d prévia=%d, quer total oficial e prévia zerada", dev.tokens.Total, dev.live.Total)
	}
	if dev.info.Model != "claude-opus-5-5" || dev.info.Effort != "alto" || len(dev.info.Quota) != 1 {
		t.Fatalf("info = %+v, quer modelo e cota novos mantendo o esforço", dev.info)
	}

	m.apply(orchestrator.Event{Kind: orchestrator.EventTurn, Role: "qa"})
	if dev.status != state.StatusWaiting || qa.status != state.StatusRunning {
		t.Fatalf("no turno do QA: dev=%s qa=%s", dev.status, qa.status)
	}
	m.apply(orchestrator.Event{Kind: orchestrator.EventState, Status: state.StatusCompleted})
	if dev.status != state.StatusCompleted || qa.status != state.StatusCompleted {
		t.Fatalf("estado final não aplicado às cartas: dev=%s qa=%s", dev.status, qa.status)
	}
}

func TestCompactCount(t *testing.T) {
	for n, want := range map[int]string{950: "950", 1000: "1k", 19350: "19.4k", 312149: "312.1k", 1_200_000: "1.2M"} {
		if got := compactCount(n); got != want {
			t.Fatalf("compactCount(%d) = %q, quer %q", n, got, want)
		}
	}
}

func TestGoalTitleStripsMarkdown(t *testing.T) {
	cases := map[string]string{
		"# ESTRATEGISTA DE NAMING\n\n## SUA MISSÃO\nVocê é...": "ESTRATEGISTA DE NAMING",
		"\n\n  **criar** parser de logs\nmais":                 "criar parser de logs",
		"- item solto":                                         "item solto",
		"criar parser":                                         "criar parser",
	}
	for in, want := range cases {
		if got := goalTitle(in); got != want {
			t.Fatalf("goalTitle(%q) = %q, quer %q", in, got, want)
		}
	}
}
