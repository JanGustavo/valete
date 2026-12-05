package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/state"
	"github.com/jangustavo/valete/internal/tui"
)

type fakeInspector struct {
	models    []agy.ModelInfo
	modelsErr error
	info      agent.Info
	infoErr   error
}

func (f *fakeInspector) ListModels(context.Context) ([]agy.ModelInfo, error) {
	return f.models, f.modelsErr
}

func (f *fakeInspector) Info(context.Context) (agent.Info, error) {
	return f.info, f.infoErr
}

type fakeCLICopier struct {
	text   string
	method string
	err    error
}

func (f *fakeCLICopier) Copy(_ context.Context, text string) (string, error) {
	f.text = text
	return f.method, f.err
}

func executeWithDeps(t *testing.T, dir string, deps cliDeps, args ...string) (string, string, error) {
	t.Helper()
	root := newRootCmdWithDeps(dir, deps)
	var out, errOut bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), errOut.String(), err
}

func TestModelsCommandTextAndJSON(t *testing.T) {
	insp := &fakeInspector{
		models: []agy.ModelInfo{
			{ID: "gemini-4-hydrogen-low", Name: "Gemini 4 Hydrogen (Low)"},
			{ID: "claude-sonnet-5-5-high", Name: "Claude Sonnet 5.5 (High)"},
		},
		info: agent.Info{
			Quota: []agent.QuotaLine{
				{Group: "Gemini Models", Window: "5h", RemainingPct: 85},
				{Group: "Gemini Models", Window: "weekly", RemainingPct: 90},
				{Group: "Claude and GPT models", Window: "5h", RemainingPct: 50},
			},
		},
	}
	deps := cliDeps{newInspector: func(string) agyInspector { return insp }}

	out, _, err := executeWithDeps(t, t.TempDir(), deps, "models")
	if err != nil {
		t.Fatalf("models: %v", err)
	}
	for _, want := range []string{"gemini-4-hydrogen-low", "Gemini Models", "85%", "90%", "claude-sonnet-5-5-high", "50%"} {
		if !strings.Contains(out, want) {
			t.Fatalf("models sem %q:\n%s", want, out)
		}
	}

	out, _, err = executeWithDeps(t, t.TempDir(), deps, "models", "--json")
	if err != nil {
		t.Fatalf("models --json: %v", err)
	}
	var decoded []modelEntry
	if err := json.Unmarshal([]byte(out), &decoded); err != nil {
		t.Fatalf("decodificar JSON: %v\n%s", err, out)
	}
	if len(decoded) != 2 || decoded[0].FiveHour == nil || *decoded[0].FiveHour != 85 {
		t.Fatalf("decoded = %+v", decoded)
	}
}

func TestValidateAndResolveModel(t *testing.T) {
	insp := &fakeInspector{
		models: []agy.ModelInfo{
			{ID: "claude-sonnet-5-5-high"},
			{ID: "gemini-4-hydrogen-low"},
		},
		info: agent.Info{
			Quota: []agent.QuotaLine{
				{Group: "Claude and GPT models", Window: "5h", RemainingPct: 0},
				{Group: "Gemini Models", Window: "5h", RemainingPct: 10},
			},
		},
	}

	// Modelo inexistente retorna erro de uso.
	var errOut bytes.Buffer
	_, err := validateAndResolveModel(context.Background(), insp, "dev", "nao-existe", "", 15, false, &errOut)
	if err == nil || exitCodeFor(err) != exitUsage {
		t.Fatalf("err = %v (code %d), quer exitUsage", err, exitCodeFor(err))
	}

	// Cota 0% troca para fallback_model com aviso.
	errOut.Reset()
	got, err := validateAndResolveModel(context.Background(), insp, "qa", "claude-sonnet-5-5-high", "gemini-4-hydrogen-low", 15, false, &errOut)
	if err != nil {
		t.Fatalf("validateAndResolveModel fallback: %v", err)
	}
	if got != "gemini-4-hydrogen-low" {
		t.Fatalf("modelo resolvido = %q, quer gemini-4-hydrogen-low", got)
	}
	if !strings.Contains(errOut.String(), "fallback_model") {
		t.Fatalf("aviso sem menção ao fallback: %q", errOut.String())
	}

	// Cota baixa (10% <= 15%) emite aviso.
	errOut.Reset()
	got, err = validateAndResolveModel(context.Background(), insp, "dev", "gemini-4-hydrogen-low", "", 15, false, &errOut)
	if err != nil || got != "gemini-4-hydrogen-low" {
		t.Fatalf("got=%q, err=%v", got, err)
	}
	if !strings.Contains(errOut.String(), "cota baixa") {
		t.Fatalf("aviso de cota baixa ausente: %q", errOut.String())
	}
}

