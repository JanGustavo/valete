package main

import (
	"context"
	"strings"
	"testing"

	"github.com/jangustavo/valete/internal/state"
)

func TestContextCommandsAndPersistentQACLI(t *testing.T) {
	dir := t.TempDir()

	// `valete context init` cria .valete/context.md; segunda chamada sem --force falha.
	out, _, err := execute(t, dir, "context", "init")
	if err != nil {
		t.Fatalf("context init: %v", err)
	}
	if !strings.Contains(out, "context.md") {
		t.Fatalf("out = %q", out)
	}
	_, _, err = execute(t, dir, "context", "init")
	if err == nil || exitCodeFor(err) != exitUsage {
		t.Fatalf("esperava exitUsage sem --force, got %v", err)
	}

	// `valete run` persiste sessão do QA e permite `context show` + `context reset-qa`.
	if _, _, err := execute(t, dir, "run", "--goal", "primeira entrega"); err != nil {
		t.Fatalf("run 1: %v", err)
	}
	store := state.NewFileStore(dir)
	sid, err := store.GetProjectQASession(context.Background(), "fake")
	if err != nil || sid == "" {
		t.Fatalf("ProjectQASession fake não salva após run: (%q, %v)", sid, err)
	}

	showOut, _, err := execute(t, dir, "context", "show")
	if err != nil {
		t.Fatalf("context show: %v", err)
	}
	if !strings.Contains(showOut, "Regras de Negócio") || !strings.Contains(showOut, "fake="+sid) {
		t.Fatalf("context show inesperado:\n%s", showOut)
	}

	// `--fresh-qa` ignora a sessão salva e gera nova execução limpa.
	if _, _, err := execute(t, dir, "run", "--fresh-qa", "--goal", "isolada"); err != nil {
		t.Fatalf("run --fresh-qa: %v", err)
	}

	if _, _, err := execute(t, dir, "context", "reset-qa", "--agent", "fake"); err != nil {
		t.Fatalf("context reset-qa: %v", err)
	}
	sidAfter, _ := store.GetProjectQASession(context.Background(), "fake")
	if sidAfter != "" {
		t.Fatalf("sessão deveria estar vazia após reset-qa, obteve %q", sidAfter)
	}
}
