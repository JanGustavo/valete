// Package agenttest oferece a suíte de conformidade que todo adapter de
// agent.Agent deve passar, inclusive os futuros Antigravity e Claude Code.
package agenttest

import (
	"context"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// drainTimeout limita quanto tempo a suíte espera o canal fechar.
const drainTimeout = 3 * time.Second

// RunConformance valida o contrato de agent.Agent sobre instâncias criadas
// por factory:
//   - o primeiro evento é "init" com SessionID não vazio;
//   - o canal fecha após exatamente um "result" OU "error", que é o último;
//   - cancelar o ctx encerra o canal;
//   - retomar uma sessão mantém o SessionID.
func RunConformance(t *testing.T, factory func() agent.Agent) {
	t.Helper()

	t.Run("init_primeiro_um_terminal", func(t *testing.T) {
		a := factory()
		ch, err := a.Send(context.Background(), agent.Request{Prompt: "conformance"})
		if err != nil {
			t.Fatalf("Send: %v", err)
		}

		events := drain(t, ch)
		if len(events) == 0 {
			t.Fatal("nenhum evento recebido")
		}
		if events[0].Kind != agent.EventInit {
			t.Fatalf("primeiro evento = %q, quer %q", events[0].Kind, agent.EventInit)
		}
		if events[0].SessionID == "" {
			t.Fatal("evento init sem SessionID")
		}

		terminals := 0
		for i, ev := range events {
			switch ev.Kind {
			case agent.EventResult, agent.EventError:
				terminals++
				if i != len(events)-1 {
					t.Fatalf("evento terminal %q não é o último", ev.Kind)
				}
			}
		}
		if terminals != 1 {
			t.Fatalf("eventos terminais = %d, quer exatamente 1", terminals)
		}

		last := events[len(events)-1]
		if last.Kind == agent.EventError && last.Err == nil {
			t.Fatal("evento error sem Err preenchido")
		}
	})

	t.Run("retomada_preserva_sessao", func(t *testing.T) {
		a := factory()

		ch, err := a.Send(context.Background(), agent.Request{Prompt: "início"})
		if err != nil {
			t.Fatalf("Send inicial: %v", err)
		}
		first := drain(t, ch)
		if len(first) == 0 {
			t.Fatal("nenhum evento na execução inicial")
		}
		sessionID := first[0].SessionID
		if sessionID == "" {
			t.Fatal("evento init sem SessionID")
		}

		ch, err = a.Send(context.Background(), agent.Request{
			SessionID: sessionID,
			Prompt:    "continuação",
		})
		if err != nil {
			t.Fatalf("Send de retomada: %v", err)
		}
		second := drain(t, ch)
		if len(second) == 0 {
			t.Fatal("nenhum evento na retomada")
		}
		if second[0].Kind != agent.EventInit {
			t.Fatalf("primeiro evento da retomada = %q, quer %q", second[0].Kind, agent.EventInit)
		}
		if second[0].SessionID != sessionID {
			t.Fatalf("SessionID da retomada = %q, quer %q", second[0].SessionID, sessionID)
		}
	})

	t.Run("cancelamento_fecha_canal", func(t *testing.T) {
		a := factory()
		ctx, cancel := context.WithCancel(context.Background())

		ch, err := a.Send(ctx, agent.Request{Prompt: "cancela"})
		if err != nil {
			t.Fatalf("Send: %v", err)
		}
		cancel()

		// O contrato exige apenas que o canal feche; um terminal pode ou
		// não ter sido emitido antes do cancelamento.
		drain(t, ch)
	})
}

// drain lê o canal até ele fechar, falhando se estourar drainTimeout.
func drain(t *testing.T, ch <-chan agent.Event) []agent.Event {
	t.Helper()
	deadline := time.After(drainTimeout)

	var events []agent.Event
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return events
			}
			events = append(events, ev)
		case <-deadline:
			t.Fatalf("canal não fechou em %s; eventos recebidos: %+v", drainTimeout, events)
			return events
		}
	}
}
