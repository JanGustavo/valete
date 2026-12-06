package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/agent/opencode"
	"github.com/jangustavo/valete/internal/config"
)

type fakeOpenCodeInspector struct {
	models   []opencode.ModelInfo
	sessions []opencode.SessionInfo
	err      error
}

func (f fakeOpenCodeInspector) ListModels(context.Context) ([]opencode.ModelInfo, error) {
	return f.models, f.err
}

func (f fakeOpenCodeInspector) ListSessions(context.Context, int) ([]opencode.SessionInfo, error) {
	return f.sessions, f.err
}

func TestBuildAgentOpenCodeAndFlags(t *testing.T) {
	a, err := buildAgent(roleOptions{
		name:    "opencode",
		model:   "opencode/deepseek-v4.1-flash-free",
		effort:  "high",
		role:    "dev",
		workDir: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("buildAgent(opencode): %v", err)
	}
	if a.Name() != "opencode" {
		t.Fatalf("Name() = %q, quero opencode", a.Name())
	}

	if err := checkAgentFlags("opencode", "", "opencode", ""); err != nil {
		t.Fatalf("opencode não deveria exigir modelo obrigatório: %v", err)
	}
	if err := checkAgentFlags("opencode", "", "agy", ""); err == nil || !strings.Contains(err.Error(), "--qa-model") {
		t.Fatalf("esperava exigir --qa-model para agy, obtive %v", err)
	}

	for _, err := range []error{
		&opencode.BinaryNotFoundError{Bin: "opencode"},
		&opencode.PermissionDeniedError{Commands: []string{"curl"}},
		&opencode.AuthError{Detail: "401"},
	} {
		if code := exitCodeFor(err); code != exitAgentUnavailable {
			t.Errorf("exitCodeFor(%T) = %d, quero %d", err, code, exitAgentUnavailable)
		}
	}
}

func TestModelsCommandOpenCode(t *testing.T) {
	deps := defaultDeps()
	deps.newNotifier = nil
	deps.newOpenCodeInspector = func(string) opencodeInspector {
		return fakeOpenCodeInspector{
			models: []opencode.ModelInfo{
				{ID: "opencode/deepseek-v4.1-flash-free", Provider: "opencode", Name: "deepseek-v4.1-flash-free"},
				{ID: "openai/gpt-5.4", Provider: "openai", Name: "gpt-5.4"},
			},
		}
	}

	out, _, err := executeWithDeps(t, t.TempDir(), deps, "models", "--agent", "opencode")
	if err != nil {
		t.Fatalf("models --agent opencode: %v", err)
	}
	if !strings.Contains(out, "opencode/deepseek-v4.1-flash-free") || !strings.Contains(out, "PROVIDER") {
		t.Fatalf("saída inesperada:\n%s", out)
	}

	jsonOut, _, err := executeWithDeps(t, t.TempDir(), deps, "models", "--agent", "opencode", "--json")
	if err != nil {
		t.Fatalf("models --agent opencode --json: %v", err)
	}
	var entries []modelEntry
	if err := json.Unmarshal([]byte(jsonOut), &entries); err != nil {
		t.Fatalf("decodificar JSON: %v\n%s", err, jsonOut)
	}
	if len(entries) != 2 || entries[0].ID != "opencode/deepseek-v4.1-flash-free" || entries[0].Group != "opencode" {
		t.Fatalf("entries inesperadas: %+v", entries)
	}
}

func TestDoctorOpenCodeChecks(t *testing.T) {
	makeDeps := func(present bool, version string) cliDeps {
		d := doctorDeps("agy")
		origLook := d.lookPath
		d.lookPath = func(file string) (string, error) {
			if file == "opencode" {
				if !present {
					return "", errors.New("not found")
				}
				return "/usr/local/bin/opencode", nil
			}
			return origLook(file)
		}
		origRun := d.runCmd
		d.runCmd = func(ctx context.Context, dir, name string, args ...string) (string, string, error) {
			if name == "opencode" && len(args) > 0 && args[0] == "--version" {
				return version + "\n", "", nil
			}
			return origRun(ctx, dir, name, args...)
		}
		return d
	}

	t.Run("so_opencode_sem_agy_passa_e_mostra_v2", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, `{"dev":{"agent":"opencode","model":"opencode/deepseek-v4.1-flash-free"},"qa":{"agent":"opencode"}}`)
		out, _, err := executeWithDeps(t, dir, makeDeps(true, "opencode v2.4.5"), "doctor", "--json")
		if err != nil {
			t.Fatalf("doctor falhou: %v\n%s", err, out)
		}
		report, check := doctorCheckNamed(t, out, "opencode")
		if !report.OK || check.Status != "ok" || !strings.Contains(check.Detail, "v2") {
			t.Fatalf("check opencode inesperado: report.OK=%v check=%+v", report.OK, check)
		}
	})

	t.Run("opencode_v1_detectado", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, `{"dev":{"agent":"opencode"},"qa":{"agent":"opencode"}}`)
		out, _, err := executeWithDeps(t, dir, makeDeps(true, "1.3.12"), "doctor", "--json")
		if err != nil {
			t.Fatalf("doctor v1 falhou: %v\n%s", err, out)
		}
		_, check := doctorCheckNamed(t, out, "opencode")
		if check.Status != "ok" || !strings.Contains(check.Detail, "v1") {
			t.Fatalf("esperava v1 no detalhe, obtive %+v", check)
		}
	})

	t.Run("ausente_quando_usado_reprova", func(t *testing.T) {
		dir := t.TempDir()
		writeConfig(t, dir, `{"dev":{"agent":"opencode"},"qa":{"agent":"opencode"}}`)
		out, _, err := executeWithDeps(t, dir, makeDeps(false, ""), "doctor", "--json")
		if err == nil {
			t.Fatalf("doctor deveria falhar sem opencode:\n%s", out)
		}
		_, check := doctorCheckNamed(t, out, "opencode")
		if check.Status != "fail" {
			t.Fatalf("esperava fail, obtive %+v", check)
		}
	})
}

