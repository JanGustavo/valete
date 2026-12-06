package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/config"
	"github.com/jangustavo/valete/internal/handoff"
)

type contextAIOptions struct {
	configPath string
	profile    string
	agentName  string
	model      string
}

func newContextAICmd(dir string, workDir, role *string, deps cliDeps) *cobra.Command {
	var opts contextAIOptions
	cmd := &cobra.Command{
		Use:     "ai <instrução>",
		Aliases: []string{"refactor", "ia"},
		Short:   "Pede ao agente configurado para adicionar regras ou refatorar o contexto (Projeto, Dev ou QA)",
		Example: `  valete context ai --role qa "Adicione que pagamentos exigem teste de idempotência e estorno"
  valete context ai --role dev "Organize as convenções de pacotes e proíba variáveis globais"
  valete context ai --role all "Alinhe o contexto de Dev e QA com a arquitetura atual do repositório"`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			root := effectiveWorkDir(dir, *workDir)
			instruction := strings.TrimSpace(strings.Join(args, " "))
			scopes, err := scopesFromRoleFlag(*role)
			if err != nil {
				return withExitCode(exitUsage, err)
			}
			for _, sc := range scopes {
				path, err := refactorContextWithAI(cmd.Context(), dir, root, sc, instruction, opts, deps)
				if err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "contexto (%s) atualizado via IA em %s\n", sc, path)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&opts.configPath, "config", "", "caminho do config.json")
	cmd.Flags().StringVar(&opts.profile, "profile", "", "perfil de .valete/config.json")
	cmd.Flags().StringVar(&opts.agentName, "agent", "", "agente a usar: agy|fake (padrão: do perfil ativo)")
	cmd.Flags().StringVar(&opts.model, "model", "", "modelo do agente")
	return cmd
}

func appendContextRule(ctx context.Context, root, scope, note string) (string, error) {
	if note == "" {
		return "", fmt.Errorf("context: informe o texto da regra")
	}
	h := handoff.New(root)
	if _, err := h.RoleContextPath(scope); err != nil {
		return "", err
	}
	cur, err := h.ReadRoleContext(ctx, scope)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(cur) == "" {
		cur = handoff.DefaultContextTemplate(scope)
	}
	bullet := note
	if !strings.HasPrefix(bullet, "- ") && !strings.HasPrefix(bullet, "#") {
		bullet = "- " + bullet
	}
	updated := strings.TrimRight(cur, "\n") + "\n" + bullet + "\n"
	if err := h.WriteRoleContext(ctx, scope, updated); err != nil {
		return "", err
	}
	return h.RoleContextPath(scope)
}

func refactorContextWithAI(
	ctx context.Context,
	dir, workDir, scope, instruction string,
	opts contextAIOptions,
	deps cliDeps,
) (string, error) {
	if strings.TrimSpace(instruction) == "" {
		return "", withExitCode(exitUsage, fmt.Errorf("context ai: instrução vazia"))
	}
	h := handoff.New(workDir)
	_, _ = h.EnsureDefaultContexts(ctx)
	targetPath, err := h.RoleContextPath(scope)
	if err != nil {
		return "", withExitCode(exitUsage, err)
	}
	before, err := h.ReadRoleContext(ctx, scope)
	if err != nil {
		return "", err
	}

	roleOpt, err := resolveContextAIRole(dir, workDir, scope, opts)
	if err != nil {
		return "", err
	}
	if roleOpt.name == "agy" && deps.newInspector != nil {
		// Valida modelo rapidamente caso disponível.
		_, _, _, _, err := resolveRolesModelsAndQuota(ctx, deps.newInspector(workDir), roleOpt, roleOptions{}, 0, false)
		if err != nil {
			return "", err
		}
	}
	ag, err := buildAgent(roleOpt)
	if err != nil {
		return "", err
	}

	prompt := buildContextRefactorPrompt(scope, targetPath, before, instruction)
	ch, err := ag.Send(ctx, agent.Request{Prompt: prompt, WorkDir: workDir})
	if err != nil {
		return "", fmt.Errorf("context ai: %w", err)
	}
	var resp strings.Builder
	var agentErr error
	for ev := range ch {
		switch ev.Kind {
		case agent.EventText:
			resp.WriteString(ev.Text)
		case agent.EventResult:
			if resp.Len() == 0 && ev.Text != "" {
				resp.WriteString(ev.Text)
			}
		case agent.EventError:
			agentErr = ev.Err
		}
	}
	if agentErr != nil {
		return "", fmt.Errorf("context ai: %w", agentErr)
	}

	after, err := h.ReadRoleContext(ctx, scope)
	if err != nil {
		return "", err
	}
	// Se o agente já gravou diretamente no arquivo em disco, preserva a escrita dele.
	if strings.TrimSpace(after) != "" && after != before {
		return targetPath, nil
	}

	// Caso o agente devolva o markdown por texto (ou seja o agente fake), aplica no arquivo.
	extracted := extractContextMarkdown(resp.String(), before, scope, instruction)
	if err := h.WriteRoleContext(ctx, scope, extracted); err != nil {
		return "", err
	}
	return targetPath, nil
}

