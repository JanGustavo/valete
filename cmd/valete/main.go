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
	"github.com/jangustavo/valete/internal/agent/claude"
	"github.com/jangustavo/valete/internal/agent/opencode"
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
	if errors.Is(err, agy.ErrBinaryNotFound) || errors.Is(err, agy.ErrPermissionDenied) ||
		errors.Is(err, claude.ErrBinaryNotFound) || errors.Is(err, claude.ErrPermissionDenied) ||
		errors.Is(err, claude.ErrAuth) ||
		errors.Is(err, opencode.ErrBinaryNotFound) || errors.Is(err, opencode.ErrPermissionDenied) ||
		errors.Is(err, opencode.ErrAuth) {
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
		Use:   "valete",
		Short: "Orquestra agentes dev e QA por troca de tarefas",
		Long: `Valete orquestra dois agentes de IA — Dev (♥) e QA (♠) — em ciclos de validação:
1. O Dev implementa a tarefa e o Valete grava .valete/tasks/<id>/brief.md.
2. O QA valida arquivos, build/testes e grava .valete/tasks/<id>/report.md.
3. Em caso de reprovação (status: failed), os problemas voltam ao Dev até aprovar
   ou esgotar --max-attempts.

Configuração opcional por projeto em .valete/config.json (papéis, presets, cota e --allow).
Contextos vivos em .valete/{context,dev-context,qa-context}.md (gerenciáveis manualmente ou
via IA com 'valete context ai'); o QA mantém memória entre tarefas do projeto (--fresh-qa ignora).
Códigos de saída: 0 ok, 1 falha na tarefa, 2 uso/config inválida, 3 agente/permissão, 130 SIGINT.

Rode apenas 'valete' em um terminal interativo para abrir a Central do Projeto (tarefas, perfis e contextos)!
Primeira vez usando o Valete? Rode: valete first-use
Para criar, editar e alternar múltiplos perfis sem sobrescrever: valete configure | valete profile
Para contextos (Projeto, Dev, QA) e memória do QA: valete context [show|init|add|edit|ai|reset-qa]`,
		Example: `  valete
  valete first-use
  valete configure
  valete profile use desempenho
  valete context ai --role qa "Cobrar testes de integração em pagamentos"
  valete doctor
  valete models
  valete run --goal "criar parser" --tui
  valete run --dev agy --qa agy --dev-model gemini-4-hydrogen-low --qa-model gemini-4-hydrogen-low --tui --goal "implementar API"
  valete run --dev claude --qa agy --qa-model gemini-4-hydrogen-low --tui --goal "implementar API"
  valete run --dev opencode --qa opencode --dev-model opencode/deepseek-v4.1-flash-free --tui --goal "implementar API"
  valete resume --allow "go mod tidy"`,
		Version:       versionLine(),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !isTerminalWriter(cmd.OutOrStdout()) {
				return cmd.Help()
			}
			return runHomeHub(cmd, dir, deps)
		},
	}
	root.AddCommand(
		newRunCmd(dir, deps),
		newResumeCmd(dir, deps),
		newConfigureCmd(dir, deps),
		newProfileCmd(dir),
		newContextCmd(dir, deps),
		newStatusCmd(dir),
		newModelsCmd(dir, deps),
		newDoctorCmd(dir, deps),
		newFirstUseCmd(),
		newLogsCmd(dir),
		newVersionCmd(),
	)
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	root.InitDefaultHelpFlag()
	root.InitDefaultVersionFlag()
	if f := root.Flags().Lookup("help"); f != nil {
		f.Usage = "exibe ajuda sobre o comando"
	}
	if f := root.Flags().Lookup("version"); f != nil {
		f.Usage = "exibe a versão do valete"
	}
	for _, sub := range root.Commands() {
		switch sub.Name() {
		case "help":
			sub.Short = "Exibe ajuda sobre qualquer comando"
			sub.Aliases = []string{"h", "ajuda"}
		case "completion":
			sub.Short = "Gera script de autocompletar para o shell"
		}
	}
	return root
}
