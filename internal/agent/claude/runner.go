package claude

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
)

// WaitFunc aguarda o fim do processo e devolve o exit code, o stderr
// acumulado e um erro de infraestrutura (nil quando o processo terminou,
// mesmo com exit code != 0).
type WaitFunc func() (exitCode int, stderr string, err error)

// Runner inicia o processo do claude. É a fronteira injetável para que os
// testes nunca executem o binário real do Claude Code.
type Runner interface {
	Start(ctx context.Context, args []string, workDir string) (stdout io.ReadCloser, wait WaitFunc, err error)
}

// ExecRunner executa o binário real do Claude Code via os/exec.
type ExecRunner struct {
	// Bin é o caminho do claude. Vazio usa "claude" do PATH.
	Bin string
}

// Start implementa Runner. O processo é morto quando ctx é cancelado.
func (r ExecRunner) Start(ctx context.Context, args []string, workDir string) (io.ReadCloser, WaitFunc, error) {
	bin := r.Bin
	if bin == "" {
		bin = "claude"
	}

	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = workDir
	configureProcessGroup(cmd)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, fmt.Errorf("claude: obter stdout: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, nil, fmt.Errorf("claude: iniciar %s: %w", bin, err)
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
