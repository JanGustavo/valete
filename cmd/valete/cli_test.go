package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/state"
)

func execute(t *testing.T, dir string, args ...string) (string, string, error) {
	t.Helper()
	root := newRootCmd(dir)
	var out, errOut bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), errOut.String(), err
}

func TestRunWithFake(t *testing.T) {
	dir := t.TempDir()

	out, errOut, err := execute(t, dir, "run", "--goal", "criar parser")
	if err != nil {
		t.Fatalf("run: %v\nstdout: %s\nstderr: %s", err, out, errOut)
	}
	if !strings.Contains(out, "estado: COMPLETED") {
		t.Fatalf("stdout sem estado final COMPLETED: %q", out)
	}
	if !strings.Contains(out, "tentativa 1") {
		t.Fatalf("stdout sem tentativa: %q", out)
	}
	if !strings.Contains(out, "[dev] implementação simulada") {
		t.Fatalf("stdout sem texto do dev: %q", out)
	}

	tasks, err := state.NewFileStore(dir).List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("tarefas = %d, quer 1", len(tasks))
	}
	task := tasks[0]
	if task.Status != state.StatusCompleted {
		t.Fatalf("status = %q, quer %q", task.Status, state.StatusCompleted)
	}
	if task.Attempts != 1 {
		t.Fatalf("tentativas = %d, quer 1", task.Attempts)
	}

	taskDir := filepath.Join(dir, ".valete", "tasks", task.ID)
	for _, name := range []string{"brief.md", "report.md"} {
		if _, err := os.Stat(filepath.Join(taskDir, name)); err != nil {
			t.Fatalf("%s ausente: %v", name, err)
		}
	}
}

func TestRunWithoutGoal(t *testing.T) {
	if _, _, err := execute(t, t.TempDir(), "run"); err == nil {
		t.Fatal("run sem --goal: erro esperado")
	}
}

func TestStatus(t *testing.T) {
	dir := t.TempDir()
	store := state.NewFileStore(dir)
	tasks := []state.Task{
		{ID: "t1", Goal: "criar parser", Status: state.StatusCompleted, Attempts: 1, UpdatedAt: time.Now()},
		{ID: "t2", Goal: "ajustar testes", Status: state.StatusFailed, Attempts: 3, UpdatedAt: time.Now()},
	}
	for _, task := range tasks {
		if err := store.Save(context.Background(), task); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}

	out, _, err := execute(t, dir, "status")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	for _, want := range []string{"ID", "STATUS", "t1", "COMPLETED", "criar parser", "t2", "FAILED"} {
		if !strings.Contains(out, want) {
			t.Fatalf("stdout sem %q: %q", want, out)
		}
	}
}

func TestStatusEmpty(t *testing.T) {
	out, _, err := execute(t, t.TempDir(), "status")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if !strings.Contains(out, "nenhuma tarefa registrada") {
		t.Fatalf("stdout = %q", out)
	}
}

func TestRunWithWorkdir(t *testing.T) {
	dir := t.TempDir()
	workDir := t.TempDir()

	out, errOut, err := execute(t, dir, "run", "--goal", "criar parser", "--workdir", workDir)
	if err != nil {
		t.Fatalf("run: %v\nstdout: %s\nstderr: %s", err, out, errOut)
	}
	if !strings.Contains(out, "estado: COMPLETED") {
		t.Fatalf("stdout sem estado final COMPLETED: %q", out)
	}

	tasks, err := state.NewFileStore(dir).List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("tarefas = %d, quer 1", len(tasks))
	}

	taskDir := filepath.Join(workDir, ".valete", "tasks", tasks[0].ID)
	for _, name := range []string{"brief.md", "report.md"} {
		if _, err := os.Stat(filepath.Join(taskDir, name)); err != nil {
			t.Fatalf("%s ausente em workdir: %v", name, err)
		}
	}
}

func TestRunAgyRequiresModel(t *testing.T) {
	tests := map[string][]string{
		"--dev-model": {"run", "--goal", "x", "--dev", "agy"},
		"--qa-model":  {"run", "--goal", "x", "--qa", "agy"},
	}
	for flag, args := range tests {
		t.Run(flag, func(t *testing.T) {
			_, _, err := execute(t, t.TempDir(), args...)
			if err == nil || !strings.Contains(err.Error(), flag) {
				t.Fatalf("err = %v, quer erro mencionando %s", err, flag)
			}
		})
	}
}

func TestRunUnknownAgent(t *testing.T) {
	_, _, err := execute(t, t.TempDir(), "run", "--goal", "x", "--dev", "inexistente")
	if err == nil || !strings.Contains(err.Error(), "não registrado") {
		t.Fatalf("err = %v, quer agente não registrado", err)
	}
}

func TestBuildRegistryHasFakeAgyAndClaude(t *testing.T) {
	reg, err := buildRegistry("gemini-4-hydrogen-low", t.TempDir(), "dev", t.TempDir(), nil, false)
	if err != nil {
		t.Fatalf("buildRegistry: %v", err)
	}

	for _, name := range []string{"fake", "agy", "claude"} {
		a, err := reg.New(name)
		if err != nil {
			t.Fatalf("New(%s): %v", name, err)
		}
		if a.Name() != name {
			t.Fatalf("Name(%s) = %q", name, a.Name())
		}
	}
}

func TestRunHasTimeoutFlag(t *testing.T) {
	cmd := newRunCmd(t.TempDir())
	flag := cmd.Flags().Lookup("timeout")
	if flag == nil {
		t.Fatal("flag --timeout ausente")
	}
	if flag.DefValue != "30m0s" {
		t.Fatalf("--timeout padrão = %q, quer %q", flag.DefValue, "30m0s")
	}
}

