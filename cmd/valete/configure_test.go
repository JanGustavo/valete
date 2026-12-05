package main

import (
	"encoding/json"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/config"
)

func TestConfigureAndProfileFlow(t *testing.T) {
	dir := t.TempDir()
	deps := cliDeps{
		newInspector: func(string) agyInspector {
			return &fakeInspector{
				models: []agy.ModelInfo{
					{ID: "gemini-4-hydrogen-low", Name: "Gemini 4 Hydrogen (Low)"},
					{ID: "claude-opus-5-5-high", Name: "Claude Opus 5.5 (High)"},
					{ID: "claude-sonnet-5-5-high", Name: "Claude Sonnet 5.5 (High)"},
				},
			}
		},
	}

	// 1. Cria perfil "economico" (ativado por padrão).
	out, _, err := executeWithDeps(t, dir, deps,
		"configure",
		"--profile", "economico",
		"--dev", "agy", "--qa", "agy",
		"--dev-model", "gemini-4-hydrogen-low", "--qa-model", "gemini-4-hydrogen-low",
		"--dev-effort", "low", "--qa-effort", "low",
	)
	if err != nil {
		t.Fatalf("configure economico: %v", err)
	}
	if !strings.Contains(out, `perfil "economico" salvo e ativado`) {
		t.Fatalf("stdout inesperado: %q", out)
	}

	// 2. Cria perfil "desempenho" sem ativar (--activate=false).
	out, _, err = executeWithDeps(t, dir, deps,
		"configure",
		"--profile", "desempenho",
		"--dev", "agy", "--qa", "agy",
		"--dev-model", "claude-opus-5-5-high", "--qa-model", "claude-sonnet-5-5-high",
		"--dev-effort", "high", "--qa-effort", "high",
		"--activate=false",
	)
	if err != nil {
		t.Fatalf("configure desempenho: %v", err)
	}
	if !strings.Contains(out, `perfil "desempenho" salvo em`) {
		t.Fatalf("stdout inesperado: %q", out)
	}

	// 3. Modelo inexistente é rejeitado.
	_, _, err = executeWithDeps(t, dir, deps,
		"configure", "--profile", "ruim", "--dev", "agy", "--dev-model", "nao-existe",
	)
	if err == nil || exitCodeFor(err) != exitUsage {
		t.Fatalf("err = %v (code %d), quer exitUsage", err, exitCodeFor(err))
	}

	// 3b. Conflito explícito modelo + effort é rejeitado na configuração e na execução.
	_, _, err = executeWithDeps(t, dir, deps,
		"configure", "--profile", "conflito", "--dev", "agy",
		"--dev-model", "gemini-4-hydrogen-low", "--dev-effort", "high",
	)
	if err == nil || exitCodeFor(err) != exitUsage || !strings.Contains(err.Error(), "conflita") {
		t.Fatalf("esperava exitUsage de conflito, got err=%v (code=%d)", err, exitCodeFor(err))
	}
	_, _, err = executeWithDeps(t, dir, deps,
		"run", "--dev", "agy", "--dev-model", "gemini-4-hydrogen-low", "--dev-effort", "high", "--goal", "x",
	)
	if err == nil || exitCodeFor(err) != exitUsage || !strings.Contains(err.Error(), "conflita") {
		t.Fatalf("run deveria falhar com conflito antes de executar agy: err=%v", err)
	}

	// 3c. Trocar --qa-model para modelo com outro sufixo limpa effort obsoleto herdado.
	_, _, err = executeWithDeps(t, dir, deps,
		"configure", "--profile", "economico", "--qa-model", "claude-sonnet-5-5-high", "--activate=false",
	)
	if err != nil {
		t.Fatalf("atualizar modelo do QA no perfil existente: %v", err)
	}
	updatedCfg, _, err := config.Load("", dir)
	if err != nil {
		t.Fatalf("load updated config: %v", err)
	}
	if updatedCfg.Presets["economico"].QA.Effort != "" {
		t.Fatalf("effort obsoleto deveria ser limpo ao trocar modelo: %+v", updatedCfg.Presets["economico"].QA)
	}

	// 4. `valete profile` lista ambos e marca "economico" como ativo.
	listOut, _, err := executeWithDeps(t, dir, deps, "profile")
	if err != nil {
		t.Fatalf("profile list: %v", err)
	}
	if !strings.Contains(listOut, "economico") || !strings.Contains(listOut, "desempenho") || !strings.Contains(listOut, "*") {
		t.Fatalf("profile list inesperado:\n%s", listOut)
	}

	// 5. `valete profile use desempenho` alterna o perfil ativo.
	useOut, _, err := executeWithDeps(t, dir, deps, "profile", "use", "desempenho")
	if err != nil {
		t.Fatalf("profile use: %v", err)
	}
	if !strings.Contains(useOut, `"desempenho"`) {
		t.Fatalf("profile use out = %q", useOut)
	}

	// 6. `valete profile show --json` reflete o perfil ativo ("desempenho").
	showOut, _, err := executeWithDeps(t, dir, deps, "profile", "show", "--json")
	if err != nil {
		t.Fatalf("profile show: %v", err)
	}
	var shown struct {
		Profile string            `json:"profile"`
		Dev     config.RoleConfig `json:"dev"`
		QA      config.RoleConfig `json:"qa"`
	}
	if err := json.Unmarshal([]byte(showOut), &shown); err != nil {
		t.Fatalf("json show: %v\n%s", err, showOut)
	}
	if shown.Profile != "desempenho" || shown.Dev.Model != "claude-opus-5-5-high" || shown.QA.Model != "claude-sonnet-5-5-high" {
		t.Fatalf("shown = %+v", shown)
	}

	// 7. `valete profile delete economico` remove o perfil.
	delOut, _, err := executeWithDeps(t, dir, deps, "profile", "delete", "economico")
	if err != nil {
		t.Fatalf("profile delete: %v", err)
	}
	if !strings.Contains(delOut, `"economico" removido`) {
		t.Fatalf("delOut = %q", delOut)
	}

	// 8. Tab completion para `profile use` e `run --profile`.
	compOut, _, err := executeWithDeps(t, dir, deps, "__complete", "profile", "use", "")
	if err != nil || !strings.Contains(compOut, "desempenho") {
		t.Fatalf("__complete profile use = %q, err=%v", compOut, err)
	}
	compOut, _, err = executeWithDeps(t, dir, deps, "__complete", "run", "--profile", "")
	if err != nil || !strings.Contains(compOut, "desempenho") {
		t.Fatalf("__complete run --profile = %q, err=%v", compOut, err)
	}
}

