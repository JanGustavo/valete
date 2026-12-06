package agy

import (
	"context"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

const wantSessionID = "a7fde749-9118-4cc8-af18-f535ce6409ed"

const wantResponse = "Oi! Como posso ajudar no projeto Valete hoje?\n"

func TestSendSuccess(t *testing.T) {
	runner := streamRunner(t, "stream_ok.ndjson")
	a := &Agent{runner: runner, model: "gemini-4-hydrogen-low"}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collect(t, ch)

	if len(events) == 0 {
		t.Fatal("nenhum evento")
	}
	if events[0].Kind != agent.EventInit {
		t.Fatalf("primeiro evento = %q, quer %q", events[0].Kind, agent.EventInit)
	}
	if events[0].SessionID != wantSessionID {
		t.Fatalf("SessionID = %q, quer %q", events[0].SessionID, wantSessionID)
	}
	if got := concatText(events); got != wantResponse {
		t.Fatalf("texto concatenado = %q, quer %q", got, wantResponse)
	}

	if n := countKind(events, agent.EventStepDone); n != 1 {
		t.Fatalf("step_done = %d, quer 1", n)
	}
	if n := countKind(events, agent.EventResult); n != 1 {
		t.Fatalf("result = %d, quer 1", n)
	}
	if n := countKind(events, agent.EventError); n != 0 {
		t.Fatalf("error = %d, quer 0", n)
	}

	var stepDone, result *agent.Event
	for i := range events {
		switch events[i].Kind {
		case agent.EventStepDone:
			stepDone = &events[i]
		case agent.EventResult:
			result = &events[i]
		}
	}

	if stepDone.Usage == nil || stepDone.Usage.Total != 10928 {
		t.Fatalf("usage do step_done = %+v, quer Total 10928", stepDone.Usage)
	}
	if stepDone.Usage.Thinking != 28 || stepDone.Usage.CacheRead != 0 {
		t.Fatalf("usage do step_done = %+v", stepDone.Usage)
	}
	if got := stepDone.Duration; got < 1600*time.Millisecond || got > 1700*time.Millisecond {
		t.Fatalf("duração do step_done = %s, quer ~1.649s", got)
	}

	if result.Text != wantResponse {
		t.Fatalf("texto do result = %q, quer %q", result.Text, wantResponse)
	}
	if result.Usage == nil || result.Usage.Total != 10928 {
		t.Fatalf("usage do result = %+v", result.Usage)
	}
	if got := result.Duration; got < 1600*time.Millisecond || got > 1700*time.Millisecond {
		t.Fatalf("duração do result = %s, quer ~1.685s", got)
	}
	if last := events[len(events)-1]; last.Kind != agent.EventResult {
		t.Fatalf("último evento = %q, quer %q", last.Kind, agent.EventResult)
	}
}

func TestSendArgs(t *testing.T) {
	runner := streamRunner(t, "stream_ok.ndjson")
	a := &Agent{
		runner:       runner,
		model:        "cfg-model",
		effort:       "cfg-effort",
		workDir:      "/cfg/workdir",
		sandbox:      true,
		mode:         "accept-edits",
		printTimeout: 15 * time.Minute,
	}

	ch, err := a.Send(context.Background(), agent.Request{
		Prompt:    "faça o parser",
		SessionID: "conv-1",
		Model:     "req-model",
		Effort:    "high",
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	collect(t, ch)

	want := []string{
		"-p", "faça o parser",
		"--output-format", "stream-json",
		"--conversation", "conv-1",
		"--model", "req-model",
		"--effort", "high",
		"--sandbox",
		"--mode", "accept-edits",
		"--print-timeout", "15m",
	}
	if !reflect.DeepEqual(runner.args, want) {
		t.Fatalf("args = %#v\nquer %#v", runner.args, want)
	}
	if runner.dir != "/cfg/workdir" {
		t.Fatalf("workDir = %q, quer %q", runner.dir, "/cfg/workdir")
	}
}

func TestSendArgsFallbackToConfig(t *testing.T) {
	runner := streamRunner(t, "stream_ok.ndjson")
	a := &Agent{runner: runner, model: "cfg-model", effort: "cfg-effort"}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	collect(t, ch)

	if !containsPair(runner.args, "--model", "cfg-model") {
		t.Fatalf("args sem --model da config: %#v", runner.args)
	}
	if !containsPair(runner.args, "--effort", "cfg-effort") {
		t.Fatalf("args sem --effort da config: %#v", runner.args)
	}
	if contains(runner.args, "--conversation") {
		t.Fatalf("args com --conversation sem sessão: %#v", runner.args)
	}
	if contains(runner.args, "--sandbox") {
		t.Fatalf("args com --sandbox desligado: %#v", runner.args)
	}
}

func contains(args []string, flag string) bool {
	for _, arg := range args {
		if arg == flag {
			return true
		}
	}
	return false
}

func containsPair(args []string, flag, value string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag && args[i+1] == value {
			return true
		}
	}
	return false
}

func TestSendIgnoresInvalidAndUnknownLines(t *testing.T) {
	const stream = `not json at all
{"event":"evento_novo","payload":42}
{"event":"init","conversation_id":"c1","init":{"conversation_id":"c1","model":"m"}}
{"event":"step_update","step_update":{"conversation_id":"c1","state":"ACTIVE","step_type":"agent_response","text_delta":"ok"}}
{"event":"result","result":{"conversation_id":"c1","status":"SUCCESS","response":"ok","usage":{"total_tokens":5}}}
`
	runner := &fakeRunner{stdout: io.NopCloser(strings.NewReader(stream))}
	a := &Agent{runner: runner}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "x"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collect(t, ch)

	if countKind(events, agent.EventResult) != 1 {
		t.Fatalf("result = %d, quer 1 (eventos: %+v)", countKind(events, agent.EventResult), events)
	}
	if got := concatText(events); got != "ok" {
		t.Fatalf("texto = %q, quer %q", got, "ok")
	}
	if events[0].Kind != agent.EventInit || events[0].SessionID != "c1" {
		t.Fatalf("init = %+v", events[0])
	}
}

func TestSendResultFailures(t *testing.T) {
	tests := map[string]struct {
		result string
		want   string
	}{
		"status_error": {
			result: `{"event":"result","result":{"conversation_id":"c1","status":"ERROR","response":"parcial","error":"falhou feio"}}`,
			want:   "falhou feio",
		},
		"print_timeout": {
			result: `{"event":"result","result":{"conversation_id":"c1","status":"SUCCESS","response":"parcial","finished_reason":"print_timeout"}}`,
			want:   "tempo de impressão esgotado",
		},
		"interrupted": {
			result: `{"event":"result","result":{"conversation_id":"c1","status":"SUCCESS","finished_reason":"interrupted"}}`,
			want:   "interrompida",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			stream := `{"event":"init","conversation_id":"c1","init":{"conversation_id":"c1"}}` + "\n" + tc.result + "\n"
			runner := &fakeRunner{stdout: io.NopCloser(strings.NewReader(stream))}
			a := &Agent{runner: runner}

			ch, err := a.Send(context.Background(), agent.Request{Prompt: "x"})
			if err != nil {
				t.Fatalf("Send: %v", err)
			}
			events := collect(t, ch)

			if n := countKind(events, agent.EventError); n != 1 {
				t.Fatalf("error = %d, quer 1 (eventos: %+v)", n, events)
			}
			if n := countKind(events, agent.EventResult); n != 0 {
				t.Fatalf("result = %d, quer 0", n)
			}
			last := events[len(events)-1]
			if last.Err == nil || !strings.Contains(last.Err.Error(), tc.want) {
				t.Fatalf("erro = %v, quer conter %q", last.Err, tc.want)
			}
			if !strings.Contains(last.Err.Error(), "parcial") && tc.want != "interrompida" {
				t.Fatalf("erro sem texto parcial: %v", last.Err)
			}
		})
	}
}

func TestSendExitErrorWithoutResult(t *testing.T) {
	stream := `{"event":"init","conversation_id":"c1","init":{"conversation_id":"c1"}}` + "\n"
	runner := &fakeRunner{
		stdout: io.NopCloser(strings.NewReader(stream)),
		wait:   func() (int, string, error) { return 3, "AGY_ERROR: cota estourada", nil },
	}
	a := &Agent{runner: runner}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "x"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collect(t, ch)

	if n := countKind(events, agent.EventError); n != 1 {
		t.Fatalf("error = %d, quer 1", n)
	}
	if last := events[len(events)-1]; !strings.Contains(last.Err.Error(), "cota estourada") {
		t.Fatalf("erro = %v, quer conter o stderr", last.Err)
	}
}

func TestSendEmptyStreamIsError(t *testing.T) {
	runner := &fakeRunner{stdout: io.NopCloser(strings.NewReader(""))}
	a := &Agent{runner: runner}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "x"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collect(t, ch)

	if len(events) != 2 {
		t.Fatalf("eventos = %+v, quer init + error", events)
	}
	if events[0].Kind != agent.EventInit || events[1].Kind != agent.EventError {
		t.Fatalf("eventos = %+v", events)
	}
}

func TestSendStartError(t *testing.T) {
	runner := &fakeRunner{startErr: io.ErrClosedPipe}
	a := &Agent{runner: runner}

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "x"})
	if err == nil {
		t.Fatal("Send com falha de start: erro esperado")
	}
	if ch != nil {
		t.Fatal("Send com falha de start: canal deveria ser nil")
	}
}

func TestSendCancellationClosesChannel(t *testing.T) {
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
	cancel()

	events := collect(t, ch)
	if n := countKind(events, agent.EventResult); n != 0 {
		t.Fatalf("result após cancelamento = %d, quer 0", n)
	}
	if n := countKind(events, agent.EventError); n != 0 {
		t.Fatalf("error após cancelamento = %d, quer 0", n)
	}
}

// Steps de ferramenta viram EventTool (uma vez por step) para a UI.
func TestSendAnnouncesToolSteps(t *testing.T) {
	a := &Agent{runner: streamRunner(t, "denied_done_no_output.ndjson"), model: "gemini-4-hydrogen-low"}
	ch, err := a.Send(context.Background(), agent.Request{Prompt: "x"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collect(t, ch)
	var tools []string
	for _, ev := range events {
		if ev.Kind == agent.EventTool {
			tools = append(tools, ev.Text)
		}
	}
	want := []string{"$ ls -la && git status", "$ go build hello.go && rm -f hello && go test -v hello_test.go hello.go"}
	if strings.Join(tools, "|") != strings.Join(want, "|") {
		t.Fatalf("ferramentas = %q", tools)
	}
}