func TestResolveTimeout(t *testing.T) {
	agyMin := agy.DefaultConfig().PrintTimeout

	tests := map[string]struct {
		requested time.Duration
		usesAgy   bool
		want      time.Duration
		raised    bool
	}{
		"fake_preserva":    {requested: 5 * time.Minute, usesAgy: false, want: 5 * time.Minute},
		"agy_acima_do_min": {requested: 45 * time.Minute, usesAgy: true, want: 45 * time.Minute},
		"agy_no_minimo":    {requested: agyMin, usesAgy: true, want: agyMin},
		"agy_curto_sobe":   {requested: 5 * time.Minute, usesAgy: true, want: agyMin, raised: true},
		"agy_zero_sobe":    {requested: 0, usesAgy: true, want: agyMin, raised: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, raised := resolveTimeout(tc.requested, tc.usesAgy)
			if got != tc.want {
				t.Fatalf("resolveTimeout = %s, quer %s", got, tc.want)
			}
			if raised != tc.raised {
				t.Fatalf("raised = %v, quer %v", raised, tc.raised)
			}
		})
	}
}

func TestRunHasLogDirFlag(t *testing.T) {
	cmd := newRunCmd(t.TempDir())
	if cmd.Flags().Lookup("log-dir") == nil {
		t.Fatal("flag --log-dir ausente")
	}
}

func TestRunHasPermissionFlags(t *testing.T) {
	cmd := newRunCmd(t.TempDir())
	if cmd.Flags().Lookup("skip-permissions") == nil {
		t.Fatal("flag --skip-permissions ausente")
	}
	allow := cmd.Flags().Lookup("allow")
	if allow == nil {
		t.Fatal("flag --allow ausente")
	}
	if err := cmd.Flags().Set("allow", "go test"); err != nil {
		t.Fatalf("--allow: %v", err)
	}
	if err := cmd.Flags().Set("allow", "make"); err != nil {
		t.Fatalf("--allow repetido: %v", err)
	}
	values, err := cmd.Flags().GetStringArray("allow")
	if err != nil {
		t.Fatalf("GetStringArray: %v", err)
	}
	if len(values) != 2 || values[0] != "go test" || values[1] != "make" {
		t.Fatalf("--allow = %#v, quer [go test make]", values)
	}
}

func TestRunSkipPermissionsWarnsInRed(t *testing.T) {
	_, errOut, err := execute(t, t.TempDir(), "run", "--goal", "criar parser", "--skip-permissions")
	if err != nil {
		t.Fatalf("run: %v\nstderr: %s", err, errOut)
	}
	if !strings.Contains(errOut, "\x1b[31m") {
		t.Fatalf("aviso sem vermelho: %q", errOut)
	}
	if !strings.Contains(errOut, "--dangerously-skip-permissions") {
		t.Fatalf("aviso sem a flag perigosa: %q", errOut)
	}
}

func TestRunWithoutSkipPermissionsHasNoWarning(t *testing.T) {
	_, errOut, err := execute(t, t.TempDir(), "run", "--goal", "criar parser")
	if err != nil {
		t.Fatalf("run: %v\nstderr: %s", err, errOut)
	}
	if strings.Contains(errOut, "dangerously-skip-permissions") {
		t.Fatalf("aviso inesperado sem opt-in: %q", errOut)
	}
}

func TestVersionFlagAndCommand(t *testing.T) {
	out, _, err := execute(t, t.TempDir(), "--version")
	if err != nil {
		t.Fatalf("--version: %v", err)
	}
	if !strings.Contains(out, "valete version") {
		t.Fatalf("--version = %q", out)
	}

	out, _, err = execute(t, t.TempDir(), "version", "--json")
	if err != nil {
		t.Fatalf("version --json: %v", err)
	}
	for _, want := range []string{`"version"`, `"commit"`, `"date"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("version --json sem %q: %q", want, out)
		}
	}
}

func TestHelpOutputHasExamplesAndCleanFlags(t *testing.T) {
	out, _, err := execute(t, t.TempDir(), "--help")
	if err != nil {
		t.Fatalf("--help: %v", err)
	}
	for _, want := range []string{"brief.md", "report.md", "Exemplos:", "valete doctor", "Códigos de saída:"} {
		// Cobra imprime "Examples:" em inglês.
		if want == "Exemplos:" {
			want = "Examples:"
		}
		if !strings.Contains(out, want) {
			t.Fatalf("--help sem %q:\n%s", want, out)
		}
	}

	runHelp, _, err := execute(t, t.TempDir(), "run", "--help")
	if err != nil {
		t.Fatalf("run --help: %v", err)
	}
	if strings.Contains(runHelp, "--skip-model-check agy models") {
		t.Fatalf("placeholder inválido no run --help:\n%s", runHelp)
	}
}

func TestFirstUseCommandRenderedAndRaw(t *testing.T) {
	out, _, err := execute(t, t.TempDir(), "first-use", "--no-pager")
	if err != nil {
		t.Fatalf("first-use: %v", err)
	}
	for _, want := range []string{"Valete — Guia de Primeiro Uso", "valete doctor", "valete resume"} {
		if !strings.Contains(out, want) {
			t.Fatalf("first-use sem %q:\n%s", want, out)
		}
	}

	rawOut, _, err := execute(t, t.TempDir(), "first_use", "--raw")
	if err != nil {
		t.Fatalf("first_use --raw: %v", err)
	}
	if !strings.Contains(rawOut, "# Valete — Guia de Primeiro Uso") {
		t.Fatalf("first_use --raw inesperado:\n%s", rawOut)
	}
}