func TestRunWithProfileFlag(t *testing.T) {
	dir := t.TempDir()
	_, _, err := execute(t, dir, "configure", "--profile", "sim", "--dev", "fake", "--qa", "fake", "--activate=false")
	if err != nil {
		t.Fatalf("configure sim: %v", err)
	}
	out, _, err := execute(t, dir, "run", "--profile", "sim", "--goal", "via profile")
	if err != nil {
		t.Fatalf("run --profile: %v", err)
	}
	if !strings.Contains(out, "COMPLETED") {
		t.Fatalf("out = %q", out)
	}

	// Conflito --preset e --profile diferentes retorna erro de uso.
	_, _, err = execute(t, dir, "run", "--preset", "sim", "--profile", "outro", "--goal", "x")
	if err == nil || exitCodeFor(err) != exitUsage {
		t.Fatalf("err = %v (code %d), quer exitUsage", err, exitCodeFor(err))
	}
}

func TestConfigureInteractiveWizardModel(t *testing.T) {
	models := []agy.ModelInfo{
		{ID: "gemini-4-hydrogen-low", Name: "Gemini 4 Hydrogen (Low)"},
		{ID: "claude-opus-5-5-high", Name: "Claude Opus 5.5 (High)"},
	}
	m := newConfigureModel(config.DefaultPath(t.TempDir()), config.Config{}, models)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = next.(configureModel)

	send := func(msg tea.KeyMsg) {
		n, _ := m.Update(msg)
		m = n.(configureModel)
	}
	enter := tea.KeyMsg{Type: tea.KeyEnter}

	// 1. Aceita nome sugerido "economico".
	if m.textInput != "economico" {
		t.Fatalf("sugestão inicial = %q, quer economico", m.textInput)
	}
	send(enter)
	// 2. Dev agent = agy (index 0).
	send(enter)
	// 3. Filtra modelo dev por "opus" e seleciona claude-opus-5-5-high (pula stepDevEffort).
	for _, r := range "opus" {
		send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	send(enter)
	if m.step != stepQAAgent {
		t.Fatalf("após modelo com sufixo deveria pular para stepQAAgent, got %d", m.step)
	}
	// 4. QA agent = agy (index 0).
	send(enter)
	// 5. QA model = [mesmo do Dev] (index 0, pula stepQAEffort).
	send(enter)
	if m.step != stepActivate {
		t.Fatalf("após mesmo modelo com sufixo deveria pular para stepActivate, got %d", m.step)
	}
	// Ctrl+B volta direto para stepQAModel (sem passar por stepQAEffort).
	send(tea.KeyMsg{Type: tea.KeyCtrlB})
	if m.step != stepQAModel {
		t.Fatalf("Ctrl+B deveria voltar para stepQAModel, got %d", m.step)
	}
	send(enter)
	// 6. Ativar = Sim (index 0).
	send(enter)
	// 7. Confirma resumo.
	if !strings.Contains(m.View(), "Confirmar configuração") || !strings.Contains(m.View(), "high (modelo)") {
		t.Fatalf("esperava tela de confirmação com esforço inferido:\n%s", m.View())
	}
	send(enter)

	res := m.result()
	if !res.Confirmed || res.ProfileName != "economico" || res.Dev.Model != "claude-opus-5-5-high" ||
		res.QA.Model != "claude-opus-5-5-high" || res.Dev.Effort != "" || res.QA.Effort != "" || !res.Activate {
		t.Fatalf("resultado wizard inesperado: %+v", res)
	}
}

func TestConfigureInteractiveWizardUnsuffixedModelPromptsEffort(t *testing.T) {
	models := []agy.ModelInfo{
		{ID: "gemini-pro-orchestrator", Name: "Orchestrator (Carbon)"},
	}
	m := newConfigureModel(config.DefaultPath(t.TempDir()), config.Config{}, models)
	send := func(msg tea.KeyMsg) {
		n, _ := m.Update(msg)
		m = n.(configureModel)
	}
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	down := tea.KeyMsg{Type: tea.KeyDown}

	send(enter) // perfil
	send(enter) // dev agy
	send(enter) // gemini-pro-orchestrator -> pede esforço dev
	if m.step != stepDevEffort {
		t.Fatalf("modelo sem sufixo deveria pedir esforço, got step %d", m.step)
	}
	send(down)
	send(down)
	send(enter) // dev effort = medium
	send(enter) // qa agy
	send(enter) // qa mesmo do dev -> pede esforço qa
	if m.step != stepQAEffort {
		t.Fatalf("qa com modelo sem sufixo deveria pedir esforço, got step %d", m.step)
	}
	send(down)
	send(enter) // qa effort = low
	send(enter) // ativar = sim
	send(enter) // confirmar

	res := m.result()
	if !res.Confirmed || res.Dev.Effort != "medium" || res.QA.Effort != "low" {
		t.Fatalf("resultado wizard sem sufixo inesperado: %+v", res)
	}
}

func TestConfigureWizardMultipleProfilesNeverOverwritesAccidentally(t *testing.T) {
	dir := t.TempDir()
	path := config.DefaultPath(dir)
	models := []agy.ModelInfo{
		{ID: "gemini-4-hydrogen-low", Name: "Gemini 4 Hydrogen (Low)"},
		{ID: "claude-opus-5-5-high", Name: "Claude Opus 5.5 (High)"},
	}

	existing := config.Config{
		DefaultPreset: "economico",
		Presets: map[string]config.Preset{
			"economico": {
				Dev: config.RoleConfig{Agent: "agy", Model: "gemini-4-hydrogen-low"},
				QA:  config.RoleConfig{Agent: "agy", Model: "gemini-4-hydrogen-low"},
			},
		},
	}

	// 1. Com perfil existente, wizard abre em stepProfileAction; escolher Criar Novo bloqueia duplicata e mantém ativo anterior se pedido.
	m := newConfigureModel(path, existing, models)
	if m.step != stepProfileAction {
		t.Fatalf("esperava stepProfileAction quando já há perfis, got %d", m.step)
	}
	send := func(msg tea.KeyMsg) {
		n, _ := m.Update(msg)
		m = n.(configureModel)
	}
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	down := tea.KeyMsg{Type: tea.KeyDown}

	send(enter) // + Criar novo perfil -> sugere "desempenho"
	if m.step != stepProfileName || m.textInput != "desempenho" {
		t.Fatalf("esperava sugestão 'desempenho', got step=%d input=%q", m.step, m.textInput)
	}
	// Tentar digitar "economico" no modo criação é bloqueado sem sobrescrever.
	m.textInput = "economico"
	send(enter)
	if m.step != stepProfileName || !strings.Contains(m.errMsg, "já existe") {
		t.Fatalf("deveria bloquear nome duplicado: step=%d err=%q", m.step, m.errMsg)
	}

	m.textInput = "desempenho"
	send(enter) // aceita "desempenho"
	send(enter) // dev agy
	send(down)  // claude-opus-5-5-high
	send(enter) // pula effort
	send(enter) // qa agy
	send(enter) // mesmo do dev -> pula effort -> stepActivate
	if m.step != stepActivate || !strings.Contains(m.View(), `Manter "economico"`) {
		t.Fatalf("esperava opção explícita de manter economico:\n%s", m.View())
	}
	send(down)  // escolhe manter "economico" como ativo (Activate=false)
	send(enter) // stepConfirm
	send(enter) // confirma

	res := m.result()
	if !res.Confirmed || res.ProfileName != "desempenho" || res.Activate {
		t.Fatalf("res inesperado: %+v", res)
	}
	if err := existing.SetPreset(res.ProfileName, config.Preset{Dev: res.Dev, QA: res.QA}, res.Activate); err != nil {
		t.Fatalf("SetPreset: %v", err)
	}
	if len(existing.Presets) != 2 || existing.DefaultPreset != "economico" || existing.Presets["economico"].Dev.Model != "gemini-4-hydrogen-low" {
		t.Fatalf("economico foi alterado ou sobrescrito: %+v", existing)
	}

	// 2. Modo "Alternar perfil ativo" (opção index 1) troca o ativo sem sobrescrever nada.
	mSwitch := newConfigureModel(path, existing, models)
	n, _ := mSwitch.Update(down)
	mSwitch = n.(configureModel)
	n, _ = mSwitch.Update(enter) // ★ Alternar perfil ativo -> stepSelectExisting
	mSwitch = n.(configureModel)
	// PresetNames() ordenados: ["desempenho", "economico"] -> index 0 é "desempenho".
	n, _ = mSwitch.Update(enter)
	mSwitch = n.(configureModel)
	swRes := mSwitch.result()
	if !swRes.Confirmed || !swRes.SwitchOnly || swRes.ProfileName != "desempenho" {
		t.Fatalf("switch result inesperado: %+v", swRes)
	}
}
