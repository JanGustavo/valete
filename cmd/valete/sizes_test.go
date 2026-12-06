package main

import (
	"context"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jangustavo/valete/internal/agent/agy"
	"github.com/jangustavo/valete/internal/config"
	"github.com/jangustavo/valete/internal/textedit"
	"github.com/jangustavo/valete/internal/theme"
)

func sizedHub(screen hubScreen, w, h int) homeModel {
	m := newHomeModel(context.Background(), "/p", cliDeps{}, hubSnapshot{
		dir: "/data/data/com.termux/files/home/projetos/valete", profileLabel: "padrão",
		profilesLine: "padrão, rapido, caro", devSummary: "claude · opus · high",
		qaSummary: "agy · gemini-4-hydrogen-low · low", qaSession: "nova sessão na próxima tarefa",
		profiles:     []profileSummaryItem{{name: "padrão", active: true, dev: "claude", qa: "agy"}, {name: "rapido", dev: "agy", qa: "agy"}},
		contexts:     map[string]string{"project": "# Projeto\n\nregra longa " + longText, "dev": "", "qa": ""},
		contextPaths: map[string]string{"project": "/data/data/com.termux/files/home/projetos/valete/.valete/context.md"},
	})
	m.screen, m.width, m.height = screen, w, h
	m.input = textedit.NewField("um objetivo bem comprido para ver se a caixa de texto quebra direito")
	return m
}

const longText = "Sempre rode os testes com race, mantenha arquivos com menos de trezentas linhas e erros com contexto."

func TestHubFitsEveryTerminalSize(t *testing.T) {
	screens := map[string]hubScreen{"menu": hubScreenMenu, "goal": hubScreenGoalInput, "context": hubScreenContext, "contextAdd": hubScreenContextAdd, "contextAI": hubScreenContextAI, "profiles": hubScreenProfiles}
	for name, sc := range screens {
		for _, s := range theme.TerminalSizes {
			if err := theme.CheckFit(sizedHub(sc, s.W, s.H).View(), s.W, s.H); err != nil {
				t.Errorf("central/%s %v", name, err)
			}
		}
	}
}

func TestConfigureFitsEveryTerminalSize(t *testing.T) {
	models := []agy.ModelInfo{{ID: "gemini-4-hydrogen-low", Name: "Gemini 4 Hydrogen (low)"}, {ID: "claude-opus-5-5-high", Name: "Claude Opus 5.5 (high)"}}
	existing := config.Config{}
	for _, s := range theme.TerminalSizes {
		m := newConfigureModel("/p/.valete/config.json", existing, models)
		next, _ := m.Update(tea.WindowSizeMsg{Width: s.W, Height: s.H})
		m = next.(configureModel)
		for step := 0; step < 12; step++ {
			if err := theme.CheckFit(m.View(), s.W, s.H); err != nil {
				t.Errorf("configure passo %d %v", m.step, err)
				break
			}
			next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			m = next.(configureModel)
		}
	}
}

func TestHubAndConfigureHaveNoTransparentHoles(t *testing.T) {
	defer theme.ForceTrueColor()()
	for _, s := range theme.TerminalSizes {
		for _, sc := range []hubScreen{hubScreenMenu, hubScreenGoalInput, hubScreenContext, hubScreenProfiles} {
			m := sizedHub(sc, s.W, s.H)
			m.statusMsg = "erro: algo deu errado ao salvar"
			if err := theme.CheckPainted(m.View()); err != nil {
				t.Errorf("central/%d %dx%d: %v", sc, s.W, s.H, err)
			}
		}
		m := newConfigureModel("/p/.valete/config.json", config.Config{}, nil)
		next, _ := m.Update(tea.WindowSizeMsg{Width: s.W, Height: s.H})
		if err := theme.CheckPainted(next.(configureModel).View()); err != nil {
			t.Errorf("configure %dx%d: %v", s.W, s.H, err)
		}
	}
}
