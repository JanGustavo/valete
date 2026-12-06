package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/agent/opencode"
	"github.com/jangustavo/valete/internal/config"
)

type configureOptions struct {
	workDir        string
	configPath     string
	profileName    string
	devAgent       string
	qaAgent        string
	devModel       string
	qaModel        string
	devEffort      string
	qaEffort       string
	devFallback    string
	qaFallback     string
	devTimeout     string
	qaTimeout      string
	allow          []string
	activate       bool
	quotaWarnPct   int
	nonInteractive bool
	skipModelCheck bool
	asJSON         bool
}

func newConfigureCmd(dir string, deps cliDeps) *cobra.Command {
	opts := configureOptions{
		activate: true,
	}

	cmd := &cobra.Command{
		Use:   "configure",
		Short: "Configura modelos, esforços e perfis no .valete/config.json",
		Long: `Assistente interativo (ou via flags) para configurar Dev e QA sem editar JSON manualmente.
Salva perfis nomeados (ex.: "economico", "desempenho") em .valete/config.json, que podem
ser alternados a qualquer momento com "valete profile use <nome>".`,
		Example: `  valete configure
  valete configure --profile economico --dev agy --qa agy --dev-model gemini-4-hydrogen-low --qa-model gemini-4-hydrogen-low
  valete configure --profile desempenho --dev agy --qa agy --dev-model claude-opus-5-5-high --qa-model claude-sonnet-5-5-high --dev-effort high
  valete configure --profile claude --dev claude --qa claude --dev-model opus --qa-model sonnet --dev-effort high
  valete configure --profile opencode --dev opencode --qa opencode --dev-model opencode/deepseek-v4.1-flash-free --qa-model opencode/deepseek-v4.1-flash-free`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runConfigure(cmd, dir, opts, deps)
		},
	}

	cmd.Flags().StringVar(&opts.workDir, "workdir", "", "diretório do projeto (padrão: diretório atual)")
	cmd.Flags().StringVar(&opts.configPath, "config", "", "caminho opcional do config.json")
	cmd.Flags().StringVar(&opts.profileName, "profile", "", "nome do perfil a criar/atualizar (ex.: economico, desempenho)")
	cmd.Flags().StringVar(&opts.devAgent, "dev", "", "agente do Dev: agy|claude|opencode|fake")
	cmd.Flags().StringVar(&opts.qaAgent, "qa", "", "agente do QA: agy|claude|opencode|fake")
	cmd.Flags().StringVar(&opts.devModel, "dev-model", "", "modelo do Dev")
	cmd.Flags().StringVar(&opts.qaModel, "qa-model", "", "modelo do QA")
	cmd.Flags().StringVar(&opts.devEffort, "dev-effort", "", "esforço do Dev (low|medium|high|xhigh|max)")
	cmd.Flags().StringVar(&opts.qaEffort, "qa-effort", "", "esforço do QA (low|medium|high|xhigh|max)")
	cmd.Flags().StringVar(&opts.devFallback, "dev-fallback", "", "modelo fallback do Dev quando a cota zerar")
	cmd.Flags().StringVar(&opts.qaFallback, "qa-fallback", "", "modelo fallback do QA quando a cota zerar")
	cmd.Flags().StringVar(&opts.devTimeout, "dev-timeout", "", "timeout por turno do Dev (ex.: 10m)")
	cmd.Flags().StringVar(&opts.qaTimeout, "qa-timeout", "", "timeout por turno do QA (ex.: 10m)")
	cmd.Flags().StringArrayVar(&opts.allow, "allow", nil, "regra adicional --allow salva no perfil")
	cmd.Flags().BoolVar(&opts.activate, "activate", true, "define o perfil criado como padrão ativo (default_preset)")
	cmd.Flags().IntVar(&opts.quotaWarnPct, "quota-warn-pct", 0, "limiar (%) de aviso de cota baixa")
	cmd.Flags().BoolVarP(&opts.nonInteractive, "yes", "y", false, "executa sem assistente interativo")
	cmd.Flags().BoolVar(&opts.skipModelCheck, "skip-model-check", false, "pula validação de modelos em agy models")
	cmd.Flags().BoolVar(&opts.asJSON, "json", false, "saída em JSON")

	_ = cmd.RegisterFlagCompletionFunc("dev", completeAgents)
	_ = cmd.RegisterFlagCompletionFunc("qa", completeAgents)
	_ = cmd.RegisterFlagCompletionFunc("dev-effort", completeEfforts)
	_ = cmd.RegisterFlagCompletionFunc("qa-effort", completeEfforts)
	_ = cmd.RegisterFlagCompletionFunc("profile", func(cmd *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return completePresets(cmd, dir, toComplete)
	})
	_ = cmd.RegisterFlagCompletionFunc("dev-model", func(cmd *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return completeModelsForRole(cmd, dir, deps, "dev", toComplete)
	})
	_ = cmd.RegisterFlagCompletionFunc("qa-model", func(cmd *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return completeModelsForRole(cmd, dir, deps, "qa", toComplete)
	})
	return cmd
}

