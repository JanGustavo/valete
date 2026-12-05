package fake

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

const testTimeout = 2 * time.Second

// collect lê o canal até fechá-lo, falhando se estourar o timeout.
func collect(t *testing.T, ch <-chan agent.Event) []agent.Event {
	t.Helper()
	var events []agent.Event
	deadline := time.After(testTimeout)
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return events
			}
			events = append(events, ev)
		case <-deadline:
			t.Fatalf("canal não fechou em %s; eventos: %+v", testTimeout, events)
			return events
		}
	}
}

func countKind(events []agent.Event, kind agent.EventKind) int {
	n := 0
	for _, ev := range events {
		if ev.Kind == kind {
			n++
		}
	}
	return n
}

func TestSendSuccess(t *testing.T) {
	a := New(Config{
		Replies: []Reply{{
			Text:  "implementado",
			Usage: &agent.Usage{Input: 3, Output: 4, Total: 7},
		}},
	})

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "faça"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collect(t, ch)

	if len(events) == 0 {
		t.Fatal("nenhum evento recebido")
	}
	if got := events[0].Kind; got != agent.EventInit {
		t.Fatalf("primeiro evento = %q, quer %q", got, agent.EventInit)
	}
	if got := events[0].SessionID; got != "fake-1" {
		t.Fatalf("session id inicial = %q, quer %q", got, "fake-1")
	}
	if n := countKind(events, agent.EventResult); n != 1 {
		t.Fatalf("eventos result = %d, quer 1", n)
	}
	if n := countKind(events, agent.EventError); n != 0 {
		t.Fatalf("eventos error = %d, quer 0", n)
	}

	last := events[len(events)-1]
	if last.Kind != agent.EventResult {
		t.Fatalf("último evento = %q, quer %q", last.Kind, agent.EventResult)
	}
	if last.Text != "implementado" {
		t.Fatalf("texto = %q, quer %q", last.Text, "implementado")
	}
	if last.Usage == nil || last.Usage.Total != 7 {
		t.Fatalf("usage = %+v, quer Total 7", last.Usage)
	}
	if last.SessionID != "fake-1" {
		t.Fatalf("session id final = %q, quer %q", last.SessionID, "fake-1")
	}
}

func TestSendSessionIDs(t *testing.T) {
	a := New(Config{Replies: []Reply{{Text: "ok"}}})

	// Sessão nova: ID sequencial.
	ch, _ := a.Send(context.Background(), agent.Request{})
	first := collect(t, ch)
	if first[0].SessionID != "fake-1" {
		t.Fatalf("primeira sessão = %q, quer %q", first[0].SessionID, "fake-1")
	}

	// Retomada: mantém o ID informado.
	ch, _ = a.Send(context.Background(), agent.Request{SessionID: "fake-1"})
	resumed := collect(t, ch)
	if resumed[0].SessionID != "fake-1" {
		t.Fatalf("retomada = %q, quer %q", resumed[0].SessionID, "fake-1")
	}

	// Outra sessão nova: próximo ID.
	ch, _ = a.Send(context.Background(), agent.Request{})
	second := collect(t, ch)
	if second[0].SessionID != "fake-2" {
		t.Fatalf("segunda sessão = %q, quer %q", second[0].SessionID, "fake-2")
	}
}

func TestSendFailure(t *testing.T) {
	a := New(Config{
		Replies: []Reply{{Text: "não deveria chegar"}},
		FailAt:  1,
	})

	ch, err := a.Send(context.Background(), agent.Request{})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collect(t, ch)

	if len(events) < 2 {
		t.Fatalf("eventos = %d, quer init + error", len(events))
	}
	if events[0].Kind != agent.EventInit {
		t.Fatalf("primeiro evento = %q, quer %q", events[0].Kind, agent.EventInit)
	}
	last := events[len(events)-1]
	if last.Kind != agent.EventError {
		t.Fatalf("último evento = %q, quer %q", last.Kind, agent.EventError)
	}
	if !errors.Is(last.Err, ErrFailure) {
		t.Fatalf("erro = %v, quer ErrFailure", last.Err)
	}
	if n := countKind(events, agent.EventResult); n != 0 {
		t.Fatalf("eventos result = %d, quer 0", n)
	}
}

func TestSendCancellation(t *testing.T) {
	a := New(Config{
		Replies: []Reply{{Text: "tarde demais"}},
		Delay:   100 * time.Millisecond,
	})

	ctx, cancel := context.WithCancel(context.Background())
	ch, err := a.Send(ctx, agent.Request{})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	// Recebe o init e cancela enquanto o agente espera o atraso.
	select {
	case ev := <-ch:
		if ev.Kind != agent.EventInit {
			t.Fatalf("primeiro evento = %q, quer %q", ev.Kind, agent.EventInit)
		}
	case <-time.After(testTimeout):
		t.Fatal("não recebeu init")
	}
	cancel()

	events := collect(t, ch)
	if n := countKind(events, agent.EventResult); n != 0 {
		t.Fatalf("eventos result após cancelamento = %d, quer 0", n)
	}
	if n := countKind(events, agent.EventError); n != 0 {
		t.Fatalf("eventos error após cancelamento = %d, quer 0", n)
	}
}

func TestInfo(t *testing.T) {
	quota := []agent.QuotaLine{{Group: "dev", Window: "5h", RemainingPct: 42}}
	a := New(Config{
		Info: agent.Info{Model: "fake-1", Effort: "high", Quota: quota},
	})

	info, err := a.Info(context.Background())
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	if info.Model != "fake-1" || info.Effort != "high" {
		t.Fatalf("info = %+v", info)
	}
	if len(info.Quota) != 1 || info.Quota[0].RemainingPct != 42 {
		t.Fatalf("quota = %+v", info.Quota)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.Info(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Info com ctx cancelado: err = %v, quer context.Canceled", err)
	}
}
