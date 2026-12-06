package claude

import (
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/jangustavo/valete/internal/agent"
)

func TestSendPermissionDeniedFromRealFixture(t *testing.T) {
	a := newTestAgent(streamRunner(t, "denied.ndjson"))
	events := send(t, a, agent.Request{Prompt: "touch"})

	if events[0].Kind != agent.EventInit || events[0].SessionID != deniedSession {
		t.Fatalf("primeiro evento = %+v", events[0])
	}
	last := lastEvent(t, events)
	if last.Kind != agent.EventError || !errors.Is(last.Err, ErrPermissionDenied) {
		t.Fatalf("último evento = %+v, quer ErrPermissionDenied", last)
	}

	var denied interface {
		Permanent() bool
		PermissionDenied() bool
		AllowSuggestions() []string
	}
	if !errors.As(last.Err, &denied) || !denied.Permanent() || !denied.PermissionDenied() {
		t.Fatalf("erro sem as interfaces do orquestrador: %v", last.Err)
	}
	if got := denied.AllowSuggestions(); !reflect.DeepEqual(got, []string{"touch"}) {
		t.Fatalf("sugestões = %v, quer [touch] (sem duplicar system+result)", got)
	}
	if !strings.Contains(last.Err.Error(), `--allow "touch"`) {
		t.Fatalf("mensagem sem sugestão de --allow: %v", last.Err)
	}
}

