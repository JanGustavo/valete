package main

import (
	"context"
	"strings"
	"sync"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/config"
	"github.com/jangustavo/valete/internal/orchestrator"
)

type permissionUpdater interface {
	AddAllowRules(rules ...string)
	EnableSkipPermissions()
}

func newPermissionGranter(opts execOptions, dev, qa agent.Agent) func(context.Context, string, []string, orchestrator.PermissionDecision) error {
	var cfgMu sync.Mutex
	return func(_ context.Context, role string, rules []string, decision orchestrator.PermissionDecision) error {
		target := dev
		if role == "qa" {
			target = qa
		}
		if updater, ok := target.(permissionUpdater); ok {
			switch decision {
			case orchestrator.PermissionAllowOnce, orchestrator.PermissionAllowAlways:
				if len(rules) > 0 {
					updater.AddAllowRules(rules...)
				} else {
					updater.EnableSkipPermissions()
				}
			case orchestrator.PermissionAllowAll:
				updater.EnableSkipPermissions()
			}
		}

		if decision == orchestrator.PermissionAllowAlways && len(rules) > 0 {
			cfgMu.Lock()
			defer cfgMu.Unlock()
			return persistRoleAllowRules(opts, role, rules)
		}
		return nil
	}
}

func persistRoleAllowRules(opts execOptions, role string, rules []string) error {
	cfg, cfgFile, err := config.Load(opts.configPath, opts.workDir, opts.dir)
	if err != nil {
		return err
	}
	targetPath := cfgFile
	if targetPath == "" {
		baseDir := opts.workDir
		if baseDir == "" {
			baseDir = opts.dir
		}
		targetPath = config.DefaultPath(baseDir)
	}

	presetName := strings.TrimSpace(opts.profile)
	if presetName == "" {
		presetName = strings.TrimSpace(opts.preset)
	}
	if presetName == "" {
		presetName = strings.TrimSpace(cfg.DefaultPreset)
	}

	if presetName != "" {
		if p, ok := cfg.Presets[presetName]; ok {
			if role == "qa" {
				p.QA.Allow = appendUniqueRules(p.QA.Allow, rules...)
			} else {
				p.Dev.Allow = appendUniqueRules(p.Dev.Allow, rules...)
			}
			cfg.Presets[presetName] = p
			return config.Save(targetPath, cfg)
		}
	}

	if role == "qa" {
		cfg.QA.Allow = appendUniqueRules(cfg.QA.Allow, rules...)
	} else {
		cfg.Dev.Allow = appendUniqueRules(cfg.Dev.Allow, rules...)
	}
	return config.Save(targetPath, cfg)
}

func appendUniqueRules(base []string, extra ...string) []string {
	seen := make(map[string]bool, len(base)+len(extra))
	var out []string
	for _, r := range base {
		if r != "" && !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	for _, r := range extra {
		r = strings.TrimSpace(r)
		if r != "" && !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}
