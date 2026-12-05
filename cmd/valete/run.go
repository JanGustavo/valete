package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/agent/fake"
	"github.com/jangustavo/valete/internal/agent/registry"
	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/state"
	"github.com/jangustavo/valete/internal/tui"
)

const passedReport = "---\nstatus: passed\n---\nImplementação simulada aprovada pelo QA fake.\n"

// defaultTimeout é o limite padrão da tarefa inteira.
const defaultTimeout = 30 * time.Minute

func newRunCmd(dir string) *cobra.Command {
	var (
		goal        string
		maxAttempts int
		useTUI      bool
		devName     string
		qaName      string
		devModel    string
		qaModel     string
		workDir     string
		timeout     time.Duration
		logDir      string
		allow       []string
		skipPerms   bool
	)

	cmd := &cobra.Command{
		Use:   "run",
		Short: "Executa uma tarefa com os agentes",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(goal) == "" {
				return fmt.Errorf("run: --goal é obrigatório")
			}
			if workDir == "" {
				workDir = dir
			}
			if logDir == "" {
				logDir = filepath.Join(workDir, ".valete", "logs")
			}
			if err := checkAgentFlags(devName, devModel, qaName, qaModel); err != nil {
				return fmt.Errorf("run: %w", err)
			}

			usesAgy := devName == "agy" || qaName == "agy"
			effective, raised := resolveTimeout(timeout, usesAgy)
			if raised {
				fmt.Fprintf(cmd.ErrOrStderr(),
					"aviso: --timeout %s é menor que o print-timeout do agy (%s); usando %s\n",
					timeout, effective, effective)
			}
			timeout = effective

			if skipPerms {
				fmt.Fprintf(cmd.ErrOrStderr(),
					"\x1b[31maviso: --skip-permissions habilita --dangerously-skip-permissions: o agente executará comandos sem confirmação\x1b[0m\n")
			}

			devReg, err := buildRegistry(devModel, workDir, "dev", logDir, allow, skipPerms)
			if err != nil {
				return err
			}
			dev, err := devReg.New(devName)
			if err != nil {
				return fmt.Errorf("run: %w", err)
			}

			qaReg, err := buildRegistry(qaModel, workDir, "qa", logDir, allow, skipPerms)
			if err != nil {
				return err
			}
			qa, err := qaReg.New(qaName)
			if err != nil {
				return fmt.Errorf("run: %w", err)
			}
			if qaName == "fake" {
				qa = &fakeQA{Agent: qa, root: workDir}
			}

			o := &orchestrator.Orchestrator{
				Dev:         dev,
				QA:          qa,
				Store:       state.NewFileStore(dir),
				Handoff:     handoff.New(workDir),
				MaxAttempts: maxAttempts,
				Timeout:     timeout,
				LogDir:      logDir,
			}

			events, err := o.Run(cmd.Context(), goal)
			if err != nil {
				return fmt.Errorf("run: %w", err)
			}

			if useTUI {
				devInfo, _ := dev.Info(cmd.Context())
				qaInfo, _ := qa.Info(cmd.Context())
				if err := tui.Run(cmd.Context(), tui.Config{
					DevName: dev.Name(),
					QAName:  qa.Name(),
					DevInfo: devInfo,
					QAInfo:  qaInfo,
					Goal:    goal,
					Events:  events,
				}); err != nil {
					return fmt.Errorf("run: %w", err)
				}
				return nil
			}

			out := cmd.OutOrStdout()
			errOut := cmd.ErrOrStderr()
			var (
				taskID  string
				final   state.Status
				lastErr error
			)
			for ev := range events {
				if taskID == "" && ev.TaskID != "" {
					taskID = ev.TaskID
				}
				switch ev.Kind {
				case orchestrator.EventState:
					final = ev.Status
					fmt.Fprintf(out, "estado: %s\n", ev.Status)
				case orchestrator.EventAttempt:
					fmt.Fprintf(out, "tentativa %d\n", ev.Attempt)
				case orchestrator.EventText:
					if text := strings.TrimSpace(ev.Text); text != "" {
						fmt.Fprintf(out, "[%s] %s\n", ev.Role, text)
					}
				case orchestrator.EventUsage:
					fmt.Fprintf(out, "[%s] tokens: %d\n", ev.Role, ev.Usage.Total)
				case orchestrator.EventError:
					lastErr = ev.Err
					fmt.Fprintf(errOut, "erro: %v\n", ev.Err)
				}
			}

			if final == state.StatusFailed {
				if lastErr != nil {
					return fmt.Errorf("run: tarefa %s terminou em %s: %w", taskID, final, lastErr)
				}
				return fmt.Errorf("run: tarefa %s terminou em %s", taskID, final)
			}
			fmt.Fprintf(out, "tarefa %s: %s\n", taskID, final)
			return nil
		},
	}

	cmd.Flags().StringVar(&goal, "goal", "", "objetivo da tarefa")
	cmd.Flags().IntVar(&maxAttempts, "max-attempts", 3, "tentativas máximas")
	cmd.Flags().BoolVar(&useTUI, "tui", false, "exibe o painel interativo")
	cmd.Flags().StringVar(&devName, "dev", "fake", "agente Dev: fake|agy")
	cmd.Flags().StringVar(&qaName, "qa", "fake", "agente QA: fake|agy")
	cmd.Flags().StringVar(&devModel, "dev-model", "", "modelo do agy para o Dev (ex.: gemini-4-hydrogen-low)")
	cmd.Flags().StringVar(&qaModel, "qa-model", "", "modelo do agy para o QA (ex.: gemini-4-hydrogen-low)")
	cmd.Flags().StringVar(&workDir, "workdir", "", "diretório de trabalho dos agentes (padrão: diretório atual)")
	cmd.Flags().DurationVar(&timeout, "timeout", defaultTimeout, "timeout da tarefa inteira")
	cmd.Flags().StringVar(&logDir, "log-dir", "", "diretório dos logs por turno (padrão: <workdir>/.valete/logs)")
	cmd.Flags().StringArrayVar(&allow, "allow", nil, `libera um comando literal no modo headless (repetível; ex.: --allow "go test")`)
	cmd.Flags().BoolVar(&skipPerms, "skip-permissions", false, "passa --dangerously-skip-permissions ao agy (inseguro)")
	return cmd
}

