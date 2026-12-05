// Command valete orquestra agentes de IA dev e QA por troca de tarefas.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/jangustavo/valete/internal/agent/agy"
)

const (
	exitOK               = 0
	exitFailed           = 1
	exitUsage            = 2
	exitAgentUnavailable = 3
	exitInterrupted      = 130
)

type cliError struct {
	code int
	err  error
}

func (e *cliError) Error() string { return e.err.Error() }
func (e *cliError) Unwrap() error { return e.err }

func withExitCode(code int, err error) error {
	if err == nil {
		return nil
	}
	return &cliError{code: code, err: err}
}

func exitCodeFor(err error) int {
	if err == nil {
		return exitOK
	}
	var ce *cliError
	if errors.As(err, &ce) {
		return ce.code
	}
	if errors.Is(err, context.Canceled) {
		return exitInterrupted
	}
	if errors.Is(err, agy.ErrBinaryNotFound) || errors.Is(err, agy.ErrPermissionDenied) {
		return exitAgentUnavailable
	}
	msg := err.Error()
	if strings.Contains(msg, "unknown flag") ||
		strings.Contains(msg, "unknown command") ||
		strings.Contains(msg, "required flag") ||
		strings.Contains(msg, "é obrigatório") {
		return exitUsage
	}
	return exitFailed
}

func main() {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "valete: obter diretório atual: %v\n", err)
		os.Exit(exitFailed)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := newRootCmd(dir).ExecuteContext(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "valete: %v\n", err)
		os.Exit(exitCodeFor(err))
	}
}

func newRootCmd(dir string) *cobra.Command {
	return newRootCmdWithDeps(dir, defaultDeps())
}

func newRootCmdWithDeps(dir string, deps cliDeps) *cobra.Command {
	root := &cobra.Command{
		Use:           "valete",
		Short:         "Orquestra agentes dev e QA por troca de tarefas",
		Version:       versionLine(),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(
		newRunCmd(dir, deps),
		newResumeCmd(dir, deps),
		newStatusCmd(dir),
		newModelsCmd(dir, deps),
		newDoctorCmd(dir, deps),
		newLogsCmd(dir),
		newVersionCmd(),
	)
	return root
}
