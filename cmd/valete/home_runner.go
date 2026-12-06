package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/jangustavo/valete/internal/config"
	"github.com/jangustavo/valete/internal/guide"
	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/state"
)

func loadHubSnapshot(ctx context.Context, dir string) (hubSnapshot, error) {
	h := handoff.New(dir)
	if _, err := h.EnsureDefaultContexts(ctx); err != nil {
		return hubSnapshot{}, err
	}

	cfg, _, _ := config.Load("", dir)
	devCfg, qaCfg, _, _ := cfg.Resolve("")
	profileLabel := cfg.DefaultPreset
	if profileLabel == "" {
		profileLabel = "(raiz / padrão)"
	}
	var profItems []profileSummaryItem
	var profTags []string
	for _, name := range cfg.PresetNames() {
		p := cfg.Presets[name]
		active := cfg.DefaultPreset == name
		profItems = append(profItems, profileSummaryItem{
			name:   name,
			active: active,
			dev:    formatRoleSummary(p.Dev),
			qa:     formatRoleSummary(p.QA),
		})
		if active {
			profTags = append(profTags, "*"+name)
		} else {
			profTags = append(profTags, name)
		}
	}
	profilesLine := "nenhum perfil salvo ainda"
	if len(profTags) > 0 {
		profilesLine = strings.Join(profTags, ", ")
	}

	store := state.NewFileStore(dir)
	tasks, _ := store.List(ctx)
	var resumable *state.Task
	for i := range tasks {
		t := tasks[i]
		if t.Status == state.StatusCompleted {
			continue
		}
		if resumable == nil || t.UpdatedAt.After(resumable.UpdatedAt) {
			copyTask := t
			resumable = &copyTask
		}
	}

	var qaSess []string
	for _, ag := range []string{"agy", "claude", "opencode", "fake"} {
		if sid, _ := store.GetProjectQASession(ctx, ag); sid != "" {
			qaSess = append(qaSess, fmt.Sprintf("%s (%s)", ag, truncateID(sid)))
		}
	}
	qaSessionLabel := "nova sessão na próxima tarefa"
	if len(qaSess) > 0 {
		qaSessionLabel = "ativa — " + strings.Join(qaSess, ", ")
	}

	ctxs := make(map[string]string, 3)
	paths := make(map[string]string, 3)
	for _, sc := range contextTabScopes {
		txt, _ := h.ReadRoleContext(ctx, sc)
		p, _ := h.RoleContextPath(sc)
		ctxs[sc] = txt
		paths[sc] = p
	}

	return hubSnapshot{
		dir:          dir,
		profileLabel: profileLabel,
		profilesLine: profilesLine,
		profiles:     profItems,
		devSummary:   formatRoleSummary(devCfg),
		qaSummary:    formatRoleSummary(qaCfg),
		qaSession:    qaSessionLabel,
		resumable:    resumable,
		totalTasks:   len(tasks),
		contexts:     ctxs,
		contextPaths: paths,
	}, nil
}

func runHomeHub(cmd *cobra.Command, dir string, deps cliDeps) error {
	ctx := cmd.Context()
	for {
		snap, err := loadHubSnapshot(ctx, dir)
		if err != nil {
			return err
		}
		p := tea.NewProgram(newHomeModel(ctx, dir, deps, snap), tea.WithContext(ctx), tea.WithAltScreen())
		final, err := p.Run()
		if err != nil {
			return fmt.Errorf("hub: %w", err)
		}
		hm, ok := final.(homeModel)
		if !ok {
			return nil
		}
		switch hm.chosen.kind {
		case hubActionQuit:
			return nil
		case hubActionRun:
			sub := newRootCmdWithDeps(dir, deps)
			sub.SetOut(cmd.OutOrStdout())
			sub.SetErr(cmd.ErrOrStderr())
			sub.SetArgs([]string{"run", "--tui", "--goal", hm.chosen.goal})
			return sub.ExecuteContext(ctx)
		case hubActionResume:
			sub := newRootCmdWithDeps(dir, deps)
			sub.SetOut(cmd.OutOrStdout())
			sub.SetErr(cmd.ErrOrStderr())
			sub.SetArgs([]string{"resume", hm.chosen.taskID, "--tui"})
			return sub.ExecuteContext(ctx)
		case hubActionConfigure:
			cfg, _, err := config.Load("", dir)
			if err == nil {
				_ = runInteractiveConfigure(cmd, dir, config.DefaultPath(dir), cfg, deps, false, false)
			}
		case hubActionGuide:
			_ = guide.RunPager(ctx, guide.Raw())
		case hubActionEditFile:
			_ = openContextInEditor(ctx, dir, hm.chosen.scope)
		}
	}
}

func openContextInEditor(ctx context.Context, dir, scope string) error {
	path, err := handoff.New(dir).RoleContextPath(scope)
	if err != nil {
		return err
	}
	editor := firstNonEmpty(strings.TrimSpace(os.Getenv("VISUAL")), strings.TrimSpace(os.Getenv("EDITOR")))
	if editor == "" {
		return nil
	}
	c := exec.CommandContext(ctx, editor, path)
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	return c.Run()
}

func activateSavedProfile(dir, name string) error {
	cfg, path, err := config.Load("", dir)
	if err != nil {
		return err
	}
	if path == "" {
		path = config.DefaultPath(dir)
	}
	if err := cfg.UsePreset(name); err != nil {
		return err
	}
	return config.Save(path, cfg)
}

func deleteSavedProfile(dir, name string) error {
	cfg, path, err := config.Load("", dir)
	if err != nil {
		return err
	}
	if path == "" {
		path = config.DefaultPath(dir)
	}
	if err := cfg.DeletePreset(name); err != nil {
		return err
	}
	return config.Save(path, cfg)
}
