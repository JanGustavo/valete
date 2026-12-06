package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jangustavo/valete/internal/handoff"
	"github.com/jangustavo/valete/internal/state"
	"github.com/jangustavo/valete/internal/textedit"
)

type hubActionKind int

const (
	hubActionQuit hubActionKind = iota
	hubActionRun
	hubActionResume
	hubActionConfigure
	hubActionGuide
	hubActionEditFile
)

type hubAction struct {
	kind   hubActionKind
	goal   string
	taskID string
	scope  string
}

type hubScreen int

const (
	hubScreenMenu hubScreen = iota
	hubScreenGoalInput
	hubScreenContext
	hubScreenContextAdd
	hubScreenContextAI
	hubScreenProfiles
)

type profileSummaryItem struct {
	name   string
	active bool
	dev    string
	qa     string
}

type hubSnapshot struct {
	dir          string
	profileLabel string
	profilesLine string
	profiles     []profileSummaryItem
	devSummary   string
	qaSummary    string
	qaSession    string
	resumable    *state.Task
	totalTasks   int
	contexts     map[string]string
	contextPaths map[string]string
}

type hubMenuItem struct {
	label string
	kind  hubActionKind
	open  hubScreen
}

type aiRefactorDoneMsg struct {
	scope string
	err   error
}

type homeModel struct {
	ctx       context.Context
	dir       string
	deps      cliDeps
	snap      hubSnapshot
	screen    hubScreen
	cursor    int
	tab       int // 0=project, 1=dev, 2=qa
	scroll    int
	input     textedit.Field
	busy      bool
	statusMsg string
	width     int
	height    int
	asciiArt  bool // TERM=dumb: arte e naipes em ASCII
	chosen    hubAction
}

var contextTabScopes = []string{handoff.ContextProject, handoff.ContextDev, handoff.ContextQA}

func newHomeModel(ctx context.Context, dir string, deps cliDeps, snap hubSnapshot) homeModel {
	return homeModel{
		ctx:    ctx,
		dir:    dir,
		deps:   deps,
		snap:   snap,
		screen: hubScreenMenu,
		width:  96,
		height: 30,
		// Sem Unicode confiável em TERM=dumb: a carta do valete vira ASCII.
		asciiArt: os.Getenv("TERM") == "dumb",
	}
}

func (m homeModel) menuItems() []hubMenuItem {
	var items []hubMenuItem
	if m.snap.resumable != nil {
		items = append(items, hubMenuItem{
			label: fmt.Sprintf("↻ Retomar tarefa pendente (%s — %q)", m.snap.resumable.ID, truncateRunes(m.snap.resumable.Goal, 40)),
			kind:  hubActionResume,
		})
	}
	items = append(items,
		hubMenuItem{label: "▶ Iniciar nova tarefa agora", open: hubScreenGoalInput},
		hubMenuItem{label: "≡ Contextos: Projeto, Dev ♥ e QA ♠", open: hubScreenContext},
		hubMenuItem{label: "⇄ Perfis e modelos", open: hubScreenProfiles},
		hubMenuItem{label: "? Guia rápido de uso", kind: hubActionGuide},
		hubMenuItem{label: "✕ Sair", kind: hubActionQuit},
	)
	return items
}

func (m homeModel) Init() tea.Cmd { return nil }

func (m homeModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case aiRefactorDoneMsg:
		m.busy = false
		if msg.err != nil {
			m.statusMsg = fmt.Sprintf("erro na IA: %v", msg.err)
			return m, nil
		}
		if refreshed, err := loadHubSnapshot(m.ctx, m.dir); err == nil {
			m.snap = refreshed
		}
		m.screen = hubScreenContext
		m.statusMsg = fmt.Sprintf("contexto (%s) atualizado com sucesso via IA!", msg.scope)
		return m, nil
	case tea.KeyMsg:
		if m.busy {
			if msg.String() == "ctrl+c" {
				m.chosen = hubAction{kind: hubActionQuit}
				return m, tea.Quit
			}
			return m, nil
		}
		return m.handleKey(msg)
	}
	return m, nil
}

func (m homeModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch m.screen {
	case hubScreenMenu:
		items := m.menuItems()
		switch key {
		case "ctrl+c", "q", "esc":
			m.chosen = hubAction{kind: hubActionQuit}
			return m, tea.Quit
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor+1 < len(items) {
				m.cursor++
			}
		case "c":
			m.screen = hubScreenContext
			m.scroll = 0
		case "p":
			m.screen = hubScreenProfiles
			m.cursor = 0
		case "n":
			m.screen = hubScreenGoalInput
			m.input = textedit.Field{}
		case "enter":
			it := items[m.cursor]
			if it.open != hubScreenMenu {
				m.screen = it.open
				m.input = textedit.Field{}
				m.scroll = 0
				m.cursor = 0
				return m, nil
			}
			if it.kind == hubActionResume && m.snap.resumable != nil {
				m.chosen = hubAction{kind: hubActionResume, taskID: m.snap.resumable.ID}
			} else {
				m.chosen = hubAction{kind: it.kind}
			}
			return m, tea.Quit
		}
	case hubScreenGoalInput, hubScreenContextAdd, hubScreenContextAI:
		return m.handleInputScreen(msg)
	case hubScreenContext:
		return m.handleContextScreen(key)
	case hubScreenProfiles:
		return m.handleProfilesScreen(key)
	}
	return m, nil
}