// resolveTimeout garante que o timeout da tarefa nunca seja menor que o
// print-timeout de um turno do agy. Devolve o valor efetivo e se houve ajuste.
func resolveTimeout(requested time.Duration, usesAgy bool) (time.Duration, bool) {
	if !usesAgy {
		return requested, false
	}
	min := agy.DefaultConfig().PrintTimeout
	if requested < min {
		return min, true
	}
	return requested, false
}

// checkAgentFlags exige modelo quando o agy é escolhido: o ID do modelo
// carrega o esforço e não há default embutido no adapter.
func checkAgentFlags(devName, devModel, qaName, qaModel string) error {
	if devName == "agy" && strings.TrimSpace(devModel) == "" {
		return fmt.Errorf("--dev-model é obrigatório quando --dev é agy")
	}
	if qaName == "agy" && strings.TrimSpace(qaModel) == "" {
		return fmt.Errorf("--qa-model é obrigatório quando --qa é agy")
	}
	return nil
}

// buildRegistry registra os adapters disponíveis: fake e agy.
func buildRegistry(model, workDir, role, logDir string, allow []string, skipPermissions bool) (*registry.Registry, error) {
	reg := registry.New()

	err := reg.Register("fake", func() (agent.Agent, error) {
		return fake.New(fake.Config{
			Info: agent.Info{Model: "fake", Effort: "médio"},
			Replies: []fake.Reply{{
				Text:  "implementação simulada",
				Usage: &agent.Usage{Input: 10, Output: 20, Total: 30},
			}},
		}), nil
	})
	if err != nil {
		return nil, fmt.Errorf("run: registrar agentes: %w", err)
	}

	err = reg.Register("agy", func() (agent.Agent, error) {
		cfg := agy.DefaultConfig()
		cfg.Model = model
		cfg.WorkDir = workDir
		cfg.Role = role
		cfg.LogDir = logDir
		cfg.AllowRules = append(cfg.AllowRules, allow...)
		cfg.SkipPermissions = skipPermissions
		return agy.New(cfg), nil
	})
	if err != nil {
		return nil, fmt.Errorf("run: registrar agentes: %w", err)
	}

	return reg, nil
}

// fakeQA simula o QA real: o FakeAgent não escreve arquivos, então este
// wrapper grava um report.md aprovado antes de delegar a execução.
type fakeQA struct {
	agent.Agent
	root string
}

func (q *fakeQA) Send(ctx context.Context, req agent.Request) (<-chan agent.Event, error) {
	if err := writePassedReport(q.root); err != nil {
		return nil, err
	}
	return q.Agent.Send(ctx, req)
}

func writePassedReport(root string) error {
	dir, err := newestTaskDir(root)
	if err != nil {
		return fmt.Errorf("run: localizar tarefa: %w", err)
	}
	path := filepath.Join(dir, "report.md")
	if err := os.WriteFile(path, []byte(passedReport), 0o644); err != nil {
		return fmt.Errorf("run: gravar report: %w", err)
	}
	return nil
}

func newestTaskDir(root string) (string, error) {
	matches, err := filepath.Glob(filepath.Join(root, ".valete", "tasks", "*"))
	if err != nil {
		return "", err
	}

	var (
		newest    string
		newestMod time.Time
	)
	for _, match := range matches {
		info, err := os.Stat(match)
		if err != nil || !info.IsDir() {
			continue
		}
		if newest == "" || info.ModTime().After(newestMod) {
			newest = match
			newestMod = info.ModTime()
		}
	}
	if newest == "" {
		return "", fmt.Errorf("nenhuma tarefa encontrada")
	}
	return newest, nil
}