func TestDoctorCommandOKAndFailure(t *testing.T) {
	dir := t.TempDir()
	insp := &fakeInspector{
		models: []agy.ModelInfo{{ID: "gemini-4-hydrogen-low", Name: "Gemini 4 Hydrogen (Low)"}},
		info:   agent.Info{Quota: []agent.QuotaLine{{Group: "Gemini Models", Window: "5h", RemainingPct: 95}}},
	}
	okDeps := cliDeps{
		newInspector:   func(string) agyInspector { return insp },
		clipboardTools: func() []string { return []string{"wl-copy"} },
		lookPath:       func(name string) (string, error) { return "/usr/bin/" + name, nil },
		runCmd: func(_ context.Context, _ string, name string, args ...string) (string, string, error) {
			if name == "agy" && len(args) > 0 && args[0] == "--version" {
				return "1.5.25\n", "", nil
			}
			if name == "agy" {
				return "Permission rules:\nglobal allow command(git status)\n", "", nil
			}
			return "true\n", "", nil
		},
	}

	out, _, err := executeWithDeps(t, dir, okDeps, "doctor", "--json")
	if err != nil {
		t.Fatalf("doctor ok: %v\n%s", err, out)
	}
	var report doctorReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("json: %v", err)
	}
	if !report.OK {
		t.Fatalf("report.OK = false: %+v", report)
	}

	// Sem agy no PATH deve falhar com código 3 (exitAgentUnavailable).
	failDeps := okDeps
	failDeps.lookPath = func(string) (string, error) { return "", errors.New("not found") }
	outFail, _, err := executeWithDeps(t, dir, failDeps, "doctor", "--json")
	if err == nil || exitCodeFor(err) != exitAgentUnavailable {
		t.Fatalf("err = %v (code %d), quer exitAgentUnavailable", err, exitCodeFor(err))
	}
	var failReport doctorReport
	if err := json.Unmarshal([]byte(outFail), &failReport); err != nil {
		t.Fatalf("json fail: %v", err)
	}
	foundCopilot := false
	for _, c := range failReport.Checks {
		if c.Name == "copilot" && c.Status == "ok" {
			foundCopilot = true
		}
	}
	if !foundCopilot {
		t.Fatalf("doctor sem copilot deveria reportar ok opcional: %+v", failReport.Checks)
	}

	// Shim copilot-shim deve virar warn sem falhar doctor.OK.
	shimDir := t.TempDir()
	shimPath := filepath.Join(shimDir, "copilot")
	if err := os.Symlink("/usr/share/code/bin/copilot-shim/copilot", shimPath); err == nil {
		shimDeps := okDeps
		shimDeps.lookPath = func(name string) (string, error) {
			if name == "copilot" {
				return shimPath, nil
			}
			return "/usr/bin/" + name, nil
		}
		shimOut, _, err := executeWithDeps(t, dir, shimDeps, "doctor", "--json")
		if err != nil {
			t.Fatalf("doctor com copilot-shim não deveria falhar: %v", err)
		}
		var shimRep doctorReport
		_ = json.Unmarshal([]byte(shimOut), &shimRep)
		var copilotCheck doctorCheck
		for _, c := range shimRep.Checks {
			if c.Name == "copilot" {
				copilotCheck = c
			}
		}
		if copilotCheck.Status != "warn" || !strings.Contains(copilotCheck.Detail, "copilot-shim") {
			t.Fatalf("check copilot = %+v, quer warn com copilot-shim", copilotCheck)
		}
	}
}

