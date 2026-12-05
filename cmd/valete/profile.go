package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/jangustavo/valete/internal/config"
)

type profileSummary struct {
	Name   string            `json:"name"`
	Active bool              `json:"active"`
	Dev    config.RoleConfig `json:"dev"`
	QA     config.RoleConfig `json:"qa"`
}

func newProfileCmd(dir string) *cobra.Command {
	var (
		workDir    string
		configPath string
		asJSON     bool
	)

	cmd := &cobra.Command{
		Use:     "profile",
		Aliases: []string{"profiles", "perfil"},
		Short:   "Lista, exibe, alterna ou remove perfis salvos",
		Long:    "Gerencia perfis salvos em .valete/config.json (criados manualmente ou via `valete configure`).",
		Example: `  valete profile
  valete profile use desempenho
  valete profile show economico
  valete profile delete rascunho`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runProfileList(cmd, dir, workDir, configPath, asJSON)
		},
	}

	cmd.PersistentFlags().StringVar(&workDir, "workdir", "", "diretório do projeto (padrão: diretório atual)")
	cmd.PersistentFlags().StringVar(&configPath, "config", "", "caminho opcional do config.json")
	cmd.Flags().BoolVar(&asJSON, "json", false, "saída em JSON")

	cmd.AddCommand(
		newProfileListCmd(dir, &workDir, &configPath),
		newProfileUseCmd(dir, &workDir, &configPath),
		newProfileShowCmd(dir, &workDir, &configPath),
		newProfileDeleteCmd(dir, &workDir, &configPath),
	)
	return cmd
}

func newProfileListCmd(dir string, workDir, configPath *string) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "Lista os perfis salvos",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runProfileList(cmd, dir, *workDir, *configPath, asJSON)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "saída em JSON")
	return cmd
}

func newProfileUseCmd(dir string, workDir, configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:               "use <nome>",
		Aliases:           []string{"switch", "set", "ativar"},
		Short:             "Define o perfil ativo padrão em .valete/config.json",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeProfileNames(dir),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, path, err := loadConfigForProfile(dir, *workDir, *configPath)
			if err != nil {
				return withExitCode(exitUsage, fmt.Errorf("profile use: %w", err))
			}
			if path == "" {
				return withExitCode(exitUsage, fmt.Errorf("profile use: nenhum .valete/config.json encontrado; rode `valete configure` primeiro"))
			}
			if err := cfg.UsePreset(args[0]); err != nil {
				return withExitCode(exitUsage, fmt.Errorf("profile use: %w", err))
			}
			if err := config.Save(path, cfg); err != nil {
				return fmt.Errorf("profile use: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "perfil ativo alterado para %q (%s)\n", cfg.DefaultPreset, path)
			return nil
		},
	}
}

func newProfileShowCmd(dir string, workDir, configPath *string) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:               "show [nome]",
		Short:             "Exibe a configuração efetiva de um perfil (ou do perfil ativo)",
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completeProfileNames(dir),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, path, err := loadConfigForProfile(dir, *workDir, *configPath)
			if err != nil {
				return withExitCode(exitUsage, fmt.Errorf("profile show: %w", err))
			}
			name := cfg.DefaultPreset
			if len(args) == 1 {
				name = args[0]
			}
			dev, qa, warnPct, err := cfg.Resolve(name)
			if err != nil {
				return withExitCode(exitUsage, fmt.Errorf("profile show: %w", err))
			}
			out := cmd.OutOrStdout()
			if asJSON {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				return enc.Encode(struct {
					Path         string            `json:"path,omitempty"`
					Profile      string            `json:"profile,omitempty"`
					QuotaWarnPct int               `json:"quota_warn_pct"`
					Dev          config.RoleConfig `json:"dev"`
					QA           config.RoleConfig `json:"qa"`
				}{
					Path:         path,
					Profile:      name,
					QuotaWarnPct: warnPct,
					Dev:          dev,
					QA:           qa,
				})
			}

			label := name
			if label == "" {
				label = "(padrão raiz)"
			}
			fmt.Fprintf(out, "Perfil: %s\n", label)
			if path != "" {
				fmt.Fprintf(out, "Arquivo: %s\n", path)
			}
			fmt.Fprintf(out, "Aviso de cota: <= %d%%\n", warnPct)
			fmt.Fprintf(out, "Dev (♥): %s\n", formatRoleSummary(dev))
			fmt.Fprintf(out, "QA  (♠): %s\n", formatRoleSummary(qa))
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "saída em JSON")
	return cmd
}

func newProfileDeleteCmd(dir string, workDir, configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:               "delete <nome>",
		Aliases:           []string{"rm", "remove"},
		Short:             "Remove um perfil salvo de .valete/config.json",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeProfileNames(dir),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, path, err := loadConfigForProfile(dir, *workDir, *configPath)
			if err != nil {
				return withExitCode(exitUsage, fmt.Errorf("profile delete: %w", err))
			}
			if path == "" {
				return withExitCode(exitUsage, fmt.Errorf("profile delete: nenhum .valete/config.json encontrado"))
			}
			if err := cfg.DeletePreset(args[0]); err != nil {
				return withExitCode(exitUsage, fmt.Errorf("profile delete: %w", err))
			}
			if err := config.Save(path, cfg); err != nil {
				return fmt.Errorf("profile delete: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "perfil %q removido de %s\n", args[0], path)
			return nil
		},
	}
}

func runProfileList(cmd *cobra.Command, dir, workDir, configPath string, asJSON bool) error {
	cfg, _, err := loadConfigForProfile(dir, workDir, configPath)
	if err != nil {
		return withExitCode(exitUsage, fmt.Errorf("profile: %w", err))
	}

	names := cfg.PresetNames()
	summaries := make([]profileSummary, 0, len(names))
	for _, name := range names {
		dev, qa, _, _ := cfg.Resolve(name)
		summaries = append(summaries, profileSummary{
			Name:   name,
			Active: name == cfg.DefaultPreset,
			Dev:    dev,
			QA:     qa,
		})
	}

	out := cmd.OutOrStdout()
	if asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(summaries)
	}
	if len(summaries) == 0 {
		fmt.Fprintln(out, "nenhum perfil salvo; rode `valete configure` para criar")
		return nil
	}

	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ATIVO\tPERFIL\tDEV\tQA")
	for _, s := range summaries {
		mark := ""
		if s.Active {
			mark = "*"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", mark, s.Name, formatRoleSummary(s.Dev), formatRoleSummary(s.QA))
	}
	return w.Flush()
}

func loadConfigForProfile(dir, workDir, configPath string) (config.Config, string, error) {
	if workDir == "" {
		workDir = dir
	}
	return config.Load(configPath, workDir, dir)
}

func formatRoleSummary(r config.RoleConfig) string {
	agent := r.Agent
	if agent == "" {
		agent = "fake"
	}
	parts := []string{agent}
	if r.Model != "" {
		parts = append(parts, r.Model)
	}
	if r.Effort != "" {
		parts = append(parts, "effort="+r.Effort)
	}
	if r.Timeout != "" {
		parts = append(parts, "timeout="+r.Timeout)
	}
	return strings.Join(parts, " / ")
}

func completeProfileNames(dir string) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return completePresets(cmd, dir, toComplete)
	}
}
