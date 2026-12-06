package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/config"
)

type doctorCheck struct {
	Name   string `json:"name"`
	Status string `json:"status"` // ok, warn, fail
	Detail string `json:"detail"`
}

type doctorReport struct {
	OK     bool          `json:"ok"`
	Checks []doctorCheck `json:"checks"`
}

func newDoctorCmd(dir string, deps cliDeps) *cobra.Command {
	var (
		asJSON     bool
		configPath string
	)

	cmd := &cobra.Command{
		Use:   "doctor",
		Short: "Verifica agy, claude, opencode, autenticação, cota, permissões, clipboard, config e copilot",
		RunE: func(cmd *cobra.Command, args []string) error {
			report := runDoctorChecks(cmd.Context(), dir, configPath, deps)
			out := cmd.OutOrStdout()

			if asJSON {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				if err := enc.Encode(report); err != nil {
					return err
				}
			} else {
				w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
				fmt.Fprintln(w, "CHECK\tSTATUS\tDETALHE")
				for _, c := range report.Checks {
					fmt.Fprintf(w, "%s\t%s\t%s\n", c.Name, strings.ToUpper(c.Status), c.Detail)
				}
				if err := w.Flush(); err != nil {
					return err
				}
			}

			if !report.OK {
				return withExitCode(exitAgentUnavailable, fmt.Errorf("doctor: uma ou mais verificações críticas falharam"))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "saída em JSON")
	cmd.Flags().StringVar(&configPath, "config", "", "caminho opcional do config.json")
	return cmd
}

func runDoctorChecks(ctx context.Context, dir, configPath string, deps cliDeps) doctorReport {
	var checks []doctorCheck
	ok := true

	cfg, cfgFile, cfgErr := config.Load(configPath, dir)
	switch {
	case cfgErr != nil:
		ok = false
		checks = append(checks, doctorCheck{Name: "config", Status: "fail", Detail: cfgErr.Error()})
	case cfgFile == "":
		checks = append(checks, doctorCheck{Name: "config", Status: "ok", Detail: "usando defaults (sem .valete/config.json)"})
	default:
		checks = append(checks, doctorCheck{Name: "config", Status: "ok", Detail: cfgFile})
	}

	agyPath, lookErr := deps.lookPath("agy")
	switch {
	case lookErr != nil && agyRequired(cfg):
		ok = false
		checks = append(checks, doctorCheck{Name: "agy", Status: "fail", Detail: "binário agy não encontrado no PATH"})
	case lookErr != nil:
		checks = append(checks, doctorCheck{Name: "agy", Status: "ok", Detail: "opcional (config usa outro agente); não encontrado no PATH"})
	default:
		verOut, _, verErr := deps.runCmd(ctx, dir, "agy", "--version")
		ver := strings.TrimSpace(verOut)
		if verErr != nil || ver == "" {
			checks = append(checks, doctorCheck{Name: "agy", Status: "warn", Detail: fmt.Sprintf("%s (falha ao ler --version)", agyPath)})
		} else {
			checks = append(checks, doctorCheck{Name: "agy", Status: "ok", Detail: fmt.Sprintf("%s (%s)", agyPath, ver)})
		}
	}

	insp := deps.newInspector(dir)
	if lookErr == nil && insp != nil {
		info, infoErr := insp.Info(ctx)
		if infoErr != nil {
			ok = false
			checks = append(checks, doctorCheck{Name: "agy-usage", Status: "fail", Detail: infoErr.Error()})
		} else {
			checks = append(checks, summarizeQuotaCheck(info, cfg.QuotaWarnPct))
		}

		models, mErr := insp.ListModels(ctx)
		if mErr != nil {
			ok = false
			checks = append(checks, doctorCheck{Name: "agy-models", Status: "fail", Detail: mErr.Error()})
		} else {
			checks = append(checks, summarizeModelsCheck(models, cfg, &ok))
		}

		permOut, permErrOut, permErr := deps.runCmd(ctx, dir, "agy", "-p", "/permissions")
		if permErr != nil {
			detail := strings.TrimSpace(permErrOut)
			if detail == "" {
				detail = permErr.Error()
			}
			checks = append(checks, doctorCheck{Name: "agy-permissions", Status: "warn", Detail: detail})
		} else {
			lines := countNonEmptyLines(permOut)
			checks = append(checks, doctorCheck{Name: "agy-permissions", Status: "ok", Detail: fmt.Sprintf("%d regra(s)/linha(s)", lines)})
		}
	}

	checks = append(checks, checkClaude(ctx, dir, cfg, deps, &ok))
	checks = append(checks, checkOpenCode(ctx, dir, cfg, deps, &ok))

	tools := deps.clipboardTools()
	if len(tools) == 0 {
		checks = append(checks, doctorCheck{Name: "clipboard", Status: "warn", Detail: "nenhum mecanismo detectado"})
	} else {
		checks = append(checks, doctorCheck{Name: "clipboard", Status: "ok", Detail: strings.Join(tools, ", ")})
	}

	if _, err := deps.lookPath("git"); err != nil {
		checks = append(checks, doctorCheck{Name: "git", Status: "warn", Detail: "git não encontrado no PATH"})
	} else if _, _, err := deps.runCmd(ctx, dir, "git", "rev-parse", "--is-inside-work-tree"); err != nil {
		checks = append(checks, doctorCheck{Name: "git", Status: "warn", Detail: "diretório atual não é repositório git"})
	} else {
		checks = append(checks, doctorCheck{Name: "git", Status: "ok", Detail: "repositório git detectado"})
	}

	checks = append(checks, checkCopilotPresence(deps.lookPath))

	return doctorReport{OK: ok, Checks: checks}
}

// checkCopilotPresence verifica apenas a existência no PATH sem executar o
// binário (evita prompts interativos de shims e consumo de cota).
func checkCopilotPresence(lookPath func(string) (string, error)) doctorCheck {
	p, err := lookPath("copilot")
	if err != nil {
		return doctorCheck{Name: "copilot", Status: "ok", Detail: "opcional; não encontrado no PATH"}
	}
	if target, linkErr := os.Readlink(p); linkErr == nil && strings.Contains(target, "copilot-shim") {
		return doctorCheck{
			Name:   "copilot",
			Status: "warn",
			Detail: fmt.Sprintf("%s aponta para %s (shim instalador; CLI oficial não instalado)", p, target),
		}
	}
	return doctorCheck{Name: "copilot", Status: "ok", Detail: fmt.Sprintf("%s (opcional; não executado)", p)}
}

func summarizeQuotaCheck(info agent.Info, warnPct int) doctorCheck {
	if len(info.Quota) == 0 {
		return doctorCheck{Name: "agy-usage", Status: "warn", Detail: "nenhuma linha de cota retornada"}
	}
	status := "ok"
	parts := make([]string, 0, len(info.Quota))
	for _, q := range info.Quota {
		parts = append(parts, fmt.Sprintf("%s %s=%d%%", q.Group, q.Window, q.RemainingPct))
		if q.RemainingPct <= warnPct {
			status = "warn"
		}
	}
	return doctorCheck{Name: "agy-usage", Status: status, Detail: strings.Join(parts, "; ")}
}

func summarizeModelsCheck(models []agy.ModelInfo, cfg config.Config, ok *bool) doctorCheck {
	dev, qa, _, err := cfg.Resolve("")
	if err != nil {
		*ok = false
		return doctorCheck{Name: "agy-models", Status: "fail", Detail: err.Error()}
	}
	for role, rc := range map[string]config.RoleConfig{"dev": dev, "qa": qa} {
		if rc.Agent == "claude" || rc.Agent == "opencode" {
			continue // modelos de claude/opencode não constam em `agy models`
		}
		if rc.Model != "" && len(models) > 0 && !hasModel(models, rc.Model) {
			*ok = false
			return doctorCheck{
				Name:   "agy-models",
				Status: "fail",
				Detail: fmt.Sprintf("modelo configurado para %s (%q) ausente em agy models", role, rc.Model),
			}
		}
	}
	return doctorCheck{Name: "agy-models", Status: "ok", Detail: fmt.Sprintf("%d modelo(s) disponível(is)", len(models))}
}

func countNonEmptyLines(s string) int {
	n := 0
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}
