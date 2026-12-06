package opencode

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// WaitFunc aguarda o fim do processo e devolve o exit code, o stderr
// acumulado e um erro de infraestrutura (nil quando o processo terminou,
// mesmo com exit code != 0).
type WaitFunc func() (exitCode int, stderr string, err error)

// Runner inicia o processo do opencode. É a fronteira injetável para que os
// testes nunca executem o binário real do OpenCode.
type Runner interface {
	Start(ctx context.Context, args []string, workDir string, env []string) (stdout io.ReadCloser, wait WaitFunc, err error)
}

// ExecRunner executa o binário real do OpenCode via os/exec.
type ExecRunner struct {
	// Bin é o caminho do opencode. Vazio usa "opencode" do PATH.
	Bin string
}

// Start implementa Runner. O processo é morto quando ctx é cancelado.
func (r ExecRunner) Start(ctx context.Context, args []string, workDir string, env []string) (io.ReadCloser, WaitFunc, error) {
	bin := r.Bin
	if bin == "" {
		bin = "opencode"
	}

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = workDir
	if len(env) > 0 {
		cmd.Env = mergeEnv(os.Environ(), env)
	}
	configureProcessGroup(cmd)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, fmt.Errorf("opencode: obter stdout: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, fmt.Errorf("opencode: iniciar %s: %w", bin, err)
	}

	wait := func() (int, string, error) {
		waitErr := cmd.Wait()
		stderrText := stderr.String()

		var exitErr *exec.ExitError
		switch {
		case waitErr == nil:
			return 0, stderrText, nil
		case errors.As(waitErr, &exitErr):
			return exitErr.ExitCode(), stderrText, nil
		default:
			return -1, stderrText, waitErr
		}
	}
	return stdout, wait, nil
}

// mergeEnv aplica overrides sobre base substituindo chaves duplicadas.
func mergeEnv(base, overrides []string) []string {
	keys := make(map[string]bool, len(overrides))
	for _, kv := range overrides {
		if k, _, ok := strings.Cut(kv, "="); ok {
			keys[k] = true
		}
	}
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		if k, _, ok := strings.Cut(kv, "="); ok && keys[k] {
			continue
		}
		out = append(out, kv)
	}
	return append(out, overrides...)
}
