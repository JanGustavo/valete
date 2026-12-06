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

func TestPermissionDeniedIncludesCommandLineAndSuggestion(t *testing.T) {
	a := &Agent{
		runner:     streamRunner(t, "denied_command.ndjson"),
		allowRules: DefaultAllowRules(),
	}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "rode os testes"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collect(t, ch)

	last := lastEvent(t, events)
	if !errors.Is(last.Err, ErrPermissionDenied) {
		t.Fatalf("errors.Is(%v, ErrPermissionDenied) = false", last.Err)
	}

	var denied *PermissionDeniedError
	if !errors.As(last.Err, &denied) {
		t.Fatalf("erro %T não é *PermissionDeniedError", last.Err)
	}
	if len(denied.Commands) != 1 || denied.Commands[0] != "ls -la && go version && go mod tidy" {
		t.Fatalf("Commands = %#v", denied.Commands)
	}

	msg := last.Err.Error()
	if !strings.Contains(msg, "comando negado: ls -la && go version && go mod tidy") {
		t.Fatalf("mensagem sem o comando negado: %q", msg)
	}
	if !strings.Contains(msg, `--allow "go mod tidy"`) {
		t.Fatalf("mensagem sem a sugestão do segmento descoberto: %q", msg)
	}
	if strings.Contains(msg, `--allow "ls`) || strings.Contains(msg, `--allow "go version"`) {
		t.Fatalf("mensagem sugeriu segmento já coberto por regra: %q", msg)
	}
	if !strings.Contains(msg, "possivelmente") {
		t.Fatalf("mensagem sem a ressalva sobre regras globais: %q", msg)
	}
}

func TestPermissionDeniedNoSuggestionWhenRulesCoverAll(t *testing.T) {
	a := &Agent{
		runner:     streamRunner(t, "denied_command.ndjson"),
		allowRules: append(DefaultAllowRules(), "go mod tidy"),
	}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "x"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collect(t, ch)

	last := lastEvent(t, events)
	var denied *PermissionDeniedError
	if !errors.As(last.Err, &denied) {
		t.Fatalf("erro %T não é *PermissionDeniedError", last.Err)
	}
	if got := denied.AllowSuggestions(); len(got) != 0 {
		t.Fatalf("AllowSuggestions = %#v, quer vazio", got)
	}
	if strings.Contains(last.Err.Error(), "Tente:") {
		t.Fatalf("mensagem sugeriu comando já liberado: %q", last.Err)
	}
}

func TestSettingsHostileValueStaysJSON(t *testing.T) {
	hostile := `go test"] , "x":"y`
	a := &Agent{allowRules: []string{hostile}}

	raw := a.settings()
	if raw == "" {
		t.Fatal("settings vazio")
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatalf("settings não é JSON válido: %v\n%s", err, raw)
	}
	permissions, ok := payload["permissions"].(map[string]any)
	if !ok {
		t.Fatalf("settings sem permissions: %#v", payload)
	}
	if _, injected := payload["x"]; injected {
		t.Fatalf("valor hostil injetou chave no JSON: %s", raw)
	}
	allow, ok := permissions["allow"].([]any)
	if !ok || len(allow) != 1 {
		t.Fatalf("allow = %#v", permissions["allow"])
	}
	want := "command(" + hostile + ")"
	if allow[0] != want {
		t.Fatalf("allow[0] = %q, quer %q", allow[0], want)
	}
}

func TestSplitCommandAndCoverage(t *testing.T) {
	got := splitCommand("  ls -la && go test ./... || go vet ; printf 'a|b' | cat ")
	want := []string{"ls -la", "go test ./...", "go vet", "printf 'a", "b'", "cat"}
	if len(got) != len(want) {
		t.Fatalf("splitCommand = %#v, quer %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("splitCommand[%d] = %q, quer %q", i, got[i], want[i])
		}
	}

	rules := []string{"go test", "ls", "go"}
	if !coveredByRules("go test ./...", rules) {
		t.Fatal("go test deveria cobrir go test ./...")
	}
	if !coveredByRules("go get example.com/x", rules) {
		t.Fatal("go deveria cobrir o toolchain inteiro")
	}
	if coveredByRules("gofmt -l .", rules) {
		t.Fatal("go não deveria cobrir gofmt por prefixo de palavra")
	}
}

