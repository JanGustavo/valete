package main

import (
	"fmt"
	"github.com/jangustavo/valete/internal/notify"
	"strings"

	"github.com/spf13/cobra"
)

func newRunCmd(dir string, deps ...cliDeps) *cobra.Command {
	resolved := defaultDeps()
	if len(deps) > 0 {
		resolved = deps[0]
	}
	opts := execOptions{
		cmdName:     "run",
		dir:         dir,
		maxAttempts: 3,
		timeout:     defaultTimeout,
		devName:     "fake",
		qaName:      "fake",
	}

	cmd := &cobra.Command{
		Use:   "run",
		Short: "Executa uma tarefa com os agentes",
		Long:  "Inicia o ciclo Dev ↔ QA para um objetivo (--goal), gravando estado em .valete/state.json e handoffs em <workdir>/.valete/tasks/<id>/.",
		Example: `  valete run --goal "criar parser"
  valete run --goal "criar parser" --tui --copy
  valete run --dev agy --qa agy --dev-model gemini-4-hydrogen-low --qa-model gemini-4-hydrogen-medium --workdir /tmp/proj --goal "criar hello.go"
  valete run --dev claude --qa claude --dev-model sonnet --qa-model haiku --goal "criar hello.go"
  valete run --dev opencode --qa opencode --dev-model opencode/deepseek-v4.1-flash-free --goal "criar hello.go"
  valete run --preset economico --allow "go mod tidy" --goal "atualizar módulos"`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(opts.goal) == "" {
				return withExitCode(exitUsage, fmt.Errorf("run: --goal é obrigatório"))
			}
			return runTaskExecution(cmd, opts, resolved)
		},
	}

	cmd.Flags().StringVar(&opts.goal, "goal", "", "objetivo da tarefa")
	cmd.Flags().IntVar(&opts.maxAttempts, "max-attempts", 3, "tentativas máximas")
	cmd.Flags().BoolVar(&opts.useTUI, "tui", false, "exibe o painel interativo")
	cmd.Flags().BoolVar(&opts.asJSON, "json", false, "emite eventos e resumo em NDJSON")
	cmd.Flags().BoolVar(&opts.copyResult, "copy", false, "copia o resultado final para o clipboard")
	cmd.Flags().StringVar(&opts.configPath, "config", "", "caminho do config.json")
	cmd.Flags().StringVar(&opts.preset, "preset", "", "preset definido em .valete/config.json")
	cmd.Flags().StringVar(&opts.profile, "profile", "", "perfil salvo em .valete/config.json (sinônimo de --preset)")
	cmd.Flags().StringVar(&opts.devName, "dev", "fake", "agente Dev: fake|agy|claude|opencode")
	cmd.Flags().StringVar(&opts.qaName, "qa", "fake", "agente QA: fake|agy|claude|opencode")
	cmd.Flags().StringVar(&opts.devModel, "dev-model", "", "modelo do Dev (agy: ID obrigatório; claude/opencode: opcional)")
	cmd.Flags().StringVar(&opts.qaModel, "qa-model", "", "modelo do QA (agy: ID obrigatório; claude/opencode: opcional)")
	cmd.Flags().StringVar(&opts.devEffort, "dev-effort", "", "esforço do Dev (low|medium|high|xhigh|max)")
	cmd.Flags().StringVar(&opts.qaEffort, "qa-effort", "", "esforço do QA (low|medium|high|xhigh|max)")
	cmd.Flags().BoolVar(&opts.skipModelCheck, "skip-model-check", false, "pula validação de modelo via agy models")
	cmd.Flags().StringVar(&opts.workDir, "workdir", "", "diretório de trabalho dos agentes (padrão: diretório atual)")
	cmd.Flags().DurationVar(&opts.timeout, "timeout", defaultTimeout, "timeout da tarefa inteira")
	cmd.Flags().StringVar(&opts.logDir, "log-dir", "", "diretório dos logs por turno (padrão: <workdir>/.valete/logs)")
	cmd.Flags().StringArrayVar(&opts.allow, "allow", nil, `libera um comando literal no modo headless (repetível; ex.: --allow "go test")`)
	cmd.Flags().BoolVar(&opts.skipPerms, "skip-permissions", false, "passa --dangerously-skip-permissions ao agente (inseguro)")
	cmd.Flags().BoolVar(&opts.noDiff, "no-diff", false, "não inclui o snapshot git no brief")
	cmd.Flags().BoolVar(&opts.noNotify, "no-notify", false, "não avisa no desktop quando a tarefa termina (ou defina "+notify.EnvDisable+")")
	cmd.Flags().BoolVar(&opts.freshQA, "fresh-qa", false, "inicia nova sessão de QA ignorando a memória persistente do projeto")
	registerExecCompletions(cmd, dir, resolved)
	return cmd
}
