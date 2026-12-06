package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/agent/fake"
	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/state"
)

func TestGitChangesReaderShowsModifiedAndNewFilesIgnoringValete(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init")
	run("config", "user.email", "dev@example.com")
	run("config", "user.name", "Dev")

	tracked := filepath.Join(dir, "main.go")
	if err := os.WriteFile(tracked, []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "main.go")
	run("commit", "-m", "init")

	// Modifica arquivo rastreado, cria arquivo novo e cria arquivo interno .valete/.
	if err := os.WriteFile(tracked, []byte("package main\n\nfunc main() { println(1) }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "soma.go"), []byte("package main\n\nfunc Soma(a, b int) int { return a + b }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".valete"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".valete", "state.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := (gitChangesReader{workDir: dir}).ReadChanges(context.Background())
	if err != nil {
		t.Fatalf("ReadChanges: %v", err)
	}
	for _, want := range []string{"== Arquivos ==", "M main.go", "?? soma.go", "== Diff ==", "+func main() { println(1) }", "+++ b/soma.go (novo)", "+ func Soma(a, b int) int"} {
		if !strings.Contains(got, want) {
			t.Fatalf("ReadChanges sem %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, ".valete") {
		t.Fatalf("ReadChanges não deveria listar .valete:\n%s", got)
	}
}

func TestTUITaskStarterStartsFollowUpCycle(t *testing.T) {
	dir := t.TempDir()
	h := handoff.New(dir)
	o := &orchestrator.Orchestrator{
		Dev:     fake.New(fake.Config{Replies: []fake.Reply{{Text: "ok"}}}),
		QA:      &fakeQA{Agent: fake.New(fake.Config{Replies: []fake.Reply{{Text: "ok"}}}), root: dir},
		Store:   state.NewFileStore(dir),
		Handoff: h,
	}
	starter := &tuiTaskStarter{o: o}
	ch, err := starter.Start(context.Background(), "próximo objetivo")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	var completed bool
	for ev := range ch {
		if ev.Kind == orchestrator.EventState && ev.Status == state.StatusCompleted {
			completed = true
		}
	}
	if !completed {
		t.Fatal("ciclo follow-up não atingiu COMPLETED")
	}
	starter.drainAll(nil)
}

type countingInspector struct {
	infoCalls   atomic.Int32
	modelsCalls atomic.Int32
	models      []agy.ModelInfo
	info        agent.Info
}

func (c *countingInspector) Info(_ context.Context) (agent.Info, error) {
	c.infoCalls.Add(1)
	return c.info, nil
}

func (c *countingInspector) ListModels(_ context.Context) ([]agy.ModelInfo, error) {
	c.modelsCalls.Add(1)
	return c.models, nil
}

func TestResolveRolesModelsAndQuotaQueriesOnceInParallel(t *testing.T) {
	insp := &countingInspector{
		models: []agy.ModelInfo{
			{ID: "gemini-4-hydrogen-medium"},
			{ID: "claude-sonnet-5-5-low"},
		},
		info: agent.Info{Quota: []agent.QuotaLine{{Group: "Gemini Models", Window: "5h", RemainingPct: 90}}},
	}
	dev := roleOptions{role: "dev", name: "agy", model: "gemini-4-hydrogen-medium"}
	qa := roleOptions{role: "qa", name: "agy", model: "claude-sonnet-5-5-low"}

	gotDev, gotQA, usageInfo, _, err := resolveRolesModelsAndQuota(context.Background(), insp, dev, qa, 15, false)
	if err != nil {
		t.Fatalf("resolveRolesModelsAndQuota: %v", err)
	}
	if insp.modelsCalls.Load() != 1 || insp.infoCalls.Load() != 1 {
		t.Fatalf("chamadas esperadas (1,1), obteve models=%d info=%d", insp.modelsCalls.Load(), insp.infoCalls.Load())
	}
	if gotDev.model != "gemini-4-hydrogen-medium" || gotQA.model != "claude-sonnet-5-5-low" || len(usageInfo.Quota) != 1 {
		t.Fatalf("resultado inesperado: dev=%+v qa=%+v quota=%+v", gotDev, gotQA, usageInfo.Quota)
	}
}

func TestTUISessionBootstrapperRunsFakeCycle(t *testing.T) {
	dir := t.TempDir()
	boot := &tuiSessionBootstrapper{
		opts: execOptions{
			cmdName: "run",
			dir:     dir,
			workDir: dir,
			goal:    "via bootstrap",
			noDiff:  true,
		},
		devRole: roleOptions{role: "dev", name: "fake", workDir: dir},
		qaRole:  roleOptions{role: "qa", name: "fake", workDir: dir},
		deps:    defaultDeps(),
		warnPct: 15,
	}
	res, err := boot.Bootstrap(context.Background())
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	if res.DevName != "fake" || res.QAName != "fake" || res.Events == nil || res.Starter == nil {
		t.Fatalf("resultado Bootstrap incompleto: %+v", res)
	}
	boot.drainAll()
}

// Fora de um repositório git (ex.: rodar o valete na home), a caixa de
// mudanças explica a situação em vez de exibir "exit status 128".
func TestGitChangesReaderOutsideRepoExplainsInsteadOfFailing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	got, err := gitChangesReader{workDir: dir}.ReadChanges(context.Background())
	if err != nil {
		t.Fatalf("ReadChanges fora de repo devolveu erro: %v", err)
	}
	if got != noRepoNotice || strings.Contains(got, "exit status") {
		t.Fatalf("texto = %q, quer o aviso amigável", got)
	}
}
