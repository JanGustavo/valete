package claude

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"
)

func TestExecRunner(t *testing.T) {
	r := ExecRunner{Bin: "sh"}

	stdout, wait, err := r.Start(
		context.Background(),
		[]string{"-c", `printf saida; printf "erro no stderr" >&2; exit 3`},
		t.TempDir(),
	)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	raw, err := io.ReadAll(stdout)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	stdout.Close()

	code, stderr, err := wait()
	if err != nil {
		t.Fatalf("wait: %v", err)
	}
	if code != 3 {
		t.Fatalf("exit code = %d, quer 3", code)
	}
	if string(raw) != "saida" {
		t.Fatalf("stdout = %q, quer %q", raw, "saida")
	}
	if !strings.Contains(stderr, "erro no stderr") {
		t.Fatalf("stderr = %q, quer conter %q", stderr, "erro no stderr")
	}
}

func TestExecRunnerCancelsProcess(t *testing.T) {
	r := ExecRunner{Bin: "sh"}
	ctx, cancel := context.WithCancel(context.Background())

	stdout, wait, err := r.Start(ctx, []string{"-c", "sleep 5"}, t.TempDir())
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	cancel()
	started := time.Now()
	_, _, _ = wait()
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("wait levou %s após cancelar, quer encerrar rápido", elapsed)
	}
	io.Copy(io.Discard, stdout)
	stdout.Close()
}

func TestExecRunnerKillsSubprocessGroup(t *testing.T) {
	r := ExecRunner{Bin: "sh"}
	ctx, cancel := context.WithCancel(context.Background())

	// Filho inicia um sub-processo que mantém stdout herdado se não for morto.
	stdout, wait, err := r.Start(ctx, []string{"-c", "sleep 5 & wait"}, t.TempDir())
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	cancel()
	started := time.Now()
	_, _, _ = wait()
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("wait levou %s (possível processo órfão)", elapsed)
	}
	io.Copy(io.Discard, stdout)
	stdout.Close()
}