func TestLogsCommandListLastTailAndSecurity(t *testing.T) {
	dir := t.TempDir()
	logDir := filepath.Join(dir, ".valete", "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	oldPath := filepath.Join(logDir, "dev-20261205T100000-001.log")
	newPath := filepath.Join(logDir, "qa-20261205T100100-002.log")
	if err := os.WriteFile(oldPath, []byte("linha1\n"), 0o644); err != nil {
		t.Fatalf("WriteFile old: %v", err)
	}
	if err := os.WriteFile(newPath, []byte("a\nb\nc\n"), 0o644); err != nil {
		t.Fatalf("WriteFile new: %v", err)
	}
	past := time.Now().Add(-time.Minute)
	_ = os.Chtimes(oldPath, past, past)

	out, _, err := execute(t, dir, "logs")
	if err != nil {
		t.Fatalf("logs: %v", err)
	}
	if !strings.Contains(out, "qa-20261205T100100-002.log") || !strings.Contains(out, "dev-20261205T100000-001.log") {
		t.Fatalf("listagem inesperada:\n%s", out)
	}

	out, _, err = execute(t, dir, "logs", "--last", "--tail", "2")
	if err != nil {
		t.Fatalf("logs --last: %v", err)
	}
	if out != "b\nc\n" {
		t.Fatalf("tail = %q, quer %q", out, "b\\nc\\n")
	}

	// Path traversal deve falhar com código de uso.
	_, _, err = execute(t, dir, "logs", "../state.json")
	if err == nil || exitCodeFor(err) != exitUsage {
		t.Fatalf("err = %v (code %d), quer exitUsage", err, exitCodeFor(err))
	}
}

func TestRunJSONAndCopyAndResume(t *testing.T) {
	dir := t.TempDir()
	cp := &fakeCLICopier{method: "wl-copy"}
	deps := cliDeps{
		newCopier: func() tui.Copier { return cp },
	}

	out, errOut, err := executeWithDeps(t, dir, deps, "run", "--goal", "fluxo json", "--json", "--copy")
	if err != nil {
		t.Fatalf("run --json --copy: %v\nstderr: %s", err, errOut)
	}
	if !strings.Contains(out, `"type":"summary"`) || !strings.Contains(out, `"status":"COMPLETED"`) {
		t.Fatalf("NDJSON inesperado:\n%s", out)
	}
	if !strings.Contains(cp.text, "status: passed") {
		t.Fatalf("clipboard não recebeu report.md: %q", cp.text)
	}

	// Status --json deve listar a tarefa criada.
	statusOut, _, err := execute(t, dir, "status", "--json")
	if err != nil {
		t.Fatalf("status --json: %v", err)
	}
	var tasks []state.Task
	if err := json.Unmarshal([]byte(statusOut), &tasks); err != nil || len(tasks) != 1 {
		t.Fatalf("status --json = %q, err=%v", statusOut, err)
	}

	// Grava tarefa falhada e testa `valete resume`.
	failed := state.Task{
		ID:       "task-falhou",
		Goal:     "retomar tarefa",
		Status:   state.StatusFailed,
		Attempts: 1,
		WorkDir:  dir,
		DevAgent: "fake",
		QAAgent:  "fake",
	}
	if err := state.NewFileStore(dir).Save(context.Background(), failed); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	resOut, resErr, err := executeWithDeps(t, dir, deps, "resume")
	if err != nil {
		t.Fatalf("resume: %v\nstderr: %s", err, resErr)
	}
	if !strings.Contains(resOut, "tarefa task-falhou: COMPLETED") {
		t.Fatalf("resume out = %q", resOut)
	}
}

func TestRunUsesConfigPreset(t *testing.T) {
	dir := t.TempDir()
	cfgDir := filepath.Join(dir, ".valete")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	cfgJSON := `{"presets":{"sim":{"dev":{"agent":"fake"},"qa":{"agent":"fake"}}}}`
	if err := os.WriteFile(filepath.Join(cfgDir, "config.json"), []byte(cfgJSON), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	out, _, err := execute(t, dir, "run", "--goal", "via preset", "--preset", "sim")
	if err != nil {
		t.Fatalf("run --preset: %v", err)
	}
	if !strings.Contains(out, "COMPLETED") {
		t.Fatalf("out = %q", out)
	}

	// Preset inexistente falha com exitUsage.
	_, _, err = execute(t, dir, "run", "--goal", "x", "--preset", "desconhecido")
	if err == nil || exitCodeFor(err) != exitUsage {
		t.Fatalf("err = %v (code %d), quer exitUsage", err, exitCodeFor(err))
	}
}

func TestExitCodeMapping(t *testing.T) {
	if got := exitCodeFor(nil); got != exitOK {
		t.Fatalf("nil -> %d", got)
	}
	if got := exitCodeFor(context.Canceled); got != exitInterrupted {
		t.Fatalf("Canceled -> %d", got)
	}
	if got := exitCodeFor(agy.ErrBinaryNotFound); got != exitAgentUnavailable {
		t.Fatalf("ErrBinaryNotFound -> %d", got)
	}
	if got := exitCodeFor(agy.ErrPermissionDenied); got != exitAgentUnavailable {
		t.Fatalf("ErrPermissionDenied -> %d", got)
	}
	if got := exitCodeFor(errors.New("falha qualquer")); got != exitFailed {
		t.Fatalf("generic -> %d", got)
	}
}
