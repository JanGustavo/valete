package opencode

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"
)

func TestExecRunnerWithRealCommandAndEnv(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh indisponível")
	}
	r := ExecRunner{Bin: sh}
	stdout, wait, err := r.Start(
		context.Background(),
		[]string{"-c", `printf "%s" "$VALETE_OC_TEST"`},
		t.TempDir(),
		[]string{"VALETE_OC_TEST=ok-env"},
	)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	raw, _ := io.ReadAll(stdout)
	_ = stdout.Close()
	code, stderr, waitErr := wait()
	if waitErr != nil || code != 0 || stderr != "" {
		t.Fatalf("wait falhou: code=%d stderr=%q err=%v", code, stderr, waitErr)
	}
	if string(raw) != "ok-env" {
		t.Fatalf("stdout = %q, quero ok-env", string(raw))
	}
}

func TestExecRunnerMissingBinary(t *testing.T) {
	r := ExecRunner{Bin: "opencode-binario-que-nao-existe-xyz"}
	_, _, err := r.Start(context.Background(), nil, "", nil)
	if !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("esperava exec.ErrNotFound, obtive %v", err)
	}
}

func TestMergeEnvReplacesKey(t *testing.T) {
	got := mergeEnv([]string{"A=1", "B=2"}, []string{"B=novo", "C=3"})
	joined := strings.Join(got, ",")
	if strings.Contains(joined, "B=2") || !strings.Contains(joined, "B=novo") || !strings.Contains(joined, "C=3") {
		t.Fatalf("mergeEnv inesperado: %q", got)
	}
}
