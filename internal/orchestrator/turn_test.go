package orchestrator

import (
	"context"
	"testing"

	"github.com/jangustavo/valete/internal/agent"
)

// thinkingAgent emite init, um passo só de raciocínio e o result, e só
// conhece o modelo depois de rodar (como o adapter do Claude).
type thinkingAgent struct{ ran bool }

func (a *thinkingAgent) Name() string { return "pensador" }

func (a *thinkingAgent) Send(ctx context.Context, req agent.Request) (<-chan agent.Event, error) {
	ch := make(chan agent.Event, 4)
	ch <- agent.Event{Kind: agent.EventInit, SessionID: "s1"}
	ch <- agent.Event{Kind: agent.EventTool, Text: "$ go test ./..."}
	ch <- agent.Event{Kind: agent.EventStepDone, Usage: &agent.Usage{Thinking: 150, Total: 150}}
	ch <- agent.Event{Kind: agent.EventResult, Text: "ok", Usage: &agent.Usage{Output: 200, Total: 300}}
	close(ch)
	a.ran = true
	return ch, nil
}

func (a *thinkingAgent) Info(context.Context) (agent.Info, error) {
	if !a.ran {
		return agent.Info{}, nil
	}
	return agent.Info{Model: "claude-opus-5-5", Quota: []agent.QuotaLine{{Group: "Claude Code", Window: "5h", RemainingPct: 80}}}, nil
}

func TestRunTurnAnnouncesTurnProgressAndInfo(t *testing.T) {
	ch := make(chan Event, 16)
	session := ""
	out := (&Orchestrator{}).runTurn(context.Background(), &thinkingAgent{}, "dev", "faça", &session, "t1", ch)
	close(ch)
	if out.err != nil || out.text != "ok" || session != "s1" {
		t.Fatalf("outcome = %+v sessão %q", out, session)
	}

	var kinds []EventKind
	var progress, info, tool *Event
	for ev := range ch {
		ev := ev
		kinds = append(kinds, ev.Kind)
		switch ev.Kind {
		case EventProgress:
			progress = &ev
		case EventInfo:
			info = &ev
		case EventTool:
			tool = &ev
		}
	}
	if len(kinds) == 0 || kinds[0] != EventTurn {
		t.Fatalf("primeiro evento = %v, quer turn", kinds)
	}
	if kinds[len(kinds)-1] != EventInfo {
		t.Fatalf("último evento = %v, quer info (depois do turno)", kinds)
	}
	if progress == nil || progress.Role != "dev" || progress.Usage.Thinking != 150 {
		t.Fatalf("progresso = %+v, quer dev com 150 de thinking", progress)
	}
	if tool == nil || tool.Role != "dev" || tool.Text != "$ go test ./..." {
		t.Fatalf("ferramenta = %+v, quer dev com o comando", tool)
	}
	if info == nil || info.Info.Model != "claude-opus-5-5" || len(info.Info.Quota) != 1 {
		t.Fatalf("info = %+v, quer modelo e cota conhecidos após o turno", info)
	}
}
