package main

import (
	"context"
	"slices"
	"testing"

	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/config"
	"github.com/jangustavo/valete/internal/orchestrator"
)

func TestPermissionGranterUpdatesAgentAndPersistsConfig(t *testing.T) {
	t.Run("persiste em preset ativo", func(t *testing.T) {
		dir := t.TempDir()
		cfgPath := config.DefaultPath(dir)
		initial := config.Config{
			DefaultPreset: "deploy",
			Presets: map[string]config.Preset{
				"deploy": {
					Dev: config.RoleConfig{Agent: "agy", Model: "gemini-4-hydrogen-low"},
					QA:  config.RoleConfig{Agent: "opencode"},
				},
			},
		}
		if err := config.Save(cfgPath, initial); err != nil {
			t.Fatalf("Save: %v", err)
		}

		dev := agy.New(agy.DefaultConfig())
		qa := agy.New(agy.DefaultConfig())
		granter := newPermissionGranter(execOptions{dir: dir, workDir: dir}, dev, qa)

		if err := granter(context.Background(), "dev", []string{"vercel", "gh"}, orchestrator.PermissionAllowAlways); err != nil {
			t.Fatalf("granter: %v", err)
		}

		loaded, _, err := config.Load("", dir)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		gotAllow := loaded.Presets["deploy"].Dev.Allow
		if !slices.Contains(gotAllow, "vercel") || !slices.Contains(gotAllow, "gh") {
			t.Fatalf("preset dev.allow = %q, esperava vercel e gh", gotAllow)
		}
	})

	t.Run("cria config raiz quando nao existe", func(t *testing.T) {
		dir := t.TempDir()
		dev := agy.New(agy.DefaultConfig())
		qa := agy.New(agy.DefaultConfig())
		granter := newPermissionGranter(execOptions{dir: dir, workDir: dir}, dev, qa)

		if err := granter(context.Background(), "qa", []string{"npm run preview"}, orchestrator.PermissionAllowAlways); err != nil {
			t.Fatalf("granter qa: %v", err)
		}
		loaded, _, err := config.Load("", dir)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if !slices.Contains(loaded.QA.Allow, "npm run preview") {
			t.Fatalf("qa.allow = %q", loaded.QA.Allow)
		}
	})

	t.Run("allow once nao escreve disco", func(t *testing.T) {
		dir := t.TempDir()
		dev := agy.New(agy.DefaultConfig())
		qa := agy.New(agy.DefaultConfig())
		granter := newPermissionGranter(execOptions{dir: dir, workDir: dir}, dev, qa)

		if err := granter(context.Background(), "dev", []string{"vercel"}, orchestrator.PermissionAllowOnce); err != nil {
			t.Fatalf("granter once: %v", err)
		}
		_, cfgFile, err := config.Load("", dir)
		if err != nil || cfgFile != "" {
			t.Fatalf("AllowOnce não deveria criar config.json (cfgFile=%q err=%v)", cfgFile, err)
		}
	})
}
