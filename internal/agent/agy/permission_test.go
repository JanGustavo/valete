package agy

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/jangustavo/valete/internal/agent"
)

const headlessStderr = `jetski: no output produced — a tool required the "command" permission that headless mode cannot prompt for`

const emptySuccessResult = `{"event":"result","result":{"conversation_id":"c1","status":"SUCCESS","response":"","usage":{"total_tokens":1}}}`

func lastEvent(t *testing.T, events []agent.Event) agent.Event {
	t.Helper()
	if len(events) == 0 {
		t.Fatal("nenhum evento recebido")
	}
	return events[len(events)-1]
}

func argAfter(t *testing.T, args []string, flag string) string {
	t.Helper()
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			return args[i+1]
		}
	}
	t.Fatalf("arg %s ausente em %#v", flag, args)
	return ""
}

func TestSendPermissionDeniedFromDeniedActions(t *testing.T) {
	a := &Agent{runner: streamRunner(t, "denied.ndjson"), model: "gemini-4-hydrogen-low"}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "rode os testes"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collect(t, ch)

	last := lastEvent(t, events)
	if last.Kind != agent.EventError {
		t.Fatalf("último evento = %q, quer %q (eventos: %+v)", last.Kind, agent.EventError, events)
	}
	if !errors.Is(last.Err, ErrPermissionDenied) {
		t.Fatalf("errors.Is(%v, ErrPermissionDenied) = false", last.Err)
	}
	if n := countKind(events, agent.EventResult); n != 0 {
		t.Fatalf("result = %d, quer 0", n)
	}

	var denied *PermissionDeniedError
	if !errors.As(last.Err, &denied) {
		t.Fatalf("erro %T não é *PermissionDeniedError", last.Err)
	}
	if len(denied.Actions) != 1 || denied.Actions[0] != "Bash" {
		t.Fatalf("Actions = %#v, quer [Bash]", denied.Actions)
	}
	for _, want := range []string{"Bash", "--allow", "permissão negada"} {
		if !strings.Contains(last.Err.Error(), want) {
			t.Fatalf("erro %q sem %q", last.Err, want)
		}
	}
}

func TestSendPermissionDeniedFromStderr(t *testing.T) {
	runner := &fakeRunner{
		stdout: io.NopCloser(strings.NewReader(initLine + "\n" + emptySuccessResult + "\n")),
		wait:   func() (int, string, error) { return 0, headlessStderr, nil },
	}
	a := &Agent{runner: runner}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "x"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collect(t, ch)

	last := lastEvent(t, events)
	if last.Kind != agent.EventError || !errors.Is(last.Err, ErrPermissionDenied) {
		t.Fatalf("último evento = %+v, quer erro de permissão", last)
	}
	for _, want := range []string{"--allow", "headless mode cannot prompt"} {
		if !strings.Contains(last.Err.Error(), want) {
			t.Fatalf("erro %q sem %q", last.Err, want)
		}
	}
}

func TestSendEmptySuccessWithoutHeadlessHintIsResult(t *testing.T) {
	runner := &fakeRunner{
		stdout: io.NopCloser(strings.NewReader(initLine + "\n" + emptySuccessResult + "\n")),
		wait:   func() (int, string, error) { return 0, "aviso qualquer", nil },
	}
	a := &Agent{runner: runner}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "x"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collect(t, ch)

	last := lastEvent(t, events)
	if last.Kind != agent.EventResult {
		t.Fatalf("último evento = %q, quer %q (erro: %v)", last.Kind, agent.EventResult, last.Err)
	}
	if n := countKind(events, agent.EventError); n != 0 {
		t.Fatalf("error = %d, quer 0", n)
	}
}

func TestSettingsArg(t *testing.T) {
	runner := streamRunner(t, "stream_ok.ndjson")
	a := &Agent{runner: runner, allowRules: []string{"go test", "make"}}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	collect(t, ch)

	var payload struct {
		Permissions struct {
			Allow []string `json:"allow"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(argAfter(t, runner.args, "--settings")), &payload); err != nil {
		t.Fatalf("decodificar --settings: %v", err)
	}
	want := []string{"command(go test)", "command(make)"}
	if len(payload.Permissions.Allow) != len(want) {
		t.Fatalf("allow = %#v, quer %#v", payload.Permissions.Allow, want)
	}
	for i, rule := range want {
		if payload.Permissions.Allow[i] != rule {
			t.Fatalf("allow[%d] = %q, quer %q", i, payload.Permissions.Allow[i], rule)
		}
	}
}

func TestSkipPermissionsArg(t *testing.T) {
	newArgs := func(t *testing.T, skip bool) []string {
		t.Helper()
		runner := streamRunner(t, "stream_ok.ndjson")
		a := &Agent{runner: runner, skipPermissions: skip}
		ch, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
		if err != nil {
			t.Fatalf("Send: %v", err)
		}
		collect(t, ch)
		return runner.args
	}

	if args := newArgs(t, false); contains(args, "--dangerously-skip-permissions") {
		t.Fatalf("args sem opt-in têm a flag perigosa: %#v", args)
	}
	if args := newArgs(t, true); !contains(args, "--dangerously-skip-permissions") {
		t.Fatalf("args sem --dangerously-skip-permissions: %#v", args)
	}
}

func TestSettingsEmptyRulesOmitted(t *testing.T) {
	a := &Agent{allowRules: []string{"", "  "}}
	if got := a.settings(); got != "" {
		t.Fatalf("settings = %q, quer vazio", got)
	}
}
