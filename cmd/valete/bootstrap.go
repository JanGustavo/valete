package main

import (
	"bytes"
	"context"
	"fmt"
	"github.com/jangustavo/valete/internal/notify"
	"sync"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/orchestrator"
	"github.com/jangustavo/valete/internal/state"
	"github.com/jangustavo/valete/internal/tui"
)

type preparedExecution struct {
	dev      agent.Agent
	qa       agent.Agent
	devInfo  agent.Info
	qaInfo   agent.Info
	orch     *orchestrator.Orchestrator
	events   <-chan orchestrator.Event
	starter  *tuiTaskStarter
	warnings []string
}

// resolveRolesModelsAndQuota consulta `agy models` e `agy usage` no máximo
// uma vez cada (em paralelo), evitando múltiplos subprocessos sequenciais.
func resolveRolesModelsAndQuota(
	ctx context.Context,
	insp agyInspector,
	devRole, qaRole roleOptions,
	warnPct int,
	skipModelCheck bool,
) (roleOptions, roleOptions, agent.Info, []string, error) {
	if insp == nil || (devRole.name != "agy" && qaRole.name != "agy") {
		return devRole, qaRole, agent.Info{}, nil, nil
	}

	var (
		wg         sync.WaitGroup
		catalog    []agy.ModelInfo
		catalogErr error
		usageInfo  agent.Info
		usageErr   error
	)

	if !skipModelCheck {
		wg.Add(1)
		go func() {
			defer wg.Done()
			catalog, catalogErr = insp.ListModels(ctx)
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		usageInfo, usageErr = insp.Info(ctx)
	}()
	wg.Wait()

	if !skipModelCheck && catalogErr != nil {
		role := "dev"
		model := devRole.model
		if devRole.name != "agy" {
			role, model = "qa", qaRole.model
		}
		return devRole, qaRole, agent.Info{}, nil, fmt.Errorf("%s: validar modelo %q: %w", role, model, catalogErr)
	}

	var warnBuf bytes.Buffer
	if devRole.name == "agy" {
		resolved, err := validateRoleWithData("dev", devRole.model, devRole.fallbackModel, catalog, usageInfo, usageErr == nil, warnPct, skipModelCheck, &warnBuf)
		if err != nil {
			return devRole, qaRole, agent.Info{}, nil, err
		}
		devRole = applyResolvedModel(devRole, resolved)
	}
	if qaRole.name == "agy" {
		resolved, err := validateRoleWithData("qa", qaRole.model, qaRole.fallbackModel, catalog, usageInfo, usageErr == nil, warnPct, skipModelCheck, &warnBuf)
		if err != nil {
			return devRole, qaRole, agent.Info{}, nil, err
		}
		qaRole = applyResolvedModel(qaRole, resolved)
	}

	var warnings []string
	for _, line := range splitNonEmptyLines(warnBuf.String()) {
		warnings = append(warnings, line)
	}
	return devRole, qaRole, usageInfo, warnings, nil
}

func validateRoleWithData(
	role, modelID, fallbackModel string,
	catalog []agy.ModelInfo,
	usageInfo agent.Info,
	hasUsage bool,
	warnPct int,
	skipModelCheck bool,
	errOut *bytes.Buffer,
) (string, error) {
	if !skipModelCheck && len(catalog) > 0 && !hasModel(catalog, modelID) {
		return "", withExitCode(exitUsage, fmt.Errorf(
			"%s: modelo %q não encontrado em `agy models`; rode `valete models` para listar os disponíveis",
			role, modelID))
	}
	if !hasUsage {
		return modelID, nil
	}
	return applyQuotaCheck(role, modelID, fallbackModel, catalog, usageInfo, warnPct, skipModelCheck, errOut)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func buildRoleInfo(ctx context.Context, a agent.Agent, r roleOptions, sharedQuota []agent.QuotaLine) agent.Info {
	if r.name != "agy" {
		info, _ := a.Info(ctx)
		return info
	}
	return agent.Info{
		Model:  r.model,
		Effort: roleEffort(r),
		Quota:  append([]agent.QuotaLine(nil), sharedQuota...),
	}
}

func prepareExecution(
	ctx context.Context,
	opts execOptions,
	devRole, qaRole roleOptions,
	deps cliDeps,
	warnPct int,
) (preparedExecution, error) {
	var insp agyInspector
	if devRole.name == "agy" || qaRole.name == "agy" {
		insp = deps.newInspector(opts.workDir)
	}
	devRole, qaRole, usageInfo, warnings, err := resolveRolesModelsAndQuota(ctx, insp, devRole, qaRole, warnPct, opts.skipModelCheck)
	if err != nil {
		return preparedExecution{}, err
	}
	dev, err := buildAgent(devRole)
	if err != nil {
		return preparedExecution{}, err
	}
	qa, err := buildAgent(qaRole)
	if err != nil {
		return preparedExecution{}, err
	}
	if qaRole.name == "fake" {
		qa = &fakeQA{Agent: qa, root: opts.workDir}
	}

	h := handoff.New(opts.workDir)
	var diffSnapshot func(context.Context) string
	if !opts.noDiff {
		diffSnapshot = orchestrator.GitDiffSnapshot(opts.workDir)
	}
	effTimeout, _ := resolveTimeout(opts.timeout, devRole.name == "agy" || qaRole.name == "agy")
	for _, rt := range []roleOptions{devRole, qaRole} {
		if rt.printTimeout > effTimeout {
			effTimeout = rt.printTimeout
		}
	}
	o := &orchestrator.Orchestrator{
		Dev:                 dev,
		QA:                  qa,
		Store:               state.NewFileStore(opts.dir),
		Handoff:             h,
		MaxAttempts:         opts.maxAttempts,
		Timeout:             effTimeout,
		LogDir:              opts.logDir,
		DiffSnapshot:        diffSnapshot,
		DisablePersistentQA: opts.freshQA,
		Meta: orchestrator.TaskMeta{
			WorkDir:  opts.workDir,
			DevAgent: devRole.name,
			QAAgent:  qaRole.name,
			DevModel: devRole.model,
			QAModel:  qaRole.model,
		},
	}
	if opts.useTUI {
		o.OnPermissionGrant = newPermissionGranter(opts, dev, qa)
	}

	var events <-chan orchestrator.Event
	if opts.resumeTaskID != "" {
		events, err = o.Resume(ctx, opts.resumeTaskID)
	} else {
		events, err = o.Run(ctx, opts.goal)
	}
	if err != nil {
		return preparedExecution{}, err
	}
	notifier := deps.notifier(opts)
	events = notify.Watch(ctx, events, notifier, notify.Task{Goal: opts.goal, TaskID: opts.resumeTaskID})

	return preparedExecution{
		dev:      dev,
		qa:       qa,
		devInfo:  buildRoleInfo(ctx, dev, devRole, usageInfo.Quota),
		qaInfo:   buildRoleInfo(ctx, qa, qaRole, usageInfo.Quota),
		orch:     o,
		events:   events,
		starter:  &tuiTaskStarter{o: o, notify: notifier},
		warnings: warnings,
	}, nil
}

type tuiSessionBootstrapper struct {
	opts    execOptions
	devRole roleOptions
	qaRole  roleOptions
	deps    cliDeps
	warnPct int

	mu       sync.Mutex
	initial  <-chan orchestrator.Event
	starter  *tuiTaskStarter
	prepared bool
}

func (b *tuiSessionBootstrapper) Bootstrap(ctx context.Context) (tui.InitResult, error) {
	prep, err := prepareExecution(ctx, b.opts, b.devRole, b.qaRole, b.deps, b.warnPct)
	if err != nil {
		return tui.InitResult{}, err
	}
	b.mu.Lock()
	b.initial = prep.events
	b.starter = prep.starter
	b.prepared = true
	b.mu.Unlock()

	return tui.InitResult{
		DevName:  prep.dev.Name(),
		QAName:   prep.qa.Name(),
		DevInfo:  prep.devInfo,
		QAInfo:   prep.qaInfo,
		Events:   prep.events,
		Starter:  prep.starter,
		Warnings: prep.warnings,
	}, nil
}

func (b *tuiSessionBootstrapper) drainAll() {
	b.mu.Lock()
	initCh := b.initial
	starter := b.starter
	b.mu.Unlock()
	if starter != nil {
		starter.drainAll(initCh)
	} else if initCh != nil {
		for range initCh {
		}
	}
}

func splitNonEmptyLines(s string) []string {
	var out []string
	for _, line := range bytes.Split([]byte(s), []byte("\n")) {
		trimmed := string(bytes.TrimSpace(line))
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