func (m homeModel) handleInputScreen(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		m.chosen = hubAction{kind: hubActionQuit}
		return m, tea.Quit
	case "esc":
		if m.screen == hubScreenGoalInput {
			m.screen = hubScreenMenu
		} else {
			m.screen = hubScreenContext
		}
		m.input = textedit.Field{}
		return m, nil
	case "enter":
		text := strings.TrimSpace(m.input.Text)
		if text == "" {
			m.statusMsg = "digite um texto antes de confirmar"
			return m, nil
		}
		switch m.screen {
		case hubScreenGoalInput:
			m.chosen = hubAction{kind: hubActionRun, goal: text}
			return m, tea.Quit
		case hubScreenContextAdd:
			sc := contextTabScopes[m.tab]
			if _, err := appendContextRule(m.ctx, m.dir, sc, text); err != nil {
				m.statusMsg = err.Error()
			} else {
				if refreshed, err := loadHubSnapshot(m.ctx, m.dir); err == nil {
					m.snap = refreshed
				}
				m.statusMsg = fmt.Sprintf("regra adicionada em %s", sc)
			}
			m.input = textedit.Field{}
			m.screen = hubScreenContext
		case hubScreenContextAI:
			sc := contextTabScopes[m.tab]
			m.busy = true
			m.statusMsg = fmt.Sprintf("aguarde: agente refatorando contexto (%s)...", sc)
			instruction := text
			m.input = textedit.Field{}
			return m, func() tea.Msg {
				_, err := refactorContextWithAI(m.ctx, m.dir, m.dir, sc, instruction, contextAIOptions{}, m.deps)
				return aiRefactorDoneMsg{scope: sc, err: err}
			}
		}
	default:
		// Regra de contexto é uma linha; objetivo e pedido à IA aceitam
		// texto colado com várias linhas (Markdown).
		m.input.Apply(msg, m.screen != hubScreenContextAdd)
	}
	return m, nil
}

func (m homeModel) handleContextScreen(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "ctrl+c":
		m.chosen = hubAction{kind: hubActionQuit}
		return m, tea.Quit
	case "esc", "b", "q":
		m.screen = hubScreenMenu
		m.statusMsg = ""
	case "left", "h", "shift+tab":
		m.tab = (m.tab + len(contextTabScopes) - 1) % len(contextTabScopes)
		m.scroll = 0
	case "right", "l", "tab":
		m.tab = (m.tab + 1) % len(contextTabScopes)
		m.scroll = 0
	case "up", "k":
		if m.scroll > 0 {
			m.scroll--
		}
	case "down", "j":
		m.scroll++
	case "a":
		m.screen = hubScreenContextAdd
		m.input = textedit.Field{}
		m.statusMsg = ""
	case "r", "i":
		m.screen = hubScreenContextAI
		m.input = textedit.Field{}
		m.statusMsg = ""
	case "e":
		m.chosen = hubAction{kind: hubActionEditFile, scope: contextTabScopes[m.tab]}
		return m, tea.Quit
	case "x":
		store := state.NewFileStore(m.dir)
		for _, ag := range []string{"agy", "claude", "opencode", "fake"} {
			_ = store.SaveProjectQASession(m.ctx, ag, "")
		}
		if refreshed, err := loadHubSnapshot(m.ctx, m.dir); err == nil {
			m.snap = refreshed
		}
		m.statusMsg = "memória persistente do QA reiniciada!"
	}
	return m, nil
}

func (m homeModel) handleProfilesScreen(key string) (tea.Model, tea.Cmd) {
	total := len(m.snap.profiles) + 1 // +1 para "+ Criar novo perfil"
	switch key {
	case "ctrl+c":
		m.chosen = hubAction{kind: hubActionQuit}
		return m, tea.Quit
	case "esc", "b", "q":
		m.screen = hubScreenMenu
		m.cursor = 0
		m.statusMsg = ""
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor+1 < total {
			m.cursor++
		}
	case "n", "a":
		m.chosen = hubAction{kind: hubActionConfigure}
		return m, tea.Quit
	case "d", "x":
		if m.cursor < len(m.snap.profiles) {
			target := m.snap.profiles[m.cursor].name
			if err := deleteSavedProfile(m.dir, target); err != nil {
				m.statusMsg = "erro: " + err.Error()
			} else {
				if refreshed, err := loadHubSnapshot(m.ctx, m.dir); err == nil {
					m.snap = refreshed
				}
				if m.cursor >= len(m.snap.profiles)+1 {
					m.cursor = max(0, len(m.snap.profiles))
				}
				m.statusMsg = fmt.Sprintf("perfil %q removido", target)
			}
		}
	case "enter":
		if m.cursor == len(m.snap.profiles) {
			m.chosen = hubAction{kind: hubActionConfigure}
			return m, tea.Quit
		}
		target := m.snap.profiles[m.cursor].name
		if err := activateSavedProfile(m.dir, target); err != nil {
			m.statusMsg = "erro: " + err.Error()
		} else {
			if refreshed, err := loadHubSnapshot(m.ctx, m.dir); err == nil {
				m.snap = refreshed
			}
			m.statusMsg = fmt.Sprintf("perfil %q ativado (demais perfis mantidos)!", target)
		}
	}
	return m, nil
}
