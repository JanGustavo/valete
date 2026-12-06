package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/config"
	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/state"
	"github.com/jangustavo/valete/internal/tui"
)

type execOptions struct {
	cmdName        string
	dir            string
	workDir        string
	logDir         string
	configPath     string
	preset         string
	profile        string
	goal           string
	resumeTaskID   string
	maxAttempts    int
	timeout        time.Duration
	useTUI         bool
	asJSON         bool
	copyResult     bool
	skipModelCheck bool
	devName        string
	qaName         string
	devModel       string
	qaModel        string
	devEffort      string
	qaEffort       string
	allow          []string
	skipPerms      bool
	noDiff         bool
	freshQA        bool
	noNotify       bool
}

func runTaskExecution(cmd *cobra.Command, opts execOptions, deps cliDeps) error {
	ctx := cmd.Context()
	errOut := cmd.ErrOrStderr()
	out := cmd.OutOrStdout()

	if opts.workDir == "" {
		opts.workDir = opts.dir
	}
	if opts.logDir == "" {
		opts.logDir = filepath.Join(opts.workDir, ".valete", "logs")
	}

	cfg, _, err := config.Load(opts.configPath, opts.workDir, opts.dir)
	if err != nil {
		return withExitCode(exitUsage, fmt.Errorf("%s: %w", opts.cmdName, err))
	}
	presetName := opts.preset
	if opts.profile != "" {
		if presetName != "" && presetName != opts.profile {
			return withExitCode(exitUsage, fmt.Errorf("%s: --preset (%q) e --profile (%q) conflitam; use apenas um", opts.cmdName, presetName, opts.profile))
		}
		presetName = opts.profile
	}
	devCfg, qaCfg, warnPct, err := cfg.Resolve(presetName)
	if err != nil {
		return withExitCode(exitUsage, fmt.Errorf("%s: %w", opts.cmdName, err))
	}

	devRole, err := mergeRoleOptions(cmd, "dev", opts, devCfg)
	if err != nil {
		return withExitCode(exitUsage, fmt.Errorf("%s: %w", opts.cmdName, err))
	}
	qaRole, err := mergeRoleOptions(cmd, "qa", opts, qaCfg)
	if err != nil {
		return withExitCode(exitUsage, fmt.Errorf("%s: %w", opts.cmdName, err))
	}

	if err := checkAgentFlags(devRole.name, devRole.model, qaRole.name, qaRole.model); err != nil {
		return withExitCode(exitUsage, fmt.Errorf("%s: %w", opts.cmdName, err))
	}
	if err := validateRoleEfforts(devRole, qaRole); err != nil {
		return withExitCode(exitUsage, fmt.Errorf("%s: %w", opts.cmdName, err))
	}

	usesAgy := devRole.name == "agy" || qaRole.name == "agy"
	effectiveTimeout, raised := resolveTimeout(opts.timeout, usesAgy)
	for _, roleTimeout := range []time.Duration{devRole.printTimeout, qaRole.printTimeout} {
		if roleTimeout > effectiveTimeout {
			effectiveTimeout = roleTimeout
			raised = true
		}
	}
	if raised {
		fmt.Fprintf(errOut,
			"aviso: --timeout %s é menor que o print-timeout do agy (%s); usando %s\n",
			opts.timeout, effectiveTimeout, effectiveTimeout)
	}

	if opts.skipPerms {
		fmt.Fprintf(errOut,
			"\x1b[31maviso: --skip-permissions habilita --dangerously-skip-permissions: o agente executará comandos sem confirmação\x1b[0m\n")
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	if opts.useTUI {
		boot := &tuiSessionBootstrapper{
			opts:    opts,
			devRole: devRole,
			qaRole:  qaRole,
			deps:    deps,
			warnPct: warnPct,
		}
		return runWithTUI(runCtx, cancel, devRole, qaRole, opts.cmdName, opts.goal, opts.resumeTaskID, opts.workDir, handoff.New(opts.workDir), boot, deps, opts.copyResult, out, errOut)
	}

	prep, err := prepareExecution(runCtx, opts, devRole, qaRole, deps, warnPct)
	if err != nil {
		return fmt.Errorf("%s: %w", opts.cmdName, err)
	}
	for _, w := range prep.warnings {
		fmt.Fprintln(errOut, w)
	}
	return streamEvents(ctx, out, errOut, prep.events, opts, prep.orch.Handoff.(*handoff.Handoff), deps)
}

func runWithTUI(
	ctx context.Context,
	cancel context.CancelFunc,
	devRole, qaRole roleOptions,
	cmdName, goal, taskID, workDir string,
	h *handoff.Handoff,
	boot *tuiSessionBootstrapper,
	deps cliDeps,
	copyResult bool,
	out, errOut io.Writer,
) error {
	var changesReader tui.ChangesReader
	if workDir != "" {
		changesReader = gitChangesReader{workDir: workDir, baseline: snapshotChanges(ctx, workDir)}
	}

	res, runErr := tui.Run(ctx, tui.Config{
		DevName:       devRole.name,
		QAName:        qaRole.name,
		DevInfo:       agent.Info{Model: devRole.model, Effort: roleEffort(devRole)},
		QAInfo:        agent.Info{Model: qaRole.model, Effort: roleEffort(qaRole)},
		Goal:          goal,
		TaskID:        taskID,
		Clipboard:     deps.newCopier(),
		ReportReader:  h,
		ChangesReader: changesReader,
		Bootstrapper:  boot,
		RunCtx:        ctx,
	})
	cancel()
	boot.drainAll()

	if res.TaskID != "" {
		taskID = res.TaskID
	}
	if copyResult && taskID != "" {
		copyFinalOutput(ctx, h, taskID, "", runErr, deps.newCopier(), errOut)
	}
	if runErr != nil {
		return fmt.Errorf("%s: %w", cmdName, runErr)
	}
	if taskID != "" && res.Status != "" {
		fmt.Fprintf(out, "tarefa %s: %s\n", taskID, res.Status)
	}
	return nil
}

func streamEvents(
	ctx context.Context,
	out, errOut io.Writer,
	events <-chan orchestrator.Event,
	opts execOptions,
	h *handoff.Handoff,
	deps cliDeps,
) error {
	var (
		taskID      string
		final       state.Status
		lastErr     error
		lastDevText strings.Builder
	)

	var enc *json.Encoder
	if opts.asJSON {
		enc = json.NewEncoder(out)
	}

	for ev := range events {
		if taskID == "" && ev.TaskID != "" {
			taskID = ev.TaskID
		}
		switch ev.Kind {
		case orchestrator.EventState:
			final = ev.Status
			if enc != nil {
				writeJSONLine(enc, runJSONEvent{Type: "state", TaskID: ev.TaskID, Status: string(ev.Status)})
			} else {
				fmt.Fprintf(out, "estado: %s\n", ev.Status)
			}
		case orchestrator.EventAttempt:
			lastDevText.Reset()
			if enc != nil {
				writeJSONLine(enc, runJSONEvent{Type: "attempt", TaskID: ev.TaskID, Attempt: ev.Attempt})
			} else {
				fmt.Fprintf(out, "tentativa %d\n", ev.Attempt)
			}
		case orchestrator.EventText:
			if ev.Role == "dev" {
				lastDevText.WriteString(ev.Text)
			}
			if text := strings.TrimSpace(ev.Text); text != "" {
				if enc != nil {
					writeJSONLine(enc, runJSONEvent{Type: "text", TaskID: ev.TaskID, Role: ev.Role, Text: ev.Text})
				} else {
					fmt.Fprintf(out, "[%s] %s\n", ev.Role, text)
				}
			}
		case orchestrator.EventUsage:
			if enc != nil {
				writeJSONLine(enc, runJSONEvent{Type: "usage", TaskID: ev.TaskID, Role: ev.Role, Usage: ev.Usage})
			} else if ev.Usage.CacheRead > 0 {
				fmt.Fprintf(out, "[%s] tokens: %d (cache: %d)\n", ev.Role, ev.Usage.Total, ev.Usage.CacheRead)
			} else {
				fmt.Fprintf(out, "[%s] tokens: %d\n", ev.Role, ev.Usage.Total)
			}
		case orchestrator.EventError:
			lastErr = ev.Err
			if enc != nil {
				writeJSONLine(enc, runJSONEvent{Type: "error", TaskID: ev.TaskID, Role: ev.Role, Attempt: ev.Attempt, Error: ev.Err.Error()})
			} else {
				fmt.Fprintf(errOut, "erro: %v\n", ev.Err)
			}
		}
	}

	if opts.copyResult {
		copyFinalOutput(ctx, h, taskID, lastDevText.String(), lastErr, deps.newCopier(), errOut)
	}

	if final == state.StatusFailed {
		if lastErr != nil {
			return fmt.Errorf("%s: tarefa %s terminou em %s: %w", opts.cmdName, taskID, final, lastErr)
		}
		return fmt.Errorf("%s: tarefa %s terminou em %s", opts.cmdName, taskID, final)
	}
	if enc != nil {
		writeJSONLine(enc, runJSONEvent{Type: "summary", TaskID: taskID, Status: string(final)})
	} else {
		fmt.Fprintf(out, "tarefa %s: %s\n", taskID, final)
	}
	return nil
}

func copyFinalOutput(ctx context.Context, h *handoff.Handoff, taskID, devText string, lastErr error, copier tui.Copier, errOut io.Writer) {
	if copier == nil {
		return
	}
	var payload string
	if taskID != "" && h != nil {
		if raw, err := h.ReadRawReport(ctx, taskID); err == nil && strings.TrimSpace(raw) != "" {
			payload = raw
		}
	}
	if payload == "" && strings.TrimSpace(devText) != "" {
		payload = strings.TrimSpace(devText)
	}
	if payload == "" && lastErr != nil {
		payload = lastErr.Error()
	}
	if strings.TrimSpace(payload) == "" {
		return
	}
	method, err := copier.Copy(ctx, payload)
	if err != nil {
		fmt.Fprintf(errOut, "aviso: copiar resultado: %v\n", err)
		return
	}
	fmt.Fprintf(errOut, "resultado copiado para clipboard (%s)\n", method)
}

func mergeRoleOptions(cmd *cobra.Command, role string, opts execOptions, cfg config.RoleConfig) (roleOptions, error) {
	out := roleOptions{
		name:            cfg.Agent,
		model:           cfg.Model,
		effort:          cfg.Effort,
		fallbackModel:   cfg.FallbackModel,
		mode:            cfg.Mode,
		sandbox:         cfg.Sandbox,
		allow:           append([]string(nil), cfg.Allow...),
		skipPermissions: opts.skipPerms,
		workDir:         opts.workDir,
		logDir:          opts.logDir,
		role:            role,
	}
	if d, err := cfg.ParseTimeout(); err != nil {
		return roleOptions{}, err
	} else if d > 0 {
		out.printTimeout = d
	}

	var flagName, flagModel, flagEffort string
	var agentFlag, modelFlag, effortFlag string
	if role == "dev" {
		flagName, flagModel, flagEffort = "dev", "dev-model", "dev-effort"
		agentFlag, modelFlag, effortFlag = opts.devName, opts.devModel, opts.devEffort
	} else {
		flagName, flagModel, flagEffort = "qa", "qa-model", "qa-effort"
		agentFlag, modelFlag, effortFlag = opts.qaName, opts.qaModel, opts.qaEffort
	}

	if cmd.Flags().Changed(flagName) || (opts.resumeTaskID != "" && agentFlag != "") || out.name == "" {
		if agentFlag != "" {
			out.name = agentFlag
		}
	}
	if out.name == "" {
		out.name = "fake"
	}
	modelChanged := cmd.Flags().Changed(flagModel) || (opts.resumeTaskID != "" && modelFlag != "") || (out.model == "" && modelFlag != "")
	if modelChanged {
		out.model = modelFlag
	}
	if cmd.Flags().Changed(flagEffort) || (out.effort == "" && effortFlag != "") {
		out.effort = effortFlag
	} else if modelChanged && out.name == "agy" && agy.ValidateModelEffort(out.model, out.effort) != nil {
		out.effort = ""
	}
	if len(opts.allow) > 0 {
		out.allow = append(out.allow, opts.allow...)
	}
	return out, nil
}

func validateRoleEfforts(roles ...roleOptions) error {
	for _, r := range roles {
		if r.name != "agy" {
			continue
		}
		if err := agy.ValidateModelEffort(r.model, r.effort); err != nil {
			return fmt.Errorf("%s: %w", r.role, err)
		}
	}
	return nil
}

func applyResolvedModel(r roleOptions, resolved string) roleOptions {
	if resolved == r.model {
		return r
	}
	r.model = resolved
	if agy.ValidateModelEffort(r.model, r.effort) != nil {
		r.effort = ""
	}
	return r
}
