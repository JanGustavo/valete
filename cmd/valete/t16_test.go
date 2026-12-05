package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jangustavo/valete/internal/state"
)

func TestNoDiffFlagOnRunAndResume(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git não disponível")
	}
	dir := t.TempDir()
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "Test"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	file := filepath.Join(dir, "app.go")
	if err := os.WriteFile(file, []byte("package main\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	for _, args := range [][]string{{"add", "app.go"}, {"commit", "-m", "init"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.WriteFile(file, []byte("package main\nvar x = 1\n"), 0o644); err != nil {
		t.Fatalf("WriteFile mod: %v", err)
	}

	out, errOut, err := execute(t, dir, "run", "--goal", "sem diff", "--no-diff")
	if err != nil {
		t.Fatalf("run --no-diff: %v\nstdout: %s\nstderr: %s", err, out, errOut)
	}
	tasks, err := state.NewFileStore(dir).List(context.Background())
	if err != nil || len(tasks) != 1 {
		t.Fatalf("tasks = %+v, err=%v", tasks, err)
	}
	brief, err := os.ReadFile(filepath.Join(dir, ".valete", "tasks", tasks[0].ID, "brief.md"))
	if err != nil {
		t.Fatalf("ReadFile brief: %v", err)
	}
	if strings.Contains(string(brief), "Mudanças detectadas") || strings.Contains(string(brief), "var x = 1") {
		t.Fatalf("brief com --no-diff ainda trouxe diff:\n%s", brief)
	}

	// Resume com --no-diff e --allow também funciona e não inclui diff.
	failed := tasks[0]
	failed.Status = state.StatusFailed
	if err := state.NewFileStore(dir).Save(context.Background(), failed); err != nil {
		t.Fatalf("Save: %v", err)
	}
	out, errOut, err = execute(t, dir, "resume", failed.ID, "--no-diff", "--allow", "go mod tidy")
	if err != nil {
		t.Fatalf("resume --no-diff --allow: %v\nstdout: %s\nstderr: %s", err, out, errOut)
	}
	brief, err = os.ReadFile(filepath.Join(dir, ".valete", "tasks", failed.ID, "brief.md"))
	if err != nil {
		t.Fatalf("ReadFile brief resume: %v", err)
	}
	if strings.Contains(string(brief), "Mudanças detectadas") {
		t.Fatalf("brief do resume com --no-diff trouxe diff:\n%s", brief)
	}
}
