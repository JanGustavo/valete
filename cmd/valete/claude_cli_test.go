package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/cobra"

	"github.com/jangustavo/valete/internal/agent"
	"github.com/jangustavo/valete/internal/agent/claude"
	"github.com/jangustavo/valete/internal/config"
)

func TestClaudeConfigFromRole(t *testing.T) {
	sandbox := true
	cfg := claudeConfig(roleOptions{
		model:           "opus",
		effort:          "high",
		fallbackModel:   "sonnet",
		mode:            "plan",
		sandbox:         &sandbox,
		printTimeout:    7 * time.Minute,
		allow:           []string{"go mod tidy"},
		skipPermissions: true,
		workDir:         "/proj",
		logDir:          "/proj/.valete/logs",
		role:            "qa",
	})

	if cfg.Model != "opus" || cfg.Effort != "high" || cfg.FallbackModel != "sonnet" || cfg.Mode != "plan" {
		t.Fatalf("modelo/esforço/modo não repassados: %+v", cfg)
	}
	if !cfg.Sandbox || !cfg.SkipPermissions || cfg.TurnTimeout != 7*time.Minute {
		t.Fatalf("sandbox/skip/timeout não repassados: %+v", cfg)
	}
	if cfg.WorkDir != "/proj" || cfg.LogDir != "/proj/.valete/logs" || cfg.Role != "qa" {
		t.Fatalf("dirs/papel não repassados: %+v", cfg)
	}
	want := append(claude.DefaultAllowRules(), "go mod tidy")
	if !reflect.DeepEqual(cfg.AllowRules, want) {
		t.Fatalf("AllowRules = %v, quer defaults + --allow", cfg.AllowRules)
	}
}

func TestClaudeConfigDefaults(t *testing.T) {
	cfg := claudeConfig(roleOptions{role: "dev"})
	def := claude.DefaultConfig()
	if cfg.Mode != def.Mode || cfg.TurnTimeout != def.TurnTimeout || cfg.Sandbox || cfg.SkipPermissions {
		t.Fatalf("defaults alterados sem opções: %+v", cfg)
	}
}

func TestBuildAgentClaude(t *testing.T) {
	a, err := buildAgent(roleOptions{name: "claude", model: "sonnet", role: "dev", workDir: t.TempDir()})
	if err != nil {
		t.Fatalf("buildAgent: %v", err)
	}
	if a.Name() != "claude" {
		t.Fatalf("Name = %q, quer claude", a.Name())
	}
	info, err := a.Info(context.Background())
	if err != nil || info.Model != "sonnet" {
		t.Fatalf("Info = %+v, %v; quer modelo sonnet sem executar o binário", info, err)
	}
}

func TestCheckAgentFlagsClaudeModelOptional(t *testing.T) {
	if err := checkAgentFlags("claude", "", "claude", ""); err != nil {
		t.Fatalf("claude sem modelo deveria ser aceito: %v", err)
	}
	if err := checkAgentFlags("claude", "", "agy", ""); err == nil || !strings.Contains(err.Error(), "--qa-model") {
		t.Fatalf("agy continua exigindo modelo: %v", err)
	}
}

func TestRoleEffort(t *testing.T) {
	cases := []struct {
		role roleOptions
		want string
	}{
		{roleOptions{name: "agy", model: "gemini-4-hydrogen-low"}, "low"},
		{roleOptions{name: "agy", model: "gemini-4-hydrogen-low", effort: "high"}, "high"},
		{roleOptions{name: "claude", model: "modelo-x-low"}, ""},
		{roleOptions{name: "claude", effort: "max"}, "max"},
	}
	for _, tc := range cases {
		if got := roleEffort(tc.role); got != tc.want {
			t.Fatalf("roleEffort(%+v) = %q, quer %q", tc.role, got, tc.want)
		}
	}
}

