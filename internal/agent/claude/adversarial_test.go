package claude

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

const initLine = `{"type":"system","subtype":"init","session_id":"s1","model":"m"}`

func TestStreamGiantLineErrorsCleanly(t *testing.T) {
	giant := `{"type":"assistant","message":{"id":"m1","content":[{"type":"text","text":"` +
		strings.Repeat("x", maxLineBytes+10) + `"}]}}`
	runner := &fakeRunner{stdout: io.NopCloser(strings.NewReader(initLine + "\n" + giant + "\n"))}
	events := send(t, newTestAgent(runner), agent.Request{Prompt: "x"})

	last := lastEvent(t, events)
	if last.Kind != agent.EventError || !strings.Contains(last.Err.Error(), "ler stream") {
		t.Fatalf("último evento = %+v, quer erro de leitura", last)
	}
}

func TestStreamClosedEarlyWithoutResult(t *testing.T) {
	runner := &fakeRunner{stdout: io.NopCloser(strings.NewReader(initLine + "\n"))}
	events := send(t, newTestAgent(runner), agent.Request{Prompt: "x"})

	if events[0].Kind != agent.EventInit {
		t.Fatalf("primeiro evento = %+v", events[0])
	}
	last := lastEvent(t, events)
	if last.Kind != agent.EventError || !strings.Contains(last.Err.Error(), "sem result") {
		t.Fatalf("último evento = %+v, quer stream sem result", last)
	}
}

func TestEmptyStreamStillEmitsInitFirst(t *testing.T) {
	runner := &fakeRunner{
		stdout: io.NopCloser(strings.NewReader("")),
		wait:   func() (int, string, error) { return 1, "erro qualquer", nil },
	}
	events := send(t, newTestAgent(runner), agent.Request{Prompt: "x"})
	if len(events) != 2 || events[0].Kind != agent.EventInit || events[1].Kind != agent.EventError {
		t.Fatalf("eventos = %+v, quer init + error", events)
	}
}

func TestStreamCancelMidStream(t *testing.T) {
	read, write := io.Pipe()
	defer write.Close()
	runner := &fakeRunner{stdout: read}
	a := newTestAgent(runner)

	ctx, cancel := context.WithCancel(context.Background())
	ch, err := a.Send(ctx, agent.Request{Prompt: "x"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	_, _ = io.WriteString(write, initLine+"\n")
	if ev := <-ch; ev.Kind != agent.EventInit {
		t.Fatalf("primeiro evento = %+v, quer init", ev)
	}
	_, _ = io.WriteString(write, `{"type":"assistant","message":{"id":"m1","content":[{"type":"text","text":"oi"}]},"session_id":"s1"}`+"\n")
	if ev := <-ch; ev.Kind != agent.EventText {
		t.Fatalf("segundo evento = %+v, quer text", ev)
	}

	cancel()
	for _, e := range collect(t, ch) {
		if e.Kind == agent.EventResult || e.Kind == agent.EventError {
			t.Fatalf("evento terminal inesperado após cancelamento: %+v", e)
		}
	}
}

func TestTurnTimeoutEmitsTimeoutError(t *testing.T) {
	read, write := io.Pipe()
	defer write.Close()
	runner := &fakeRunner{stdout: read}
	a := newTestAgent(runner, func(c *Config) { c.TurnTimeout = 50 * time.Millisecond })

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "x"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	_, _ = io.WriteString(write, initLine+"\n")

	last := lastEvent(t, collect(t, ch))
	if last.Kind != agent.EventError || !errors.Is(last.Err, ErrTimeout) {
		t.Fatalf("último evento = %+v, quer ErrTimeout", last)
	}
}

func TestTextBeforeInitStillStartsWithInit(t *testing.T) {
	stream := strings.Join([]string{
		`{"type":"assistant","message":{"id":"m1","content":[{"type":"text","text":"cedo"}]},"session_id":"s-late"}`,
		`{"type":"result","subtype":"success","result":"cedo","session_id":"s-late"}`,
	}, "\n")
	runner := &fakeRunner{stdout: io.NopCloser(strings.NewReader(stream))}
	events := send(t, newTestAgent(runner), agent.Request{Prompt: "x"})

	if events[0].Kind != agent.EventInit || events[0].SessionID != "s-late" {
		t.Fatalf("primeiro evento = %+v, quer init com s-late", events[0])
	}
	if n := countKind(events, agent.EventResult); n != 1 {
		t.Fatalf("EventResult = %d, quer 1", n)
	}
}