func TestConfigureWizardOpenCode(t *testing.T) {
	ocModels := []opencode.ModelInfo{
		{ID: "opencode/deepseek-v4.1-flash-free", Provider: "opencode", Name: "deepseek-v4.1-flash-free"},
		{ID: "openai/gpt-5.4", Provider: "openai", Name: "gpt-5.4"},
	}
	m := newConfigureModel("/tmp/.valete/config.json", config.Config{}, nil, ocModels)
	m.step = stepDevAgent
	m.profileName = "free"
	enter := tea.KeyMsg{Type: tea.KeyEnter}

	// Seleciona opencode (índice 3: agy, fake, claude, opencode) -> vai para stepDevModel
	m.cursor = 3
	next, _ := m.Update(enter)
	m = next.(configureModel)
	if m.devAgent != "opencode" || m.step != stepDevModel {
		t.Fatalf("após escolher opencode: agent=%q step=%v", m.devAgent, m.step)
	}
	// Índice 0 é (padrão do opencode.json); índice 1 é deepseek-v4.1-flash-free
	m.cursor = 1
	next, _ = m.Update(enter)
	m = next.(configureModel)
	if m.devModel != "opencode/deepseek-v4.1-flash-free" || m.step != stepDevEffort {
		t.Fatalf("após escolher modelo opencode: model=%q step=%v", m.devModel, m.step)
	}
	// Esforço high (índice 3: "", low, medium, high)
	m.cursor = 3
	next, _ = m.Update(enter)
	m = next.(configureModel)
	if m.step != stepQAAgent {
		t.Fatalf("esperava stepQAAgent, obtive %v", m.step)
	}
	// QA também opencode -> escolhe índice 0 (padrão do opencode.json -> "")
	m.cursor = 3
	next, _ = m.Update(enter)
	m = next.(configureModel)
	if m.qaAgent != "opencode" || m.step != stepQAModel {
		t.Fatalf("QA opencode inesperado: agent=%q step=%v", m.qaAgent, m.step)
	}
	m.cursor = 0
	next, _ = m.Update(enter)
	m = next.(configureModel)
	if m.qaModel != "" || m.step != stepQAEffort {
		t.Fatalf("QA modelo padrão inesperado: model=%q step=%v", m.qaModel, m.step)
	}
	res := m.result()
	if res.Dev.Agent != "opencode" || res.Dev.Model != "opencode/deepseek-v4.1-flash-free" || res.Dev.Effort != "high" || res.QA.Agent != "opencode" || res.QA.Model != "" {
		t.Fatalf("resultado inesperado: %+v", res)
	}
}

func TestConfigureWizardAsyncCatalogLoad(t *testing.T) {
	m := newConfigureModel("/tmp/.valete/config.json", config.Config{}, nil)
	m.ctx = context.Background()
	m.loadingCatalog = true
	m.catalogLoader = func(context.Context) ([]agy.ModelInfo, []opencode.ModelInfo) {
		return nil, []opencode.ModelInfo{
			{ID: "opencode/deepseek-v4.1-flash-free", Provider: "opencode", Name: "deepseek-v4.1-flash-free"},
		}
	}

	cmd := m.Init()
	if cmd == nil {
		t.Fatal("Init() deveria retornar comando assíncrono quando catalogLoader está configurado")
	}

	// Navega até stepDevModel antes do catálogo chegar.
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	m.step = stepDevAgent
	m.cursor = 3 // opencode
	next, _ := m.Update(enter)
	m = next.(configureModel)
	if m.step != stepDevModel {
		t.Fatalf("esperava stepDevModel, obtive %v", m.step)
	}
	if view := m.View(); !strings.Contains(view, "Carregando catálogo de modelos...") {
		t.Fatalf("View() durante carregamento deveria indicar carregamento:\n%s", view)
	}

	// Enter enquanto carrega é ignorado (não cai no input manual).
	next, _ = m.Update(enter)
	m = next.(configureModel)
	if m.step != stepDevModel {
		t.Fatalf("Enter durante carregamento não deveria avançar step: %v", m.step)
	}

	// Entrega a mensagem produzida por Init().
	msg := cmd()
	next, _ = m.Update(msg)
	m = next.(configureModel)
	if m.loadingCatalog {
		t.Fatal("loadingCatalog deveria ser false após configureCatalogLoadedMsg")
	}
	if view := m.View(); !strings.Contains(view, "opencode/deepseek-v4.1-flash-free") {
		t.Fatalf("lista de modelos deveria aparecer após carregamento:\n%s", view)
	}

	// Seleciona índice 1 (deepseek-v4.1-flash-free).
	m.cursor = 1
	next, _ = m.Update(enter)
	m = next.(configureModel)
	if m.devModel != "opencode/deepseek-v4.1-flash-free" || m.step != stepDevEffort {
		t.Fatalf("seleção após carregamento falhou: model=%q step=%v", m.devModel, m.step)
	}
}