func TestPermissionDeniedToolWithoutCommand(t *testing.T) {
	stream := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"s1"}`,
		`{"type":"result","subtype":"success","is_error":false,"result":"não consegui","session_id":"s1","permission_denials":[{"tool_name":"WebFetch","tool_use_id":"t1","tool_input":{"url":"https://x"}}]}`,
	}, "\n")
	a := newTestAgent(&fakeRunner{stdout: io.NopCloser(strings.NewReader(stream))})
	last := lastEvent(t, send(t, a, agent.Request{Prompt: "x"}))

	var denied *PermissionDeniedError
	if !errors.As(last.Err, &denied) {
		t.Fatalf("erro = %v, quer PermissionDeniedError", last.Err)
	}
	if got := denied.AllowSuggestions(); !reflect.DeepEqual(got, []string{"WebFetch"}) {
		t.Fatalf("sugestões = %v, quer [WebFetch]", got)
	}
}

func TestPermissionDeniedNoSuggestionWhenRulesCover(t *testing.T) {
	err := &PermissionDeniedError{
		Commands: []string{"go test ./... && go vet ./...", "npm run build"},
		Rules:    []string{"go test", "Bash(go vet *)", "Bash(npm run *)"},
	}
	if got := err.AllowSuggestions(); len(got) != 0 {
		t.Fatalf("sugestões = %v, quer nenhuma", got)
	}
}

func TestSplitCommandAndCoverage(t *testing.T) {
	got := splitCommand("go build ./... && go test ./... 2>&1 | tee out.txt; rm -rf x\nls")
	want := []string{"go build ./...", "go test ./... 2>&1", "tee out.txt", "rm -rf x", "ls"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("splitCommand = %v, quer %v", got, want)
	}

	err := &PermissionDeniedError{
		Commands: []string{"go build ./... && rm -rf x && rm -rf x"},
		Rules:    DefaultAllowRules(),
	}
	if got := err.AllowSuggestions(); !reflect.DeepEqual(got, []string{"rm -rf x"}) {
		t.Fatalf("sugestões = %v, quer [rm -rf x]", got)
	}
}

func TestAllowedToolsArg(t *testing.T) {
	runner := streamRunner(t, "stream_ok.ndjson")
	a := newTestAgent(runner, func(c *Config) {
		c.AllowRules = []string{"go test", "  go   vet ", "Bash(npm run *)", "WebFetch", "go test", ""}
	})
	send(t, a, agent.Request{Prompt: "x"})

	want := "Bash(go test *),Bash(go vet *),Bash(npm run *),WebFetch"
	if !hasArgPair(runner.args, "--allowedTools", want) {
		t.Fatalf("args sem --allowedTools %q: %v", want, runner.args)
	}
}

func TestDefaultAllowRulesBecomeAllowedTools(t *testing.T) {
	runner := streamRunner(t, "stream_ok.ndjson")
	send(t, newTestAgent(runner), agent.Request{Prompt: "x"})

	var tools string
	for i := 0; i+1 < len(runner.args); i++ {
		if runner.args[i] == "--allowedTools" {
			tools = runner.args[i+1]
		}
	}
	for _, want := range []string{"Bash(go test *)", "Bash(git diff *)", "Bash(ls *)"} {
		if !strings.Contains(tools, want) {
			t.Fatalf("--allowedTools sem %q: %q", want, tools)
		}
	}
	if strings.Contains(tools, "go get") || strings.Contains(tools, "go mod tidy") {
		t.Fatalf("comandos de rede não devem ser liberados por padrão: %q", tools)
	}
}

func TestEmptyAllowRulesOmitFlag(t *testing.T) {
	runner := streamRunner(t, "stream_ok.ndjson")
	send(t, newTestAgent(runner, func(c *Config) { c.AllowRules = []string{} }), agent.Request{Prompt: "x"})
	if hasArg(runner.args, "--allowedTools") {
		t.Fatalf("regras vazias não devem gerar --allowedTools: %v", runner.args)
	}
}

func TestSkipPermissionsAndSandboxArgs(t *testing.T) {
	runner := streamRunner(t, "stream_ok.ndjson")
	a := newTestAgent(runner, func(c *Config) {
		c.SkipPermissions = true
		c.Sandbox = true
		c.Mode = "plan"
	})
	send(t, a, agent.Request{Prompt: "x"})

	if !hasArg(runner.args, "--dangerously-skip-permissions") {
		t.Fatalf("SkipPermissions sem flag: %v", runner.args)
	}
	if !hasArgPair(runner.args, "--settings", `{"sandbox":{"enabled":true}}`) {
		t.Fatalf("Sandbox sem --settings: %v", runner.args)
	}
	if !hasArgPair(runner.args, "--permission-mode", "plan") {
		t.Fatalf("modo plan ausente: %v", runner.args)
	}
}

func TestDynamicPermissionsAndThinking(t *testing.T) {
	stream := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"s1"}`,
		`{"type":"assistant","message":{"id":"m1","content":[{"type":"thinking","thinking":"planejando passos"}]},"session_id":"s1"}`,
		`{"type":"assistant","message":{"id":"m2","content":[{"type":"text","text":"feito"}]},"session_id":"s1"}`,
		`{"type":"result","subtype":"success","result":"feito","session_id":"s1"}`,
	}, "\n")

	runner := &fakeRunner{stdout: io.NopCloser(strings.NewReader(stream))}
	a := newTestAgent(runner, func(c *Config) { c.AllowRules = []string{"go test"} })
	a.AddAllowRules("npm run preview")
	a.EnableSkipPermissions()

	events := send(t, a, agent.Request{Prompt: "x"})
	if !hasArg(runner.args, "--dangerously-skip-permissions") {
		t.Fatalf("EnableSkipPermissions ausente: %v", runner.args)
	}
	if !hasArgPair(runner.args, "--allowedTools", "Bash(go test *),Bash(npm run preview *)") {
		t.Fatalf("AddAllowRules ausente em --allowedTools: %v", runner.args)
	}

	var thinkings []string
	for _, ev := range events {
		if ev.Kind == agent.EventThinking {
			thinkings = append(thinkings, ev.Text)
		}
	}
	if len(thinkings) != 1 || thinkings[0] != "planejando passos" {
		t.Fatalf("EventThinking = %#v, quer [planejando passos]", thinkings)
	}
}