func runConfigure(cmd *cobra.Command, dir string, opts configureOptions, deps cliDeps) error {
	workDir := opts.workDir
	if workDir == "" {
		workDir = dir
	}

	targetPath := opts.configPath
	if targetPath == "" {
		targetPath = config.DefaultPath(workDir)
	}

	cfg, _, err := config.Load(opts.configPath, workDir)
	if err != nil {
		return withExitCode(exitUsage, fmt.Errorf("configure: %w", err))
	}

	hasFlags := opts.nonInteractive ||
		cmd.Flags().Changed("profile") ||
		cmd.Flags().Changed("dev") ||
		cmd.Flags().Changed("qa") ||
		cmd.Flags().Changed("dev-model") ||
		cmd.Flags().Changed("qa-model") ||
		cmd.Flags().Changed("dev-effort") ||
		cmd.Flags().Changed("qa-effort") ||
		cmd.Flags().Changed("quota-warn-pct")

	if !hasFlags {
		return runInteractiveConfigure(cmd, workDir, targetPath, cfg, deps, opts.asJSON, true)
	}

	devRole, qaRole, err := buildRolesFromFlags(cmd, opts, cfg)
	if err != nil {
		return withExitCode(exitUsage, fmt.Errorf("configure: %w", err))
	}

	if !opts.skipModelCheck && deps.newInspector != nil {
		insp := deps.newInspector(workDir)
		for role, rc := range map[string]config.RoleConfig{"dev": devRole, "qa": qaRole} {
			if rc.Agent == "agy" && rc.Model != "" {
				if _, err := validateAndResolveModel(cmd.Context(), insp, role, rc.Model, rc.FallbackModel, cfg.QuotaWarnPct, false, cmd.ErrOrStderr()); err != nil {
					return fmt.Errorf("configure: %w", err)
				}
			}
		}
	}

	if cmd.Flags().Changed("quota-warn-pct") {
		cfg.QuotaWarnPct = opts.quotaWarnPct
	}
	res := configureResult{
		ProfileName: strings.TrimSpace(opts.profileName),
		Dev:         devRole,
		QA:          qaRole,
		Activate:    opts.activate,
		Confirmed:   true,
	}
	return saveConfiguredResult(cmd, targetPath, cfg, res, opts.asJSON)
}

func buildRolesFromFlags(cmd *cobra.Command, opts configureOptions, cfg config.Config) (config.RoleConfig, config.RoleConfig, error) {
	var baseDev, baseQA config.RoleConfig
	if opts.profileName != "" {
		if existing, ok := cfg.Presets[strings.TrimSpace(opts.profileName)]; ok {
			baseDev = existing.Dev
			baseQA = existing.QA
		}
	} else {
		baseDev = cfg.Dev
		baseQA = cfg.QA
	}

	if cmd.Flags().Changed("dev") {
		baseDev.Agent = opts.devAgent
	} else if baseDev.Agent == "" && (opts.devModel != "" || opts.devEffort != "") {
		baseDev.Agent = "agy"
	}
	if cmd.Flags().Changed("qa") {
		baseQA.Agent = opts.qaAgent
	} else if baseQA.Agent == "" && (opts.qaModel != "" || opts.qaEffort != "") {
		baseQA.Agent = "agy"
	}

	if opts.devModel != "" {
		baseDev.Model = opts.devModel
		if !cmd.Flags().Changed("dev-effort") && agy.ValidateModelEffort(baseDev.Model, baseDev.Effort) != nil {
			baseDev.Effort = ""
		}
	}
	if opts.qaModel != "" {
		baseQA.Model = opts.qaModel
		if !cmd.Flags().Changed("qa-effort") && agy.ValidateModelEffort(baseQA.Model, baseQA.Effort) != nil {
			baseQA.Effort = ""
		}
	}
	if cmd.Flags().Changed("dev-effort") || opts.devEffort != "" {
		baseDev.Effort = opts.devEffort
	}
	if cmd.Flags().Changed("qa-effort") || opts.qaEffort != "" {
		baseQA.Effort = opts.qaEffort
	}
	if opts.devFallback != "" {
		baseDev.FallbackModel = opts.devFallback
	}
	if opts.qaFallback != "" {
		baseQA.FallbackModel = opts.qaFallback
	}
	if opts.devTimeout != "" {
		baseDev.Timeout = opts.devTimeout
	}
	if opts.qaTimeout != "" {
		baseQA.Timeout = opts.qaTimeout
	}
	if len(opts.allow) > 0 {
		baseDev.Allow = append(baseDev.Allow, opts.allow...)
		baseQA.Allow = append(baseQA.Allow, opts.allow...)
	}
	for _, entry := range []struct {
		name string
		role config.RoleConfig
	}{
		{"dev", baseDev},
		{"qa", baseQA},
	} {
		if entry.role.Agent == "agy" {
			if err := agy.ValidateModelEffort(entry.role.Model, entry.role.Effort); err != nil {
				return config.RoleConfig{}, config.RoleConfig{}, fmt.Errorf("%s: %w", entry.name, err)
			}
		}
	}
	return baseDev, baseQA, nil
}