func TestMergeRoleOptionsKeepsClaudeEffort(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.Flags().String("dev", "", "")
	cmd.Flags().String("dev-model", "", "")
	cmd.Flags().String("dev-effort", "", "")
	_ = cmd.Flags().Set("dev-model", "modelo-x-low")

	got, err := mergeRoleOptions(cmd, "dev", execOptions{devModel: "modelo-x-low"},
		config.RoleConfig{Agent: "claude", Effort: "high"})
	if err != nil {
		t.Fatalf("mergeRoleOptions: %v", err)
	}
	if got.name != "claude" || got.model != "modelo-x-low" || got.effort != "high" {
		t.Fatalf("papel = %+v, quer claude/modelo-x-low/high (sem regra de sufixo do agy)", got)
	}
}

func TestExitCodeForClaudeErrors(t *testing.T) {
	for _, err := range []error{
		&claude.BinaryNotFoundError{Bin: "claude"},
		&claude.PermissionDeniedError{Commands: []string{"rm x"}},
		&claude.AuthError{},
	} {
		wrapped := fmt.Errorf("run: %w", err)
		if code := exitCodeFor(wrapped); code != exitAgentUnavailable {
			t.Fatalf("exitCodeFor(%v) = %d, quer %d", err, code, exitAgentUnavailable)
		}
	}
	if code := exitCodeFor(errors.New("claude: outro")); code != exitFailed {
		t.Fatalf("erro genérico = %d, quer %d", code, exitFailed)
	}
}

func TestCompleteAgentsIncludesClaude(t *testing.T) {
	got, _ := completeAgents(nil, nil, "cl")
	if len(got) != 1 || !strings.HasPrefix(got[0], "claude\t") {
		t.Fatalf("completar %q = %v, quer claude", "cl", got)
	}
}

func doctorDeps(missing ...string) cliDeps {
	return cliDeps{
		newInspector:   func(string) agyInspector { return &fakeInspector{} },
		clipboardTools: func() []string { return []string{"wl-copy"} },
		lookPath: func(name string) (string, error) {
			for _, m := range missing {
				if m == name {
					return "", errors.New("not found")
				}
			}
			return "/usr/bin/" + name, nil
		},
		runCmd: func(_ context.Context, _ string, name string, args ...string) (string, string, error) {
			if name == "claude" && len(args) > 0 && args[0] == "--version" {
				return "2.1.337 (Claude Code)\n", "", nil
			}
			if len(args) > 0 && args[0] == "-p" {
				return "", "", errors.New("doctor não pode executar turnos")
			}
			return "true\n", "", nil
		},
	}
}

