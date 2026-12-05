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
	down := tea.KeyMsg{Type: tea.KeyDown}

	// 1. Aceita nome sugerido "economico".
	if m.textInput != "economico" {
		t.Fatalf("sugestão inicial = %q, quer economico", m.textInput)
	}
	send(enter)
	// 2. Dev agent = agy (index 0).
	send(enter)
	// 3. Filtra modelo dev por "opus" e seleciona claude-opus-5-5-high.
	for _, r := range "opus" {
		send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	send(enter)
	// 4. Esforço dev = high (index 3: padrão, low, medium, high).
	send(down)
	send(down)
	send(down)
	send(enter)
	// 5. QA agent = agy (index 0).
	send(enter)
	// 6. QA model = [mesmo do Dev] (index 0).
	send(enter)
	// 7. Esforço qa = low (index 1).
	send(down)
	send(enter)
	// 8. Ativar = Sim (index 0).
	send(enter)
	// 9. Confirma resumo.
	if !strings.Contains(m.View(), "Confirmar configuração") {
		t.Fatalf("esperava tela de confirmação:\n%s", m.View())
	}
	send(enter)

	res := m.result()
	if !res.Confirmed || res.ProfileName != "economico" || res.Dev.Model != "claude-opus-5-5-high" ||
		res.QA.Model != "claude-opus-5-5-high" || res.Dev.Effort != "high" || res.QA.Effort != "low" || !res.Activate {
		t.Fatalf("resultado wizard inesperado: %+v", res)
	}
}
