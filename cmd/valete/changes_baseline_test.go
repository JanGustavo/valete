package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// O que já estava pendente antes da tarefa (dist/, binários soltos) não
// aparece nas mudanças, a não ser que a tarefa mexa de novo.
func TestChangesHidePendingFilesFromBeforeTheTask(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init")
	run("config", "user.email", "dev@example.com")
	run("config", "user.name", "Dev")
	write("main.go", "package main\n")
	write("leia.md", "v1\n")
	run("add", ".")
	run("commit", "-m", "init")

	// Antes da tarefa: binário solto e leia.md já modificado.
	write("dist/valete_v1", "binario")
	write("leia.md", "v2\n")
	ctx := context.Background()
	r := gitChangesReader{workDir: dir, baseline: snapshotChanges(ctx, dir)}

	got, err := r.ReadChanges(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "A tarefa não alterou arquivos do projeto.") || strings.Contains(got, "dist/") || !strings.Contains(got, "2 arquivo(s) já pendente(s)") {
		t.Fatalf("sem mudanças da tarefa:\n%s", got)
	}

	// A tarefa cria nomes.md e mexe de novo em leia.md.
	write("nomes.md", "Prumo\n")
	write("leia.md", "v3\n")
	got, _ = r.ReadChanges(ctx)
	for _, want := range []string{"?? nomes.md", " M leia.md", "+v3", "1 arquivo(s) já pendente(s)"} {
		if !strings.Contains(got, want) {
			t.Fatalf("mudanças sem %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "dist/") {
		t.Fatalf("dist/ intocado apareceu:\n%s", got)
	}
}