func loadConfigureCatalog(ctx context.Context, workDir string, deps cliDeps) ([]agy.ModelInfo, []opencode.ModelInfo) {
	var (
		models   []agy.ModelInfo
		ocModels []opencode.ModelInfo
		wg       sync.WaitGroup
	)
	if deps.newInspector != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			models, _ = deps.newInspector(workDir).ListModels(ctx)
		}()
	}
	if deps.newOpenCodeInspector != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ocModels, _ = deps.newOpenCodeInspector(workDir).ListModels(ctx)
		}()
	}
	wg.Wait()
	return models, ocModels
}

func runInteractiveConfigure(cmd *cobra.Command, workDir, targetPath string, cfg config.Config, deps cliDeps, asJSON, printOutput bool) error {
	out := cmd.OutOrStdout()
	if !isTerminalWriter(out) {
		return withExitCode(exitUsage, fmt.Errorf("configure: modo interativo exige TTY; passe flags (ex.: --profile economico --dev agy --dev-model ...)"))
	}
	var loader configureCatalogLoader
	if deps.newInspector != nil || deps.newOpenCodeInspector != nil {
		loader = func(qCtx context.Context) ([]agy.ModelInfo, []opencode.ModelInfo) {
			return loadConfigureCatalog(qCtx, workDir, deps)
		}
	}
	res, err := runConfigureWizardAsync(cmd.Context(), targetPath, cfg, loader)
	if err != nil {
		return err
	}
	if !res.Confirmed {
		if printOutput {
			fmt.Fprintln(out, "configuração cancelada")
		}
		return nil
	}
	dest := out
	if !printOutput {
		dest = io.Discard
	}
	return saveConfiguredResultTo(dest, targetPath, cfg, res, asJSON)
}

func saveConfiguredResult(cmd *cobra.Command, targetPath string, cfg config.Config, res configureResult, asJSON bool) error {
	return saveConfiguredResultTo(cmd.OutOrStdout(), targetPath, cfg, res, asJSON)
}

func saveConfiguredResultTo(out io.Writer, targetPath string, cfg config.Config, res configureResult, asJSON bool) error {
	if res.SwitchOnly {
		if err := cfg.UsePreset(res.ProfileName); err != nil {
			return withExitCode(exitUsage, err)
		}
	} else if res.ProfileName != "" {
		if err := cfg.SetPreset(res.ProfileName, config.Preset{Dev: res.Dev, QA: res.QA}, res.Activate); err != nil {
			return withExitCode(exitUsage, err)
		}
	} else {
		cfg.Dev = res.Dev
		cfg.QA = res.QA
	}
	if err := config.Save(targetPath, cfg); err != nil {
		return withExitCode(exitUsage, err)
	}

	if asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(struct {
			Path          string        `json:"path"`
			DefaultPreset string        `json:"default_preset,omitempty"`
			Config        config.Config `json:"config"`
		}{
			Path:          targetPath,
			DefaultPreset: cfg.DefaultPreset,
			Config:        cfg,
		})
	}

	if res.SwitchOnly {
		fmt.Fprintf(out, "perfil %q ativado em %s (demais perfis mantidos)\n", res.ProfileName, targetPath)
		return nil
	}
	if res.ProfileName != "" {
		status := "salvo"
		extra := ""
		if cfg.DefaultPreset == res.ProfileName {
			status = "salvo e ativado"
		} else if cfg.DefaultPreset != "" {
			extra = fmt.Sprintf(" (ativo mantido: %q)", cfg.DefaultPreset)
		}
		fmt.Fprintf(out, "perfil %q %s em %s%s\n", res.ProfileName, status, targetPath, extra)
		return nil
	}
	fmt.Fprintf(out, "configuração salva em %s\n", targetPath)
	return nil
}
