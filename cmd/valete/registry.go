package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/agent/claude"
	"github.com/jangustavo/valete/internal/agent/fake"
	"github.com/jangustavo/valete/internal/agent/opencode"
	"github.com/jangustavo/valete/internal/agent/registry"
)

const passedReport = "---\nstatus: passed\n---\nImplementação simulada aprovada pelo QA fake.\n"

// defaultTimeout é o limite padrão da tarefa inteira.
const defaultTimeout = 30 * time.Minute

type roleOptions struct {
	name            string
	model           string
	effort          string
	fallbackModel   string
	mode            string
	sandbox         *bool
	printTimeout    time.Duration
	allow           []string
	skipPermissions bool
	workDir         string
	logDir          string
	role            string
}

func buildAgent(opts roleOptions) (agent.Agent, error) {
	reg, err := buildRoleRegistry(opts)
	if err != nil {
		return nil, err
	}
	return reg.New(opts.name)
}

// buildRegistry registra os adapters disponíveis: fake, agy, claude e opencode.
func buildRegistry(model, workDir, role, logDir string, allow []string, skipPermissions bool) (*registry.Registry, error) {
	return buildRoleRegistry(roleOptions{
		model:           model,
		workDir:         workDir,
		role:            role,
		logDir:          logDir,
		allow:           allow,
		skipPermissions: skipPermissions,
	})
}

func buildRoleRegistry(opts roleOptions) (*registry.Registry, error) {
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
		return nil, fmt.Errorf("registrar agentes: %w", err)
	}

	err = reg.Register("agy", func() (agent.Agent, error) {
		cfg := agy.DefaultConfig()
		cfg.Model = opts.model
		cfg.Effort = opts.effort
		cfg.WorkDir = opts.workDir
		cfg.Role = opts.role
		cfg.LogDir = opts.logDir
		if opts.mode != "" {
			cfg.Mode = opts.mode
		}
		if opts.sandbox != nil {
			cfg.Sandbox = *opts.sandbox
		}
		if opts.printTimeout > 0 {
			cfg.PrintTimeout = opts.printTimeout
		}
		cfg.AllowRules = append(cfg.AllowRules, opts.allow...)
		cfg.SkipPermissions = opts.skipPermissions
		return agy.New(cfg), nil
	})
	if err != nil {
		return nil, fmt.Errorf("registrar agentes: %w", err)
	}

	err = reg.Register("claude", func() (agent.Agent, error) {
		return claude.New(claudeConfig(opts)), nil
	})
	if err != nil {
		return nil, fmt.Errorf("registrar agentes: %w", err)
	}

	err = reg.Register("opencode", func() (agent.Agent, error) {
		return opencode.New(opencodeConfig(opts)), nil
	})
	if err != nil {
		return nil, fmt.Errorf("registrar agentes: %w", err)
	}
	return reg, nil
}

// opencodeConfig traduz as opções do papel para o adapter do OpenCode CLI.
func opencodeConfig(opts roleOptions) opencode.Config {
	cfg := opencode.DefaultConfig()
	cfg.Model = opts.model
	cfg.Effort = opts.effort
	cfg.WorkDir = opts.workDir
	cfg.Role = opts.role
	cfg.LogDir = opts.logDir
	if opts.mode != "" {
		cfg.Mode = opts.mode
	}
	if opts.printTimeout > 0 {
		cfg.TurnTimeout = opts.printTimeout
	}
	cfg.AllowRules = append(cfg.AllowRules, opts.allow...)
	cfg.SkipPermissions = opts.skipPermissions
	return cfg
}

// claudeConfig traduz as opções do papel para o adapter do Claude Code.
// O timeout do papel (config "timeout") limita cada turno.
func claudeConfig(opts roleOptions) claude.Config {
	cfg := claude.DefaultConfig()
	cfg.Model = opts.model
	cfg.Effort = opts.effort
	cfg.FallbackModel = opts.fallbackModel
	cfg.WorkDir = opts.workDir
	cfg.Role = opts.role
	cfg.LogDir = opts.logDir
	if opts.mode != "" {
		cfg.Mode = opts.mode
	}
	if opts.sandbox != nil {
		cfg.Sandbox = *opts.sandbox
	}
	if opts.printTimeout > 0 {
		cfg.TurnTimeout = opts.printTimeout
	}
	cfg.AllowRules = append(cfg.AllowRules, opts.allow...)
	cfg.SkipPermissions = opts.skipPermissions
	return cfg
}

// roleEffort devolve o esforço exibido no painel: no agy o esforço pode
// vir embutido no sufixo do ID do modelo; nos demais, só o configurado.
func roleEffort(r roleOptions) string {
	if r.name == "agy" {
		return firstNonEmpty(r.effort, agy.ModelEffort(r.model))
	}
	return r.effort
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
// carrega o esforço e não há default embutido no adapter. O claude usa o
// modelo padrão do Claude Code quando nenhum é informado.
func checkAgentFlags(devName, devModel, qaName, qaModel string) error {
	if devName == "agy" && strings.TrimSpace(devModel) == "" {
		return fmt.Errorf("--dev-model é obrigatório quando --dev é agy")
	}
	if qaName == "agy" && strings.TrimSpace(qaModel) == "" {
		return fmt.Errorf("--qa-model é obrigatório quando --qa é agy")
	}
	return nil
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
