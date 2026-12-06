package main

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/jangustavo/valete/internal/config"
	"github.com/jangustavo/valete/internal/state"
)

func registerExecCompletions(cmd *cobra.Command, dir string, deps cliDeps) {
	_ = cmd.RegisterFlagCompletionFunc("dev", completeAgents)
	_ = cmd.RegisterFlagCompletionFunc("qa", completeAgents)
	_ = cmd.RegisterFlagCompletionFunc("dev-effort", completeEfforts)
	_ = cmd.RegisterFlagCompletionFunc("qa-effort", completeEfforts)
	_ = cmd.RegisterFlagCompletionFunc("preset", func(cmd *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return completePresets(cmd, dir, toComplete)
	})
	_ = cmd.RegisterFlagCompletionFunc("profile", func(cmd *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return completePresets(cmd, dir, toComplete)
	})
	_ = cmd.RegisterFlagCompletionFunc("dev-model", func(cmd *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return completeModelsForRole(cmd, dir, deps, "dev", toComplete)
	})
	_ = cmd.RegisterFlagCompletionFunc("qa-model", func(cmd *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return completeModelsForRole(cmd, dir, deps, "qa", toComplete)
	})
}

func completeAgents(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	candidates := []string{
		"agy\tAntigravity CLI (modelos reais)",
		"claude\tClaude Code CLI (modelos reais)",
		"opencode\tOpenCode CLI v1/v2 (modelos reais)",
		"fake\tAgente simulado local (sem cota)",
	}
	return filterCompletionPrefix(candidates, toComplete), cobra.ShellCompDirectiveNoFileComp
}

func completeEfforts(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	candidates := []string{"low", "medium", "high", "xhigh", "max"}
	return filterCompletionPrefix(candidates, toComplete), cobra.ShellCompDirectiveNoFileComp
}

func completePresets(cmd *cobra.Command, dir, toComplete string) ([]string, cobra.ShellCompDirective) {
	workDir, _ := cmd.Flags().GetString("workdir")
	cfgPath, _ := cmd.Flags().GetString("config")
	cfg, _, err := config.Load(cfgPath, workDir, dir)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	names := make([]string, 0, len(cfg.Presets))
	for name := range cfg.Presets {
		if strings.HasPrefix(name, toComplete) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, cobra.ShellCompDirectiveNoFileComp
}

func completeModelsForRole(cmd *cobra.Command, dir string, deps cliDeps, roleFlag, toComplete string) ([]string, cobra.ShellCompDirective) {
	if ag, _ := cmd.Flags().GetString(roleFlag); strings.EqualFold(strings.TrimSpace(ag), "opencode") {
		return completeOpenCodeModels(cmd, dir, deps, toComplete)
	}
	return completeModels(cmd, dir, deps, toComplete)
}

func completeOpenCodeModels(cmd *cobra.Command, dir string, deps cliDeps, toComplete string) ([]string, cobra.ShellCompDirective) {
	if deps.newOpenCodeInspector == nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	workDir, _ := cmd.Flags().GetString("workdir")
	if workDir == "" {
		workDir = dir
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), 2*time.Second)
	defer cancel()

	models, err := deps.newOpenCodeInspector(workDir).ListModels(ctx)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, m := range models {
		if strings.HasPrefix(m.ID, toComplete) {
			out = append(out, fmt.Sprintf("%s\t%s", m.ID, m.Provider))
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

func completeModels(cmd *cobra.Command, dir string, deps cliDeps, toComplete string) ([]string, cobra.ShellCompDirective) {
	if deps.newInspector == nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	workDir, _ := cmd.Flags().GetString("workdir")
	if workDir == "" {
		workDir = dir
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), 2*time.Second)
	defer cancel()

	models, err := deps.newInspector(workDir).ListModels(ctx)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, m := range models {
		if strings.HasPrefix(m.ID, toComplete) {
			if m.Name != "" {
				out = append(out, fmt.Sprintf("%s\t%s", m.ID, m.Name))
			} else {
				out = append(out, m.ID)
			}
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

func completeResumableTasks(dir string) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		tasks, err := state.NewFileStore(dir).List(cmd.Context())
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		var out []string
		for _, t := range tasks {
			if t.Status == state.StatusCompleted {
				continue
			}
			if strings.HasPrefix(t.ID, toComplete) {
				out = append(out, fmt.Sprintf("%s\t%s (%s)", t.ID, t.Status, t.Goal))
			}
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	}
}

func completeLogFiles(dir string) func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		workDir, _ := cmd.Flags().GetString("workdir")
		if workDir == "" {
			workDir = dir
		}
		logDir, _ := cmd.Flags().GetString("log-dir")
		if logDir == "" {
			logDir = filepath.Join(workDir, ".valete", "logs")
		}
		role, _ := cmd.Flags().GetString("role")
		entries, err := listLogEntries(logDir, role)
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		var out []string
		for _, e := range entries {
			if strings.HasPrefix(e.Name, toComplete) {
				out = append(out, fmt.Sprintf("%s\t%s (%dB)", e.Name, e.Role, e.Size))
			}
		}
		return out, cobra.ShellCompDirectiveNoFileComp
	}
}

func filterCompletionPrefix(candidates []string, prefix string) []string {
	var out []string
	for _, c := range candidates {
		name, _, _ := strings.Cut(c, "\t")
		if strings.HasPrefix(name, prefix) {
			out = append(out, c)
		}
	}
	return out
}
