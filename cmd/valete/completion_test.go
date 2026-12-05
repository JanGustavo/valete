package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/state"
)

func TestShellCompletionCommandsFlagsAndDynamicValues(t *testing.T) {
	dir := t.TempDir()
	cfgDir := filepath.Join(dir, ".valete")
	if err := os.MkdirAll(filepath.Join(cfgDir, "logs"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(`{"presets":{"rapido":{}}}`), 0o644); err != nil {
		t.Fatalf("WriteFile config: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "logs", "dev-001.log"), []byte("x\n"), 0o644); err != nil {
		t.Fatalf("WriteFile log: %v", err)
	}
	store := state.NewFileStore(dir)
	_ = store.Save(context.Background(), state.Task{ID: "t-falhou", Goal: "corrigir", Status: state.StatusFailed})
	_ = store.Save(context.Background(), state.Task{ID: "t-ok", Goal: "pronta", Status: state.StatusCompleted})

	deps := cliDeps{
		newInspector: func(string) agyInspector {
			return &fakeInspector{models: []agy.ModelInfo{{ID: "gemini-4-hydrogen-low", Name: "Gemini 4 Hydrogen (Low)"}}}
		},
	}

	// Subcomandos no nível raiz.
	out, _, err := executeWithDeps(t, dir, deps, "__complete", "")
	if err != nil {
		t.Fatalf("__complete root: %v", err)
	}
	for _, want := range []string{"run", "resume", "configure", "profile", "doctor", "first-use", "models", "logs", "status"} {
		if !strings.Contains(out, want) {
			t.Fatalf("__complete root sem %q:\n%s", want, out)
		}
	}

	// Flags de run.
	out, _, err = executeWithDeps(t, dir, deps, "__complete", "run", "--")
	if err != nil {
		t.Fatalf("__complete run --: %v", err)
	}
	for _, want := range []string{"--goal", "--dev-model", "--tui", "--no-diff", "--allow"} {
		if !strings.Contains(out, want) {
			t.Fatalf("__complete run -- sem %q:\n%s", want, out)
		}
	}

	// Valores de --dev-model, --dev-effort e --preset.
	out, _, err = executeWithDeps(t, dir, deps, "__complete", "run", "--dev-model", "gem")
	if err != nil || !strings.Contains(out, "gemini-4-hydrogen-low") {
		t.Fatalf("__complete --dev-model = %q, err=%v", out, err)
	}
	out, _, err = executeWithDeps(t, dir, deps, "__complete", "run", "--dev-effort", "")
	if err != nil || !strings.Contains(out, "high") {
		t.Fatalf("__complete --dev-effort = %q, err=%v", out, err)
	}
	out, _, err = executeWithDeps(t, dir, deps, "__complete", "run", "--preset", "")
	if err != nil || !strings.Contains(out, "rapido") {
		t.Fatalf("__complete --preset = %q, err=%v", out, err)
	}

	// Resume completa apenas tarefas não concluídas.
	out, _, err = executeWithDeps(t, dir, deps, "__complete", "resume", "")
	if err != nil || !strings.Contains(out, "t-falhou") || strings.Contains(out, "t-ok") {
		t.Fatalf("__complete resume = %q, err=%v", out, err)
	}

	// Logs completa arquivos de log.
	out, _, err = executeWithDeps(t, dir, deps, "__complete", "logs", "")
	if err != nil || !strings.Contains(out, "dev-001.log") {
		t.Fatalf("__complete logs = %q, err=%v", out, err)
	}

	// Script bash completion gera função válida.
	var bashBuf bytes.Buffer
	root := newRootCmdWithDeps(dir, deps)
	if err := root.GenBashCompletionV2(&bashBuf, true); err != nil {
		t.Fatalf("GenBashCompletionV2: %v", err)
	}
	if !strings.Contains(bashBuf.String(), "__start_valete") {
		t.Fatalf("completion bash sem __start_valete")
	}
}
