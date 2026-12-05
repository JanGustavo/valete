// Package agenttest oferece a suíte de conformidade que todo adapter de
// agent.Agent deve passar, inclusive os futuros Antigravity e Claude Code.
package agenttest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

// drainTimeout é o limite padrão de espera pelo fechamento do canal.
const drainTimeout = 3 * time.Second

// Options ajusta a suíte de conformidade.
type Options struct {
	// Timeout limita quanto tempo a suíte espera o canal fechar.
	// Zero usa drainTimeout (3s).
	Timeout time.Duration
}

// RunConformance valida o contrato de agent.Agent com o timeout padrão.
func RunConformance(t *testing.T, factory func() agent.Agent) {
	t.Helper()
	RunConformanceWithOptions(t, factory, Options{})
}

// RunConformanceWithOptions valida o contrato de agent.Agent sobre instâncias
// criadas por factory:
//   - o primeiro evento é "init" com SessionID não vazio;
//   - o canal fecha após exatamente um "result" OU "error", que é o último;
//   - cancelar o ctx encerra o canal;
//   - retomar uma sessão mantém o SessionID.
//
// Options.Timeout permite dar mais tempo a agentes reais. Mensagens de falha
// incluem o Err dos eventos de erro recebidos.
func RunConformanceWithOptions(t *testing.T, factory func() agent.Agent, opts Options) {
	t.Helper()
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = drainTimeout
	}

	t.Run("init_primeiro_um_terminal", func(t *testing.T) {
		a := factory()
		ch, err := a.Send(context.Background(), agent.Request{Prompt: "conformance"})
		if err != nil {
			t.Fatalf("Send: %v", err)
		}

		events := drain(t, ch, timeout)
		if len(events) == 0 {
			t.Fatal("nenhum evento recebido")
		}
		if events[0].Kind != agent.EventInit {
			t.Fatalf("primeiro evento = %q, quer %q%s", events[0].Kind, agent.EventInit, describe(events))
		}
		if events[0].SessionID == "" {
			t.Fatalf("evento init sem SessionID%s", describe(events))
		}

		terminals := 0
		for i, ev := range events {
			switch ev.Kind {
			case agent.EventResult, agent.EventError:
				terminals++
				if i != len(events)-1 {
					t.Fatalf("evento terminal %q não é o último%s", ev.Kind, describe(events))
				}
			}
		}
		if terminals != 1 {
			t.Fatalf("eventos terminais = %d, quer exatamente 1%s", terminals, describe(events))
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
		first := drain(t, ch, timeout)
		if len(first) == 0 {
			t.Fatal("nenhum evento na execução inicial")
		}
		sessionID := first[0].SessionID
		if sessionID == "" {
			t.Fatalf("evento init sem SessionID%s", describe(first))
		}

		ch, err = a.Send(context.Background(), agent.Request{
			SessionID: sessionID,
			Prompt:    "continuação",
		})
		if err != nil {
			t.Fatalf("Send de retomada: %v", err)
		}
		second := drain(t, ch, timeout)
		if len(second) == 0 {
			t.Fatal("nenhum evento na retomada")
		}
		if second[0].Kind != agent.EventInit {
			t.Fatalf("primeiro evento da retomada = %q, quer %q%s", second[0].Kind, agent.EventInit, describe(second))
		}
		if second[0].SessionID != sessionID {
			t.Fatalf("SessionID da retomada = %q, quer %q%s", second[0].SessionID, sessionID, describe(second))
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
		drain(t, ch, timeout)
	})
}

// drain lê o canal até ele fechar, falhando se estourar timeout. Quando um
// EventError chegou, a mensagem do Err aparece na causa da falha.
func drain(t *testing.T, ch <-chan agent.Event, timeout time.Duration) []agent.Event {
	t.Helper()
	events, closed := collectEvents(ch, timeout)
	if !closed {
		t.Fatalf("canal não fechou em %s%s; eventos recebidos: %+v",
			timeout, describe(events), events)
	}
	return events
}

// collectEvents lê o canal até fechar ou até o timeout, sem falhar o teste.
func collectEvents(ch <-chan agent.Event, timeout time.Duration) ([]agent.Event, bool) {
	deadline := time.After(timeout)

	var events []agent.Event
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return events, true
			}
			events = append(events, ev)
		case <-deadline:
			return events, false
		}
	}
}

// describe resume os erros recebidos para anexar às mensagens de falha.
func describe(events []agent.Event) string {
	var msgs []string
	for _, ev := range events {
		if ev.Kind == agent.EventError && ev.Err != nil {
			msgs = append(msgs, ev.Err.Error())
		}
	}
	if len(msgs) == 0 {
		return ""
	}
	return "; erro do agente: " + strings.Join(msgs, "; ")
}