func TestPermissionDeniedIgnoresNonPermissionToolErrors(t *testing.T) {
	stream := strings.Join([]string{
		initLine,
		`{"event":"step_update","step_update":{"state":"ERROR","step_type":"tool","tool_name":"run_command","tool_info":{"name":"run_command","parameters":{"CommandLine":"go test ./..."},"error":{"type":"TOOL_ERROR","message":"exit status 1"}}}}`,
		`{"event":"step_update","step_update":{"state":"ERROR","step_type":"tool","tool_name":"run_command","tool_info":{"name":"run_command","parameters":{"CommandLine":"go mod tidy"},"error":{"type":"TOOL_ERROR","message":"permission check failed for command \"go mod tidy\": headless mode cannot prompt"}}}}`,
		`{"event":"result","result":{"conversation_id":"c1","status":"SUCCESS","response":"","denied_actions":[{"action":"command","display_name":"Bash"}]}}`,
	}, "\n")

	a := &Agent{
		runner:     &fakeRunner{stdout: io.NopCloser(strings.NewReader(stream))},
		allowRules: DefaultAllowRules(),
	}
	ch, err := a.Send(context.Background(), agent.Request{Prompt: "x"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	last := lastEvent(t, collect(t, ch))
	var denied *PermissionDeniedError
	if !errors.As(last.Err, &denied) {
		t.Fatalf("erro %T não é *PermissionDeniedError", last.Err)
	}
	if len(denied.Commands) != 1 || denied.Commands[0] != "go mod tidy" {
		t.Fatalf("Commands = %#v, quer apenas [go mod tidy]", denied.Commands)
	}
}

func TestPermissionDeniedFromDoneWithoutOutputRealLogShape(t *testing.T) {
	a := &Agent{
		runner:     streamRunner(t, "denied_done_no_output.ndjson"),
		allowRules: DefaultAllowRules(),
	}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "validar"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	last := lastEvent(t, collect(t, ch))

	var denied *PermissionDeniedError
	if !errors.As(last.Err, &denied) {
		t.Fatalf("erro %T não é *PermissionDeniedError: %v", last.Err, last.Err)
	}
	if len(denied.Commands) != 1 || !strings.Contains(denied.Commands[0], "rm -f hello") {
		t.Fatalf("Commands = %#v, quer comando com rm -f hello", denied.Commands)
	}
	got := denied.AllowSuggestions()
	if len(got) != 1 || got[0] != "rm -f hello" {
		t.Fatalf("AllowSuggestions = %#v, quer [rm -f hello]", got)
	}
}

func TestSplitCommandPreservesRedirects(t *testing.T) {
	got := splitCommand("go test ./... 2>&1 && go vet ./...")
	if len(got) != 2 || got[0] != "go test ./... 2>&1" || got[1] != "go vet ./..." {
		t.Fatalf("splitCommand = %#v", got)
	}
}

func TestDynamicPermissionsAndToolCallRule(t *testing.T) {
	a := New(Config{AllowRules: []string{"go test"}})
	a.AddAllowRules("go mod tidy", "read_file(/etc/hosts)", "go mod tidy")

	raw := a.settings()
	var parsed struct {
		Permissions struct {
			Allow []string `json:"allow"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("settings inválido %q: %v", raw, err)
	}
	want := []string{"command(go test)", "command(go mod tidy)", "read_file(/etc/hosts)"}
	if len(parsed.Permissions.Allow) != len(want) {
		t.Fatalf("Allow = %#v, quer %#v", parsed.Permissions.Allow, want)
	}
	for i := range want {
		if parsed.Permissions.Allow[i] != want[i] {
			t.Fatalf("Allow[%d] = %q, quer %q", i, parsed.Permissions.Allow[i], want[i])
		}
	}

	a.EnableSkipPermissions()
	args := a.args(agent.Request{Prompt: "x"})
	if !strings.Contains(strings.Join(args, " "), "--dangerously-skip-permissions") {
		t.Fatalf("EnableSkipPermissions não ativou flag: %q", args)
	}
}

func TestThinkingStepEmitsEventThinking(t *testing.T) {
	stream := strings.Join([]string{
		`{"event":"init","conversation_id":"c1","init":{"model":"gemini-4"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"c1","step_index":1,"state":"ACTIVE","step_type":"thought","text_delta":"analisando requisitos"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"c1","step_index":2,"state":"ACTIVE","step_type":"agent_response","text_delta":"pronto"}}`,
		`{"event":"result","result":{"conversation_id":"c1","status":"SUCCESS","response":"pronto"}}`,
	}, "\n")

	a := New(Config{Runner: &fakeRunner{stdout: io.NopCloser(strings.NewReader(stream))}})
	ch, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	var thinkings []string
	for _, ev := range collect(t, ch) {
		if ev.Kind == agent.EventThinking {
			thinkings = append(thinkings, ev.Text)
		}
	}
	if len(thinkings) != 1 || thinkings[0] != "analisando requisitos" {
		t.Fatalf("EventThinking = %#v, quer [analisando requisitos]", thinkings)
	}
}
