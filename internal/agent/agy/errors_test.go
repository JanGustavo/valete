package agy

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"

	"github.com/jangustavo/valete/internal/agent"
)

const initLine = `{"event":"init","conversation_id":"c1","init":{"conversation_id":"c1","model":"m"}}`

func resultRunner(result string) *fakeRunner {
	return &fakeRunner{stdout: io.NopCloser(strings.NewReader(initLine + "\n" + result + "\n"))}
}

func lastError(t *testing.T, events []agent.Event) error {
	t.Helper()
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == agent.EventError {
			if events[i].Err == nil {
				t.Fatal("EventError sem Err")
			}
			return events[i].Err
		}
	}
	t.Fatalf("nenhum EventError em %+v", events)
	return nil
}

func sendAndError(t *testing.T, a *Agent, req agent.Request) error {
	t.Helper()
	ch, err := a.Send(context.Background(), req)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	return lastError(t, collect(t, ch))
}

func TestResultErrorClassification(t *testing.T) {
	tests := map[string]struct {
		result  string
		kind    error
		reason  string
		message string
	}{
		"print_timeout": {
			result: `{"event":"result","result":{"conversation_id":"c1","status":"SUCCESS","response":"parcial","finished_reason":"print_timeout"}}`,
			kind:   ErrTimeout,
			reason: "print_timeout",
		},
		"interrupted": {
			result: `{"event":"result","result":{"conversation_id":"c1","status":"SUCCESS","finished_reason":"interrupted"}}`,
			kind:   ErrInterrupted,
			reason: "interrupted",
		},
		"status_error": {
			result:  `{"event":"result","result":{"conversation_id":"c1","status":"ERROR","response":"parcial","error":"falhou feio"}}`,
			kind:    ErrAgentFailed,
			message: "falhou feio",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			err := sendAndError(t, &Agent{runner: resultRunner(tc.result)}, agent.Request{Prompt: "x"})

			if !errors.Is(err, tc.kind) {
				t.Fatalf("errors.Is(%v, %v) = false", err, tc.kind)
			}

			var resultErr *ResultError
			if !errors.As(err, &resultErr) {
				t.Fatalf("erro %T não é *ResultError", err)
			}
			if !errors.Is(resultErr.Kind, tc.kind) {
				t.Fatalf("ResultError.Kind = %v, quer %v", resultErr.Kind, tc.kind)
			}
			if resultErr.Reason != tc.reason {
				t.Fatalf("ResultError.Reason = %q, quer %q", resultErr.Reason, tc.reason)
			}
			if tc.message != "" && !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("erro %q não contém %q", err, tc.message)
			}
			if strings.Contains(tc.result, `"response":"parcial"`) && !strings.Contains(err.Error(), "parcial") {
				t.Fatalf("erro %q sem o texto parcial", err)
			}
		})
	}
}

func TestExitCodeBecomesAgentFailed(t *testing.T) {
	runner := &fakeRunner{
		stdout: io.NopCloser(strings.NewReader(initLine + "\n")),
		wait:   func() (int, string, error) { return 3, "AGY_ERROR: cota estourada", nil },
	}

	err := sendAndError(t, &Agent{runner: runner}, agent.Request{Prompt: "x"})

	if !errors.Is(err, ErrAgentFailed) {
		t.Fatalf("errors.Is(%v, ErrAgentFailed) = false", err)
	}
	if errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("erro %v não deveria ser conversa inexistente", err)
	}

	var failed *AgentFailedError
	if !errors.As(err, &failed) {
		t.Fatalf("erro %T não é *AgentFailedError", err)
	}
	if failed.ExitCode != 3 {
		t.Fatalf("ExitCode = %d, quer 3", failed.ExitCode)
	}
	if !strings.Contains(failed.Stderr, "cota estourada") {
		t.Fatalf("Stderr = %q, quer conter %q", failed.Stderr, "cota estourada")
	}
	if !strings.Contains(err.Error(), "cota estourada") {
		t.Fatalf("erro %q sem o stderr", err)
	}
}

func TestExitWithoutInitAndSessionIsConversationNotFound(t *testing.T) {
	runner := &fakeRunner{
		stdout: io.NopCloser(strings.NewReader("")),
		wait:   func() (int, string, error) { return 1, "AGY_ERROR: conversation not found", nil },
	}

	err := sendAndError(t, &Agent{runner: runner}, agent.Request{Prompt: "x", SessionID: "sumiu"})

	if !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("errors.Is(%v, ErrConversationNotFound) = false", err)
	}
	if errors.Is(err, ErrAgentFailed) {
		t.Fatalf("erro %v não deveria ser ErrAgentFailed", err)
	}

	var notFound *ConversationNotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("erro %T não é *ConversationNotFoundError", err)
	}
	if notFound.SessionID != "sumiu" {
		t.Fatalf("SessionID = %q, quer %q", notFound.SessionID, "sumiu")
	}
	if !strings.Contains(notFound.Stderr, "conversation not found") {
		t.Fatalf("Stderr = %q", notFound.Stderr)
	}
}

