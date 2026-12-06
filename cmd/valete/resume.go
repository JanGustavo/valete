package main

import (
	"fmt"
	"github.com/jangustavo/valete/internal/notify"

	"github.com/spf13/cobra"

	"github.com/jangustavo/valete/internal/state"
)

func newResumeCmd(dir string, deps cliDeps) *cobra.Command {
	opts := execOptions{
		cmdName:     "resume",
		dir:         dir,
		maxAttempts: 3,
		timeout:     defaultTimeout,
	}

	cmd := &cobra.Command{
		Use:   "resume [task-id]",
		Short: "Retoma uma tarefa interrompida ou que falhou",
		Long:  "Retoma a tarefa informada (ou a mais recente não concluída) preservando sessões Dev/QA e problemas do último report.md.",
		Example: `  valete resume
  valete resume task-123 --allow "go mod tidy"
  valete resume task-123 --tui --max-attempts 2`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeResumableTasks(dir),
		RunE: func(cmd *cobra.Command, args []string) error {
			store := state.NewFileStore(dir)
			var task state.Task
			var err error
			if len(args) == 1 {
				task, err = store.Get(cmd.Context(), args[0])
				if err != nil {
					return fmt.Errorf("resume: %w", err)
				}
			} else {
				task, err = latestResumableTask(cmd, store)
				if err != nil {
					return fmt.Errorf("resume: %w", err)
				}
			}

			opts.resumeTaskID = task.ID
			opts.goal = task.Goal
			if !cmd.Flags().Changed("workdir") && task.WorkDir != "" {
				opts.workDir = task.WorkDir
			}
			if !cmd.Flags().Changed("dev") && task.DevAgent != "" {
				opts.devName = task.DevAgent
			}
			if !cmd.Flags().Changed("qa") && task.QAAgent != "" {
				opts.qaName = task.QAAgent
			}
			if !cmd.Flags().Changed("dev-model") && task.DevModel != "" {
				opts.devModel = task.DevModel
			}
			if !cmd.Flags().Changed("qa-model") && task.QAModel != "" {
				opts.qaModel = task.QAModel
			}
			return runTaskExecution(cmd, opts, deps)
		},
	}

	cmd.Flags().IntVar(&opts.maxAttempts, "max-attempts", 3, "novas tentativas a executar")
	cmd.Flags().BoolVar(&opts.useTUI, "tui", false, "exibe o painel interativo")
	cmd.Flags().BoolVar(&opts.asJSON, "json", false, "emite eventos e resumo em NDJSON")
	cmd.Flags().BoolVar(&opts.copyResult, "copy", false, "copia o resultado final para o clipboard")
	cmd.Flags().StringVar(&opts.configPath, "config", "", "caminho do config.json")
	cmd.Flags().StringVar(&opts.preset, "preset", "", "preset definido em .valete/config.json")
	cmd.Flags().StringVar(&opts.profile, "profile", "", "perfil salvo em .valete/config.json (sinônimo de --preset)")
	cmd.Flags().StringVar(&opts.devName, "dev", "", "agente Dev: fake|agy|claude|opencode (padrão: preserva tarefa/config)")
	cmd.Flags().StringVar(&opts.qaName, "qa", "", "agente QA: fake|agy|claude|opencode (padrão: preserva tarefa/config)")
	cmd.Flags().StringVar(&opts.devModel, "dev-model", "", "modelo do Dev (obrigatório no agy; opcional no claude/opencode)")
	cmd.Flags().StringVar(&opts.qaModel, "qa-model", "", "modelo do QA (obrigatório no agy; opcional no claude/opencode)")
	cmd.Flags().StringVar(&opts.devEffort, "dev-effort", "", "esforço do Dev (low|medium|high|xhigh|max)")
	cmd.Flags().StringVar(&opts.qaEffort, "qa-effort", "", "esforço do QA (low|medium|high|xhigh|max)")
	cmd.Flags().BoolVar(&opts.skipModelCheck, "skip-model-check", false, "pula validação de modelo via agy models")
	cmd.Flags().StringVar(&opts.workDir, "workdir", "", "diretório de trabalho dos agentes")
	cmd.Flags().DurationVar(&opts.timeout, "timeout", defaultTimeout, "timeout da execução")
	cmd.Flags().StringVar(&opts.logDir, "log-dir", "", "diretório dos logs por turno")
	cmd.Flags().StringArrayVar(&opts.allow, "allow", nil, "libera um comando literal no modo headless")
	cmd.Flags().BoolVar(&opts.skipPerms, "skip-permissions", false, "passa --dangerously-skip-permissions ao agente (inseguro)")
	cmd.Flags().BoolVar(&opts.noDiff, "no-diff", false, "não inclui o snapshot git no brief")
	cmd.Flags().BoolVar(&opts.noNotify, "no-notify", false, "não avisa no desktop quando a tarefa termina (ou defina "+notify.EnvDisable+")")
	cmd.Flags().BoolVar(&opts.freshQA, "fresh-qa", false, "inicia nova sessão de QA ignorando a memória persistente do projeto")
	registerExecCompletions(cmd, dir, deps)
	return cmd
}

func latestResumableTask(cmd *cobra.Command, store state.Store) (state.Task, error) {
	tasks, err := store.List(cmd.Context())
	if err != nil {
		return state.Task{}, err
	}
	var latest state.Task
	found := false
	for _, t := range tasks {
		if t.Status == state.StatusCompleted {
			continue
		}
		if !found || t.UpdatedAt.After(latest.UpdatedAt) {
			latest = t
			found = true
		}
	}
	if !found {
		return state.Task{}, fmt.Errorf("nenhuma tarefa pendente ou falhada para retomar")
	}
	return latest, nil
}
