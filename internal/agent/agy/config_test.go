package agy

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.Bin != "agy" {
		t.Fatalf("Bin = %q, quer %q", cfg.Bin, "agy")
	}
	if !cfg.Sandbox {
		t.Fatal("Sandbox deveria vir ligado por padrão")
	}
	if cfg.Mode != "accept-edits" {
		t.Fatalf("Mode = %q, quer %q", cfg.Mode, "accept-edits")
	}
	if cfg.PrintTimeout != 15*time.Minute {
		t.Fatalf("PrintTimeout = %s, quer 15m", cfg.PrintTimeout)
	}
}

func TestNewDefaults(t *testing.T) {
	a := New(Config{Model: "gemini-4-hydrogen-low"})

	if a.bin != "agy" {
		t.Fatalf("bin = %q, quer %q", a.bin, "agy")
	}
	if a.mode != "accept-edits" {
		t.Fatalf("mode = %q, quer %q", a.mode, "accept-edits")
	}
	if a.printTimeout != 15*time.Minute {
		t.Fatalf("printTimeout = %s, quer 15m", a.printTimeout)
	}
	if a.model != "gemini-4-hydrogen-low" {
		t.Fatalf("model = %q", a.model)
	}
	if _, ok := a.runner.(ExecRunner); !ok {
		t.Fatalf("runner = %T, quer ExecRunner", a.runner)
	}
	if a.runner.(ExecRunner).Bin != "agy" {
		t.Fatalf("bin do runner = %q, quer %q", a.runner.(ExecRunner).Bin, "agy")
	}
}

func TestNewKeepsConfigValues(t *testing.T) {
	a := New(Config{
		Bin:          "/opt/agy",
		Model:        "m",
		Effort:       "low",
		Sandbox:      true,
		Mode:         "plan",
		PrintTimeout: 5 * time.Minute,
		WorkDir:      "/proj",
	})

	if a.bin != "/opt/agy" || a.mode != "plan" || a.printTimeout != 5*time.Minute {
		t.Fatalf("config não preservada: bin=%q mode=%q timeout=%s", a.bin, a.mode, a.printTimeout)
	}
	if !a.sandbox || a.workDir != "/proj" {
		t.Fatalf("sandbox/workDir não preservados: %v/%q", a.sandbox, a.workDir)
	}
	if a.runner.(ExecRunner).Bin != "/opt/agy" {
		t.Fatalf("runner deveria usar o Bin da config")
	}
}

func TestSendUsesSafeFlags(t *testing.T) {
	a := New(Config{
		Model:        "gemini-4-hydrogen-low",
		Effort:       "low",
		Sandbox:      true,
		Mode:         "accept-edits",
		PrintTimeout: 15 * time.Minute,
		WorkDir:      "/proj",
	})
	runner := streamRunner(t, "stream_ok.ndjson")
	a.runner = runner

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	collect(t, ch)

	for _, arg := range runner.args {
		if arg == "--dangerously-skip-permissions" {
			t.Fatalf("args contêm flag proibida: %#v", runner.args)
		}
	}
	if !contains(runner.args, "--sandbox") {
		t.Fatalf("args sem --sandbox: %#v", runner.args)
	}
	for _, pair := range [][2]string{
		{"--model", "gemini-4-hydrogen-low"},
		{"--effort", "low"},
		{"--mode", "accept-edits"},
		{"--print-timeout", "15m"},
	} {
		if !containsPair(runner.args, pair[0], pair[1]) {
			t.Fatalf("args sem %s %s: %#v", pair[0], pair[1], runner.args)
		}
	}
	if runner.dir != "/proj" {
		t.Fatalf("workDir = %q, quer %q", runner.dir, "/proj")
	}
}

func TestNewWithoutSandbox(t *testing.T) {
	a := New(Config{Model: "m"})
	runner := streamRunner(t, "stream_ok.ndjson")
	a.runner = runner

	ch, err := a.Send(context.Background(), agent.Request{Prompt: "oi"})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	collect(t, ch)

	if contains(runner.args, "--sandbox") {
		t.Fatalf("args com --sandbox desligado: %#v", runner.args)
	}
	if !containsPair(runner.args, "--mode", "accept-edits") {
		t.Fatalf("args sem o mode padrão: %#v", runner.args)
	}
	if !strings.Contains(strings.Join(runner.args, " "), "--print-timeout 15m") {
		t.Fatalf("args sem o timeout padrão: %#v", runner.args)
	}
}

func TestDefaultAllowRulesT16(t *testing.T) {
	rules := DefaultAllowRules()
	has := make(map[string]bool, len(rules))
	for _, r := range rules {
		has[r] = true
	}

	want := []string{
		"go build", "go test", "go vet", "go run", "go fmt", "gofmt",
		"go version", "go env", "go list", "go mod init",
		"mkdir", "pwd", "ls", "cat", "find",
		"git status", "git diff",
	}
	for _, rule := range want {
		if !has[rule] {
			t.Errorf("DefaultAllowRules sem %q", rule)
		}
	}
	for _, networkRule := range []string{"go get", "go mod tidy", "go install", "go"} {
		if has[networkRule] {
			t.Errorf("DefaultAllowRules não deve liberar %q por padrão", networkRule)
		}
	}
}