func writeConfig(t *testing.T, dir, body string) {
	t.Helper()
	path := config.DefaultPath(dir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func doctorCheckNamed(t *testing.T, out, name string) (doctorReport, doctorCheck) {
	t.Helper()
	var report doctorReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	for _, c := range report.Checks {
		if c.Name == name {
			return report, c
		}
	}
	t.Fatalf("check %q ausente: %+v", name, report.Checks)
	return report, doctorCheck{}
}

func TestDoctorClaudeOnlyConfigDoesNotRequireAgy(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, dir, `{"dev":{"agent":"claude","model":"opus"},"qa":{"agent":"claude"}}`)

	out, _, err := executeWithDeps(t, dir, doctorDeps("agy"), "doctor", "--json")
	if err != nil {
		t.Fatalf("doctor com config só-claude e sem agy deveria passar: %v\n%s", err, out)
	}
	report, check := doctorCheckNamed(t, out, "claude")
	if !report.OK || check.Status != "ok" || !strings.Contains(check.Detail, "2.1.337") {
		t.Fatalf("check claude = %+v (OK=%v)", check, report.OK)
	}
	if _, agyCheck := doctorCheckNamed(t, out, "agy"); agyCheck.Status != "ok" {
		t.Fatalf("agy ausente deveria ser opcional: %+v", agyCheck)
	}
}

func TestDoctorClaudeMissingFailsOnlyWhenConfigured(t *testing.T) {
	dir := t.TempDir()
	out, _, err := executeWithDeps(t, dir, doctorDeps("claude"), "doctor", "--json")
	if err != nil {
		t.Fatalf("claude ausente sem uso na config não deveria falhar: %v\n%s", err, out)
	}
	if _, check := doctorCheckNamed(t, out, "claude"); check.Status != "ok" || !strings.Contains(check.Detail, "opcional") {
		t.Fatalf("check claude = %+v, quer ok opcional", check)
	}

	writeConfig(t, dir, `{"presets":{"c":{"dev":{"agent":"claude"},"qa":{"agent":"agy","model":"gemini-4-hydrogen-low"}}}}`)
	out, _, err = executeWithDeps(t, dir, doctorDeps("claude"), "doctor", "--json")
	if err == nil || exitCodeFor(err) != exitAgentUnavailable {
		t.Fatalf("claude ausente usado em preset deveria falhar com exit %d: %v", exitAgentUnavailable, err)
	}
	if _, check := doctorCheckNamed(t, out, "claude"); check.Status != "fail" {
		t.Fatalf("check claude = %+v, quer fail", check)
	}
}

func TestConfigureWizardClaudeSkipsModelAndAsksEffort(t *testing.T) {
	m := newConfigureModel(config.DefaultPath(t.TempDir()), config.Config{}, nil)
	send := func(msg tea.KeyMsg) {
		n, _ := m.Update(msg)
		m = n.(configureModel)
	}
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	down := tea.KeyMsg{Type: tea.KeyDown}

	send(enter) // perfil sugerido
	send(down)  // fake
	send(down)  // claude
	if !strings.Contains(m.View(), "claude — Claude Code CLI") {
		t.Fatalf("opção claude ausente:\n%s", m.View())
	}
	send(enter) // dev claude -> esforço
	if m.step != stepDevEffort || m.devAgent != "claude" {
		t.Fatalf("claude deveria ir direto ao esforço, step=%d agent=%q", m.step, m.devAgent)
	}
	send(tea.KeyMsg{Type: tea.KeyCtrlB})
	if m.step != stepDevAgent {
		t.Fatalf("Ctrl+B no esforço do claude deveria voltar ao agente, got %d", m.step)
	}
	send(down)
	send(down)
	send(enter) // dev claude de novo
	send(down)
	send(down)
	send(down)
	send(enter) // esforço high
	send(down)
	send(down)
	send(enter) // qa claude -> esforço
	if m.step != stepQAEffort {
		t.Fatalf("qa claude deveria pedir esforço, got %d", m.step)
	}
	send(enter) // esforço padrão
	if m.step != stepActivate {
		t.Fatalf("após esforço do QA deveria ir para ativar, got %d", m.step)
	}
	send(tea.KeyMsg{Type: tea.KeyCtrlB})
	if m.step != stepQAEffort {
		t.Fatalf("voltar de ativar com QA claude deveria cair no esforço, got %d", m.step)
	}
	send(enter)
	send(enter) // ativar = sim
	send(enter) // confirmar

	res := m.result()
	want := config.RoleConfig{Agent: "claude", Effort: "high"}
	if !res.Confirmed || res.Dev.Agent != want.Agent || res.Dev.Model != "" || res.Dev.Effort != "high" ||
		res.QA.Agent != "claude" || res.QA.Model != "" || res.QA.Effort != "" {
		t.Fatalf("resultado wizard claude inesperado: %+v", res)
	}
}

// Garante que o Info do claude não precise de cota compartilhada do agy.
func TestBuildRoleInfoClaudeUsesAdapterInfo(t *testing.T) {
	a, err := buildAgent(roleOptions{name: "claude", effort: "low", role: "qa"})
	if err != nil {
		t.Fatalf("buildAgent: %v", err)
	}
	info := buildRoleInfo(context.Background(), a, roleOptions{name: "claude", effort: "low"},
		[]agent.QuotaLine{{Group: "Gemini Models", Window: "5h"}})
	if info.Effort != "low" || len(info.Quota) != 0 {
		t.Fatalf("info = %+v, quer esforço low e sem cota do agy", info)
	}
}
