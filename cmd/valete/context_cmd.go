package main

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/state"
)

const contextTemplate = `# Contexto Central do Projeto

Este arquivo é consultado pelo Dev antes de implementar e pelo QA para validar regras de negócio, contratos entre módulos e testes de integração.

## Regras de Negócio
- (descreva aqui invariantes que nunca podem quebrar, ex.: "Pagamento exige chave de idempotência")

## Contratos e Integrações Críticas
- (descreva módulos compartilhados, APIs internas e fluxos ponta a ponta)

## Validação Esperada do QA
- Rode testes unitários e de integração aplicáveis além de validar as regras acima.
`

func newContextCmd(dir string) *cobra.Command {
	var workDir string

	cmd := &cobra.Command{
		Use:     "context",
		Aliases: []string{"contexto", "ctx"},
		Short:   "Gerencia o contexto central vivo (.valete/context.md) e a sessão persistente do QA",
		Example: `  valete context
  valete context init
  valete context reset-qa --agent agy`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return showProjectContext(cmd, dir, workDir)
		},
	}
	cmd.PersistentFlags().StringVar(&workDir, "workdir", "", "diretório do projeto (padrão: diretório atual)")
	cmd.AddCommand(
		newContextShowCmd(dir, &workDir),
		newContextInitCmd(dir, &workDir),
		newContextResetQACmd(dir, &workDir),
	)
	return cmd
}

func newContextShowCmd(dir string, workDir *string) *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Exibe .valete/context.md e as sessões persistentes de QA",
		RunE: func(cmd *cobra.Command, args []string) error {
			return showProjectContext(cmd, dir, *workDir)
		},
	}
}

func newContextInitCmd(dir string, workDir *string) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Cria um modelo inicial em .valete/context.md",
		RunE: func(cmd *cobra.Command, args []string) error {
			root := effectiveWorkDir(dir, *workDir)
			h := handoff.New(root)
			if !force {
				cur, err := h.ReadContext(cmd.Context())
				if err != nil {
					return err
				}
				if strings.TrimSpace(cur) != "" {
					return withExitCode(exitUsage, fmt.Errorf("context: %s já existe (use --force para sobrescrever)", h.ContextPath()))
				}
			}
			if err := h.WriteContext(cmd.Context(), contextTemplate); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "contexto central criado em %s\n", h.ContextPath())
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "sobrescreve .valete/context.md caso já exista")
	return cmd
}

func newContextResetQACmd(dir string, workDir *string) *cobra.Command {
	var agentName string
	cmd := &cobra.Command{
		Use:   "reset-qa",
		Short: "Limpa a sessão contínua de QA salva para iniciar uma nova na próxima execução",
		RunE: func(cmd *cobra.Command, args []string) error {
			store := state.NewFileStore(dir)
			targets := []string{agentName}
			if strings.TrimSpace(agentName) == "" {
				targets = []string{"agy", "fake", "claude"}
			}
			for _, name := range targets {
				if err := store.SaveProjectQASession(cmd.Context(), name, ""); err != nil {
					return err
				}
			}
			fmt.Fprintf(cmd.OutOrStdout(), "sessão persistente de QA reiniciada em %s\n", store.Path())
			return nil
		},
	}
	cmd.Flags().StringVar(&agentName, "agent", "", "agente específico a limpar (agy|fake|claude; padrão: todos)")
	return cmd
}

func showProjectContext(cmd *cobra.Command, dir, workDir string) error {
	root := effectiveWorkDir(dir, workDir)
	h := handoff.New(root)
	content, err := h.ReadContext(cmd.Context())
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if strings.TrimSpace(content) == "" {
		fmt.Fprintf(out, "nenhum %s encontrado (rode `valete context init` para criar)\n", h.ContextPath())
	} else {
		fmt.Fprintln(out, strings.TrimRight(content, "\n"))
	}

	store := state.NewFileStore(dir)
	var sessions []string
	for _, ag := range []string{"agy", "fake", "claude"} {
		if sid, _ := store.GetProjectQASession(cmd.Context(), ag); sid != "" {
			sessions = append(sessions, fmt.Sprintf("%s=%s", ag, sid))
		}
	}
	if len(sessions) > 0 {
		fmt.Fprintf(out, "\nsessões persistentes de QA: %s\n", strings.Join(sessions, ", "))
	}
	return nil
}

func effectiveWorkDir(dir, workDir string) string {
	if strings.TrimSpace(workDir) != "" {
		return workDir
	}
	return dir
}
