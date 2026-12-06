package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/state"
)

func newContextCmd(dir string, deps ...cliDeps) *cobra.Command {
	resolved := defaultDeps()
	if len(deps) > 0 {
		resolved = deps[0]
	}

	var workDir string
	var role string

	cmd := &cobra.Command{
		Use:     "context",
		Aliases: []string{"contexto", "ctx"},
		Short:   "Gerencia contextos do projeto, Dev e QA (.valete/*context.md) e memória do QA",
		Example: `  valete context
  valete context init
  valete context add --role qa "Pagamento exige teste de idempotência"
  valete context ai --role dev "Refatore organizando por pacote e adicione regra de erros com %w"
  valete context reset-qa --agent agy`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return showProjectContext(cmd, dir, workDir, role)
		},
	}
	cmd.PersistentFlags().StringVar(&workDir, "workdir", "", "diretório do projeto (padrão: diretório atual)")
	cmd.PersistentFlags().StringVar(&role, "role", "all", "alvo do contexto: all|project|dev|qa")
	_ = cmd.RegisterFlagCompletionFunc("role", func(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return filterCompletionPrefix([]string{
			"all\tProjeto + Dev + QA",
			"project\tContexto central (.valete/context.md)",
			"dev\tContexto do Dev (.valete/dev-context.md)",
			"qa\tContexto do QA (.valete/qa-context.md)",
		}, toComplete), cobra.ShellCompDirectiveNoFileComp
	})
	cmd.AddCommand(
		newContextShowCmd(dir, &workDir, &role),
		newContextInitCmd(dir, &workDir),
		newContextAddCmd(dir, &workDir, &role),
		newContextEditCmd(dir, &workDir, &role),
		newContextAICmd(dir, &workDir, &role, resolved),
		newContextResetQACmd(dir, &workDir),
	)
	return cmd
}

func newContextShowCmd(dir string, workDir, role *string) *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Exibe os arquivos de contexto (Projeto, Dev, QA) e sessões de QA salvas",
		RunE: func(cmd *cobra.Command, args []string) error {
			return showProjectContext(cmd, dir, *workDir, *role)
		},
	}
}

func newContextInitCmd(dir string, workDir *string) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Cria os modelos iniciais context.md, dev-context.md e qa-context.md",
		RunE: func(cmd *cobra.Command, args []string) error {
			root := effectiveWorkDir(dir, *workDir)
			h := handoff.New(root)
			if force {
				for _, scope := range []string{handoff.ContextProject, handoff.ContextDev, handoff.ContextQA} {
					if err := h.WriteRoleContext(cmd.Context(), scope, handoff.DefaultContextTemplate(scope)); err != nil {
						return err
					}
				}
				fmt.Fprintf(cmd.OutOrStdout(), "contextos recriados em %s/.valete/\n", root)
				return nil
			}
			created, err := h.EnsureDefaultContexts(cmd.Context())
			if err != nil {
				return err
			}
			if len(created) == 0 {
				return withExitCode(exitUsage, fmt.Errorf("context: arquivos de contexto já existem em %s/.valete/ (use --force para sobrescrever)", root))
			}
			fmt.Fprintf(cmd.OutOrStdout(), "contextos criados (%d): %s\n", len(created), strings.Join(created, ", "))
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "sobrescreve os arquivos de contexto existentes")
	return cmd
}

func newContextAddCmd(dir string, workDir, role *string) *cobra.Command {
	return &cobra.Command{
		Use:   "add <regra ou nota>",
		Short: "Adiciona uma regra diretamente ao contexto (project, dev ou qa)",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root := effectiveWorkDir(dir, *workDir)
			scope := resolveSingleScope(*role)
			note := strings.TrimSpace(strings.Join(args, " "))
			path, err := appendContextRule(cmd.Context(), root, scope, note)
			if err != nil {
				return withExitCode(exitUsage, err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "regra adicionada em %s\n", path)
			return nil
		},
	}
}