func resolveContextAIRole(dir, workDir, scope string, opts contextAIOptions) (roleOptions, error) {
	cfg, _, err := config.Load(opts.configPath, workDir, dir)
	if err != nil {
		return roleOptions{}, withExitCode(exitUsage, err)
	}
	devCfg, qaCfg, _, err := cfg.Resolve(opts.profile)
	if err != nil {
		return roleOptions{}, withExitCode(exitUsage, err)
	}
	picked := devCfg
	if scope == handoff.ContextQA && qaCfg.Agent != "" {
		picked = qaCfg
	} else if picked.Agent == "" && qaCfg.Agent != "" {
		picked = qaCfg
	}

	r := roleOptions{
		role:    "context",
		name:    firstNonEmpty(opts.agentName, picked.Agent, "fake"),
		model:   firstNonEmpty(opts.model, picked.Model),
		effort:  picked.Effort,
		workDir: workDir,
	}
	if r.name == "agy" && strings.TrimSpace(r.model) == "" {
		return roleOptions{}, withExitCode(exitUsage, fmt.Errorf("context ai: configure um modelo primeiro com `valete configure` ou passe --model"))
	}
	return r, nil
}

func buildContextRefactorPrompt(scope, targetPath, current, instruction string) string {
	return fmt.Sprintf(
		"Atualize e refatore o arquivo de contexto %s (escopo: %s).\n"+
			"Pedido do usuário: %s\n\n"+
			"Conteúdo atual:\n```md\n%s\n```\n\n"+
			"Regras:\n"+
			"1. Preserve informações úteis existentes, incorporando ou refatorando conforme pedido.\n"+
			"2. Mantenha o texto enxuto, em Markdown claro com listas objetivas.\n"+
			"3. Grave o resultado final em %s (ou devolva apenas o Markdown completo atualizado na resposta).\n",
		targetPath, scope, instruction, strings.TrimSpace(current), targetPath,
	)
}

func extractContextMarkdown(rawResp, before, scope, instruction string) string {
	trimmed := strings.TrimSpace(rawResp)
	if trimmed == "" || trimmed == "implementação simulada" {
		base := before
		if strings.TrimSpace(base) == "" {
			base = handoff.DefaultContextTemplate(scope)
		}
		return strings.TrimRight(base, "\n") + "\n- " + instruction + "\n"
	}
	lines := strings.Split(strings.ReplaceAll(trimmed, "\r\n", "\n"), "\n")
	if len(lines) >= 2 && strings.HasPrefix(strings.TrimSpace(lines[0]), "```") && strings.TrimSpace(lines[len(lines)-1]) == "```" {
		lines = lines[1 : len(lines)-1]
	}
	return strings.TrimSpace(strings.Join(lines, "\n")) + "\n"
}
