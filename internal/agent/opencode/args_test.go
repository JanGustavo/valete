package opencode

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jangustavo/valete/internal/agent"
)

func TestParseMajorVersion(t *testing.T) {
	cases := []struct {
		raw  string
		want int
	}{
		{"opencode v2.4.5\n", 2},
		{"v2.0.0", 2},
		{"2.1.0-beta.1", 2},
		{"1.3.12", 1},
		{"opencode 1.2.27", 1},
		{"opencode v1.0.0", 1},
		{"v3.0.1", 3},
		{"sem versao", 0},
		{"", 0},
	}
	for _, tc := range cases {
		if got := ParseMajorVersion(tc.raw); got != tc.want {
			t.Errorf("ParseMajorVersion(%q) = %d, quero %d", tc.raw, got, tc.want)
		}
	}
}

func TestArgsAndEnvV2(t *testing.T) {
	a := New(Config{
		Model:      "opencode/deepseek-v4.1-flash-free",
		Effort:     "high",
		AllowRules: []string{"go test", "git status"},
		Archived:   true,
	})

	args, env, err := a.argsAndEnv(agent.Request{
		SessionID: "ses_123",
		Prompt:    "--prompt com hifen",
	}, 2)
	if err != nil {
		t.Fatalf("argsAndEnv v2 falhou: %v", err)
	}

	wantArgs := []string{
		"run", "--format", "json",
		"--standalone", "--archived",
		"--session", "ses_123",
		"--model", "opencode/deepseek-v4.1-flash-free#high",
		"--", "--prompt com hifen",
	}
	if !slices.Equal(args, wantArgs) {
		t.Fatalf("args v2:\nobtido: %q\nquero:  %q", args, wantArgs)
	}
	if slices.Contains(args, "--variant") {
		t.Fatalf("v2 não deve passar --variant: %q", args)
	}
	if len(env) != 1 || !strings.HasPrefix(env[0], "OPENCODE_CONFIG_CONTENT=") {
		t.Fatalf("esperava OPENCODE_CONFIG_CONTENT, obtive %q", env)
	}
	rawCfg := strings.TrimPrefix(env[0], "OPENCODE_CONFIG_CONTENT=")
	if !strings.HasPrefix(rawCfg, `{"permission":{"bash":{"*":"ask"`) {
		t.Fatalf("regra '*' deve vir primeiro (last-match-wins): %s", rawCfg)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(rawCfg), &parsed); err != nil {
		t.Fatalf("JSON inválido em OPENCODE_CONFIG_CONTENT: %v (%s)", err, rawCfg)
	}
	if !strings.Contains(rawCfg, `"go test":"allow"`) || !strings.Contains(rawCfg, `"go test *":"allow"`) {
		t.Fatalf("regras de go test ausentes: %s", rawCfg)
	}
}

func TestArgsAndEnvV1(t *testing.T) {
	a := New(Config{
		Model:      "anthropic/claude-sonnet-4",
		Effort:     "medium",
		AllowRules: []string{"go test"},
		Archived:   true,
	})

	args, env, err := a.argsAndEnv(agent.Request{
		SessionID: "ses_v1",
		Prompt:    "olá",
	}, 1)
	if err != nil {
		t.Fatalf("argsAndEnv v1 falhou: %v", err)
	}

	wantArgs := []string{
		"run", "--format", "json",
		"--session", "ses_v1",
		"--model", "anthropic/claude-sonnet-4",
		"--variant", "medium",
		"--", "olá",
	}
	if !slices.Equal(args, wantArgs) {
		t.Fatalf("args v1:\nobtido: %q\nquero:  %q", args, wantArgs)
	}
	if slices.Contains(args, "--standalone") || slices.Contains(args, "--archived") {
		t.Fatalf("v1 não suporta --standalone/--archived: %q", args)
	}
	if len(env) != 1 || !strings.HasPrefix(env[0], "OPENCODE_CONFIG_CONTENT=") {
		t.Fatalf("esperava OPENCODE_CONFIG_CONTENT no v1, obtive %q", env)
	}
}

func TestArgsAndEnvSkipPermissionsAndPlan(t *testing.T) {
	v2Skip := New(Config{SkipPermissions: true})
	args, env, err := v2Skip.argsAndEnv(agent.Request{Prompt: "oi"}, 2)
	if err != nil {
		t.Fatalf("v2 skip: %v", err)
	}
	if !slices.Contains(args, "--auto") {
		t.Fatalf("v2 skip deve passar --auto: %q", args)
	}
	if len(env) != 0 {
		t.Fatalf("v2 skip não deve restringir via OPENCODE_CONFIG_CONTENT: %q", env)
	}

	v1Skip := New(Config{SkipPermissions: true})
	args, env, err = v1Skip.argsAndEnv(agent.Request{Prompt: "oi"}, 1)
	if err != nil {
		t.Fatalf("v1 skip: %v", err)
	}
	if slices.Contains(args, "--auto") {
		t.Fatalf("v1 skip usa OPENCODE_CONFIG_CONTENT allow, não --auto: %q", args)
	}
	if len(env) != 1 || !strings.Contains(env[0], `"*":"allow"`) {
		t.Fatalf("v1 skip deve liberar via OPENCODE_CONFIG_CONTENT: %q", env)
	}

	plan := New(Config{Mode: "plan", AllowRules: []string{"pwd"}})
	args, env, err = plan.argsAndEnv(agent.Request{Prompt: "analise"}, 2)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if !slices.Contains(args, "--agent") || !slices.Contains(args, "plan") {
		t.Fatalf("modo plan deve passar --agent plan: %q", args)
	}
	if len(env) != 1 || !strings.Contains(env[0], `"edit":"deny"`) {
		t.Fatalf("modo plan deve negar edit/write: %q", env)
	}
}

func TestInvalidModeReturnsModeError(t *testing.T) {
	a := New(Config{Mode: "invalido"})
	_, _, err := a.argsAndEnv(agent.Request{Prompt: "oi"}, 2)
	var me *ModeError
	if !errors.As(err, &me) || !me.Permanent() {
		t.Fatalf("esperava *ModeError permanente, obtive %v", err)
	}
}

func TestAutoDetectMajorVersionCached(t *testing.T) {
	r := &fakeRunner{version: "1.3.12\n", stdout: fixture(t, "stream_v1_ok.ndjson")}
	a := New(Config{Runner: r})

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
	if err != nil {
		t.Fatalf("Send 1: %v", err)
	}
	collectEvents(t, ch)

	// Primeira chamada roda --version + run; segunda só roda run (versão em cache).
	if r.callCount() != 2 {
		t.Fatalf("esperava 2 chamadas (--version + run), obtive %d", r.callCount())
	}
	if slices.Contains(r.lastCall().args, "--standalone") {
		t.Fatalf("v1 detectado não deve usar --standalone: %q", r.lastCall().args)
	}

	ch2, err := a.Send(context.Background(), agent.Request{Prompt: "oi 2"})
	if err != nil {
		t.Fatalf("Send 2: %v", err)
	}
	collectEvents(t, ch2)
	if r.callCount() != 3 {
		t.Fatalf("versão deveria estar em cache (3 chamadas totais), obtive %d", r.callCount())
	}
}
