package agenttest

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

func TestCollectEventsTimeout(t *testing.T) {
	ch := make(chan agent.Event)

	start := time.Now()
	events, closed := collectEvents(ch, 20*time.Millisecond)
	if closed {
		t.Fatal("canal aberto foi reportado como fechado")
	}
	if len(events) != 0 {
		t.Fatalf("eventos = %+v, quer nenhum", events)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("collectEvents levou %s, quer respeitar o timeout", elapsed)
	}
}

func TestCollectEventsClosed(t *testing.T) {
	ch := make(chan agent.Event, 1)
	ch <- agent.Event{Kind: agent.EventInit, SessionID: "sess-1"}
	close(ch)

	events, closed := collectEvents(ch, time.Second)
	if !closed {
		t.Fatal("canal fechado não foi detectado")
	}
	if len(events) != 1 || events[0].SessionID != "sess-1" {
		t.Fatalf("eventos = %+v", events)
	}
}

func TestDescribeIncludesErrorMessages(t *testing.T) {
	events := []agent.Event{
		{Kind: agent.EventInit, SessionID: "sess-1"},
		{Kind: agent.EventError, Err: errors.New("agy: agente falhou (exit 3): cota estourada")},
		{Kind: agent.EventError, Err: errors.New("agy: tempo de impressão esgotado")},
	}

	got := describe(events)
	for _, want := range []string{
		"erro do agente:",
		"exit 3",
		"cota estourada",
		"tempo de impressão esgotado",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("describe = %q, quer conter %q", got, want)
		}
	}
}

func TestDescribeWithoutErrors(t *testing.T) {
	events := []agent.Event{
		{Kind: agent.EventInit, SessionID: "sess-1"},
		{Kind: agent.EventResult, Text: "ok"},
	}
	if got := describe(events); got != "" {
		t.Fatalf("describe = %q, quer vazio", got)
	}
}

func TestDescribeIgnoresNilError(t *testing.T) {
	events := []agent.Event{{Kind: agent.EventError}}
	if got := describe(events); got != "" {
		t.Fatalf("describe = %q, quer vazio", got)
	}
}
