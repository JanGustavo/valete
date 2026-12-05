package agy

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/jangustavo/valete/internal/agent"
)

func TestStreamGiantNDJSONLineErrorsCleanly(t *testing.T) {
	huge := `{"event":"step_update","step_update":{"conversation_id":"c1","step_type":"agent_response","text_delta":"` +
		strings.Repeat("a", maxLineBytes+1024) + `"}}` + "\n"
	runner := &fakeRunner{stdout: io.NopCloser(strings.NewReader(initLine + "\n" + huge))}
	a := &Agent{runner: runner}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "x"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collect(t, ch)
	if len(events) != 2 || events[0].Kind != agent.EventInit || events[1].Kind != agent.EventError {
		t.Fatalf("eventos = %+v", events)
	}
	if !strings.Contains(events[1].Err.Error(), "ler stream") {
		t.Fatalf("erro inesperado: %v", events[1].Err)
	}
}

func TestStreamClosedEarlyWithoutResult(t *testing.T) {
	partial := initLine + "\n" + `{"event":"step_update","step_update":{"conversation_id":"c1","state":"ACTIVE","step_type":"agent_response","text_delta":"parcial"}}` + "\n"
	runner := &fakeRunner{stdout: io.NopCloser(strings.NewReader(partial))}
	a := &Agent{runner: runner}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "x"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collect(t, ch)
	last := events[len(events)-1]
	if last.Kind != agent.EventError || !strings.Contains(last.Err.Error(), "sem result") {
		t.Fatalf("último evento = %+v", last)
	}
}

func TestStreamExit3WithSuccessResultStillFails(t *testing.T) {
	stream := initLine + "\n" + `{"event":"result","result":{"conversation_id":"c1","status":"SUCCESS","response":"parcial"}}` + "\n"
	runner := &fakeRunner{
		stdout: io.NopCloser(strings.NewReader(stream)),
		wait:   func() (int, string, error) { return 3, "AGY_ERROR: falha fatal", nil },
	}
	a := &Agent{runner: runner}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "x"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collect(t, ch)
	last := events[len(events)-1]
	if last.Kind != agent.EventError || !errors.Is(last.Err, ErrAgentFailed) {
		t.Fatalf("último evento = %+v, quer ErrAgentFailed", last)
	}
}

func TestStreamCancelMidStream(t *testing.T) {
	read, write := io.Pipe()
	defer write.Close()

	runner := &fakeRunner{
		stdout: read,
		wait:   func() (int, string, error) { return 0, "", nil },
	}
	a := &Agent{runner: runner}

	ctx, cancel := context.WithCancel(context.Background())
	ch, err := a.Send(ctx, agent.Request{Prompt: "x"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}

	_, _ = io.WriteString(write, initLine+"\n")
	ev := <-ch
	if ev.Kind != agent.EventInit {
		t.Fatalf("primeiro evento = %+v, quer init", ev)
	}
	_, _ = io.WriteString(write, `{"event":"step_update","step_update":{"conversation_id":"c1","state":"ACTIVE","step_type":"agent_response","text_delta":"oi"}}`+"\n")
	ev = <-ch
	if ev.Kind != agent.EventText {
		t.Fatalf("segundo evento = %+v, quer text", ev)
	}

	cancel()
	rest := collect(t, ch)
	for _, e := range rest {
		if e.Kind == agent.EventResult || e.Kind == agent.EventError {
			t.Fatalf("evento terminal inesperado após cancelamento: %+v", e)
		}
	}
}

func TestStreamDoubleTerminalIgnoredAndInitOrderGuaranteed(t *testing.T) {
	stream := strings.Join([]string{
		`{"event":"step_update","step_update":{"conversation_id":"c-late","state":"ACTIVE","step_type":"agent_response","text_delta":"antes do init"}}`,
		`{"event":"result","result":{"conversation_id":"c-late","status":"SUCCESS","response":"primeiro"}}`,
		`{"event":"result","result":{"conversation_id":"c-late","status":"ERROR","error":"segundo"}}`,
	}, "\n")
	runner := &fakeRunner{stdout: io.NopCloser(strings.NewReader(stream))}
	a := &Agent{runner: runner}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "x"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collect(t, ch)
	if events[0].Kind != agent.EventInit || events[0].SessionID != "c-late" {
		t.Fatalf("primeiro evento = %+v, quer init com c-late", events[0])
	}
	if n := countKind(events, agent.EventResult); n != 1 {
		t.Fatalf("EventResult = %d, quer 1", n)
	}
	if n := countKind(events, agent.EventError); n != 0 {
		t.Fatalf("EventError = %d, quer 0", n)
	}
}
