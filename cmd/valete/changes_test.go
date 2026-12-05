package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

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
