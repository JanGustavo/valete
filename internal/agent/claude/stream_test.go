package claude

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

func TestSendSuccess(t *testing.T) {
	a := newTestAgent(streamRunner(t, "stream_ok.ndjson"))
	events := send(t, a, agent.Request{Prompt: "Responda apenas: ok"})

	if events[0].Kind != agent.EventInit || events[0].SessionID != okSession {
		t.Fatalf("primeiro evento = %+v, quer init com %s", events[0], okSession)
	}
	if got := concatText(events); got != "ok" {
		t.Fatalf("texto = %q, quer ok", got)
	}
	if n := countKind(events, agent.EventStepDone); n != 1 {
		t.Fatalf("step_done = %d, quer 1", n)
	}

	last := lastEvent(t, events)
	if last.Kind != agent.EventResult || last.Text != "ok" || last.SessionID != okSession {
		t.Fatalf("último evento = %+v, quer result ok", last)
	}
	want := agent.Usage{Input: 2 + 47971, Output: 4, Total: 2 + 47971 + 4}
	if last.Usage == nil || *last.Usage != want {
		t.Fatalf("usage = %+v, quer %+v", last.Usage, want)
	}
	if last.Duration != 2034*time.Millisecond {
		t.Fatalf("duração = %s, quer 2.034s", last.Duration)
	}
}

func TestSendResumeKeepsSessionAndCountsSteps(t *testing.T) {
	runner := streamRunner(t, "stream_resume.ndjson")
	a := newTestAgent(runner)
	events := send(t, a, agent.Request{SessionID: okSession, Prompt: "ano"})

	if !hasArgPair(runner.args, "--resume", okSession) {
		t.Fatalf("args sem --resume %s: %v", okSession, runner.args)
	}
	for _, ev := range events {
		if ev.SessionID != okSession {
			t.Fatalf("evento com SessionID %q, quer %q: %+v", ev.SessionID, okSession, ev)
		}
	}
	if n := countKind(events, agent.EventStepDone); n != 2 {
		t.Fatalf("step_done = %d, quer 2 (tool_use + resposta)", n)
	}
	last := lastEvent(t, events)
	if last.Kind != agent.EventResult || last.Text != "2026" {
		t.Fatalf("último evento = %+v, quer result 2026", last)
	}
	if last.Usage == nil || last.Usage.CacheRead == 0 {
		t.Fatalf("usage sem CacheRead: %+v", last.Usage)
	}
}

func TestSendArgs(t *testing.T) {
	runner := streamRunner(t, "stream_ok.ndjson")
	a := newTestAgent(runner, func(c *Config) {
		c.Model = "sonnet"
		c.Effort = "low"
		c.FallbackModel = "haiku"
		c.WorkDir = "/proj"
	})
	send(t, a, agent.Request{Prompt: "faça X", Model: "opus", Effort: "high"})

	args := runner.args
	if len(args) < 2 || args[0] != "-p" || args[1] != "faça X" {
		t.Fatalf("args devem começar com -p <prompt>: %v", args)
	}
	for _, pair := range [][2]string{
		{"--output-format", "stream-json"},
		{"--model", "opus"},
		{"--effort", "high"},
		{"--fallback-model", "haiku"},
		{"--permission-mode", "acceptEdits"},
	} {
		if !hasArgPair(args, pair[0], pair[1]) {
			t.Fatalf("args sem %s %s: %v", pair[0], pair[1], args)
		}
	}
	if !hasArg(args, "--verbose") {
		t.Fatalf("stream-json exige --verbose: %v", args)
	}
	for _, unsafe := range []string{"--dangerously-skip-permissions", "--resume", "--settings"} {
		if hasArg(args, unsafe) {
			t.Fatalf("args não deveriam ter %s: %v", unsafe, args)
		}
	}
	if runner.dir != "/proj" {
		t.Fatalf("dir = %q, quer /proj", runner.dir)
	}
}

