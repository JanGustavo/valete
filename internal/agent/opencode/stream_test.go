package opencode

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

func TestStreamOKFixture(t *testing.T) {
	r := &fakeRunner{stdout: fixture(t, "stream_ok.ndjson")}
	a := newTestAgent(r)

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "Responda OK"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collectEvents(t, ch)
	if len(events) != 4 {
		t.Fatalf("esperava 4 eventos (init, text, step_done, result), obtive %d: %+v", len(events), events)
	}
	if events[0].Kind != agent.EventInit || events[0].SessionID != "ses_db3d75d33ffemGj8zREZ8tnzZ5" {
		t.Fatalf("init inesperado: %+v", events[0])
	}
	if events[1].Kind != agent.EventText || events[1].Text != "OK" {
		t.Fatalf("text inesperado: %+v", events[1])
	}
	if events[2].Kind != agent.EventStepDone || events[2].Usage == nil || events[2].Usage.Input != 4406 {
		t.Fatalf("step_done inesperado: %+v", events[2])
	}
	res := events[3]
	if res.Kind != agent.EventResult || res.Text != "OK" {
		t.Fatalf("result inesperado: %+v", res)
	}
	if res.Usage == nil || res.Usage.Input != 4406 || res.Usage.Output != 3 || res.Usage.CacheRead != 1152 || res.Usage.Total != 5561 {
		t.Fatalf("usage inesperado: %+v", res.Usage)
	}
	if res.Duration != 12*time.Millisecond {
		t.Fatalf("duration esperada 12ms, obtida %s", res.Duration)
	}
}

func TestStreamToolsMultiStepAccumulation(t *testing.T) {
	r := &fakeRunner{stdout: fixture(t, "stream_tools.ndjson")}
	a := newTestAgent(r)

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "leia e rode pwd"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collectEvents(t, ch)

	var tools []string
	var stepDoneCount int
	var result agent.Event
	for _, ev := range events {
		switch ev.Kind {
		case agent.EventTool:
			tools = append(tools, ev.Text)
		case agent.EventStepDone:
			stepDoneCount++
		case agent.EventResult:
			result = ev
		}
	}
	if len(tools) != 2 || tools[0] != "leu arquivo.txt" || tools[1] != "$ pwd" {
		t.Fatalf("tools inesperados: %q", tools)
	}
	if stepDoneCount != 2 {
		t.Fatalf("esperava 2 EventStepDone, obtive %d", stepDoneCount)
	}
	if result.Kind != agent.EventResult || !strings.Contains(result.Text, "conteudo-teste") {
		t.Fatalf("result inesperado: %+v", result)
	}
	if result.Usage == nil || result.Usage.Input != 4618 || result.Usage.Output != 123 || result.Usage.CacheRead != 6656 {
		t.Fatalf("usage acumulado inesperado: %+v", result.Usage)
	}
}

func TestStreamV1Fixture(t *testing.T) {
	r := &fakeRunner{stdout: fixture(t, "stream_v1_ok.ndjson")}
	a := newTestAgent(r, func(c *Config) { c.MajorVersion = 1 })

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "rode testes"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collectEvents(t, ch)

	var tools []string
	var result agent.Event
	for _, ev := range events {
		if ev.Kind == agent.EventTool {
			tools = append(tools, ev.Text)
		}
		if ev.Kind == agent.EventResult {
			result = ev
		}
	}
	if len(tools) != 2 || tools[0] != "leu main.go" || tools[1] != "$ go test ./..." {
		t.Fatalf("tools v1 inesperados: %q", tools)
	}
	if result.Kind != agent.EventResult || result.Text != "Testes passaram." {
		t.Fatalf("result v1 inesperado: %+v", result)
	}
	// step 1: input=1200+100(cacheWrite)=1300, output=40, thinking=0, cacheRead=300
	// step 2: input=150, output=12, thinking=5, cacheRead=1100
	if result.Usage == nil || result.Usage.Input != 1450 || result.Usage.Output != 52 || result.Usage.Thinking != 5 || result.Usage.CacheRead != 1400 {
		t.Fatalf("usage v1 inesperado: %+v", result.Usage)
	}
}

func TestStreamThinkingFixture(t *testing.T) {
	r := &fakeRunner{stdout: fixture(t, "stream_thinking.ndjson")}
	a := newTestAgent(r)

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "17 * 23"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	events := collectEvents(t, ch)
	var thinkings []string
	for _, ev := range events {
		if ev.Kind == agent.EventThinking {
			thinkings = append(thinkings, ev.Text)
		}
	}
	if len(thinkings) != 1 || !strings.Contains(thinkings[0], "17 * 23") {
		t.Fatalf("esperava EventThinking com raciocínio, obtive %#v", thinkings)
	}
	res := events[len(events)-1]
	if res.Kind != agent.EventResult || res.Text != "391" {
		t.Fatalf("result inesperado: %+v", res)
	}
	if res.Usage == nil || res.Usage.Thinking != 70 {
		t.Fatalf("esperava Thinking=70, obtive %+v", res.Usage)
	}
}

