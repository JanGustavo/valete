package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/jangustavo/valete/internal/notify"
	"os/exec"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/clipboard"
	"github.com/jangustavo/valete/internal/tui"
)

type agyInspector interface {
	ListModels(ctx context.Context) ([]agy.ModelInfo, error)
	Info(ctx context.Context) (agent.Info, error)
}

type cliDeps struct {
	newInspector   func(workDir string) agyInspector
	newCopier      func() tui.Copier
	clipboardTools func() []string
	lookPath       func(file string) (string, error)
	runCmd         func(ctx context.Context, dir, name string, args ...string) (string, string, error)
	newNotifier    func() notify.Notifier // nil (testes): sem notificações
}

func defaultDeps() cliDeps {
	return cliDeps{
		newInspector: func(workDir string) agyInspector {
			cfg := agy.DefaultConfig()
			cfg.WorkDir = workDir
			return agy.New(cfg)
		},
		newCopier: func() tui.Copier {
			return clipboard.NewDefault()
		},
		clipboardTools: func() []string {
			return clipboard.NewDefault().AvailableTools()
		},
		lookPath:    exec.LookPath,
		newNotifier: notify.NewDesktop,
		runCmd: func(ctx context.Context, dir, name string, args ...string) (string, string, error) {
			cmd := exec.CommandContext(ctx, name, args...)
			cmd.Dir = dir
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			err := cmd.Run()
			return stdout.String(), stderr.String(), err
		},
	}
}

type modelEntry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Group    string `json:"group,omitempty"`
	FiveHour *int   `json:"five_hour_pct,omitempty"`
	Weekly   *int   `json:"weekly_pct,omitempty"`
}

func newModelsCmd(dir string, deps cliDeps) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "models",
		Short: "Lista modelos disponíveis no Antigravity (agy)",
		RunE: func(cmd *cobra.Command, args []string) error {
			insp := deps.newInspector(dir)
			models, err := insp.ListModels(cmd.Context())
			if err != nil {
				return fmt.Errorf("models: %w", err)
			}
			info, _ := insp.Info(cmd.Context())

			entries := enrichModelEntries(models, info)
			out := cmd.OutOrStdout()
			if asJSON {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				return enc.Encode(entries)
			}
			if len(entries) == 0 {
				fmt.Fprintln(out, "nenhum modelo encontrado")
				return nil
			}

			w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "ID\tNOME\tGRUPO\tCOTA(5H)\tCOTA(SEMANA)")
			for _, m := range entries {
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
					m.ID, m.Name, orDash(m.Group), fmtPct(m.FiveHour), fmtPct(m.Weekly))
			}
			return w.Flush()
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "saída em JSON")
	return cmd
}

func enrichModelEntries(models []agy.ModelInfo, info agent.Info) []modelEntry {
	entries := make([]modelEntry, 0, len(models))
	for _, m := range models {
		group := quotaGroupForModel(m.ID)
		entry := modelEntry{
			ID:    m.ID,
			Name:  m.Name,
			Group: group,
		}
		for _, q := range info.Quota {
			if q.Group != group {
				continue
			}
			pct := q.RemainingPct
			switch q.Window {
			case "5h":
				entry.FiveHour = &pct
			case "weekly":
				entry.Weekly = &pct
			}
		}
		entries = append(entries, entry)
	}
	return entries
}

func quotaGroupForModel(modelID string) string {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	switch {
	case strings.HasPrefix(lower, "gemini"):
		return "Gemini Models"
	case strings.HasPrefix(lower, "claude"), strings.HasPrefix(lower, "gpt"):
		return "Claude and GPT models"
	default:
		return ""
	}
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func fmtPct(p *int) string {
	if p == nil {
		return "—"
	}
	return fmt.Sprintf("%d%%", *p)
}