func TestSendArgsFallbackToConfig(t *testing.T) {
	runner := streamRunner(t, "stream_ok.ndjson")
	a := newTestAgent(runner, func(c *Config) { c.Model = "sonnet"; c.Effort = "medium" })
	send(t, a, agent.Request{Prompt: "x", WorkDir: "/req"})

	if !hasArgPair(runner.args, "--model", "sonnet") || !hasArgPair(runner.args, "--effort", "medium") {
		t.Fatalf("args sem modelo/esforço da config: %v", runner.args)
	}
	if runner.dir != "/req" {
		t.Fatalf("dir = %q, quer /req", runner.dir)
	}
}

func TestSendWithoutModelOmitsFlags(t *testing.T) {
	runner := streamRunner(t, "stream_ok.ndjson")
	send(t, newTestAgent(runner), agent.Request{Prompt: "x"})
	for _, flag := range []string{"--model", "--effort", "--fallback-model"} {
		if hasArg(runner.args, flag) {
			t.Fatalf("args com %s sem configuração: %v", flag, runner.args)
		}
	}
}

func TestSendIgnoresInvalidAndUnknownLines(t *testing.T) {
	stream := strings.Join([]string{
		`não é json`,
		`{"type":"system","subtype":"hook_started","session_id":"s1"}`,
		`{"type":"system","subtype":"init","session_id":"s1","model":"m"}`,
		`{"type":"desconhecido","session_id":"s1"}`,
		`{"type":"assistant","message":{"id":"m1","content":[{"type":"thinking","thinking":"x"},{"type":"text","text":"oi"}]},"session_id":"s1"}`,
		`{"type":"assistant"}`,
		`{"type":"result","subtype":"success","is_error":false,"result":"oi","session_id":"s1"}`,
	}, "\n")
	a := newTestAgent(&fakeRunner{stdout: io.NopCloser(strings.NewReader(stream))})
	events := send(t, a, agent.Request{Prompt: "x"})

	if events[0].Kind != agent.EventInit || events[0].SessionID != "s1" {
		t.Fatalf("primeiro evento = %+v", events[0])
	}
	if got := concatText(events); got != "oi" {
		t.Fatalf("texto = %q, quer oi (thinking não vira texto)", got)
	}
	if last := lastEvent(t, events); last.Kind != agent.EventResult {
		t.Fatalf("último evento = %+v, quer result", last)
	}
}

func TestSendUsesLastResultAfterTaskNotification(t *testing.T) {
	stream := strings.Join([]string{
		`{"type":"system","subtype":"init","session_id":"s1"}`,
		`{"type":"result","subtype":"success","result":"primeiro","session_id":"s1"}`,
		`{"type":"assistant","message":{"id":"m2","content":[{"type":"text","text":"notificação"}]},"session_id":"s1"}`,
		`{"type":"result","subtype":"success","result":"final","session_id":"s1"}`,
	}, "\n")
	a := newTestAgent(&fakeRunner{stdout: io.NopCloser(strings.NewReader(stream))})
	events := send(t, a, agent.Request{Prompt: "x"})

	if n := countKind(events, agent.EventResult) + countKind(events, agent.EventError); n != 1 {
		t.Fatalf("terminais = %d, quer 1: %+v", n, events)
	}
	if last := lastEvent(t, events); last.Text != "final" {
		t.Fatalf("result = %q, quer final", last.Text)
	}
}

// Slash commands no objetivo (ex.: /design) chegam intactos ao -p: o
// Claude Code reconhece /nome mesmo no meio do prompt e chama a skill.
func TestSendPassesSlashCommandPromptVerbatim(t *testing.T) {
	prompt := "Tentativa 1/3 da tarefa.\nObjetivo: /design gerar nomes \"elegantes\" $HOME `x` --model y\n"
	runner := streamRunner(t, "stream_ok.ndjson")
	send(t, newTestAgent(runner), agent.Request{Prompt: prompt})

	if len(runner.args) < 2 || runner.args[0] != "-p" || runner.args[1] != prompt {
		t.Fatalf("prompt não chegou intacto como argumento único de -p: %q", runner.args)
	}
	if hasArgPair(runner.args, "--model", "y") {
		t.Fatalf("texto do prompt virou flag: %v", runner.args)
	}
}