func TestExitWithoutSessionCodeIsAgentFailed(t *testing.T) {
	runner := &fakeRunner{
		stdout: io.NopCloser(strings.NewReader("")),
		wait:   func() (int, string, error) { return 2, "", nil },
	}

	err := sendAndError(t, &Agent{runner: runner}, agent.Request{Prompt: "x"})

	if !errors.Is(err, ErrAgentFailed) {
		t.Fatalf("errors.Is(%v, ErrAgentFailed) = false", err)
	}
	if errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("erro %v não deveria ser conversa inexistente", err)
	}
}

func TestSendBinaryNotFound(t *testing.T) {
	runner := &fakeRunner{startErr: &exec.Error{Name: "agy", Err: exec.ErrNotFound}}
	a := &Agent{runner: runner, bin: "agy"}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "x"})
	if err == nil {
		t.Fatal("Send com binário ausente: erro esperado")
	}
	if ch != nil {
		t.Fatal("Send com binário ausente: canal deveria ser nil")
	}
	if !errors.Is(err, ErrBinaryNotFound) {
		t.Fatalf("errors.Is(%v, ErrBinaryNotFound) = false", err)
	}
	if !strings.Contains(err.Error(), "agy") {
		t.Fatalf("erro %q sem o nome do binário", err)
	}
}

func TestInfoBinaryNotFound(t *testing.T) {
	a := &Agent{runner: &fakeRunner{startErr: &exec.Error{Name: "agy", Err: exec.ErrNotFound}}}

	_, err := a.Info(context.Background())
	if !errors.Is(err, ErrBinaryNotFound) {
		t.Fatalf("errors.Is(%v, ErrBinaryNotFound) = false", err)
	}
	var perm interface{ Permanent() bool }
	if !errors.As(err, &perm) || !perm.Permanent() {
		t.Fatalf("erro %v deveria implementar Permanent() == true", err)
	}
}

func TestPermissionDeniedIsPermanent(t *testing.T) {
	err := &PermissionDeniedError{Actions: []string{"Bash"}}
	if !err.Permanent() {
		t.Fatal("PermissionDeniedError.Permanent() = false")
	}
}

func TestConversationNotFoundMarker(t *testing.T) {
	err := &ConversationNotFoundError{SessionID: "c1"}
	if !err.ConversationNotFound() {
		t.Fatal("ConversationNotFoundError.ConversationNotFound() = false")
	}
}

func TestModelEffortAndConflictValidation(t *testing.T) {
	cases := []struct {
		model string
		want  string
	}{
		{"claude-sonnet-5-5-low", "low"},
		{"gemini-4-hydrogen-medium", "medium"},
		{"claude-opus-5-5-high", "high"},
		{"gemini-4-neon-xhigh", "xhigh"},
		{"custom-max", "max"},
		{"gemini-pro-orchestrator", ""},
		{"gemini-pro-orchestrator-neon", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := ModelEffort(tc.model); got != tc.want {
			t.Errorf("ModelEffort(%q) = %q, quer %q", tc.model, got, tc.want)
		}
	}

	if err := ValidateModelEffort("claude-sonnet-5-5-low", "low"); err != nil {
		t.Fatalf("esforço coincidente falhou: %v", err)
	}
	if err := ValidateModelEffort("claude-sonnet-5-5-low", ""); err != nil {
		t.Fatalf("esforço vazio falhou: %v", err)
	}
	if err := ValidateModelEffort("gemini-pro-orchestrator", "high"); err != nil {
		t.Fatalf("modelo sem sufixo falhou: %v", err)
	}

	runner := &fakeRunner{}
	a := &Agent{runner: runner, model: "claude-sonnet-5-5-low", effort: "high"}
	_, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
	if err == nil {
		t.Fatal("esperava erro de conflito modelo/esforço")
	}
	var conflict *ModelEffortConflictError
	if !errors.As(err, &conflict) || !conflict.Permanent() {
		t.Fatalf("erro = %v, quer *ModelEffortConflictError permanente", err)
	}
	if !strings.Contains(err.Error(), "claude-sonnet-5-5-high") {
		t.Fatalf("sugestão ausente no erro: %v", err)
	}
	if runner.calls != 0 {
		t.Fatalf("runner não deveria ser iniciado em erro de conflito (calls=%d)", runner.calls)
	}
}