func newContextEditCmd(dir string, workDir, role *string) *cobra.Command {
	return &cobra.Command{
		Use:   "edit",
		Short: "Abre o arquivo de contexto no $VISUAL ou $EDITOR",
		RunE: func(cmd *cobra.Command, args []string) error {
			root := effectiveWorkDir(dir, *workDir)
			scope := resolveSingleScope(*role)
			h := handoff.New(root)
			_, _ = h.EnsureDefaultContexts(cmd.Context())
			path, err := h.RoleContextPath(scope)
			if err != nil {
				return withExitCode(exitUsage, err)
			}
			editor := strings.TrimSpace(os.Getenv("VISUAL"))
			if editor == "" {
				editor = strings.TrimSpace(os.Getenv("EDITOR"))
			}
			if editor == "" {
				return withExitCode(exitUsage, fmt.Errorf("context edit: defina $EDITOR (ex.: EDITOR=nano) ou edite %s diretamente", path))
			}
			c := exec.CommandContext(cmd.Context(), editor, path)
			c.Stdin = os.Stdin
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			return c.Run()
		},
	}
}

func newContextResetQACmd(dir string, workDir *string) *cobra.Command {
	var agentName string
	cmd := &cobra.Command{
		Use:   "reset-qa",
		Short: "Limpa a sessão contínua de QA salva para iniciar uma nova na próxima execução",
		RunE: func(cmd *cobra.Command, args []string) error {
			store := state.NewFileStore(effectiveWorkDir(dir, *workDir))
			if dir != effectiveWorkDir(dir, *workDir) {
				// Também limpa no diretório local caso exista.
				_ = clearQASessions(cmd, state.NewFileStore(dir), agentName)
			}
			if err := clearQASessions(cmd, store, agentName); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "sessão persistente de QA reiniciada em %s\n", store.Path())
			return nil
		},
	}
	cmd.Flags().StringVar(&agentName, "agent", "", "agente específico a limpar (agy|fake|claude|opencode; padrão: todos)")
	return cmd
}

func clearQASessions(cmd *cobra.Command, store *state.FileStore, agentName string) error {
	targets := []string{agentName}
	if strings.TrimSpace(agentName) == "" {
		targets = []string{"agy", "fake", "claude", "opencode"}
	}
	for _, name := range targets {
		if err := store.SaveProjectQASession(cmd.Context(), name, ""); err != nil {
			return err
		}
	}
	return nil
}

func showProjectContext(cmd *cobra.Command, dir, workDir, role string) error {
	root := effectiveWorkDir(dir, workDir)
	h := handoff.New(root)
	scopes, err := scopesFromRoleFlag(role)
	if err != nil {
		return withExitCode(exitUsage, err)
	}

	out := cmd.OutOrStdout()
	printedAny := false
	for _, sc := range scopes {
		content, err := h.ReadRoleContext(cmd.Context(), sc)
		if err != nil {
			return err
		}
		path, _ := h.RoleContextPath(sc)
		if strings.TrimSpace(content) == "" {
			fmt.Fprintf(out, "[%s] nenhum arquivo em %s (rode `valete context init`)\n", sc, path)
			continue
		}
		if printedAny {
			fmt.Fprintln(out, "\n---")
		}
		fmt.Fprintf(out, "== %s (%s) ==\n%s\n", strings.ToUpper(sc), path, strings.TrimRight(content, "\n"))
		printedAny = true
	}

	for _, stDir := range uniqueDirs(dir, root) {
		store := state.NewFileStore(stDir)
		var sessions []string
		for _, ag := range []string{"agy", "fake", "claude", "opencode"} {
			if sid, _ := store.GetProjectQASession(cmd.Context(), ag); sid != "" {
				sessions = append(sessions, fmt.Sprintf("%s=%s", ag, sid))
			}
		}
		if len(sessions) > 0 {
			fmt.Fprintf(out, "\nsessões persistentes de QA: %s\n", strings.Join(sessions, ", "))
			break
		}
	}
	return nil
}

func effectiveWorkDir(dir, workDir string) string {
	if strings.TrimSpace(workDir) != "" {
		return workDir
	}
	return dir
}

func resolveSingleScope(role string) string {
	r := strings.ToLower(strings.TrimSpace(role))
	if r == "" || r == "all" {
		return handoff.ContextProject
	}
	return r
}

func scopesFromRoleFlag(role string) ([]string, error) {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "", "all", "todos":
		return []string{handoff.ContextProject, handoff.ContextDev, handoff.ContextQA}, nil
	case "project", "projeto", "central":
		return []string{handoff.ContextProject}, nil
	case "dev":
		return []string{handoff.ContextDev}, nil
	case "qa":
		return []string{handoff.ContextQA}, nil
	default:
		return nil, fmt.Errorf("context: --role inválido %q (use all, project, dev ou qa)", role)
	}
}

func uniqueDirs(a, b string) []string {
	if a == b || b == "" {
		return []string{a}
	}
	return []string{a, b}
}
