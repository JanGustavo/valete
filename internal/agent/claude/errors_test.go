package claude

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"testing"

	"github.com/jangustavo/valete/internal/agent"
)

func TestResumeNotFoundFromResult(t *testing.T) {
	runner := streamRunner(t, "resume_notfound.ndjson")
	stderr := fixture(t, "resume_notfound.stderr")
	runner.wait = func() (int, string, error) { return 1, stderr, nil }
	a := newTestAgent(runner)

	sid := "00000000-0000-4000-8000-000000000000"
	events := send(t, a, agent.Request{SessionID: sid, Prompt: "oi"})
	if events[0].Kind != agent.EventInit || events[0].SessionID != sid {
		t.Fatalf("primeiro evento = %+v, quer init com %s", events[0], sid)
	}
	last := lastEvent(t, events)
	if last.Kind != agent.EventError || !errors.Is(last.Err, ErrConversationNotFound) {
		t.Fatalf("último evento = %+v, quer ErrConversationNotFound", last)
	}
	var marker interface{ ConversationNotFound() bool }
	if !errors.As(last.Err, &marker) || !marker.ConversationNotFound() {
		t.Fatalf("erro sem marcador ConversationNotFound: %v", last.Err)
	}
}

func TestResumeNotFoundFromStderrOnly(t *testing.T) {
	runner := &fakeRunner{
		stdout: io.NopCloser(strings.NewReader("")),
		wait:   func() (int, string, error) { return 1, "No conversation found with session ID: x", nil },
	}
	events := send(t, newTestAgent(runner), agent.Request{SessionID: "x", Prompt: "oi"})
	if last := lastEvent(t, events); !errors.Is(last.Err, ErrConversationNotFound) {
		t.Fatalf("último evento = %+v, quer ErrConversationNotFound", last)
	}
}

func TestMaxTurnsIsResultError(t *testing.T) {
	runner := streamRunner(t, "max_turns.ndjson")
	runner.wait = func() (int, string, error) { return 1, "", nil }
	events := send(t, newTestAgent(runner), agent.Request{Prompt: "x"})

	last := lastEvent(t, events)
	if last.Kind != agent.EventError || !errors.Is(last.Err, ErrMaxTurns) {
		t.Fatalf("último evento = %+v, quer ErrMaxTurns", last)
	}
	if !strings.Contains(last.Err.Error(), "Reached maximum number of turns") {
		t.Fatalf("erro sem detalhe: %v", last.Err)
	}
}

func TestExitCodeWithoutResultIsAgentFailed(t *testing.T) {
	runner := &fakeRunner{
		stdout: io.NopCloser(strings.NewReader(`{"type":"system","subtype":"init","session_id":"s1"}` + "\n")),
		wait:   func() (int, string, error) { return 2, "boom", nil },
	}
	events := send(t, newTestAgent(runner), agent.Request{Prompt: "x"})
	last := lastEvent(t, events)
	var failed *AgentFailedError
	if !errors.As(last.Err, &failed) || failed.ExitCode != 2 || !strings.Contains(last.Err.Error(), "boom") {
		t.Fatalf("último evento = %+v, quer AgentFailedError exit 2", last)
	}
}

func TestSuccessResultWithNonZeroExitFails(t *testing.T) {
	runner := streamRunner(t, "stream_ok.ndjson")
	runner.wait = func() (int, string, error) { return 3, "", nil }
	events := send(t, newTestAgent(runner), agent.Request{Prompt: "x"})
	if last := lastEvent(t, events); !errors.Is(last.Err, ErrAgentFailed) {
		t.Fatalf("último evento = %+v, quer ErrAgentFailed", last)
	}
}

func TestAuthFailureIsPermanent(t *testing.T) {
	cases := map[string]string{
		"result": `{"type":"result","subtype":"success","is_error":true,"result":"Invalid API key · Please run /login","session_id":"s1"}`,
		"status": `{"type":"result","subtype":"error_during_execution","is_error":true,"api_error_status":401,"session_id":"s1"}`,
	}
	for name, line := range cases {
		t.Run(name, func(t *testing.T) {
			runner := &fakeRunner{stdout: io.NopCloser(strings.NewReader(line + "\n"))}
			last := lastEvent(t, send(t, newTestAgent(runner), agent.Request{Prompt: "x"}))
			if !errors.Is(last.Err, ErrAuth) {
				t.Fatalf("erro = %v, quer ErrAuth", last.Err)
			}
			var p interface{ Permanent() bool }
			if !errors.As(last.Err, &p) || !p.Permanent() {
				t.Fatalf("erro de autenticação deveria ser permanente: %v", last.Err)
			}
		})
	}
}

func TestGenericErrorResult(t *testing.T) {
	line := `{"type":"result","subtype":"error_during_execution","is_error":true,"errors":["falhou feio"],"session_id":"s1"}`
	runner := &fakeRunner{stdout: io.NopCloser(strings.NewReader(line + "\n"))}
	last := lastEvent(t, send(t, newTestAgent(runner), agent.Request{Prompt: "x"}))
	var rerr *ResultError
	if !errors.As(last.Err, &rerr) || !errors.Is(last.Err, ErrAgentFailed) || rerr.Subtype != "error_during_execution" {
		t.Fatalf("erro = %v, quer ResultError genérico", last.Err)
	}
	var cnf interface{ ConversationNotFound() bool }
	if errors.As(last.Err, &cnf) {
		t.Fatalf("erro genérico sem --resume não deve ser ConversationNotFound")
	}
}

func TestSendBinaryNotFound(t *testing.T) {
	runner := &fakeRunner{startErr: fmt.Errorf("start: %w", exec.ErrNotFound)}
	_, err := newTestAgent(runner).Send(context.Background(), agent.Request{Prompt: "x"})
	if !errors.Is(err, ErrBinaryNotFound) {
		t.Fatalf("Send err = %v, quer ErrBinaryNotFound", err)
	}
	var p interface{ Permanent() bool }
	if !errors.As(err, &p) || !p.Permanent() {
		t.Fatalf("binário ausente deveria ser permanente: %v", err)
	}
}

func TestInvalidModeIsRejected(t *testing.T) {
	for _, mode := range []string{"bypassPermissions", "yolo"} {
		a := newTestAgent(&fakeRunner{}, func(c *Config) { c.Mode = mode })
		_, err := a.Send(context.Background(), agent.Request{Prompt: "x"})
		var modeErr *ModeError
		if !errors.As(err, &modeErr) || !modeErr.Permanent() {
			t.Fatalf("modo %q: err = %v, quer ModeError permanente", mode, err)
		}
	}
}

func TestNormalizeMode(t *testing.T) {
	cases := map[string]string{
		"":             "",
		"accept-edits": "acceptEdits",
		"acceptEdits":  "acceptEdits",
		"plan":         "plan",
		"auto":         "auto",
		"dont-ask":     "dontAsk",
		"dontAsk":      "dontAsk",
		"manual":       "default",
	}
	for in, want := range cases {
		got, err := NormalizeMode(in)
		if err != nil || got != want {
			t.Fatalf("NormalizeMode(%q) = %q, %v; quer %q", in, got, err, want)
		}
	}
}