// O progresso do raciocínio (system/thinking_tokens) vira EventStepDone com
// só tokens de thinking, para a UI mostrar o turno andando antes da resposta.
func TestSendReportsThinkingProgress(t *testing.T) {
	a := newTestAgent(streamRunner(t, "thinking.ndjson"))
	events := send(t, a, agent.Request{Prompt: "pense"})

	if events[0].Kind != agent.EventInit {
		t.Fatalf("primeiro evento = %+v, quer init", events[0])
	}
	var thinking []int
	for _, ev := range events {
		if ev.Kind == agent.EventStepDone && ev.Usage != nil && ev.Usage.Thinking > 0 {
			thinking = append(thinking, ev.Usage.Thinking)
		}
	}
	if len(thinking) != 2 || thinking[0] != 100 || thinking[1] != 150 {
		t.Fatalf("progresso de thinking = %v, quer [100 150] (deltas)", thinking)
	}
	if last := lastEvent(t, events); last.Kind != agent.EventResult || last.Usage.Output != 260 {
		t.Fatalf("último evento = %+v, quer result com output 260", last)
	}
	info, err := a.Info(context.Background())
	if err != nil || info.Model != "claude-opus-5-5" {
		t.Fatalf("Info depois do turno = %+v, %v; quer modelo do init", info, err)
	}
}

// Cada ferramenta vira um EventTool (uma vez, mesmo se a mensagem repetir)
// com uma descrição de uma linha, para o mini terminal da carta.
func TestSendAnnouncesToolsOnce(t *testing.T) {
	a := newTestAgent(streamRunner(t, "tools.ndjson"))
	events := send(t, a, agent.Request{Prompt: "trabalhe"})
	var tools []string
	for _, ev := range events {
		if ev.Kind == agent.EventTool {
			tools = append(tools, ev.Text)
		}
	}
	want := []string{"$ go test ./...", "escreveu nomes.md"}
	if strings.Join(tools, "|") != strings.Join(want, "|") {
		t.Fatalf("ferramentas = %q, quer %q", tools, want)
	}
	if last := lastEvent(t, events); last.Kind != agent.EventResult {
		t.Fatalf("último evento = %+v, quer result", last)
	}
}

func TestToolSummary(t *testing.T) {
	long := strings.Repeat("x", 300)
	cases := []struct {
		name string
		in   wireToolInput
		want string
	}{
		{"Read", wireToolInput{FilePath: "/a/b/c.go"}, "leu c.go"},
		{"Edit", wireToolInput{FilePath: "main.go"}, "editou main.go"},
		{"Grep", wireToolInput{Pattern: "func main"}, "buscou func main"},
		{"WebSearch", wireToolInput{Query: "naipe marca registrada"}, "pesquisou na web: naipe marca registrada"},
		{"Skill", wireToolInput{Skill: "design"}, "skill /design"},
		{"TodoWrite", wireToolInput{}, "TodoWrite"},
		{"Task", wireToolInput{Description: "revisar nomes"}, "Task: revisar nomes"},
	}
	for _, c := range cases {
		if got := toolSummary(c.name, c.in); got != c.want {
			t.Fatalf("toolSummary(%s) = %q, quer %q", c.name, got, c.want)
		}
	}
	if got := toolSummary("Bash", wireToolInput{Command: long}); len([]rune(got)) != maxToolSummary || !strings.HasSuffix(got, "…") {
		t.Fatalf("comando longo não foi cortado: %d runas", len([]rune(got)))
	}
}