func TestStreamRateLimitAndBadModelErrors(t *testing.T) {
	t.Run("rate limit com exit 0", func(t *testing.T) {
		r := &fakeRunner{stdout: fixture(t, "error_rate_limit.ndjson"), exitCode: 0}
		a := newTestAgent(r)
		ch, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
		if err != nil {
			t.Fatalf("Send: %v", err)
		}
		events := collectEvents(t, ch)
		last := events[len(events)-1]
		if last.Kind != agent.EventError || !errors.Is(last.Err, ErrRateLimit) {
			t.Fatalf("esperava ErrRateLimit, obtive %+v", last)
		}
	})

	t.Run("modelo indisponivel com exit 0", func(t *testing.T) {
		r := &fakeRunner{stdout: fixture(t, "error_bad_model.ndjson"), exitCode: 0}
		a := newTestAgent(r)
		ch, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
		if err != nil {
			t.Fatalf("Send: %v", err)
		}
		events := collectEvents(t, ch)
		last := events[len(events)-1]
		if last.Kind != agent.EventError || !errors.Is(last.Err, ErrAgentFailed) || !strings.Contains(last.Err.Error(), "provider.no-route") {
			t.Fatalf("esperava StreamError provider.no-route, obtive %+v", last)
		}
	})
}

func TestStreamBinaryNotFoundAndTimeout(t *testing.T) {
	t.Run("binario ausente", func(t *testing.T) {
		r := &fakeRunner{startErr: exec.ErrNotFound}
		a := newTestAgent(r)
		_, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
		if !errors.Is(err, ErrBinaryNotFound) {
			t.Fatalf("esperava ErrBinaryNotFound, obtive %v", err)
		}
	})

	t.Run("timeout do turno", func(t *testing.T) {
		pr, pw := io.Pipe()
		r := &fakeRunner{
			stdoutFn: func([]string) io.ReadCloser { return pr },
			waitHook: func(ctx context.Context) {
				<-ctx.Done()
				_ = pw.Close()
			},
		}
		a := newTestAgent(r, func(c *Config) { c.TurnTimeout = 30 * time.Millisecond })
		ch, err := a.Send(context.Background(), agent.Request{Prompt: "lento"})
		if err != nil {
			t.Fatalf("Send: %v", err)
		}
		events := collectEvents(t, ch)
		last := events[len(events)-1]
		if last.Kind != agent.EventError || !errors.Is(last.Err, ErrTimeout) {
			t.Fatalf("esperava ErrTimeout, obtive %+v", last)
		}
	})

	t.Run("idle timeout renova enquanto chegam eventos", func(t *testing.T) {
		pr, pw := io.Pipe()
		go func() {
			defer pw.Close()
			lines := []string{
				`{"type":"step_start","timestamp":1000,"sessionID":"ses_alive"}`,
				`{"type":"tool_use","timestamp":1020,"sessionID":"ses_alive","part":{"partID":"p1","tool":"shell","state":{"status":"completed","input":{"command":"npm run build"}}}}`,
				`{"type":"text","timestamp":1040,"sessionID":"ses_alive","part":{"id":"t1","messageID":"m1","text":"ok"}}`,
				`{"type":"step_finish","timestamp":1060,"sessionID":"ses_alive","part":{"reason":"stop","tokens":{"input":10,"output":2,"reasoning":0,"cache":{"read":0,"write":0}}}}`,
			}
			for _, line := range lines {
				time.Sleep(20 * time.Millisecond)
				_, _ = pw.Write([]byte(line + "\n"))
			}
		}()
		r := &fakeRunner{stdoutFn: func([]string) io.ReadCloser { return pr }}
		// Total ~80ms > TurnTimeout de 55ms, mas cada intervalo é 20ms < 55ms.
		a := newTestAgent(r, func(c *Config) { c.TurnTimeout = 55 * time.Millisecond })
		ch, err := a.Send(context.Background(), agent.Request{Prompt: "ativo"})
		if err != nil {
			t.Fatalf("Send: %v", err)
		}
		events := collectEvents(t, ch)
		last := events[len(events)-1]
		if last.Kind != agent.EventResult || last.Text != "ok" {
			t.Fatalf("turno ativo não deveria expirar: %+v", last)
		}
	})
}

func TestDynamicPermissions(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := newTestAgent(&fakeRunner{}, func(c *Config) { c.AllowRules = []string{"go test"} })
	a.AddAllowRules("npm run preview", "npm run preview")

	_, env, err := a.argsAndEnv(agent.Request{Prompt: "oi"}, 2)
	if err != nil {
		t.Fatalf("argsAndEnv: %v", err)
	}
	if !strings.Contains(env[0], `"npm run preview":"allow"`) {
		t.Fatalf("regra dinâmica ausente: %v", env)
	}

	a.EnableSkipPermissions()
	args, env2, err := a.argsAndEnv(agent.Request{Prompt: "oi"}, 2)
	if err != nil {
		t.Fatalf("argsAndEnv skip: %v", err)
	}
	if !strings.Contains(strings.Join(args, " "), "--auto") || len(env2) != 0 {
		t.Fatalf("EnableSkipPermissions não ativou --auto: args=%q env=%q", args, env2)
	}
}
